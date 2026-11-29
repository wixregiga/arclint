//! In-memory UserRepository adapter.

use std::collections::HashMap;
use std::sync::RwLock;

use crate::tenant::TenantID;
use crate::user::{User, UserError, UserID, UserRepository};

/// In-memory [`UserRepository`] suitable for tests and local runs.
#[derive(Default)]
pub struct Users {
    by_id: RwLock<HashMap<UserID, User>>,
}

impl Users {
    /// Creates an empty in-memory user store.
    pub fn new() -> Self {
        Self::default()
    }
}

impl UserRepository for Users {
    fn add(&self, user: User) -> Result<(), UserError> {
        let mut store = self.by_id.write().expect("user lock poisoned");
        let id = user.user_id().clone();
        if store.contains_key(&id) {
            return Err(UserError::UsernameTaken);
        }
        store.insert(id, user);
        Ok(())
    }

    fn save(&self, user: User) -> Result<(), UserError> {
        let mut store = self.by_id.write().expect("user lock poisoned");
        let id = user.user_id().clone();
        if !store.contains_key(&id) {
            return Err(UserError::UserNotFound);
        }
        store.insert(id, user);
        Ok(())
    }

    fn user_of_id(&self, id: &UserID) -> Result<User, UserError> {
        let store = self.by_id.read().expect("user lock poisoned");
        store.get(id).cloned().ok_or(UserError::UserNotFound)
    }

    fn users_of_tenant(&self, tenant_id: &TenantID) -> Result<Vec<User>, UserError> {
        let store = self.by_id.read().expect("user lock poisoned");
        Ok(store
            .iter()
            .filter(|(id, _)| id.tenant_id() == tenant_id)
            .map(|(_, user)| user.clone())
            .collect())
    }
}
