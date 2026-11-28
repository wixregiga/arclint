//! ProvisionTenant application use case and outbound ports.

pub mod provision_tenant;

pub use provision_tenant::{
    EventPublisher, Outcome, ProvisionTenant, ProvisionTenantError, ProvisionTenantRequest,
    UnitOfWork,
};
