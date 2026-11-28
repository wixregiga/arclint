//! Domain event contract, clock port, and per-aggregate event recorder.

use std::any::Any;
use std::fmt::Debug;
use std::time::SystemTime;

/// Event is something that happened in the identityaccess domain that
/// domain experts care about. Every event carries the instant it occurred.
pub trait Event: Debug + Any + Send + Sync {
    /// Instant the domain event occurred.
    fn occurred_on(&self) -> SystemTime;
    /// Downcast view for consumers and integration tests.
    fn as_any(&self) -> &dyn Any;
    /// Clones a boxed trait object so aggregates remain cloneable.
    fn clone_box(&self) -> Box<dyn Event>;
}

impl Clone for Box<dyn Event> {
    fn clone(&self) -> Self {
        self.clone_box()
    }
}

/// Time source used by aggregates and services when recording events or
/// checking invitation and enablement windows.
pub trait Clock: Debug + Send + Sync {
    /// Current wall-clock instant.
    fn now(&self) -> SystemTime;
}

/// Default wall-clock implementation backed by [`SystemTime::now`].
#[derive(Debug, Clone, Default)]
pub struct SystemClock;

impl Clock for SystemClock {
    fn now(&self) -> SystemTime {
        SystemTime::now()
    }
}

/// Collects domain events an aggregate raises during a command.
#[derive(Debug, Default, Clone)]
pub struct Recorder {
    pending: Vec<Box<dyn Event>>,
}

impl Recorder {
    /// Creates an empty recorder.
    pub fn new() -> Self {
        Self {
            pending: Vec::new(),
        }
    }

    /// Appends one event in raising order.
    pub fn raise<E: Event + 'static>(&mut self, event: E) {
        self.pending.push(Box::new(event));
    }

    /// Drains every recorded event in raising order.
    pub fn drain_events(&mut self) -> Vec<Box<dyn Event>> {
        std::mem::take(&mut self.pending)
    }
}
