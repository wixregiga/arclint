//! Integration tests wiring the ProvisionTenant use case to in-memory and
//! PBKDF2 adapters.

use std::sync::Arc;

use identityaccess::adapters::memory::{EventLog, InMemoryUnitOfWork, Roles, Tenants, Users};
use identityaccess::adapters::passwords::{PBKDF2KeyDerivation, SystemRandom};
use identityaccess::event::SystemClock;
use identityaccess::provision_tenant::{
    ProvisionTenant, ProvisionTenantError, ProvisionTenantRequest,
};
use identityaccess::provisioning::{
    PasswordGenerator, ProvisioningError, TenantProvisioningService, ADMINISTRATOR_ROLE_NAME,
};
use identityaccess::role::{RoleID, RoleName, RoleProvisioned, RoleRepository, UserAssignedToRole};
use identityaccess::tenant::{TenantError, TenantProvisioned, TenantRepository};
use identityaccess::user::{Encrypter, Password, UserRegistered, UserRepository};

struct Fixture {
    tenants: Arc<Tenants>,
    users: Arc<Users>,
    roles: Arc<Roles>,
    log: Arc<EventLog>,
    use_case: ProvisionTenant,
}

fn new_fixture() -> Fixture {
    let tenants = Arc::new(Tenants::new());
    let users = Arc::new(Users::new());
    let roles = Arc::new(Roles::new());
    let log = Arc::new(EventLog::new());
    let service = TenantProvisioningService::new(
        tenants.clone(),
        users.clone(),
        roles.clone(),
        PasswordGenerator::new(Arc::new(SystemRandom)),
        Encrypter::new(Arc::new(PBKDF2KeyDerivation)),
        Arc::new(SystemClock),
    );
    let use_case = ProvisionTenant::new(service, log.clone(), Arc::new(InMemoryUnitOfWork));
    Fixture {
        tenants,
        users,
        roles,
        log,
        use_case,
    }
}

#[test]
fn provision_tenant_registers_an_enabled_administrator() {
    let fixture = new_fixture();
    let outcome = fixture
        .use_case
        .execute(ProvisionTenantRequest {
            tenant_name: "SaaSOvation".to_owned(),
            tenant_description: "The first tenant.".to_owned(),
            administrator_first_name: "Jane".to_owned(),
            administrator_last_name: "Doe".to_owned(),
            administrator_email_address: "jane.doe@saasovation.example".to_owned(),
        })
        .expect("provision tenant");

    let tenant = fixture
        .tenants
        .tenant_of_id(&outcome.tenant_id)
        .expect("tenant stored");
    assert!(tenant.is_active());
    assert!(!tenant.is_registration_available_through("init"));

    let mut admin = fixture
        .users
        .user_of_id(&outcome.administrator_id)
        .expect("administrator stored");
    assert!(admin.is_enabled());
    let encrypter = Encrypter::new(Arc::new(PBKDF2KeyDerivation));
    assert!(encrypter.matches(&outcome.initial_password, admin.password()));

    let next_password = Password::new("n3w-Str0ng!Pass").expect("valid new password");
    admin
        .change_password(&outcome.initial_password, &next_password, &encrypter)
        .expect("change password");
    fixture.users.save(admin.clone()).expect("save user");
    assert!(encrypter.matches(&next_password, admin.password()));

    let admin_role_name = RoleName::new(ADMINISTRATOR_ROLE_NAME).expect("role name");
    let admin_role = fixture
        .roles
        .role_of_id(&RoleID::new(outcome.tenant_id.clone(), admin_role_name))
        .expect("administrator role stored");
    assert!(admin_role.is_assigned(admin.username()));

    let events = fixture.log.published();
    assert!(events
        .iter()
        .any(|e| e.as_any().is::<TenantProvisioned>()));
    assert!(events.iter().any(|e| e.as_any().is::<UserRegistered>()));
    assert!(events.iter().any(|e| e.as_any().is::<RoleProvisioned>()));
    assert!(events
        .iter()
        .any(|e| e.as_any().is::<UserAssignedToRole>()));
}

#[test]
fn provision_tenant_refuses_duplicate_name() {
    let fixture = new_fixture();
    let req = ProvisionTenantRequest {
        tenant_name: "Twice".to_owned(),
        tenant_description: String::new(),
        administrator_first_name: "Jane".to_owned(),
        administrator_last_name: "Doe".to_owned(),
        administrator_email_address: "jane@twice.example".to_owned(),
    };
    fixture.use_case.execute(req.clone()).expect("first run");
    let err = fixture
        .use_case
        .execute(req)
        .expect_err("second run must fail");
    assert_eq!(
        err,
        ProvisionTenantError::Provisioning(ProvisioningError::Tenant(TenantError::TenantNameTaken))
    );
}
