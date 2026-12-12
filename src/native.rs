use std::{
    path::PathBuf,
    sync::{Arc, Mutex, MutexGuard},
};

use nsh_core::{picker::PickRequest, prelude::*};
use zeroize::Zeroizing;

use crate::{
    biometric::{self, BiometricResult, BiometricSettings},
    otp::{self, Account},
    providers::{self, Provider},
    qr,
    vault::{self, Credential, Vault},
};

#[derive(JsObject)]
pub struct Preset {
    pub id: String,
    pub name: String,
    pub mark: String,
}

#[derive(JsObject)]
pub struct AccountSummary {
    pub id: String,
    pub issuer: String,
    pub name: String,
    pub period: u32,
}

#[derive(JsObject)]
pub struct AccountGroup {
    pub id: String,
    pub name: String,
    pub mark: String,
    pub accounts: Vec<AccountSummary>,
}

#[derive(JsObject)]
pub struct Fields {
    pub issuer: String,
    pub name: String,
    pub secret: String,
    pub algorithm: String,
    pub digits: u32,
    pub period: u32,
}

#[derive(JsObject)]
pub struct Code {
    pub id: String,
    pub value: String,
    pub remaining: u32,
}

#[derive(JsObject)]
pub struct CredentialSummary {
    pub id: String,
    pub platform: String,
    pub username: String,
}

#[derive(JsObject)]
pub struct PasswordHistoryEntry {
    pub index: u32,
    pub replaced_at: f64,
}

/// Native operations for the local vault and image picker.
#[module]
pub struct Auth;

#[module]
impl Auth {
    /// Whether the platform's vault file has been created.
    pub async fn vault_exists() -> Result<bool, String> {
        vault::exists(&vault_path()?)
    }

    /// Creates or opens the encrypted vault on a background worker.
    pub async fn unlock(password: String, create: bool) -> Result<Session, String> {
        let path = vault_path()?;
        let password = Zeroizing::new(password);
        #[cfg(target_os = "android")]
        let generation = {
            let generation = biometric::generation();
            let _ = biometric::attach().await;
            generation
        };
        let vault = blocking(move || {
            if create {
                Vault::create(path, &password)
            } else {
                Vault::open(path, &password)
            }
        })
        .await
        .map_err(|_| "无法打开保险库")??;
        let session = Session::new(vault, true);
        #[cfg(target_os = "android")]
        biometric::register(&session.vault, generation)?;
        Ok(session)
    }

    /// Checks local biometric binding and availability without opening a prompt.
    pub async fn biometric_settings() -> Result<BiometricSettings, String> {
        #[cfg(target_os = "android")]
        return biometric::settings().await;
        #[cfg(not(target_os = "android"))]
        Ok(BiometricSettings::default())
    }

    /// Gets the vault key using system biometric authentication.
    pub async fn unlock_biometric() -> Result<Option<Instance<Session>>, JsError> {
        #[cfg(target_os = "android")]
        {
            let generation = biometric::generation();
            let fail = |message: String| JsError::Error(message);
            let material = match biometric::authenticate().await {
                Ok(material) => material,
                Err(BiometricResult::Canceled) => return Ok(None),
                Err(result) => return Err(biometric_unlock_error(result)),
            };
            let path = vault_path().map_err(fail)?;
            let vault = blocking(move || Vault::open_with_biometric(path, &material))
                .await
                .map_err(|_| fail("无法打开保险库".into()))?
                .map_err(fail)?;
            if let Some(vault) = vault {
                let session = Session::new(vault, false);
                biometric::register(&session.vault, generation).map_err(fail)?;
                return Ok(Some(Instance::new(session)));
            }
            biometric::invalidate().await;
            Err(biometric_unlock_error(BiometricResult::Changed))
        }
        #[cfg(not(target_os = "android"))]
        Ok(None)
    }

    /// Remembers the user's choice to skip the initial suggestion.
    pub async fn dismiss_biometric_suggestion() -> Result<(), String> {
        #[cfg(target_os = "android")]
        return biometric::dismiss_suggestion().await;
        #[cfg(not(target_os = "android"))]
        Ok(())
    }

    /// The choices shown in the manual entry form.
    pub fn providers() -> Vec<Preset> {
        Provider::ALL
            .into_iter()
            .map(|p| Preset {
                id: p.id().into(),
                name: p.name().into(),
                mark: p.mark().into(),
            })
            .collect()
    }

