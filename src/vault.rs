use std::collections::HashSet;
use std::fs::{self, DirBuilder, File, OpenOptions};
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};
use std::time::{SystemTime, UNIX_EPOCH};

use aes_gcm::aead::{Aead, Payload};
use aes_gcm::{Aes256Gcm, KeyInit};
use base64::{Engine, engine::general_purpose::STANDARD};
use serde::{Deserialize, Serialize};
use sha2::Sha256;
use tempfile::NamedTempFile;
use zeroize::Zeroizing;

use crate::otp::Account;

const ITERATIONS: u32 = 600_000;
const MAX_SIZE: usize = 4 << 20;
const VERSION: u32 = 3;
const V1_AAD: &[u8] = b"ZerAuth vault v1";
const V2_AAD: &[u8] = b"ZerAuth vault v2";
const V3_AAD: &[u8] = b"ZerAuth vault v3";
const PASSWORD_ERROR: &str = "密码不正确，或保险库已损坏";

#[derive(Deserialize, Serialize)]
struct Envelope {
    version: u32,
    iterations: u32,
    salt: String,
    nonce: String,
    ciphertext: String,
}

#[derive(Clone, Deserialize, PartialEq, Eq, Serialize)]
pub struct Credential {
    pub id: String,
    pub platform: String,
    pub username: String,
    pub password: Zeroizing<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub history: Vec<PreviousPassword>,
}

#[derive(Clone, Deserialize, PartialEq, Eq, Serialize)]
pub struct PreviousPassword {
    pub replaced_at: u64,
    password: Zeroizing<String>,
}

impl Credential {
    pub fn update_password(&mut self, password: Zeroizing<String>) {
        if password.is_empty() || *password == *self.password {
            return;
        }
        self.history.push(PreviousPassword {
            replaced_at: SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap_or_default()
                .as_secs(),
            password: std::mem::replace(&mut self.password, password),
        });
    }

    pub fn password_at(&self, history_index: Option<u32>) -> Option<&str> {
        match history_index {
            Some(index) => Some(self.history.get(index as usize)?.password.as_str()),
            None => Some(self.password.as_str()),
        }
    }
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct VaultContents {
    accounts: Vec<Account>,
    credentials: Vec<Credential>,
}

pub struct Vault {
    path: PathBuf,
    _lock: File,
    salt: [u8; 32],
    key: Zeroizing<[u8; 32]>,
    accounts: Vec<Account>,
    credentials: Vec<Credential>,
}

pub fn path(dir: &Path) -> PathBuf {
    #[cfg(target_os = "android")]
    if dir.ends_with("files/nsh/dev.zer.auth")
        && let Some(files) = dir.ancestors().nth(2)
    {
        // Standalone NSH adds nsh/<app id> to Context.getFilesDir(). Keep
        // opening the existing file directly in the private files directory.
        return files.join("accounts.vault");
    }
    dir.join("accounts.vault")
}

pub fn exists(path: &Path) -> Result<bool, String> {
    match fs::metadata(path) {
        Ok(info) if info.is_file() => Ok(true),
        Ok(_) => Err("保险库路径不是文件".into()),
        Err(error) if error.kind() == io::ErrorKind::NotFound => Ok(false),
        Err(error) => Err(format!("无法访问保险库：{error}")),
    }
}

impl Vault {
    pub fn create(path: PathBuf, password: &str) -> Result<Self, String> {
        if password.chars().count() < 8 {
            return Err("主密码至少需要 8 个字符".into());
        }
        let lock = lock_file(&path)?;
        if exists(&path)? {
            return Err("保险库已存在，请解锁".into());
        }
        let mut salt = [0; 32];
        getrandom::fill(&mut salt).map_err(|_| "无法生成保险库盐值")?;
        let vault = Self {
            path,
            _lock: lock,
            salt,
            key: derive_key(password, &salt),
            accounts: Vec::new(),
            credentials: Vec::new(),
        };
        vault.write(&[], &[], true)?;
        Ok(vault)
    }

    pub fn open(path: PathBuf, password: &str) -> Result<Self, String> {
        Self::open_with_key(path, |salt| Some(derive_key(password, salt)))?
            .ok_or_else(|| PASSWORD_ERROR.into())
    }

    #[cfg(any(target_os = "android", test))]
    pub fn open_with_biometric(
        path: PathBuf,
        material: &Zeroizing<[u8; 64]>,
    ) -> Result<Option<Self>, String> {
        Self::open_with_key(path, |salt| {
            if salt != &material[..32] {
                return None;
            }
            let mut key = Zeroizing::new([0; 32]);
            key.copy_from_slice(&material[32..]);
            Some(key)
        })
    }

