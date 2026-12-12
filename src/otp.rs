use std::sync::OnceLock;

use data_encoding::{Encoding, Specification};
use hmac::{Hmac, Mac};
use serde::{Deserialize, Serialize};
use sha1::Sha1;
use sha2::{Sha256, Sha512};
use zeroize::Zeroizing;

#[derive(Clone, Default, Deserialize, PartialEq, Eq, Serialize)]
#[serde(default)]
pub struct Account {
    pub id: String,
    pub issuer: String,
    pub name: String,
    pub secret: Zeroizing<String>,
    pub algorithm: String,
    pub digits: u32,
    pub period: u32,
}

impl Account {
    pub fn normalize(&mut self) -> Result<(), String> {
        self.issuer = self.issuer.trim().into();
        self.name = self.name.trim().into();
        if self.name.is_empty() {
            return Err("请填写账号名称".into());
        }
        for label in [&self.issuer, &self.name] {
            if label.chars().count() > 100 || label.chars().any(char::is_control) {
                return Err("名称最多 100 字，不能包含控制字符".into());
            }
        }
        let mut normalized = Zeroizing::new(String::new());
        for c in self
            .secret
            .chars()
            .filter(|c| !c.is_whitespace() && *c != '-')
        {
            let mut uppercase = c.to_uppercase();
            let first = uppercase.next().unwrap_or(c);
            normalized.push(if uppercase.next().is_none() { first } else { c });
        }
        let length = normalized.trim_end_matches('=').len();
        normalized.truncate(length);
        self.secret = normalized;
        if self.secret.len() > 1024 {
            return Err("密钥过长".into());
        }
        if decode_secret(&self.secret).is_none_or(|bytes| bytes.len() < 10) {
            return Err("请输入有效的 Base32 密钥（至少 80 位）".into());
        }

        self.algorithm = self.algorithm.trim().to_ascii_uppercase();
        if self.algorithm.is_empty() {
            self.algorithm = "SHA1".into();
        }
        if !matches!(self.algorithm.as_str(), "SHA1" | "SHA256" | "SHA512") {
            return Err("仅支持 SHA1、SHA256 和 SHA512".into());
        }
        if self.digits == 0 {
            self.digits = 6;
        }
        if !matches!(self.digits, 6 | 8) {
            return Err("验证码位数必须是 6 或 8".into());
        }
        if self.period == 0 {
            self.period = 30;
        }
        if self.period > 300 {
            return Err("刷新周期必须在 1–300 秒之间".into());
        }
        if self.id.is_empty() {
            let mut id = [0; 16];
            getrandom::fill(&mut id).map_err(|_| "无法生成账号 ID")?;
            self.id = format!("{:032x}", u128::from_be_bytes(id));
        }
        Ok(())
    }

    pub fn same_token(&self, other: &Self) -> bool {
        *self.secret == *other.secret
            && self.algorithm == other.algorithm
            && self.digits == other.digits
            && self.period == other.period
    }

    pub fn code(&self, unix: u64) -> Option<String> {
        if self.period == 0 || !matches!(self.digits, 6 | 8) {
            return None;
        }
        let secret = decode_secret(&self.secret)?;
        let counter = (unix / u64::from(self.period)).to_be_bytes();
        macro_rules! digest {
            ($hash:ty) => {{
                let mut mac = Hmac::<$hash>::new_from_slice(&secret).ok()?;
                mac.update(&counter);
                truncate(&mac.finalize().into_bytes())
            }};
        }
        let value = match self.algorithm.as_str() {
            "SHA1" => digest!(Sha1),
            "SHA256" => digest!(Sha256),
            "SHA512" => digest!(Sha512),
            _ => return None,
        } % 10_u32.pow(self.digits);
        Some(format!("{value:0width$}", width = self.digits as usize))
    }

    pub fn remaining(&self, unix: u64) -> u32 {
        self.period - (unix % u64::from(self.period)) as u32
    }
}

