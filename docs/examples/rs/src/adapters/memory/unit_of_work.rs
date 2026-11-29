//! In-memory UnitOfWork demo adapter.

use crate::provision_tenant::UnitOfWork;
use crate::provisioning::{Provisioned, ProvisioningError};

/// Demo [`UnitOfWork`] executing `work` directly without rollback across
/// in-memory repositories (use a database-backed adapter for real atomicity).
#[derive(Debug, Default, Clone)]
pub struct InMemoryUnitOfWork;

impl UnitOfWork for InMemoryUnitOfWork {
    fn run(
        &self,
        work: &mut dyn FnMut() -> Result<Provisioned, ProvisioningError>,
    ) -> Result<Provisioned, ProvisioningError> {
        work()
    }
}
