//! User aggregate root.

use std::fmt;
use std::sync::Arc;

use crate::event::{Clock, Event, Recorder};
use crate::tenant::TenantID;

use super::{
    Credentials, Enablement, EncryptedPassword, Encrypter, FullName, Password, Person,
    UserEnablementChanged, UserID, UserPasswordChanged, UserRegistered, Username,
};

/// Errors produced by User aggregate invariants, values, and repository ports.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum UserError {
    UsernameLength,
    PasswordWeak,
    EncryptedPasswordEmpty,
    EncryptionFailed(String),
    PasswordEqualsUsername,
    EnablementWindowHalfOpen,
    EnablementWindowInverted,
    FullNameIncomplete,
    EmailAddressMalformed,
    PersonOfAnotherTenant,
    CurrentPasswordMismatch,
    PasswordUnchanged,
    UserNotFound,
    UsernameTaken,
}

impl fmt::Display for UserError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::UsernameLength => f.write_str("username must be 3 to 250 characters"),
            Self::PasswordWeak => {
                f.write_str("password must be at least 8 characters and mix letters, digits, and symbols")
            }
            Self::EncryptedPasswordEmpty => f.write_str("encrypted password must not be empty"),
            Self::EncryptionFailed(msg) => write!(f, "encrypt password: {msg}"),
            Self::PasswordEqualsUsername => {
                f.write_str("password must not equal the username")
            }
            Self::EnablementWindowHalfOpen => {
                f.write_str("enablement window needs both a start and an end")
            }
            Self::EnablementWindowInverted => {
                f.write_str("enablement window must not end before it starts")
            }
            Self::FullNameIncomplete => {
                f.write_str("full name needs a first and a last name")
            }
            Self::EmailAddressMalformed => f.write_str("email address is malformed"),
            Self::PersonOfAnotherTenant => {
                f.write_str("the person belongs to another tenant")
            }
            Self::CurrentPasswordMismatch => f.write_str("current password does not match"),
            Self::PasswordUnchanged => {
                f.write_str("new password must differ from the current one")
            }
            Self::UserNotFound => f.write_str("user not found"),
            Self::UsernameTaken => {
                f.write_str("username is already registered under this tenant")
            }
        }
    }
}

impl std::error::Error for UserError {}

/// Aggregate root representing a person's user account under one tenant.
#[derive(Debug, Clone)]
pub struct User {
    recorder: Recorder,
    id: UserID,
    password: EncryptedPassword,
    enablement: Enablement,
    person: Person,
    clock: Arc<dyn Clock>,
}

impl User {
    /// Registers a user under `tenant_id`. The `encrypter` service is used for
    /// this operation and never stored on the aggregate.
    pub fn new(
        tenant_id: TenantID,
        credentials: Credentials,
        enablement: Enablement,
        person: Person,
        encrypter: &Encrypter,
        clock: Arc<dyn Clock>,
    ) -> Result<Self, UserError> {
        let encrypted = encrypter.encrypt(credentials.password())?;
        let username = credentials.username().clone();
        let name = person.name().clone();
        let email = person.email_address().clone();
        let id = UserID::new(tenant_id.clone(), username.clone());
        let mut user = Self {
            recorder: Recorder::new(),
            id,
            password: encrypted,
            enablement,
            person,
            clock: clock.clone(),
        };
        user.ensure_person_belongs_to_the_users_tenant()?;
        user.recorder.raise(UserRegistered::new(
            tenant_id,
            username,
            name,
            email,
            clock.now(),
        ));
        Ok(user)
    }

    /// Composite user identity.
    pub fn user_id(&self) -> &UserID {
        &self.id
    }

    /// Owning tenant identity.
    pub fn tenant_id(&self) -> &TenantID {
        self.id.tenant_id()
    }

    /// Username identifying this user within the tenant.
    pub fn username(&self) -> &Username {
        self.id.username()
    }

    /// Stored encrypted password.
    pub fn password(&self) -> &EncryptedPassword {
        &self.password
    }

    /// User enablement configuration.
    pub fn enablement(&self) -> &Enablement {
        &self.enablement
    }

    /// Human profile behind the user account.
    pub fn person(&self) -> &Person {
        &self.person
    }

    /// Reports whether the user may sign in at the current clock instant.
    pub fn is_enabled(&self) -> bool {
        self.enablement.is_enablement_enabled(self.clock.now())
    }

