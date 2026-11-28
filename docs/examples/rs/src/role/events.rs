//! Domain events raised by the Role aggregate.

use std::any::Any;
use std::time::SystemTime;

use crate::event::Event;
use crate::tenant::TenantID;
use crate::user::Username;

use super::RoleName;

/// Raised when a new role is provisioned under a tenant.
#[derive(Debug, Clone)]
pub struct RoleProvisioned {
    pub tenant_id: TenantID,
    pub name: RoleName,
    occurred_on: SystemTime,
}

impl RoleProvisioned {
    pub(crate) fn new(tenant_id: TenantID, name: RoleName, occurred_on: SystemTime) -> Self {
        Self {
            tenant_id,
            name,
            occurred_on,
        }
    }
}

impl Event for RoleProvisioned {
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

/// Raised when a user is assigned to a role.
#[derive(Debug, Clone)]
pub struct UserAssignedToRole {
    pub tenant_id: TenantID,
    pub name: RoleName,
    pub username: Username,
    occurred_on: SystemTime,
}

impl UserAssignedToRole {
    pub(crate) fn new(
        tenant_id: TenantID,
        name: RoleName,
        username: Username,
        occurred_on: SystemTime,
    ) -> Self {
        Self {
            tenant_id,
            name,
            username,
            occurred_on,
        }
    }
}

impl Event for UserAssignedToRole {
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
