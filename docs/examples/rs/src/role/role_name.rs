//! Value object representing a role's name within a tenant.

use std::fmt;

use super::RoleError;

/// Validated role name within a tenant (1..=250 characters).
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct RoleName {
    value: String,
}

impl RoleName {
    /// Enforces `length-within-bounds`: trimmed name has 1 to 250 characters.
    pub fn new(text: &str) -> Result<Self, RoleError> {
        let trimmed = text.trim();
        let len = trimmed.chars().count();
        if !(1..=250).contains(&len) {
            return Err(RoleError::RoleNameLength);
        }
        Ok(Self {
            value: trimmed.to_owned(),
        })
    }

    /// Borrowed role name string.
    pub fn as_str(&self) -> &str {
        &self.value
    }
}

impl fmt::Display for RoleName {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.value)
    }
}

#[cfg(test)]
mod tests {
    use super::RoleName;
    use crate::role::RoleError;

    #[test]
    fn refuses_empty_or_overlong_role_name() {
        assert_eq!(RoleName::new("   "), Err(RoleError::RoleNameLength));
        let too_long = "r".repeat(251);
        assert_eq!(RoleName::new(&too_long), Err(RoleError::RoleNameLength));
        assert_eq!(
            RoleName::new("  Administrator ").expect("valid role name").as_str(),
            "Administrator"
        );
    }
}
