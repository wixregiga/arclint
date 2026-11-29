//! In-memory TenantRepository adapter.

use std::collections::HashMap;
use std::sync::RwLock;

use crate::tenant::{Tenant, TenantError, TenantID, TenantName, TenantRepository};

#[derive(Default)]
struct TenantStore {
    by_id: HashMap<TenantID, Tenant>,
    names: HashMap<String, TenantID>,
}

/// In-memory [`TenantRepository`] suitable for tests and local runs.
#[derive(Default)]
pub struct Tenants {
    store: RwLock<TenantStore>,
}

impl Tenants {
    /// Creates an empty in-memory tenant store.
    pub fn new() -> Self {
        Self::default()
    }
}

impl TenantRepository for Tenants {
    fn next_identity(&self) -> TenantID {
        TenantID::new()
    }

    fn add(&self, tenant: Tenant) -> Result<(), TenantError> {
        let mut store = self.store.write().expect("tenant lock poisoned");
        let key = tenant.name().as_str().to_owned();
        if store.names.contains_key(&key) {
            return Err(TenantError::TenantNameTaken);
        }
        let id = tenant.tenant_id().clone();
        store.names.insert(key, id.clone());
        store.by_id.insert(id, tenant);
        Ok(())
    }

    fn save(&self, tenant: Tenant) -> Result<(), TenantError> {
        let mut store = self.store.write().expect("tenant lock poisoned");
        let id = tenant.tenant_id().clone();
        if !store.by_id.contains_key(&id) {
            return Err(TenantError::TenantNotFound);
        }
        store.by_id.insert(id, tenant);
        Ok(())
    }

    fn tenant_of_id(&self, id: &TenantID) -> Result<Tenant, TenantError> {
        let store = self.store.read().expect("tenant lock poisoned");
        store
            .by_id
            .get(id)
            .cloned()
            .ok_or(TenantError::TenantNotFound)
    }

    fn tenant_named(&self, name: &TenantName) -> Result<Option<Tenant>, TenantError> {
        let store = self.store.read().expect("tenant lock poisoned");
        let Some(id) = store.names.get(name.as_str()) else {
            return Ok(None);
        };
        Ok(store.by_id.get(id).cloned())
    }
}
