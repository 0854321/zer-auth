use crate::otp::Account;

#[derive(Clone, Copy, PartialEq, Eq)]
pub enum Provider {
    Google,
    GitHub,
    Microsoft,
    Custom,
}

impl Provider {
    pub const ALL: [Self; 4] = [Self::Google, Self::GitHub, Self::Microsoft, Self::Custom];

    pub fn id(self) -> &'static str {
        match self {
            Self::Google => "google",
            Self::GitHub => "github",
            Self::Microsoft => "microsoft",
            Self::Custom => "custom",
        }
    }

    pub fn name(self) -> &'static str {
        match self {
            Self::Google => "Google",
            Self::GitHub => "GitHub",
            Self::Microsoft => "Microsoft",
            Self::Custom => "其他",
        }
    }

    pub fn mark(self) -> &'static str {
        match self {
            Self::Google => "G",
            Self::GitHub => "GH",
            Self::Microsoft => "M",
            Self::Custom => "·",
        }
    }

    pub fn from_issuer(issuer: &str) -> Self {
        match issuer.trim().to_lowercase().as_str() {
            "google" | "google.com" | "google accounts" | "gmail" | "gmail.com" | "谷歌" => {
                Self::Google
            }
            "github" | "github.com" => Self::GitHub,
            "microsoft" | "microsoft account" | "microsoft.com" | "outlook" | "outlook.com"
            | "hotmail" | "hotmail.com" | "微软" => Self::Microsoft,
            _ => Self::Custom,
        }
    }
}

#[derive(Clone, PartialEq, Eq)]
pub struct Category {
    pub id: String,
    pub name: String,
}

impl Category {
    pub fn from_issuer(issuer: &str) -> Self {
        let provider = Provider::from_issuer(issuer);
        let issuer = issuer.trim();
        match provider {
            Provider::Custom if issuer.is_empty() => Self {
                id: "uncategorized".into(),
                name: "未分类".into(),
            },
            Provider::Custom => Self {
                id: format!("custom:{}", issuer.to_lowercase()),
                name: issuer.into(),
            },
            _ => Self {
                id: provider.id().into(),
                name: provider.name().into(),
            },
        }
    }

    fn sort_key(&self) -> (bool, String) {
        (self.id == "uncategorized", self.name.to_lowercase())
    }
}

pub struct Group<'a> {
    pub category: Category,
    pub accounts: Vec<&'a Account>,
}

pub fn groups(accounts: &[Account]) -> Vec<Group<'_>> {
    let mut groups = Vec::<Group<'_>>::new();
    for account in accounts {
        let category = Category::from_issuer(&account.issuer);
        if let Some(group) = groups
            .iter_mut()
            .find(|group| group.category.id == category.id)
        {
            group.accounts.push(account);
        } else {
            groups.push(Group {
                category,
                accounts: vec![account],
            });
        }
    }
    for group in &mut groups {
        group
            .accounts
            .sort_by_cached_key(|account| account.name.to_lowercase());
    }
    groups.sort_by_cached_key(|group| group.category.sort_key());
    groups
}

pub fn next_account_name(accounts: &[Account], issuer: &str) -> String {
    let category = Category::from_issuer(issuer);
    let names: std::collections::HashSet<_> = accounts
        .iter()
        .filter(|account| Category::from_issuer(&account.issuer).id == category.id)
        .map(|account| account.name.as_str())
        .collect();
    for n in 1..=names.len() + 1 {
        let name = format!("账号 {n}");
        if !names.contains(name.as_str()) {
            return name;
        }
    }
    unreachable!("one slot beyond the number of existing names")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn legacy_aliases_share_their_provider_and_account_names() {
        let accounts = [
            Account {
                issuer: "Gmail".into(),
                name: "账号 1".into(),
                ..Account::default()
            },
            Account {
                issuer: "Google Accounts".into(),
                name: "备注".into(),
                ..Account::default()
            },
            Account::default(),
        ];
        let grouped = groups(&accounts);
        assert_eq!(grouped.len(), 2);
        assert_eq!(grouped[0].category.name, "Google");
        assert_eq!(grouped[0].accounts.len(), 2);
        assert_eq!(grouped[1].category.name, "未分类");
        assert_eq!(next_account_name(&accounts, "Google"), "账号 2");
    }
}
