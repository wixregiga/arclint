//! Enablement value object describing when a user may sign in.

use std::time::SystemTime;

use super::UserError;

/// Indicates whether a user is enabled indefinitely or inside a date window.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Enablement {
    enabled: bool,
    start_date: Option<SystemTime>,
    end_date: Option<SystemTime>,
}

impl Enablement {
    /// Enforces `window-is-whole`: a partial or inverted window is rejected.
    pub fn new(
        enabled: bool,
        start_date: Option<SystemTime>,
        end_date: Option<SystemTime>,
    ) -> Result<Self, UserError> {
        match (start_date, end_date) {
            (Some(_), None) | (None, Some(_)) => Err(UserError::EnablementWindowHalfOpen),
            (Some(start), Some(end)) if end < start => Err(UserError::EnablementWindowInverted),
            _ => Ok(Self {
                enabled,
                start_date,
                end_date,
            }),
        }
    }

    /// Enables a user indefinitely without a date window.
    pub fn indefinite() -> Self {
        Self {
            enabled: true,
            start_date: None,
            end_date: None,
        }
    }

    /// Reports whether the enablement flag itself is active.
    pub fn is_enabled(&self) -> bool {
        self.enabled
    }

    /// Reports whether the enablement permits signing in at `at`.
    pub fn is_enablement_enabled(&self, at: SystemTime) -> bool {
        if !self.enabled {
            return false;
        }
        match (self.start_date, self.end_date) {
            (Some(start), Some(end)) => at >= start && at <= end,
            _ => true,
        }
    }
}

#[cfg(test)]
mod tests {
    use std::time::{Duration, UNIX_EPOCH};

    use super::Enablement;
    use crate::user::UserError;

    #[test]
    fn refuses_half_open_or_inverted_window() {
        let t1 = UNIX_EPOCH + Duration::from_secs(100);
        let t2 = UNIX_EPOCH + Duration::from_secs(200);
        assert_eq!(
            Enablement::new(true, Some(t1), None),
            Err(UserError::EnablementWindowHalfOpen)
        );
        assert_eq!(
            Enablement::new(true, Some(t2), Some(t1)),
            Err(UserError::EnablementWindowInverted)
        );
        let valid = Enablement::new(true, Some(t1), Some(t2)).expect("whole window");
        assert!(valid.is_enablement_enabled(t1));
    }
}