    /// The preset matching an issuer or one of its legacy aliases.
    pub fn provider_for_issuer(issuer: String) -> String {
        Provider::from_issuer(&issuer).id().into()
    }

    /// Clears a password copy only while it still owns the clipboard.
    pub async fn clear_password_copy(marker: String) {
        #[cfg(any(target_os = "macos", target_os = "android"))]
        crate::password_clipboard::clear(marker).await;
        #[cfg(not(any(target_os = "macos", target_os = "android")))]
        let _ = marker;
    }

    /// Picks one image and returns its provisioning link, or null on cancel.
    pub async fn pick_qr() -> Result<Option<String>, String> {
        let mut request = PickRequest::default();
        request.max_dimension = Some(nsh_core::geometry::DevicePixels(2048));
        let Some(file) = pick_images(request).await.into_iter().next() else {
            return Ok(None);
        };
        blocking(move || qr::decode(file.data.as_ref()))
            .await
            .map_err(|_| "无法识别二维码")?
            .map(Some)
    }
}

#[cfg(target_os = "android")]
fn biometric_unlock_error(result: BiometricResult) -> JsError {
    match result {
        BiometricResult::UsePassword => {
            JsError::Error("请输入主密码".into()).with_code("BIOMETRIC_USE_PASSWORD")
        }
        BiometricResult::Changed => JsError::Error("指纹需要重新绑定。请先用主密码解锁。".into())
            .with_code("BIOMETRIC_CHANGED"),
        _ => JsError::Error("暂时无法使用生物识别，请使用主密码".into()),
    }
}

fn vault_path() -> Result<PathBuf, String> {
    // The QA runner uses a fresh directory and the release build always uses
    // the native host's data directory.
    #[cfg(debug_assertions)]
    if let Some(path) = std::env::var_os("ZER_AUTH_TEST_DIR") {
        return Ok(vault::path(&PathBuf::from(path)));
    }
    data_dir()
        .map(|dir| vault::path(&dir))
        .ok_or_else(|| "无法定位保险库目录".into())
}

/// An unlocked vault. Its encryption key stays in Rust for the session.
#[class]
pub struct Session {
    vault: VaultCell,
    #[cfg(target_os = "android")]
    password_verified: bool,
}

pub(crate) type VaultCell = Arc<Mutex<Option<Vault>>>;

#[class]
impl Session {
    /// Locks the vault and releases the key and file lock.
    pub fn close(&mut self) {
        self.vault().take();
    }

    /// Whether the native session is still open after a device or background lock.
    pub fn is_open(&self) -> bool {
        self.vault().is_some()
    }

    /// Binds biometric unlock after verifying the master password in this session.
    pub async fn enable_biometric(
        this: Instance<Self>,
        password: Option<String>,
    ) -> Result<BiometricResult, String> {
        #[cfg(target_os = "android")]
        {
            if this.is_disposed() {
                return Err(biometric::LOCKED.into());
            }
            let (vault, password_verified) =
                this.with(|session| (Arc::clone(&session.vault), session.password_verified));
            if let Some(password) = password {
                let password = Zeroizing::new(password);
                let for_verification = Arc::clone(&vault);
                let matches = blocking(move || {
                    for_verification
                        .lock()
                        .unwrap_or_else(|e| e.into_inner())
                        .as_ref()
                        .map(|vault| vault.verify_password(&password))
                })
                .await
                .map_err(|_| "无法验证主密码")?
                .ok_or(biometric::LOCKED)?;
                if !matches {
                    return Err("主密码不正确".into());
                }
            } else if !password_verified {
                return Err("请先验证主密码".into());
            }
            if vault.lock().unwrap_or_else(|e| e.into_inner()).is_none() {
                return Ok(BiometricResult::Canceled);
            }
            return biometric::enroll(vault).await;
        }
        #[cfg(not(target_os = "android"))]
        {
            let _ = (this, Zeroizing::new(password));
            Ok(BiometricResult::Retry)
        }
    }

    /// Removes this device's biometric binding from an open session.
    pub async fn disable_biometric(this: Instance<Self>) -> Result<(), String> {
        if this.is_disposed() || !this.with(Self::is_open) {
            return Err(biometric::LOCKED.into());
        }
        #[cfg(target_os = "android")]
        return biometric::disable().await;
        #[cfg(not(target_os = "android"))]
        Ok(())
    }

