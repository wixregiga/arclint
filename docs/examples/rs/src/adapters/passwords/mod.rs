//! Password hashing and random-source adapters using Rust stdlib only.

pub mod pbkdf2_key_derivation;
pub mod system_random;

pub use pbkdf2_key_derivation::PBKDF2KeyDerivation;
pub use system_random::SystemRandom;
