//! Tenant aggregate root.

use std::collections::HashSet;
use std::fmt;
use std::sync::Arc;
use std::time::SystemTime;

use crate::event::{Clock, Event, Recorder};

use super::{
    RegistrationInvitation, TenantActivated, TenantDeactivated, TenantID, TenantName,
    TenantProvisioned,
};

/// Errors produced by Tenant invariants, assertions, and repository operations.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum TenantError {
    TenantIDMalformed,
    TenantNameBlank,
    TenantNameTooLong,
    TenantInactive,
    TenantAlreadyActive,
    TenantAlreadyInactive,
    InvitationDescriptionBlank,
    InvitationWindowInverted,
    InvitationAlreadyOffered,
    InvitationUnknown,
    TenantNotFound,
    TenantNameTaken,
}

impl fmt::Display for TenantError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        let msg = match self {
            Self::TenantIDMalformed => "tenant id must be 26 base32 characters",
            Self::TenantNameBlank => "tenant name must not be blank",
            Self::TenantNameTooLong => "tenant name must be at most 100 characters",
            Self::TenantInactive => "tenant is not active",
            Self::TenantAlreadyActive => "tenant is already active",
            Self::TenantAlreadyInactive => "tenant is already inactive",
            Self::InvitationDescriptionBlank => "invitation description must not be blank",
            Self::InvitationWindowInverted => "invitation must not end before it starts",
            Self::InvitationAlreadyOffered => {
                "an available invitation with that description already exists"
            }
            Self::InvitationUnknown => "no registration invitation answers to that identifier",
            Self::TenantNotFound => "tenant not found",
            Self::TenantNameTaken => "tenant name is already registered",
        };
        f.write_str(msg)
    }
}

impl std::error::Error for TenantError {}

/// Aggregate root for a subscribing SaaSOvation tenant.
#[derive(Debug, Clone)]
pub struct Tenant {
    recorder: Recorder,
    tenant_id: TenantID,
    name: TenantName,
    description: String,
    active: bool,
    invitations: Vec<RegistrationInvitation>,
    clock: Arc<dyn Clock>,
}

impl Tenant {
    /// Provisions an active tenant with the given identity and name.
    pub fn new(
        tenant_id: TenantID,
        name: TenantName,
        description: impl Into<String>,
        clock: Arc<dyn Clock>,
    ) -> Result<Self, TenantError> {
        let mut tenant = Self {
            recorder: Recorder::new(),
            tenant_id: tenant_id.clone(),
            name: name.clone(),
            description: description.into(),
            active: true,
            invitations: Vec::new(),
            clock: clock.clone(),
        };
        tenant.ensure_one_open_invitation_per_description()?;
        tenant.recorder.raise(TenantProvisioned::new(
            tenant_id,
            name,
            clock.now(),
        ));
        Ok(tenant)
    }

    /// Aggregate identity.
    pub fn tenant_id(&self) -> &TenantID {
        &self.tenant_id
    }

    /// Registered tenant name.
    pub fn name(&self) -> &TenantName {
        &self.name
    }

    /// Free-text description of the tenant.
    pub fn description(&self) -> &str {
        &self.description
    }

    /// Reports whether the tenant is currently active.
    pub fn is_active(&self) -> bool {
        self.active
    }

    /// Activates an inactive tenant.
    pub fn activate(&mut self) -> Result<(), TenantError> {
        if self.active {
            return Err(TenantError::TenantAlreadyActive);
        }
        self.active = true;
        self.ensure_one_open_invitation_per_description()?;
        self.recorder
            .raise(TenantActivated::new(self.tenant_id.clone(), self.clock.now()));
        Ok(())
    }

    /// Deactivates an active tenant.
    // ANCHOR: command-ensure
    pub fn deactivate(&mut self) -> Result<(), TenantError> {
        if !self.active {
            return Err(TenantError::TenantAlreadyInactive);
        }
        self.active = false;
        self.ensure_one_open_invitation_per_description()?;
        self.recorder.raise(TenantDeactivated::new(
            self.tenant_id.clone(),
            self.clock.now(),
        ));
        Ok(())
    }
    // ANCHOR_END: command-ensure