    #[cfg(any(target_os = "android", test))]
    pub fn biometric_material(&self) -> Zeroizing<[u8; 64]> {
        let mut material = Zeroizing::new([0; 64]);
        material[..32].copy_from_slice(&self.salt);
        material[32..].copy_from_slice(self.key.as_ref());
        material
    }

    #[cfg(target_os = "android")]
    pub fn verify_password(&self, password: &str) -> bool {
        use subtle::ConstantTimeEq;

        self.key.ct_eq(&*derive_key(password, &self.salt)).into()
    }

    fn open_with_key(
        path: PathBuf,
        key_for_salt: impl FnOnce(&[u8; 32]) -> Option<Zeroizing<[u8; 32]>>,
    ) -> Result<Option<Self>, String> {
        let lock = lock_file(&path)?;
        let mut data = Vec::new();
        File::open(&path)
            .and_then(|file| file.take(MAX_SIZE as u64 + 1).read_to_end(&mut data))
            .map_err(|_| "无法读取保险库文件")?;
        if data.len() > MAX_SIZE {
            return Err("无法读取保险库文件".into());
        }
        let e: Envelope = serde_json::from_slice(&data).map_err(|_| "保险库格式已损坏")?;
        let unsupported = "不支持或已损坏的保险库格式";
        if e.iterations != ITERATIONS {
            return Err(unsupported.into());
        }
        let aad = match e.version {
            1 => V1_AAD,
            2 => V2_AAD,
            VERSION => V3_AAD,
            _ => return Err(unsupported.into()),
        };
        let salt: [u8; 32] = STANDARD
            .decode(e.salt)
            .ok()
            .and_then(|s| s.try_into().ok())
            .ok_or(unsupported)?;
        let nonce: [u8; 12] = STANDARD
            .decode(e.nonce)
            .ok()
            .and_then(|n| n.try_into().ok())
            .ok_or(unsupported)?;
        let ciphertext = STANDARD.decode(e.ciphertext).map_err(|_| unsupported)?;
        let Some(key) = key_for_salt(&salt) else {
            return Ok(None);
        };
        let cipher = Aes256Gcm::new((&*key).into());
        let Ok(plain) = cipher.decrypt(
            (&nonce).into(),
            Payload {
                msg: &ciphertext,
                aad,
            },
        ) else {
            return Ok(None);
        };
        let plain = Zeroizing::new(plain);
        let invalid = "保险库内容无效";
        let VaultContents {
            mut accounts,
            mut credentials,
        } = if e.version == 1 {
            // The Go writer encoded an empty account list as JSON null.
            VaultContents {
                accounts: serde_json::from_slice::<Option<_>>(&plain)
                    .map_err(|_| invalid)?
                    .unwrap_or_default(),
                credentials: Vec::new(),
            }
        } else {
            serde_json::from_slice(&plain).map_err(|_| invalid)?
        };
        validate_accounts(&mut accounts)?;
        validate_credentials(&mut credentials)?;
        Ok(Some(Self {
            path,
            _lock: lock,
            salt,
            key,
            accounts,
            credentials,
        }))
    }

    pub fn accounts(&self) -> &[Account] {
        &self.accounts
    }

    pub fn save_accounts(&mut self, mut accounts: Vec<Account>) -> Result<(), String> {
        validate_accounts(&mut accounts)?;
        self.write(&accounts, &self.credentials, false)?;
        self.accounts = accounts;
        Ok(())
    }

    pub fn credentials(&self) -> &[Credential] {
        &self.credentials
    }

    pub fn credential(&self, id: &str) -> Option<&Credential> {
        self.credentials
            .iter()
            .find(|credential| credential.id == id)
    }

    pub fn save_credentials(&mut self, mut credentials: Vec<Credential>) -> Result<(), String> {
        validate_credentials(&mut credentials)?;
        self.write(&self.accounts, &credentials, false)?;
        self.credentials = credentials;
        Ok(())
    }

    fn write(
        &self,
        accounts: &[Account],
        credentials: &[Credential],
        create: bool,
    ) -> Result<(), String> {
        #[derive(Serialize)]
        struct ContentsRef<'a> {
            accounts: &'a [Account],
            credentials: &'a [Credential],
        }

