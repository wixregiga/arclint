//! Repository port for the Tenant aggregate.

use super::{Tenant, TenantError, TenantID, TenantName};

/// Collection of all tenants. Names are unique across the repository.
pub trait TenantRepository: Send + Sync {
    /// Generates the next unique [`TenantID`].
    fn next_identity(&self) -> TenantID;
    /// Adds a newly provisioned tenant, rejecting a duplicate name.
    fn add(&self, tenant: Tenant) -> Result<(), TenantError>;
    /// Saves updates to a previously stored tenant.
    fn save(&self, tenant: Tenant) -> Result<(), TenantError>;
    /// Looks up a tenant by identity.
    fn tenant_of_id(&self, id: &TenantID) -> Result<Tenant, TenantError>;
    /// Looks up a tenant by registered name, returning `None` if absent.
    fn tenant_named(&self, name: &TenantName) -> Result<Option<Tenant>, TenantError>;
}