fn truncate(digest: &[u8]) -> u32 {
    let offset = usize::from(digest[digest.len() - 1] & 15);
    u32::from_be_bytes(digest[offset..offset + 4].try_into().expect("four bytes")) & 0x7fff_ffff
}

fn decode_secret(secret: &str) -> Option<Zeroizing<Vec<u8>>> {
    static BASE32: OnceLock<Encoding> = OnceLock::new();
    let encoding = BASE32.get_or_init(|| {
        let mut spec = Specification::new();
        spec.symbols.push_str("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567");
        spec.check_trailing_bits = false;
        spec.encoding().expect("valid Base32 encoding")
    });
    if !secret
        .bytes()
        .all(|b| b.is_ascii_uppercase() || (b'2'..=b'7').contains(&b))
    {
        return None;
    }
    // The previous unpadded Base32 decoder ignored incomplete final blocks
    // of these lengths. Their existing accounts must yield the same codes.
    let end = match secret.len() % 8 {
        tail @ (1 | 3 | 6) => secret.len() - tail,
        _ => secret.len(),
    };
    encoding
        .decode(&secret.as_bytes()[..end])
        .ok()
        .map(Zeroizing::new)
}

pub fn group_code(code: &str) -> String {
    let (left, right) = code.split_at(code.len() / 2);
    format!("{left} {right}")
}

pub fn parse_uri(raw: &str) -> Result<Account, String> {
    let (scheme, rest) = raw
        .trim()
        .split_once(':')
        .ok_or("请输入 otpauth://totp/ 链接")?;
    let rest = rest
        .strip_prefix("//")
        .filter(|_| scheme.eq_ignore_ascii_case("otpauth"))
        .ok_or("请输入 otpauth://totp/ 链接")?;
    let (rest, fragment) = rest.split_once('#').unwrap_or((rest, ""));
    if !fragment.is_empty() {
        return Err("无效的验证器链接".into());
    }
    let (target, query) = rest.split_once('?').unwrap_or((rest, ""));
    let (host, encoded_label) = target.split_once('/').unwrap_or((target, ""));
    if host != "totp" {
        return Err("目前仅支持按时间刷新的 TOTP 验证码".into());
    }
    let label = percent_decode(encoded_label, false).ok_or("无效的验证器链接")?;
    let (issuer, name) = label.split_once(':').unwrap_or(("", &label));
    let mut account = Account {
        issuer: issuer.into(),
        name: name.into(),
        ..Account::default()
    };
    let keys = ["secret", "issuer", "algorithm", "digits", "period"];
    let mut seen = [false; 5];
    for item in query.split('&').filter(|item| !item.is_empty()) {
        if item.contains(';') {
            return Err("验证器链接参数无效".into());
        }
        let (key, value) = item.split_once('=').unwrap_or((item, ""));
        let key = percent_decode(key, true).ok_or("验证器链接参数无效")?;
        let value = Zeroizing::new(percent_decode(value, true).ok_or("验证器链接参数无效")?);
        let Some(index) = keys.iter().position(|&k| k == key) else {
            continue;
        };
        if std::mem::replace(&mut seen[index], true) {
            return Err("验证器链接含有重复参数".into());
        }
        match keys[index] {
            "secret" => account.secret = value,
            "issuer" if !value.is_empty() => {
                if !issuer.is_empty() && issuer.trim() != value.trim() {
                    return Err("链接中的服务名称不一致".into());
                }
                account.issuer = value.to_string();
            }
            "algorithm" => account.algorithm = value.to_string(),
            "digits" => account.digits = positive_number(&value).ok_or("digits 参数无效")?,
            "period" => account.period = positive_number(&value).ok_or("period 参数无效")?,
            _ => {}
        }
    }
    account.normalize()?;
    Ok(account)
}

fn positive_number(value: &str) -> Option<u32> {
    value.parse::<u32>().ok().filter(|n| *n > 0)
}