        let plain = Zeroizing::new(
            serde_json::to_vec(&ContentsRef {
                accounts,
                credentials,
            })
            .map_err(|_| "无法编码保险库")?,
        );
        let mut nonce = [0; 12];
        getrandom::fill(&mut nonce).map_err(|_| "无法生成保险库随机数")?;
        let cipher = Aes256Gcm::new((&*self.key).into());
        let ciphertext = cipher
            .encrypt(
                (&nonce).into(),
                Payload {
                    msg: &plain,
                    aad: V3_AAD,
                },
            )
            .map_err(|_| "无法加密保险库")?;
        let data = serde_json::to_vec(&Envelope {
            version: VERSION,
            iterations: ITERATIONS,
            salt: STANDARD.encode(self.salt),
            nonce: STANDARD.encode(nonce),
            ciphertext: STANDARD.encode(ciphertext),
        })
        .map_err(|_| "无法编码保险库")?;
        if data.len() > MAX_SIZE {
            return Err("保险库文件已达大小上限".into());
        }
        write_atomic(&self.path, &data, create).map_err(|error| error.to_string())
    }
}

fn derive_key(password: &str, salt: &[u8]) -> Zeroizing<[u8; 32]> {
    let mut key = Zeroizing::new([0; 32]);
    pbkdf2::pbkdf2_hmac::<Sha256>(password.as_bytes(), salt, ITERATIONS, key.as_mut());
    key
}

fn validate_accounts(accounts: &mut [Account]) -> Result<(), String> {
    if accounts.len() > 1000 {
        return Err("最多保存 1000 个账号".into());
    }
    let mut ids = HashSet::with_capacity(accounts.len());
    for account in accounts {
        account
            .normalize()
            .map_err(|error| format!("账号无效：{error}"))?;
        if !ids.insert(account.id.as_str()) {
            return Err("账号 ID 重复".into());
        }
    }
    Ok(())
}

fn validate_credentials(credentials: &mut [Credential]) -> Result<(), String> {
    if credentials.len() > 1000 {
        return Err("最多保存 1000 个密码条目".into());
    }
    let mut ids = HashSet::with_capacity(credentials.len());
    for credential in credentials {
        credential.platform = credential.platform.trim().into();
        if credential.platform.is_empty() {
            return Err("请填写平台名称".into());
        }
        if credential.platform.chars().count() > 100
            || credential.platform.chars().any(char::is_control)
        {
            return Err("平台名称最多 100 字，不能包含控制字符".into());
        }
        if credential.username.trim().is_empty() {
            return Err("请填写登录账号".into());
        }
        if credential.username.chars().count() > 512
            || credential.username.chars().any(char::is_control)
        {
            return Err("登录账号最多 512 字，不能包含控制字符".into());
        }
        validate_password(&credential.password)?;
        for previous in &credential.history {
            validate_password(&previous.password)?;
        }
        if credential.id.is_empty() {
            let mut id = [0; 16];
            getrandom::fill(&mut id).map_err(|_| "无法生成密码条目 ID")?;
            credential.id = format!("{:032x}", u128::from_be_bytes(id));
        }
        if !ids.insert(credential.id.as_str()) {
            return Err("密码条目 ID 重复".into());
        }
    }
    Ok(())
}

fn validate_password(password: &str) -> Result<(), String> {
    if password.is_empty() {
        return Err("请填写登录密码".into());
    }
    if password.len() > 16 * 1024 {
        return Err("登录密码过长".into());
    }
    Ok(())
}

fn lock_file(path: &Path) -> Result<File, String> {
    let dir = path.parent().ok_or("无法定位保险库目录")?;
    let mut builder = DirBuilder::new();
    builder.recursive(true);
    let mut options = OpenOptions::new();
    options.read(true).write(true).create(true).truncate(false);
    #[cfg(unix)]
    {
        use std::os::unix::fs::{DirBuilderExt, OpenOptionsExt};
        builder.mode(0o700);
        options.mode(0o600);
    }
    builder
        .create(dir)
        .map_err(|error| format!("无法创建保险库目录：{error}"))?;
    let file = options
        .open(dir.join(".accounts.lock"))
        .map_err(|error| format!("无法访问保险库：{error}"))?;
    file.try_lock()
        .map_err(|_| "保险库正被另一个运行中的 ZerAuth 使用")?;
    Ok(file)
}

