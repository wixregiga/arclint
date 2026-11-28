//! Domain events raised by the User aggregate.

use std::any::Any;
use std::time::SystemTime;

use crate::event::Event;
use crate::tenant::TenantID;

use super::{EmailAddress, Enablement, FullName, Username};

/// Raised when a new user registers under a tenant.
#[derive(Debug, Clone)]
pub struct UserRegistered {
    pub tenant_id: TenantID,
    pub username: Username,
    pub name: FullName,
    pub email: EmailAddress,
    occurred_on: SystemTime,
}

impl UserRegistered {
    pub(crate) fn new(
        tenant_id: TenantID,
        username: Username,
        name: FullName,
        email: EmailAddress,
        occurred_on: SystemTime,
    ) -> Self {
        Self {
            tenant_id,
            username,
            name,
            email,
            occurred_on,
        }
    }
}

impl Event for UserRegistered {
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

/// Raised when a user's stored password is replaced.
#[derive(Debug, Clone)]
pub struct UserPasswordChanged {
    pub tenant_id: TenantID,
    pub username: Username,
    occurred_on: SystemTime,
}

impl UserPasswordChanged {
    pub(crate) fn new(
        tenant_id: TenantID,
        username: Username,
        occurred_on: SystemTime,
    ) -> Self {
        Self {
            tenant_id,
            username,
            occurred_on,
        }
    }
}

impl Event for UserPasswordChanged {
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

/// Raised when a user's enablement status or window changes.
#[derive(Debug, Clone)]
pub struct UserEnablementChanged {
    pub tenant_id: TenantID,
    pub username: Username,
    pub enablement: Enablement,
    occurred_on: SystemTime,
}

impl UserEnablementChanged {
    pub(crate) fn new(
        tenant_id: TenantID,
        username: Username,
        enablement: Enablement,
        occurred_on: SystemTime,
    ) -> Self {
        Self {
            tenant_id,
            username,
            enablement,
            occurred_on,
        }
    }
}

impl Event for UserEnablementChanged {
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