    /// Offers an open-ended registration invitation and returns its identifier.
    // ANCHOR: command-assert
    pub fn offer_registration_invitation(
        &mut self,
        description: &str,
    ) -> Result<String, TenantError> {
        self.assert_invites_only_while_active()?;
        let invitation = RegistrationInvitation::new(description)?;
        if self.is_registration_available_through(invitation.description()) {
            return Err(TenantError::InvitationAlreadyOffered);
        }
        let invitation_id = invitation.invitation_id().to_owned();
        self.invitations.push(invitation);
        self.ensure_one_open_invitation_per_description()?;
        Ok(invitation_id)
    }
    // ANCHOR_END: command-assert

    /// Restricts an offered invitation to the `[starting_on, until]` window.
    pub fn limit_invitation(
        &mut self,
        identifier: &str,
        starting_on: SystemTime,
        until: SystemTime,
    ) -> Result<(), TenantError> {
        self.assert_invites_only_while_active()?;
        let index = self
            .invitation_index(identifier)
            .ok_or(TenantError::InvitationUnknown)?;
        self.invitations[index].limit_to(starting_on, until)?;
        self.ensure_one_open_invitation_per_description()
    }

    /// Withdraws an offered invitation so no further registrations use it.
    pub fn withdraw_invitation(&mut self, identifier: &str) -> Result<(), TenantError> {
        let index = self
            .invitation_index(identifier)
            .ok_or(TenantError::InvitationUnknown)?;
        self.invitations.remove(index);
        self.ensure_one_open_invitation_per_description()
    }

    /// Reports whether `identifier` refers to an invitation available now.
    // ANCHOR: query
    pub fn is_registration_available_through(&self, identifier: &str) -> bool {
        let now = self.clock.now();
        self.invitation_index(identifier)
            .is_some_and(|idx| self.invitations[idx].is_available(now))
    }
    // ANCHOR_END: query

    /// Enforces aggregate invariant `one-open-invitation-per-description`.
    // ANCHOR: ensure
    pub fn ensure_one_open_invitation_per_description(&self) -> Result<(), TenantError> {
        let now = self.clock.now();
        let mut seen = HashSet::with_capacity(self.invitations.len());
        for invitation in &self.invitations {
            if !invitation.is_available(now) {
                continue;
            }
            if !seen.insert(invitation.description()) {
                return Err(TenantError::InvitationAlreadyOffered);
            }
        }
        Ok(())
    }
    // ANCHOR_END: ensure

    /// Checks assertion `invites-only-while-active`.
    // ANCHOR: assert
    pub fn assert_invites_only_while_active(&self) -> Result<(), TenantError> {
        if !self.active {
            return Err(TenantError::TenantInactive);
        }
        Ok(())
    }
    // ANCHOR_END: assert

    /// Drains pending domain events raised by commands on this aggregate.
    pub fn drain_events(&mut self) -> Vec<Box<dyn Event>> {
        self.recorder.drain_events()
    }

    fn invitation_index(&self, identifier: &str) -> Option<usize> {
        self.invitations
            .iter()
            .position(|invitation| invitation.is_identified_by(identifier))
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use crate::event::SystemClock;
    use crate::tenant::{Tenant, TenantError, TenantID, TenantName};

    fn new_tenant() -> Tenant {
        Tenant::new(
            TenantID::new(),
            TenantName::new("SaaSOvation").expect("valid name"),
            "Primary tenant",
            Arc::new(SystemClock),
        )
        .expect("provision tenant")
    }

    #[test]
    fn refuses_two_open_invitations_with_same_description() {
        let mut tenant = new_tenant();
        tenant
            .offer_registration_invitation("welcome")
            .expect("first invitation");
        assert_eq!(
            tenant.offer_registration_invitation("welcome"),
            Err(TenantError::InvitationAlreadyOffered)
        );
    }

    #[test]
    fn refuses_invitation_when_inactive() {
        let mut tenant = new_tenant();
        tenant.deactivate().expect("deactivate");
        assert_eq!(
            tenant.offer_registration_invitation("welcome"),
            Err(TenantError::TenantInactive)
        );
    }
}