    /// Account metadata grouped by platform, without the TOTP secrets.
    pub fn groups(&self) -> Vec<AccountGroup> {
        let vault = self.vault();
        let accounts = vault.as_ref().map(Vault::accounts).unwrap_or_default();
        providers::groups(accounts)
            .into_iter()
            .map(|group| AccountGroup {
                mark: Provider::from_issuer(&group.accounts[0].issuer)
                    .mark()
                    .into(),
                id: group.category.id,
                name: group.category.name,
                accounts: group
                    .accounts
                    .into_iter()
                    .map(|a| AccountSummary {
                        id: a.id.clone(),
                        issuer: a.issuer.clone(),
                        name: a.name.clone(),
                        period: a.period,
                    })
                    .collect(),
            })
            .collect()
    }

    /// Loads one account's editable fields for the masked edit form.
    pub fn fields(&self, id: String) -> Option<Fields> {
        let vault = self.vault();
        let account = vault.as_ref()?.accounts().iter().find(|a| a.id == id)?;
        Some(Fields {
            issuer: account.issuer.clone(),
            name: account.name.clone(),
            secret: account.secret.to_string(),
            algorithm: account.algorithm.clone(),
            digits: account.digits,
            period: account.period,
        })
    }

    /// Current display values and countdowns at the given Unix second.
    pub fn codes(&self, unix: f64) -> Vec<Code> {
        let unix = unix as u64;
        let vault = self.vault();
        let accounts = vault.as_ref().map(Vault::accounts).unwrap_or_default();
        accounts
            .iter()
            .filter_map(|account| {
                Some(Code {
                    id: account.id.clone(),
                    value: otp::group_code(&account.code(unix)?),
                    remaining: account.remaining(unix),
                })
            })
            .collect()
    }

    /// The raw code for a copy operation at the given Unix second.
    pub fn code(&self, id: String, unix: f64) -> Option<String> {
        self.vault()
            .as_ref()?
            .accounts()
            .iter()
            .find(|a| a.id == id)?
            .code(unix as u64)
    }

    /// Adds or edits a manual account and persists the change.
    pub fn save_account(&mut self, fields: Fields, id: Option<String>) -> Result<(), String> {
        let mut account = Account {
            id: id.clone().unwrap_or_default(),
            issuer: fields.issuer,
            name: fields.name,
            secret: Zeroizing::new(fields.secret),
            algorithm: fields.algorithm,
            digits: fields.digits,
            period: fields.period,
        };
        let mut vault = self.vault();
        let vault = vault.as_mut().ok_or(biometric::LOCKED)?;
        if account.name.trim().is_empty() {
            account.name = providers::next_account_name(vault.accounts(), &account.issuer);
        }
        account.normalize()?;
        let mut accounts = vault.accounts().to_vec();
        if accounts
            .iter()
            .any(|old| old.id != account.id && old.same_token(&account))
        {
            return Err("此密钥已添加".into());
        }
        if let Some(id) = id {
            let saved = accounts
                .iter_mut()
                .find(|a| a.id == id)
                .ok_or("账号已不存在")?;
            *saved = account;
        } else {
            accounts.push(account);
        }
        persist(vault, accounts)
    }

    /// Adds a batch of provisioning links, skipping existing tokens.
    pub fn import_links(&mut self, links: String) -> Result<u32, String> {
        let links = Zeroizing::new(links);
        let incoming = otp::parse_uris(&links)?;
        let mut vault = self.vault();
        let vault = vault.as_mut().ok_or(biometric::LOCKED)?;
        let mut accounts = vault.accounts().to_vec();
        let previous = accounts.len();
        for account in incoming {
            if !accounts.iter().any(|a| a.same_token(&account)) {
                accounts.push(account);
            }
        }
        let added = (accounts.len() - previous) as u32;
        if added == 0 {
            return Err("此密钥已添加".into());
        }
        persist(vault, accounts)?;
        Ok(added)
    }

    /// Removes an account and persists the change.
    pub fn remove_account(&mut self, id: String) -> Result<(), String> {
        let mut vault = self.vault();
        let vault = vault.as_mut().ok_or(biometric::LOCKED)?;
        let mut accounts = vault.accounts().to_vec();
        accounts.retain(|a| a.id != id);
        persist(vault, accounts)
    }

