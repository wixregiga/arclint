//! ProvisionTenant use case translating inputs, coordinating the domain
//! service inside a transaction, and publishing raised domain events.

use std::fmt;
use std::sync::Arc;

use crate::event::Event;
use crate::provisioning::{
    Administrator, Provisioned, ProvisioningError, TenantProvisioningService,
};
use crate::tenant::{TenantError, TenantID, TenantName};
use crate::user::{EmailAddress, FullName, Password, UserError, UserID};

/// Outbound port for publishing committed domain events.
pub trait EventPublisher: Send + Sync {
    /// Publishes `events` raised within the completed use case transaction.
    fn publish(&self, events: Vec<Box<dyn Event>>) -> Result<(), String>;
}

/// Outbound port controlling transactional boundaries for a use case execution.
///
/// Production adapters wrap persistent stores in a database transaction; the
/// in-memory demo adapter executes directly without rollback across stores.
pub trait UnitOfWork: Send + Sync {
    /// Runs `work` inside the adapter's unit-of-work boundary.
    fn run(
        &self,
        work: &mut dyn FnMut() -> Result<Provisioned, ProvisioningError>,
    ) -> Result<Provisioned, ProvisioningError>;
}

/// Plain-text inputs needed to provision a tenant.
#[derive(Debug, Clone)]
pub struct ProvisionTenantRequest {
    pub tenant_name: String,
    pub tenant_description: String,
    pub administrator_first_name: String,
    pub administrator_last_name: String,
    pub administrator_email_address: String,
}

/// Summary returned to the caller after provisioning completes.
#[derive(Debug, Clone)]
pub struct Outcome {
    pub tenant_id: TenantID,
    pub administrator_id: UserID,
    pub initial_password: Password,
}

/// Errors produced by the ProvisionTenant use case.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum ProvisionTenantError {
    InvalidInput(String),
    Provisioning(ProvisioningError),
    Publish(String),
}

impl fmt::Display for ProvisionTenantError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::InvalidInput(msg) => write!(f, "provision tenant: {msg}"),
            Self::Provisioning(err) => err.fmt(f),
            Self::Publish(msg) => write!(f, "provision tenant: publish events: {msg}"),
        }
    }
}

impl std::error::Error for ProvisionTenantError {}

impl From<TenantError> for ProvisionTenantError {
    fn from(err: TenantError) -> Self {
        Self::InvalidInput(err.to_string())
    }
}

impl From<UserError> for ProvisionTenantError {
    fn from(err: UserError) -> Self {
        Self::InvalidInput(err.to_string())
    }
}

impl From<ProvisioningError> for ProvisionTenantError {
    fn from(err: ProvisioningError) -> Self {
        Self::Provisioning(err)
    }
}

/// Application service implementing the ProvisionTenant use case.
#[derive(Clone)]
pub struct ProvisionTenant {
    service: TenantProvisioningService,
    publisher: Arc<dyn EventPublisher>,
    unit: Arc<dyn UnitOfWork>,
}

impl ProvisionTenant {
    /// Wires collaborators to the use case.
    pub fn new(
        service: TenantProvisioningService,
        publisher: Arc<dyn EventPublisher>,
        unit: Arc<dyn UnitOfWork>,
    ) -> Self {
        Self {
            service,
            publisher,
            unit,
        }
    }

    /// Executes the tenant provisioning flow.
    // ANCHOR: application-service
    pub fn execute(&self, req: ProvisionTenantRequest) -> Result<Outcome, ProvisionTenantError> {
        let name = TenantName::new(&req.tenant_name)?;
        let full_name = FullName::new(&req.administrator_first_name, &req.administrator_last_name)?;
        let email = EmailAddress::new(&req.administrator_email_address)?;

        let mut work = || {
            self.service.provision_tenant(
                name.clone(),
                &req.tenant_description,
                Administrator {
                    name: full_name.clone(),
                    email: email.clone(),
                },
            )
        };
        let provisioned = self.unit.run(&mut work)?;

        self.publisher
            .publish(provisioned.events)
            .map_err(ProvisionTenantError::Publish)?;

        Ok(Outcome {
            tenant_id: provisioned.tenant_id,
            administrator_id: provisioned.administrator_id,
            initial_password: provisioned.initial_password,
        })
    }
    // ANCHOR_END: application-service
}
