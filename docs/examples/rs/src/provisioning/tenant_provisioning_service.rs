//! TenantProvisioningService orchestrating Tenant, User, and Role creation.

use std::fmt;
use std::sync::Arc;

use crate::event::{Clock, Event};
use crate::role::{Role, RoleError, RoleName, RoleRepository};
use crate::tenant::{Tenant, TenantError, TenantID, TenantName, TenantRepository};
use crate::user::{
    Credentials, EmailAddress, Enablement, Encrypter, FullName, Password, Person, User, UserError,
    UserID, UserRepository, Username,
};

use super::PasswordGenerator;

/// Role provisioned automatically for every new tenant.
pub const ADMINISTRATOR_ROLE_NAME: &str = "Administrator";

const INITIAL_INVITATION: &str = "init";

/// Administrator contact details supplied when provisioning a tenant.
#[derive(Debug, Clone)]
pub struct Administrator {
    pub name: FullName,
    pub email: EmailAddress,
}

/// Output of provisioning a tenant, including identities, one-time initial
/// password, and domain events raised across the three aggregates.
#[derive(Debug)]
pub struct Provisioned {
    pub tenant_id: TenantID,
    pub administrator_id: UserID,
    pub administrator_role: crate::role::RoleID,
    pub initial_password: Password,
    pub events: Vec<Box<dyn Event>>,
}

/// Errors returned while provisioning a tenant.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum ProvisioningError {
    Tenant(TenantError),
    User(UserError),
    Role(RoleError),
    TenantLeftInactive,
    AdministratorNotRegistered,
    InitialInvitationLeftOpen,
}

impl fmt::Display for ProvisioningError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Tenant(err) => err.fmt(f),
            Self::User(err) => err.fmt(f),
            Self::Role(err) => err.fmt(f),
            Self::TenantLeftInactive => f.write_str("provisioning left the tenant inactive"),
            Self::AdministratorNotRegistered => {
                f.write_str("provisioning left the tenant without an administrator")
            }
            Self::InitialInvitationLeftOpen => {
                f.write_str("provisioning left the initial invitation open")
            }
        }
    }
}

impl std::error::Error for ProvisioningError {}

impl From<TenantError> for ProvisioningError {
    fn from(err: TenantError) -> Self {
        Self::Tenant(err)
    }
}

impl From<UserError> for ProvisioningError {
    fn from(err: UserError) -> Self {
        Self::User(err)
    }
}

impl From<RoleError> for ProvisioningError {
    fn from(err: RoleError) -> Self {
        Self::Role(err)
    }
}

/// Domain service that provisions a tenant with its Administrator role and
/// initial administrator account.
#[derive(Clone)]
pub struct TenantProvisioningService {
    tenants: Arc<dyn TenantRepository>,
    users: Arc<dyn UserRepository>,
    roles: Arc<dyn RoleRepository>,
    passwords: PasswordGenerator,
    encrypter: Encrypter,
    clock: Arc<dyn Clock>,
}

impl TenantProvisioningService {
    /// Wires collaborators to the provisioning domain service.
    pub fn new(
        tenants: Arc<dyn TenantRepository>,
        users: Arc<dyn UserRepository>,
        roles: Arc<dyn RoleRepository>,
        passwords: PasswordGenerator,
        encrypter: Encrypter,
        clock: Arc<dyn Clock>,
    ) -> Self {
        Self {
            tenants,
            users,
            roles,
            passwords,
            encrypter,
            clock,
        }
    }

    /// Provisions a new active tenant, administrator account, and role.
    // ANCHOR: service-operation
    pub fn provision_tenant(
        &self,
        name: TenantName,
        description: &str,
        admin: Administrator,
    ) -> Result<Provisioned, ProvisioningError> {
        if self.tenants.tenant_named(&name)?.is_some() {
            return Err(ProvisioningError::Tenant(TenantError::TenantNameTaken));
        }

        let mut tenant = Tenant::new(
            self.tenants.next_identity(),
            name,
            description,
            self.clock.clone(),
        )?;
        let invitation_id = tenant.offer_registration_invitation(INITIAL_INVITATION)?;

        let (mut admin_user, password) =
            self.register_administrator(&tenant, &invitation_id, admin)?;
        tenant.withdraw_invitation(&invitation_id)?;

        let admin_role_name = RoleName::new(ADMINISTRATOR_ROLE_NAME)?;
        let mut admin_role = Role::new(
            tenant.tenant_id().clone(),
            admin_role_name,
            "Default tenant administrator.",
            self.clock.clone(),
        )?;
        admin_role.assign_user(admin_user.user_id())?;

        self.assert_tenant_active_on_completion(&tenant)?;
        self.assert_administrator_registered(&tenant, &admin_user, &admin_role)?;
        self.assert_initial_invitation_withdrawn(&tenant)?;

        let tenant_id = tenant.tenant_id().clone();
        let administrator_id = admin_user.user_id().clone();
        let administrator_role = admin_role.role_id().clone();

        let mut events = tenant.drain_events();
        events.extend(admin_user.drain_events());
        events.extend(admin_role.drain_events());

        self.tenants.add(tenant)?;
        self.users.add(admin_user)?;
        self.roles.add(admin_role)?;

        Ok(Provisioned {
            tenant_id,
            administrator_id,
            administrator_role,
            initial_password: password,
            events,
        })
    }
    // ANCHOR_END: service-operation

    fn register_administrator(
        &self,
        tenant: &Tenant,
        invitation_id: &str,
        admin: Administrator,
    ) -> Result<(User, Password), ProvisioningError> {
        if !tenant.is_registration_available_through(invitation_id) {
            return Err(ProvisioningError::Tenant(TenantError::InvitationUnknown));
        }
        let username = Username::new(admin.email.address())?;
        let password = self.passwords.generate_strong_password()?;
        let credentials = Credentials::new(username, password.clone())?;
        let person = Person::new(tenant.tenant_id().clone(), admin.name, admin.email);
        let user = User::new(
            tenant.tenant_id().clone(),
            credentials,
            Enablement::indefinite(),
            person,
            &self.encrypter,
            self.clock.clone(),
        )?;
        Ok((user, password))
    }

    /// Checks assertion `tenant-active-on-completion`.
    // ANCHOR: service-assert
    pub fn assert_tenant_active_on_completion(
        &self,
        tenant: &Tenant,
    ) -> Result<(), ProvisioningError> {
        if !tenant.is_active() {
            return Err(ProvisioningError::TenantLeftInactive);
        }
        Ok(())
    }
    // ANCHOR_END: service-assert

    /// Checks assertion `administrator-registered`.
    pub fn assert_administrator_registered(
        &self,
        tenant: &Tenant,
        admin: &User,
        admin_role: &Role,
    ) -> Result<(), ProvisioningError> {
        if admin.tenant_id() != tenant.tenant_id() || admin_role.tenant_id() != tenant.tenant_id()
        {
            return Err(ProvisioningError::AdministratorNotRegistered);
        }
        if admin_role.name().as_str() != ADMINISTRATOR_ROLE_NAME
            || !admin.is_enabled()
            || !admin_role.is_assigned(admin.username())
        {
            return Err(ProvisioningError::AdministratorNotRegistered);
        }
        Ok(())
    }

    /// Checks assertion `initial-invitation-withdrawn`.
    pub fn assert_initial_invitation_withdrawn(
        &self,
        tenant: &Tenant,
    ) -> Result<(), ProvisioningError> {
        if tenant.is_registration_available_through(INITIAL_INVITATION) {
            return Err(ProvisioningError::InitialInvitationLeftOpen);
        }
        Ok(())
    }
}
