//! In-memory RoleRepository adapter.

use std::collections::HashMap;
use std::sync::RwLock;

use crate::role::{Role, RoleError, RoleID, RoleRepository};
use crate::tenant::TenantID;

/// In-memory [`RoleRepository`] suitable for tests and local runs.
#[derive(Default)]
pub struct Roles {
    by_id: RwLock<HashMap<RoleID, Role>>,
}

impl Roles {
    /// Creates an empty in-memory role store.
    pub fn new() -> Self {
        Self::default()
    }
}

impl RoleRepository for Roles {
    fn add(&self, role: Role) -> Result<(), RoleError> {
        let mut store = self.by_id.write().expect("role lock poisoned");
        let id = role.role_id().clone();
        if store.contains_key(&id) {
            return Err(RoleError::RoleNameTaken);
        }
        store.insert(id, role);
        Ok(())
    }

    fn save(&self, role: Role) -> Result<(), RoleError> {
        let mut store = self.by_id.write().expect("role lock poisoned");
        let id = role.role_id().clone();
        if !store.contains_key(&id) {
            return Err(RoleError::RoleNotFound);
        }
        store.insert(id, role);
        Ok(())
    }

    fn role_of_id(&self, id: &RoleID) -> Result<Role, RoleError> {
        let store = self.by_id.read().expect("role lock poisoned");
        store.get(id).cloned().ok_or(RoleError::RoleNotFound)
    }

    fn roles_of_tenant(&self, tenant_id: &TenantID) -> Result<Vec<Role>, RoleError> {
        let store = self.by_id.read().expect("role lock poisoned");
        Ok(store
            .iter()
            .filter(|(id, _)| id.tenant_id() == tenant_id)
            .map(|(_, role)| role.clone())
            .collect())
    }
}
