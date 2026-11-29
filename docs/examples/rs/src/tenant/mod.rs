//! Tenant aggregate, value objects, domain events, and repository port.

pub mod events;
pub mod registration_invitation;
pub mod repository;
pub mod tenant;
pub mod tenant_id;
pub mod tenant_name;

pub use events::{TenantActivated, TenantDeactivated, TenantProvisioned};
pub use registration_invitation::RegistrationInvitation;
pub use repository::TenantRepository;
pub use tenant::{Tenant, TenantError};
pub use tenant_id::TenantID;
pub use tenant_name::TenantName;
