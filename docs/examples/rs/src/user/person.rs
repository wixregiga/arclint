//! Person, FullName, and EmailAddress value objects.

use std::fmt;

use crate::tenant::TenantID;

use super::UserError;

/// Validated first and last name of a person.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct FullName {
    first_name: String,
    last_name: String,
}

impl FullName {
    /// Enforces `both-names-present`: first and last name must be non-blank.
    pub fn new(first_name: &str, last_name: &str) -> Result<Self, UserError> {
        let first = first_name.trim();
        let last = last_name.trim();
        if first.is_empty() || last.is_empty() {
            return Err(UserError::FullNameIncomplete);
        }
        Ok(Self {
            first_name: first.to_owned(),
            last_name: last.to_owned(),
        })
    }

    /// Given name.
    pub fn first_name(&self) -> &str {
        &self.first_name
    }

    /// Family name.
    pub fn last_name(&self) -> &str {
        &self.last_name
    }
}

impl fmt::Display for FullName {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{} {}", self.first_name, self.last_name)
    }
}

/// Validated mailbox address without display name.
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct EmailAddress {
    address: String,
}

impl EmailAddress {
    /// Enforces `well-formed`: single `local@domain` mailbox address.
    pub fn new(text: &str) -> Result<Self, UserError> {
        let trimmed = text.trim();
        let Some((local, domain)) = trimmed.split_once('@') else {
            return Err(UserError::EmailAddressMalformed);
        };
        if local.is_empty()
            || domain.is_empty()
            || domain.contains('@')
            || !is_valid_local(local)
            || !is_valid_domain(domain)
        {
            return Err(UserError::EmailAddressMalformed);
        }
        Ok(Self {
            address: trimmed.to_owned(),
        })
    }

    /// Borrowed mailbox address.
    pub fn address(&self) -> &str {
        &self.address
    }
}

impl fmt::Display for EmailAddress {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.address)
    }
}

fn is_valid_local(local: &str) -> bool {
    !local.starts_with('.')
        && !local.ends_with('.')
        && !local.contains("..")
        && local
            .bytes()
            .all(|b| b.is_ascii_alphanumeric() || b"!#$%&'*+-/=?^_`{|}~.".contains(&b))
}

fn is_valid_domain(domain: &str) -> bool {
    let labels: Vec<&str> = domain.split('.').collect();
    labels.len() >= 2
        && labels.iter().all(|label| {
            !label.is_empty()
                && !label.starts_with('-')
                && !label.ends_with('-')
                && label
                    .bytes()
                    .all(|b| b.is_ascii_alphanumeric() || b == b'-')
        })
}

/// Human behind a user account: tenant ownership, name, and email address.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Person {
    tenant_id: TenantID,
    name: FullName,
    email: EmailAddress,
}

impl Person {
    /// Composes a person record under `tenant_id`.
    pub fn new(tenant_id: TenantID, name: FullName, email: EmailAddress) -> Self {
        Self {
            tenant_id,
            name,
            email,
        }
    }

    /// Tenant the person belongs to.
    pub fn tenant_id(&self) -> &TenantID {
        &self.tenant_id
    }

    /// Person's full name.
    pub fn name(&self) -> &FullName {
        &self.name
    }

    /// Person's mailbox address.
    pub fn email_address(&self) -> &EmailAddress {
        &self.email
    }

    /// Returns a copy with an updated full name.
    pub fn with_name(&self, name: FullName) -> Self {
        Self {
            tenant_id: self.tenant_id.clone(),
            name,
            email: self.email.clone(),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::{EmailAddress, FullName};
    use crate::user::UserError;

    #[test]
    fn refuses_blank_first_or_last_name() {
        assert_eq!(FullName::new("", "Doe"), Err(UserError::FullNameIncomplete));
        assert_eq!(
            FullName::new("Jane", "   "),
            Err(UserError::FullNameIncomplete)
        );
        let name = FullName::new("  Jane ", " Doe ").expect("valid full name");
        assert_eq!(name.to_string(), "Jane Doe");
    }

    #[test]
    fn refuses_malformed_email_address() {
        assert_eq!(
            EmailAddress::new("not-an-email"),
            Err(UserError::EmailAddressMalformed)
        );
        assert_eq!(
            EmailAddress::new("Jane <jane@saasovation.example>"),
            Err(UserError::EmailAddressMalformed)
        );
        assert_eq!(
            EmailAddress::new("jane@localhost"),
            Err(UserError::EmailAddressMalformed)
        );
        assert_eq!(
            EmailAddress::new("jane.doe@saasovation.example")
                .expect("valid email")
                .address(),
            "jane.doe@saasovation.example"
        );
    }
}
