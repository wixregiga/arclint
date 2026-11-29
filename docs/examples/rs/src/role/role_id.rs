//! Composite identity of a Role within a Tenant.

use std::fmt;

use crate::tenant::TenantID;

use super::RoleName;

/// Identity of a [`super::Role`]: owning tenant paired with role name.
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct RoleID {
    tenant_id: TenantID,
    name: RoleName,
}

impl RoleID {
    /// Composes a role identity from its tenant and role name.
    pub fn new(tenant_id: TenantID, name: RoleName) -> Self {
        Self { tenant_id, name }
    }

    /// Tenant that owns the role.
    pub fn tenant_id(&self) -> &TenantID {
        &self.tenant_id
    }

    /// Role name within the tenant.
    pub fn name(&self) -> &RoleName {
        &self.name
    }
}

impl fmt::Display for RoleID {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}:{}", self.tenant_id, self.name)
    }
}
