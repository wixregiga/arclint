//! Role aggregate root.

use std::collections::HashSet;
use std::fmt;
use std::sync::Arc;

use crate::event::{Clock, Event, Recorder};
use crate::tenant::TenantID;
use crate::user::{UserID, Username};

use super::{RoleID, RoleName, RoleProvisioned, UserAssignedToRole};

/// Errors produced by Role invariants, assertions, and repository operations.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum RoleError {
    RoleNameLength,
    AssigneeOfAnotherTenant,
    MemberListedTwice,
    RoleNotFound,
    RoleNameTaken,
}

impl fmt::Display for RoleError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        let msg = match self {
            Self::RoleNameLength => "role name must be 1 to 250 characters",
            Self::AssigneeOfAnotherTenant => "the user belongs to another tenant",
            Self::MemberListedTwice => "a role lists each member once",
            Self::RoleNotFound => "role not found",
            Self::RoleNameTaken => "role name is already provisioned under this tenant",
        };
        f.write_str(msg)
    }
}

impl std::error::Error for RoleError {}

/// Aggregate root grouping users of one tenant under a named permission role.
#[derive(Debug, Clone)]
pub struct Role {
    recorder: Recorder,
    id: RoleID,
    description: String,
    members: Vec<Username>,
    clock: Arc<dyn Clock>,
}

impl Role {
    /// Provisions a named role under `tenant_id`.
    pub fn new(
        tenant_id: TenantID,
        name: RoleName,
        description: impl Into<String>,
        clock: Arc<dyn Clock>,
    ) -> Result<Self, RoleError> {
        let id = RoleID::new(tenant_id.clone(), name.clone());
        let mut role = Self {
            recorder: Recorder::new(),
            id,
            description: description.into(),
            members: Vec::new(),
            clock: clock.clone(),
        };
        role.ensure_members_listed_once()?;
        role.recorder
            .raise(RoleProvisioned::new(tenant_id, name, clock.now()));
        Ok(role)
    }

    /// Composite role identity.
    pub fn role_id(&self) -> &RoleID {
        &self.id
    }

    /// Owning tenant identity.
    pub fn tenant_id(&self) -> &TenantID {
        self.id.tenant_id()
    }

    /// Name of the role.
    pub fn name(&self) -> &RoleName {
        self.id.name()
    }

    /// Free-text description of the role.
    pub fn description(&self) -> &str {
        &self.description
    }

    /// Snapshot of usernames assigned to the role.
    pub fn members(&self) -> &[Username] {
        &self.members
    }

    /// Reports whether `username` currently plays the role.
    pub fn is_assigned(&self, username: &Username) -> bool {
        self.members.contains(username)
    }

    /// Assigns `user_id` to this role after verifying tenant ownership.
    pub fn assign_user(&mut self, user_id: &UserID) -> Result<(), RoleError> {
        self.assert_assignee_belongs_to_tenant(user_id)?;
        if self.is_assigned(user_id.username()) {
            return Ok(());
        }
        self.members.push(user_id.username().clone());
        self.ensure_members_listed_once()?;
        self.recorder.raise(UserAssignedToRole::new(
            self.id.tenant_id().clone(),
            self.id.name().clone(),
            user_id.username().clone(),
            self.clock.now(),
        ));
        Ok(())
    }

    /// Removes `user_id` from this role after verifying tenant ownership.
    pub fn unassign_user(&mut self, user_id: &UserID) -> Result<(), RoleError> {
        self.assert_assignee_belongs_to_tenant(user_id)?;
        self.members.retain(|member| member != user_id.username());
        self.ensure_members_listed_once()
    }

    /// Enforces aggregate invariant `members-listed-once`.
    pub fn ensure_members_listed_once(&self) -> Result<(), RoleError> {
        let mut seen = HashSet::with_capacity(self.members.len());
        for member in &self.members {
            if !seen.insert(member) {
                return Err(RoleError::MemberListedTwice);
            }
        }
        Ok(())
    }

    /// Checks assertion `assignee-belongs-to-tenant`.
    pub fn assert_assignee_belongs_to_tenant(&self, user_id: &UserID) -> Result<(), RoleError> {
        if user_id.tenant_id() != self.id.tenant_id() {
            return Err(RoleError::AssigneeOfAnotherTenant);
        }
        Ok(())
    }

    /// Drains pending domain events raised by commands on this aggregate.
    pub fn drain_events(&mut self) -> Vec<Box<dyn Event>> {
        self.recorder.drain_events()
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use crate::event::SystemClock;
    use crate::role::{Role, RoleError, RoleName};
    use crate::tenant::TenantID;
    use crate::user::{UserID, Username};

    fn administrator_role(tenant_id: TenantID) -> Role {
        Role::new(
            tenant_id,
            RoleName::new("Administrator").expect("valid role name"),
            "Tenant administrators",
            Arc::new(SystemClock),
        )
        .expect("provision role")
    }

    #[test]
    fn members_listed_once_after_repeated_assign() {
        let tenant_id = TenantID::new();
        let mut role = administrator_role(tenant_id.clone());
        let user_id = UserID::new(tenant_id, Username::new("jane.doe").expect("username"));

        role.assign_user(&user_id).expect("first assign");
        role.assign_user(&user_id).expect("idempotent second assign");
        assert_eq!(role.members().len(), 1);
    }

    #[test]
    fn refuses_assignee_from_another_tenant() {
        let role_tenant = TenantID::new();
        let user_tenant = TenantID::new();
        let mut role = administrator_role(role_tenant);
        let foreign_user = UserID::new(user_tenant, Username::new("outsider").expect("username"));

        assert_eq!(
            role.assign_user(&foreign_user),
            Err(RoleError::AssigneeOfAnotherTenant)
        );
    }
}
