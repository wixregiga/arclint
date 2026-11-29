//! Domain events raised by the Tenant aggregate.

use std::any::Any;
use std::time::SystemTime;

use crate::event::Event;

use super::{TenantID, TenantName};

/// Raised when a new tenant is provisioned.
// ANCHOR: event
#[derive(Debug, Clone)]
pub struct TenantProvisioned {
    pub tenant_id: TenantID,
    pub name: TenantName,
    occurred_on: SystemTime,
}
// ANCHOR_END: event

impl TenantProvisioned {
    pub(crate) fn new(tenant_id: TenantID, name: TenantName, occurred_on: SystemTime) -> Self {
        Self {
            tenant_id,
            name,
            occurred_on,
        }
    }
}

impl Event for TenantProvisioned {
    fn occurred_on(&self) -> SystemTime {
        self.occurred_on
    }

    fn as_any(&self) -> &dyn Any {
        self
    }

    fn clone_box(&self) -> Box<dyn Event> {
        Box::new(self.clone())
    }
}

/// Raised when an inactive tenant is activated again.
#[derive(Debug, Clone)]
pub struct TenantActivated {
    pub tenant_id: TenantID,
    occurred_on: SystemTime,
}

impl TenantActivated {
    pub(crate) fn new(tenant_id: TenantID, occurred_on: SystemTime) -> Self {
        Self {
            tenant_id,
            occurred_on,
        }
    }
}

impl Event for TenantActivated {
    fn occurred_on(&self) -> SystemTime {
        self.occurred_on
    }

    fn as_any(&self) -> &dyn Any {
        self
    }

    fn clone_box(&self) -> Box<dyn Event> {
        Box::new(self.clone())
    }
}

/// Raised when an active tenant is deactivated.
#[derive(Debug, Clone)]
pub struct TenantDeactivated {
    pub tenant_id: TenantID,
    occurred_on: SystemTime,
}

impl TenantDeactivated {
    pub(crate) fn new(tenant_id: TenantID, occurred_on: SystemTime) -> Self {
        Self {
            tenant_id,
            occurred_on,
        }
    }
}

impl Event for TenantDeactivated {
    fn occurred_on(&self) -> SystemTime {
        self.occurred_on
    }

    fn as_any(&self) -> &dyn Any {
        self
    }

    fn clone_box(&self) -> Box<dyn Event> {
        Box::new(self.clone())
    }
}
