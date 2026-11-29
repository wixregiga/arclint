//! Repository port for the Role aggregate.

use crate::tenant::TenantID;

use super::{Role, RoleError, RoleID};

/// Collection of all roles across tenants.
pub trait RoleRepository: Send + Sync {
    /// Stores a newly provisioned role, refusing a duplicate name in the tenant.
    fn add(&self, role: Role) -> Result<(), RoleError>;
    /// Persists updates to an existing role.
    fn save(&self, role: Role) -> Result<(), RoleError>;
    /// Looks up a role by composite identity.
    fn role_of_id(&self, id: &RoleID) -> Result<Role, RoleError>;
    /// Lists every role belonging to `tenant_id`.
    fn roles_of_tenant(&self, tenant_id: &TenantID) -> Result<Vec<Role>, RoleError>;
}
