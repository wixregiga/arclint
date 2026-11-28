//! In-memory UnitOfWork adapter.

use crate::provision_tenant::UnitOfWork;
use crate::provisioning::{Provisioned, ProvisioningError};

/// No-op [`UnitOfWork`] executing the work closure directly in memory.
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
