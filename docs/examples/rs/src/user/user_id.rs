//! Composite identity of a User within a Tenant.

use std::fmt;

use crate::tenant::TenantID;

use super::Username;

/// Identity of a [`super::User`]: its owning tenant paired with its username.
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct UserID {
    tenant_id: TenantID,
    username: Username,
}

impl UserID {
    /// Composes a user identity from its tenant identity and username.
    pub fn new(tenant_id: TenantID, username: Username) -> Self {
        Self {
            tenant_id,
            username,
        }
    }

    /// Tenant that owns the user.
    pub fn tenant_id(&self) -> &TenantID {
        &self.tenant_id
    }

    /// Username identifying the user within the tenant.
    pub fn username(&self) -> &Username {
        &self.username
    }
}

impl fmt::Display for UserID {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}:{}", self.tenant_id, self.username)
    }
}