    /// Replaces the stored password after verifying the current one and
    /// enforcing assertion `changed-password-differs-from-current`.
    pub fn change_password(
        &mut self,
        current: &Password,
        changed: &Password,
        encrypter: &Encrypter,
    ) -> Result<(), UserError> {
        if !encrypter.matches(current, &self.password) {
            return Err(UserError::CurrentPasswordMismatch);
        }
        self.assert_changed_password_differs_from_current(current, changed)?;
        let credentials = Credentials::new(self.id.username().clone(), changed.clone())?;
        let encrypted = encrypter.encrypt(credentials.password())?;
        self.password = encrypted;
        self.ensure_person_belongs_to_the_users_tenant()?;
        self.recorder.raise(UserPasswordChanged::new(
            self.id.tenant_id().clone(),
            self.id.username().clone(),
            self.clock.now(),
        ));
        Ok(())
    }

    /// Redefines when the user may sign in.
    pub fn define_enablement(&mut self, enablement: Enablement) -> Result<(), UserError> {
        self.enablement = enablement.clone();
        self.ensure_person_belongs_to_the_users_tenant()?;
        self.recorder.raise(UserEnablementChanged::new(
            self.id.tenant_id().clone(),
            self.id.username().clone(),
            enablement,
            self.clock.now(),
        ));
        Ok(())
    }

    /// Renames the person behind the user account.
    pub fn change_personal_name(&mut self, name: FullName) -> Result<(), UserError> {
        self.person = self.person.with_name(name);
        self.ensure_person_belongs_to_the_users_tenant()
    }

    /// Enforces aggregate invariant `person-belongs-to-the-users-tenant`.
    pub fn ensure_person_belongs_to_the_users_tenant(&self) -> Result<(), UserError> {
        if self.person.tenant_id() != self.id.tenant_id() {
            return Err(UserError::PersonOfAnotherTenant);
        }
        Ok(())
    }

    /// Checks assertion `changed-password-differs-from-current` on [`Self::change_password`].
    pub fn assert_changed_password_differs_from_current(
        &self,
        current: &Password,
        changed: &Password,
    ) -> Result<(), UserError> {
        if current.reveal() == changed.reveal() {
            return Err(UserError::PasswordUnchanged);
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
    use crate::tenant::TenantID;
    use crate::user::{
        Credentials, EmailAddress, Enablement, Encrypter, FullName, KeyDerivation, Password,
        Person, User, UserError, Username,
    };

    #[derive(Debug)]
    struct EchoDerivation;

    impl KeyDerivation for EchoDerivation {
        fn derive(&self, plain: &str) -> Result<String, String> {
            Ok(format!("enc:{plain}"))
        }

        fn matches(&self, plain: &str, stored: &str) -> bool {
            stored == format!("enc:{plain}")
        }
    }

    fn fixture_user(tenant_id: TenantID) -> (User, Password, Encrypter) {
        let username = Username::new("jane.doe").expect("username");
        let password = Password::new("c0rrect-Horse").expect("password");
        let credentials = Credentials::new(username, password.clone()).expect("credentials");
        let name = FullName::new("Jane", "Doe").expect("full name");
        let email = EmailAddress::new("jane.doe@saasovation.example").expect("email");
        let person = Person::new(tenant_id.clone(), name, email);
        let encrypter = Encrypter::new(Arc::new(EchoDerivation));
        let user = User::new(
            tenant_id,
            credentials,
            Enablement::indefinite(),
            person,
            &encrypter,
            Arc::new(SystemClock),
        )
        .expect("register user");
        (user, password, encrypter)
    }

    #[test]
    fn refuses_person_from_another_tenant() {
        let user_tenant = TenantID::new();
        let other_tenant = TenantID::new();
        let username = Username::new("jane.doe").expect("username");
        let password = Password::new("c0rrect-Horse").expect("password");
        let credentials = Credentials::new(username, password).expect("credentials");
        let name = FullName::new("Jane", "Doe").expect("full name");
        let email = EmailAddress::new("jane.doe@saasovation.example").expect("email");
        let other_person = Person::new(other_tenant, name, email);
        let encrypter = Encrypter::new(Arc::new(EchoDerivation));

        let err = User::new(
            user_tenant,
            credentials,
            Enablement::indefinite(),
            other_person,
            &encrypter,
            Arc::new(SystemClock),
        )
        .expect_err("must refuse cross-tenant person");
        assert_eq!(err, UserError::PersonOfAnotherTenant);
    }

    #[test]
    fn refuses_unchanged_new_password() {
        let tenant_id = TenantID::new();
        let (mut user, current, encrypter) = fixture_user(tenant_id);
        let err = user
            .change_password(&current, &current, &encrypter)
            .expect_err("must reject same password");
        assert_eq!(err, UserError::PasswordUnchanged);
    }
}