fn write_atomic(path: &Path, data: &[u8], create: bool) -> io::Result<()> {
    let mut temporary = NamedTempFile::new_in(path.parent().expect("vault has a parent"))?;
    temporary.write_all(data)?;
    temporary.as_file().sync_all()?;
    if create {
        temporary.persist_noclobber(path)?;
    } else {
        temporary.persist(path)?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    const PASSWORD: &str = "legacy fixture password";

    #[test]
    fn biometric_material_only_opens_its_vault_and_preserves_password_access() {
        let dir = tempfile::tempdir().unwrap();
        let original = path(dir.path());
        fs::write(
            &original,
            include_bytes!("../tests/fixtures/legacy-v1.json"),
        )
        .unwrap();

        let material = Vault::open(original.clone(), PASSWORD)
            .unwrap()
            .biometric_material();
        let mut unlocked = Vault::open_with_biometric(original.clone(), &material)
            .unwrap()
            .unwrap();
        let mut accounts = unlocked.accounts().to_vec();
        accounts[0].name = "生物识别解锁后保存".into();
        unlocked.save_accounts(accounts).unwrap();
        drop(unlocked);
        assert_eq!(
            Vault::open(original.clone(), PASSWORD).unwrap().accounts()[0].name,
            "生物识别解锁后保存"
        );

        let replacement = path(&dir.path().join("replacement"));
        drop(Vault::create(replacement.clone(), PASSWORD).unwrap());
        assert!(
            Vault::open_with_biometric(replacement, &material)
                .unwrap()
                .is_none()
        );
        let mut wrong_key = material;
        wrong_key[32] ^= 1;
        assert!(
            Vault::open_with_biometric(original, &wrong_key)
                .unwrap()
                .is_none()
        );
    }

    #[test]
    fn opens_and_updates_a_vault_written_by_the_go_release() {
        let dir = tempfile::tempdir().unwrap();
        let path = path(dir.path());
        fs::write(&path, include_bytes!("../tests/fixtures/legacy-v1.json")).unwrap();
        let mut opened = Vault::open(path.clone(), PASSWORD).unwrap();
        let mut accounts = opened.accounts().to_vec();
        let account = &mut accounts[0];
        assert_eq!(account.id, "0123456789abcdef0123456789abcdef");
        assert_eq!(account.name, "旧账号@example.test");
        assert_eq!(
            (account.algorithm.as_str(), account.digits, account.period),
            ("SHA256", 8, 45)
        );
        account.name = "新备注".into();
        opened.save_accounts(accounts).unwrap();
        drop(opened);
        let reopened = Vault::open(path, PASSWORD).unwrap();
        assert_eq!(reopened.accounts()[0].name, "新备注");
    }

    #[test]
    fn adding_a_credential_upgrades_legacy_data_without_losing_otp_or_key_access() {
        let dir = tempfile::tempdir().unwrap();
        let path = path(dir.path());
        let legacy = include_bytes!("../tests/fixtures/legacy-v1.json");
        fs::write(&path, legacy).unwrap();
        let mut vault = Vault::open(path.clone(), PASSWORD).unwrap();
        let material = vault.biometric_material();
        let mut accounts = vault.accounts().to_vec();
        assert!(vault.credentials().is_empty());

        let password = "  私有🔐 ! password  ";
        let mut credential = Credential {
            id: String::new(),
            platform: "Example Platform".into(),
            username: "private-user@example.test".into(),
            password: Zeroizing::new(String::new()),
            history: Vec::new(),
        };
        assert!(vault.save_credentials(vec![credential.clone()]).is_err());
        assert_eq!(fs::read(&path).unwrap(), legacy);
        assert!(vault.credentials().is_empty());

        credential.password.push_str(password);
        vault.save_credentials(vec![credential]).unwrap();
        let added = fs::read_to_string(&path).unwrap();
        let added_envelope: Envelope = serde_json::from_str(&added).unwrap();
        assert_eq!(added_envelope.version, VERSION);
        assert!(!added.contains(password.trim()));
        assert!(!added.contains("Example Platform"));
        assert!(!added.contains("private-user@example.test"));

        accounts[0].name = "更新的验证码账号".into();
        vault.save_accounts(accounts.clone()).unwrap();
        let mut updated: Envelope = serde_json::from_slice(&fs::read(&path).unwrap()).unwrap();
        assert_ne!(added_envelope.nonce, updated.nonce);
        drop(vault);

        let opened = Vault::open(path.clone(), PASSWORD).unwrap();
        assert!(opened.accounts() == accounts);
        assert_eq!(opened.credentials()[0].password.as_str(), password);
        drop(opened);
        let mut biometric = Vault::open_with_biometric(path.clone(), &material)
            .unwrap()
            .unwrap();
        assert_eq!(biometric.credentials()[0].password.as_str(), password);
        biometric.save_credentials(Vec::new()).unwrap();
        drop(biometric);
        let reopened = Vault::open(path.clone(), PASSWORD).unwrap();
        assert!(reopened.accounts() == accounts);
        assert!(reopened.credentials().is_empty());
        drop(reopened);

        // The encrypted payload authenticates its format version as well as its contents.
        updated.version = 2;
        fs::write(&path, serde_json::to_vec(&updated).unwrap()).unwrap();
        assert_eq!(
            Vault::open(path, PASSWORD).err().as_deref(),
            Some(PASSWORD_ERROR)
        );
    }

    #[test]
    fn retains_password_history_when_updating_a_version_two_vault() {
        let dir = tempfile::tempdir().unwrap();
        let path = path(dir.path());
        let previous_vault = include_bytes!("../tests/fixtures/credentials-v2.json");
        fs::write(&path, previous_vault).unwrap();
        let master = "history fixture master";
        let original = "  旧版密码🔐  ";
        let second = "second-synthetic-history-password";
        let newest = "current-synthetic-history-password";
        let mut vault = Vault::open(path.clone(), master).unwrap();
        assert_eq!(fs::read(&path).unwrap(), previous_vault);

        let mut credentials = vault.credentials().to_vec();
        let entry = &mut credentials[0];
        assert_eq!(entry.username, "legacy-password@example.test");
        assert_eq!(entry.password_at(None), Some(original));
        entry.update_password(Zeroizing::new(String::new()));
        entry.update_password(Zeroizing::new(original.into()));
        assert!(entry.history.is_empty());

        entry.update_password(Zeroizing::new(second.into()));
        entry.update_password(Zeroizing::new(newest.into()));
        assert!(entry.history.iter().all(|old| old.replaced_at > 0));
        vault.save_credentials(credentials.clone()).unwrap();
        let data = fs::read_to_string(&path).unwrap();
        assert_eq!(
            serde_json::from_str::<Envelope>(&data).unwrap().version,
            VERSION
        );
        assert!(!data.contains(second));
        assert!(!data.contains(newest));

        let mut oversized = credentials.clone();
        oversized[0].update_password(Zeroizing::new("x".repeat(16 * 1024 + 1)));
        assert!(vault.save_credentials(oversized).is_err());
        assert!(vault.credentials() == credentials);
        assert_eq!(fs::read_to_string(&path).unwrap(), data);
        drop(vault);

        let unlocked = Vault::open(path, master).unwrap();
        let entry = &unlocked.credentials()[0];
        assert_eq!(entry.password_at(None), Some(newest));
        assert_eq!(entry.password_at(Some(0)), Some(original));
        assert_eq!(entry.password_at(Some(1)), Some(second));
        assert_eq!(entry.password_at(Some(2)), None);
        assert!(entry.history == credentials[0].history);
    }

    #[test]
    fn persists_atomically_and_rejects_wrong_password_and_tampering() {
        let dir = tempfile::tempdir().unwrap();
        let path = path(dir.path());
        assert!(Vault::create(path.clone(), "short").is_err());
        let mut vault = Vault::create(path.clone(), PASSWORD).unwrap();
        assert!(Vault::open(path.clone(), PASSWORD).is_err());
        let empty = fs::read(&path).unwrap();
        assert!(vault.save_accounts(vec![Account::default()]).is_err());
        assert_eq!(fs::read(&path).unwrap(), empty);
        assert!(vault.accounts().is_empty());
        let account = crate::otp::parse_uri(
            "otpauth://totp/Test:private%40example.test?secret=JBSWY3DPEHPK3PXP",
        )
        .unwrap();
        vault.save_accounts(vec![account.clone()]).unwrap();
        drop(vault);
        let data = fs::read_to_string(&path).unwrap();
        assert!(!data.contains(account.secret.as_str()));
        assert!(!data.contains(&account.name));
        #[cfg(unix)]
        {
            use std::os::unix::fs::PermissionsExt;
            assert_eq!(
                fs::metadata(&path).unwrap().permissions().mode() & 0o777,
                0o600
            );
        }
        assert!(Vault::open(path.clone(), PASSWORD).unwrap().accounts()[0] == account);
        assert_eq!(
            Vault::open(path.clone(), "incorrect password")
                .err()
                .as_deref(),
            Some(PASSWORD_ERROR)
        );
        assert!(Vault::create(path.clone(), PASSWORD).is_err());
        let mut e: Envelope = serde_json::from_str(&data).unwrap();
        let mut bytes = STANDARD.decode(e.ciphertext).unwrap();
        bytes[0] ^= 1;
        e.ciphertext = STANDARD.encode(bytes);
        fs::write(&path, serde_json::to_vec(&e).unwrap()).unwrap();
        assert_eq!(
            Vault::open(path, PASSWORD).err().as_deref(),
            Some(PASSWORD_ERROR)
        );
    }
}
