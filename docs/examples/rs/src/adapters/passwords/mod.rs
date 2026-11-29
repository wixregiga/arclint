//! Password cryptography and randomness adapters.

pub mod demo_key_derivation;
pub mod system_random;

pub use demo_key_derivation::DemoKeyDerivation;
pub use system_random::SystemRandom;
