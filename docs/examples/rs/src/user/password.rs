//! Password value objects, key-derivation port, and Encrypter domain service.

use std::fmt;
use std::sync::Arc;

use super::UserError;

/// Plain-text password accepted for registration or password change; never stored.
#[derive(Clone, PartialEq, Eq)]
pub struct Password {
    value: String,
}

impl fmt::Debug for Password {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("Password([REDACTED])")
    }
}

impl Password {
    /// Enforces `not-weak`: at least 8 characters with a letter, digit, and symbol.
    pub fn new(text: &str) -> Result<Self, UserError> {
        if text.chars().count() < 8 {
            return Err(UserError::PasswordWeak);
        }
        let mut has_letter = false;
        let mut has_digit = false;
        let mut has_symbol = false;
        for ch in text.chars() {
            if ch.is_alphabetic() {
                has_letter = true;
            } else if ch.is_ascii_digit() {
                has_digit = true;
            } else if ch.is_ascii_punctuation() || (!ch.is_whitespace() && !ch.is_alphanumeric()) {
                has_symbol = true;
            }
        }
        if !has_letter || !has_digit || !has_symbol {
            return Err(UserError::PasswordWeak);
        }
        Ok(Self {
            value: text.to_owned(),
        })
    }

    /// Exposes the plain-text password only to an [`Encrypter`] or [`super::Credentials`].
    pub fn reveal(&self) -> &str {
        &self.value
    }
}

/// Protected form of a [`Password`] produced by an [`Encrypter`].
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct EncryptedPassword {
    value: String,
}

impl EncryptedPassword {
    /// Enforces `not-empty`: stored form cannot be blank.
    pub fn new(text: &str) -> Result<Self, UserError> {
        if text.is_empty() {
            return Err(UserError::EncryptedPasswordEmpty);
        }
        Ok(Self {
            value: text.to_owned(),
        })
    }

    /// Stored string representation.
    pub fn as_str(&self) -> &str {
        &self.value
    }
}

impl fmt::Display for EncryptedPassword {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.value)
    }
}

/// Port implemented by cryptography adapters to derive and verify password hashes.
pub trait KeyDerivation: fmt::Debug + Send + Sync {
    /// Derives a stored password representation from plain text.
    fn derive(&self, plain: &str) -> Result<String, String>;
    /// Constant-time match between plain text and stored hash.
    fn matches(&self, plain: &str, stored: &str) -> bool;
}

/// Domain service turning [`Password`] values into [`EncryptedPassword`]s.
#[derive(Debug, Clone)]
pub struct Encrypter {
    derivation: Arc<dyn KeyDerivation>,
}

impl Encrypter {
    /// Wires an encrypter over a cryptographic derivation adapter.
    pub fn new(derivation: Arc<dyn KeyDerivation>) -> Self {
        Self { derivation }
    }

    /// Protects `password` and asserts `not-empty`.
    pub fn encrypt(&self, password: &Password) -> Result<EncryptedPassword, UserError> {
        let derived = self
            .derivation
            .derive(password.reveal())
            .map_err(UserError::EncryptionFailed)?;
        let encrypted = EncryptedPassword::new(&derived)?;
        self.assert_not_empty(&encrypted)?;
        Ok(encrypted)
    }

    /// Checks assertion `not-empty` on [`Self::encrypt`].
    pub fn assert_not_empty(&self, encrypted: &EncryptedPassword) -> Result<(), UserError> {
        if encrypted.as_str().is_empty() {
            return Err(UserError::EncryptedPasswordEmpty);
        }
        Ok(())
    }

    /// Reports whether `password` matches `stored`.
    pub fn matches(&self, password: &Password, stored: &EncryptedPassword) -> bool {
        self.derivation.matches(password.reveal(), stored.as_str())
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Arc;

    use super::{EncryptedPassword, Encrypter, KeyDerivation, Password};
    use crate::user::UserError;

    #[derive(Debug)]
    struct StubDerivation(String);

    impl KeyDerivation for StubDerivation {
        fn derive(&self, _plain: &str) -> Result<String, String> {
            Ok(self.0.clone())
        }

        fn matches(&self, _plain: &str, stored: &str) -> bool {
            stored == self.0
        }
    }

    #[test]
    fn refuses_weak_passwords() {
        assert_eq!(Password::new("short1!"), Err(UserError::PasswordWeak));
        assert_eq!(Password::new("onlyletters!"), Err(UserError::PasswordWeak));
        assert_eq!(Password::new("letters12345"), Err(UserError::PasswordWeak));
        assert!(Password::new("c0rrect-Horse").is_ok());
    }

    #[test]
    fn refuses_empty_encrypted_password() {
        assert_eq!(
            EncryptedPassword::new(""),
            Err(UserError::EncryptedPasswordEmpty)
        );
        assert!(EncryptedPassword::new("hashed").is_ok());
    }

    #[test]
    fn debug_redacts_plaintext_password() {
        let password = Password::new("c0rrect-Horse").expect("strong password");
        let rendered = format!("{password:?}");
        assert!(!rendered.contains("c0rrect-Horse"));
        assert!(rendered.contains("REDACTED"));
    }

    #[test]
    fn encrypt_refuses_empty_stored_form() {
        let encrypter = Encrypter::new(Arc::new(StubDerivation(String::new())));
        let password = Password::new("c0rrect-Horse").expect("strong password");
        assert_eq!(
            encrypter.encrypt(&password),
            Err(UserError::EncryptedPasswordEmpty)
        );
        let empty = EncryptedPassword {
            value: String::new(),
        };
        assert_eq!(
            encrypter.assert_not_empty(&empty),
            Err(UserError::EncryptedPasswordEmpty)
        );
    }
}