    /// Login metadata for the list and editor. Passwords are read separately.
    pub fn credentials(&self) -> Vec<CredentialSummary> {
        let vault = self.vault();
        let mut credentials: Vec<_> = vault
            .as_ref()
            .map(Vault::credentials)
            .unwrap_or_default()
            .iter()
            .map(|credential| CredentialSummary {
                id: credential.id.clone(),
                platform: credential.platform.clone(),
                username: credential.username.clone(),
            })
            .collect();
        credentials.sort_by(|a, b| (&a.platform, &a.username).cmp(&(&b.platform, &b.username)));
        credentials
    }

    /// Replacement times for one login, newest first. Passwords are read separately.
    pub fn credential_history(&self, id: String) -> Vec<PasswordHistoryEntry> {
        let vault = self.vault();
        let Some(credential) = vault.as_ref().and_then(|vault| vault.credential(&id)) else {
            return Vec::new();
        };
        credential
            .history
            .iter()
            .enumerate()
            .rev()
            .map(|(index, previous)| PasswordHistoryEntry {
                index: index as u32,
                replaced_at: previous.replaced_at as f64,
            })
            .collect()
    }

    /// Obtains one saved password on an explicit reveal or copy action.
    pub fn credential_password(&self, id: String, history_index: Option<u32>) -> Option<String> {
        let vault = self.vault();
        Some(
            vault
                .as_ref()?
                .credential(&id)?
                .password_at(history_index)?
                .to_owned(),
        )
    }

    /// Copies a saved password with the platform's sensitive clipboard marker.
    pub async fn copy_credential_password(
        this: Instance<Self>,
        id: String,
        history_index: Option<u32>,
    ) -> Result<Option<String>, String> {
        if this.is_disposed() {
            return Err(biometric::LOCKED.into());
        }
        // Headless tests use the runner's simulated clipboard.
        #[cfg(debug_assertions)]
        if std::env::var_os("ZER_AUTH_TEST_DIR").is_some() {
            return Ok(None);
        }
        #[cfg(any(target_os = "macos", target_os = "android"))]
        {
            let vault = this.with(|session| Arc::clone(&session.vault));
            crate::password_clipboard::write(vault, id, history_index)
                .await
                .map(Some)
        }
        #[cfg(not(any(target_os = "macos", target_os = "android")))]
        {
            let _ = (id, history_index);
            Ok(None)
        }
    }

    /// Adds a login or updates it. An empty password on edit keeps the existing value.
    pub fn save_credential(
        &mut self,
        platform: String,
        username: String,
        password: String,
        id: Option<String>,
    ) -> Result<(), String> {
        let password = Zeroizing::new(password);
        let mut vault = self.vault();
        let vault = vault.as_mut().ok_or(biometric::LOCKED)?;
        let mut credentials = vault.credentials().to_vec();
        if let Some(id) = id {
            let current = credentials
                .iter_mut()
                .find(|current| current.id == id)
                .ok_or("密码条目已不存在")?;
            current.platform = platform;
            current.username = username;
            current.update_password(password);
        } else {
            credentials.push(Credential {
                id: String::new(),
                platform,
                username,
                password,
                history: Vec::new(),
            });
        }
        vault.save_credentials(credentials)
    }

    /// Removes just the selected login while leaving any TOTP entries intact.
    pub fn remove_credential(&mut self, id: String) -> Result<(), String> {
        let mut vault = self.vault();
        let vault = vault.as_mut().ok_or(biometric::LOCKED)?;
        let mut credentials = vault.credentials().to_vec();
        let index = credentials
            .iter()
            .position(|credential| credential.id == id)
            .ok_or("密码条目已不存在")?;
        credentials.remove(index);
        vault.save_credentials(credentials)
    }
}

impl Session {
    fn new(vault: Vault, _password_verified: bool) -> Self {
        Self {
            vault: Arc::new(Mutex::new(Some(vault))),
            #[cfg(target_os = "android")]
            password_verified: _password_verified,
        }
    }

    fn vault(&self) -> MutexGuard<'_, Option<Vault>> {
        self.vault.lock().unwrap_or_else(|e| e.into_inner())
    }
}

fn persist(vault: &mut Vault, accounts: Vec<Account>) -> Result<(), String> {
    vault
        .save_accounts(accounts)
        .map_err(|error| format!("保存失败：{error}"))
}
