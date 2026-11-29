//! Repository port for the User aggregate.

use crate::tenant::TenantID;

use super::{User, UserError, UserID};

/// Collection of all users across tenants.
pub trait UserRepository: Send + Sync {
    /// Stores a new user, refusing a duplicate username within the tenant.
    fn add(&self, user: User) -> Result<(), UserError>;
    /// Persists changes to an existing user.
    fn save(&self, user: User) -> Result<(), UserError>;
    /// Retrieves a user by composite identity.
    fn user_of_id(&self, id: &UserID) -> Result<User, UserError>;
    /// Lists every user belonging to `tenant_id`.
    fn users_of_tenant(&self, tenant_id: &TenantID) -> Result<Vec<User>, UserError>;
}