fn percent_decode(value: &str, plus_as_space: bool) -> Option<String> {
    let mut raw = value.bytes();
    let mut decoded = Vec::with_capacity(value.len());
    while let Some(byte) = raw.next() {
        let byte = match byte {
            b'%' => {
                let high = char::from(raw.next()?).to_digit(16)?;
                let low = char::from(raw.next()?).to_digit(16)?;
                (high * 16 + low) as u8
            }
            b'+' if plus_as_space => b' ',
            _ => byte,
        };
        decoded.push(byte);
    }
    String::from_utf8(decoded).ok()
}

pub fn parse_uris(raw: &str) -> Result<Vec<Account>, String> {
    if raw.len() > 128 << 10 {
        return Err("导入内容过长".into());
    }
    let mut accounts = Vec::new();
    for line in raw.lines().filter(|line| !line.trim().is_empty()) {
        if accounts.len() == 200 {
            return Err("每次最多导入 200 个账号".into());
        }
        accounts.push(parse_uri(line)?);
    }
    if accounts.is_empty() {
        return Err("请先粘贴验证器链接".into());
    }
    Ok(accounts)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rfc6238_vectors() {
        let secrets = [
            "12345678901234567890",
            "12345678901234567890123456789012",
            "1234567890123456789012345678901234567890123456789012345678901234",
        ];
        let vectors = [
            (59, ["94287082", "46119246", "90693936"]),
            (1_111_111_109, ["07081804", "68084774", "25091201"]),
            (1_111_111_111, ["14050471", "67062674", "99943326"]),
            (1_234_567_890, ["89005924", "91819424", "93441116"]),
            (2_000_000_000, ["69279037", "90698825", "38618901"]),
            (20_000_000_000, ["65353130", "77737706", "47863826"]),
        ];
        for (i, algorithm) in ["SHA1", "SHA256", "SHA512"].into_iter().enumerate() {
            let account = Account {
                algorithm: algorithm.into(),
                digits: 8,
                period: 30,
                secret: Zeroizing::new(data_encoding::BASE32_NOPAD.encode(secrets[i].as_bytes())),
                ..Account::default()
            };
            for (unix, codes) in vectors {
                assert_eq!(
                    account.code(unix).as_deref(),
                    Some(codes[i]),
                    "{algorithm} at {unix}"
                );
            }
        }
    }

    #[test]
    fn provisioning_and_refresh_boundaries() {
        let account = parse_uri(
            "otpauth://totp/GitHub:zer%2Btest%40example.test?secret=jbswy3dpehpk3pxp&issuer=GitHub",
        )
        .unwrap();
        assert_eq!(account.name, "zer+test@example.test");
        assert_eq!(
            (account.algorithm.as_str(), account.digits, account.period),
            ("SHA1", 6, 30)
        );
        assert_eq!(account.secret.as_str(), "JBSWY3DPEHPK3PXP");
        assert!(!account.id.is_empty());
        assert_eq!(account.remaining(59), 1);
        assert_eq!(account.remaining(60), 30);
        assert_ne!(account.code(59), account.code(60));
        assert_eq!(group_code("012345"), "012 345");
    }

    #[test]
    fn rejects_bad_links_and_partial_batches() {
        let base = "otpauth://totp/Test:zer?secret=JBSWY3DPEHPK3PXP";
        for suffix in [
            "&period=-1",
            "&period=0",
            "&period=NaN",
            "&digits=7",
            "&algorithm=MD5",
            "&issuer=Other",
            "&secret=ABCD",
            "&name=%B?",
            "#fragment",
        ] {
            assert!(parse_uri(&format!("{base}{suffix}")).is_err());
        }
        assert!(parse_uri(&base.replace("totp", "hotp")).is_err());
        assert!(parse_uris(&format!("{base}\nnot a link")).is_err());
    }

    #[test]
    fn legacy_base32_partial_blocks_match() {
        let base = "JBSWY3DPEHPK3PXP";
        assert_eq!(
            *decode_secret(base).unwrap(),
            *decode_secret(&format!("{base}ABC")).unwrap()
        );
        assert_eq!(
            *decode_secret(&format!("{base}AA")).unwrap(),
            *decode_secret(&format!("{base}AD")).unwrap()
        );
    }
}
