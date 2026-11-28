//! Value object representing a user's sign-in name.

use std::fmt;

use super::UserError;

/// Validated username unique within a tenant (3..=250 characters).
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct Username {
    value: String,
}

impl Username {
    /// Enforces `length-within-bounds`: trimmed name has 3 to 250 characters.
    pub fn new(text: &str) -> Result<Self, UserError> {
        let trimmed = text.trim();
        let len = trimmed.chars().count();
        if !(3..=250).contains(&len) {
            return Err(UserError::UsernameLength);
        }
        Ok(Self {
            value: trimmed.to_owned(),
        })
    }

    /// Borrowed username string.
    pub fn as_str(&self) -> &str {
        &self.value
    }
}

impl fmt::Display for Username {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.value)
    }
}

#[cfg(test)]
mod tests {
    use super::Username;
    use crate::user::UserError;

    #[test]
    fn refuses_out_of_bounds_username() {
        assert_eq!(Username::new("ab"), Err(UserError::UsernameLength));
        let too_long = "u".repeat(251);
        assert_eq!(Username::new(&too_long), Err(UserError::UsernameLength));
        assert_eq!(
            Username::new("  jane.doe  ").expect("valid username").as_str(),
            "jane.doe"
        );
    }
}
