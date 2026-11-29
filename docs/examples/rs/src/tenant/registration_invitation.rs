//! Member entity representing a tenant's registration invitation.

use std::collections::hash_map::RandomState;
use std::hash::{BuildHasher, Hasher};
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use super::tenant::TenantError;

static INVITATION_SEQ: AtomicU64 = AtomicU64::new(1);

/// Member entity of [`super::Tenant`] representing an offer to register.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RegistrationInvitation {
    invitation_id: String,
    description: String,
    window: Option<(SystemTime, SystemTime)>,
}

impl RegistrationInvitation {
    /// Creates an open-ended invitation inside a [`super::Tenant`].
    pub(crate) fn new(description: &str) -> Result<Self, TenantError> {
        let trimmed = description.trim();
        if trimmed.is_empty() {
            return Err(TenantError::InvitationDescriptionBlank);
        }
        Ok(Self {
            invitation_id: mint_invitation_id(),
            description: trimmed.to_owned(),
            window: None,
        })
    }

    /// Unique identifier within the owning tenant.
    pub fn invitation_id(&self) -> &str {
        &self.invitation_id
    }

    /// Description offered with this invitation.
    pub fn description(&self) -> &str {
        &self.description
    }

    /// Reports whether the invitation is open at `at`.
    pub fn is_available(&self, at: SystemTime) -> bool {
        match self.window {
            None => true,
            Some((start, end)) => at >= start && at <= end,
        }
    }

    /// Reports whether two invitations are ever available at the same instant.
    pub fn overlaps(&self, other: &Self) -> bool {
        match (self.window, other.window) {
            (Some((s1, e1)), Some((s2, e2))) => s1 <= e2 && s2 <= e1,
            _ => true,
        }
    }

    /// Reports whether the invitation matches `identifier` by id or description.
    pub fn is_identified_by(&self, identifier: &str) -> bool {
        self.invitation_id == identifier || self.description == identifier
    }

    pub(crate) fn limit_to(
        &mut self,
        starting_on: SystemTime,
        until: SystemTime,
    ) -> Result<(), TenantError> {
        if until < starting_on {
            return Err(TenantError::InvitationWindowInverted);
        }
        self.window = Some((starting_on, until));
        Ok(())
    }
}

fn mint_invitation_id() -> String {
    let seq = INVITATION_SEQ.fetch_add(1, Ordering::Relaxed);
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map_or(0, |d| d.as_nanos() as u64);
    let mut hasher = RandomState::new().build_hasher();
    hasher.write_u64(seq);
    hasher.write_u64(nanos);
    format!("inv-{:016x}", hasher.finish())
}
