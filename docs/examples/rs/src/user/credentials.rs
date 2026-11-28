//! Credentials value object pairing Username and Password.

use super::{Password, UserError, Username};

/// Credentials chosen for a user account: username and plain password.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Credentials {
    username: Username,
    password: Password,
}

impl Credentials {
    /// Enforces `password-differs-from-username`.
    pub fn new(username: Username, password: Password) -> Result<Self, UserError> {
        if password.reveal() == username.as_str() {
            return Err(UserError::PasswordEqualsUsername);
        }
        Ok(Self { username, password })
    }

    /// Username half of the credentials.
    pub fn username(&self) -> &Username {
        &self.username
    }

    /// Password half of the credentials.
    pub fn password(&self) -> &Password {
        &self.password
    }
}

#[cfg(test)]
mod tests {
    use super::Credentials;
    use crate::user::{Password, UserError, Username};

    #[test]
    fn refuses_password_matching_username() {
        let username = Username::new("S3cret-User1").expect("valid username");
        let password = Password::new("S3cret-User1").expect("strong password");
        assert_eq!(
            Credentials::new(username.clone(), password),
            Err(UserError::PasswordEqualsUsername)
        );
        let distinct = Password::new("c0rrect-Horse").expect("strong password");
        assert!(Credentials::new(username, distinct).is_ok());
    }
}
