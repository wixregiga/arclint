//! In-memory EventPublisher adapter.

use std::sync::Mutex;

use crate::event::Event;
use crate::provision_tenant::EventPublisher;

/// In-memory [`EventPublisher`] recording every published domain event.
#[derive(Default)]
pub struct EventLog {
    published: Mutex<Vec<Box<dyn Event>>>,
}

impl EventLog {
    /// Creates an empty event log.
    pub fn new() -> Self {
        Self::default()
    }

    /// Returns a snapshot of every published domain event.
    pub fn published(&self) -> Vec<Box<dyn Event>> {
        self.published
            .lock()
            .expect("event log lock poisoned")
            .clone()
    }
}

impl EventPublisher for EventLog {
    fn publish(&self, events: Vec<Box<dyn Event>>) -> Result<(), String> {
        self.published
            .lock()
            .expect("event log lock poisoned")
            .extend(events);
        Ok(())
    }
}
