//! Zero-dependency demo implementation of [`crate::user::KeyDerivation`].
//!
//! Intended solely to keep the `docs/examples/rs` workspace std-only without
//! third-party crates; real applications use Argon2id or PBKDF2/scrypt.

use std::collections::hash_map::{DefaultHasher, RandomState};
use std::hash::{BuildHasher, Hasher};
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use crate::user::KeyDerivation;

static SALT_SEQ: AtomicU64 = AtomicU64::new(1);

/// Standard-library demo [`KeyDerivation`] using a per-password random salt.
#[derive(Debug, Default, Clone)]
pub struct DemoKeyDerivation;

impl KeyDerivation for DemoKeyDerivation {
    fn derive(&self, plain: &str) -> Result<String, String> {
        let salt = next_salt();
        Ok(format!("demo-salted${salt:016x}${:016x}", keyed_digest(salt, plain)))
    }

    fn matches(&self, plain: &str, stored: &str) -> bool {
        let mut parts = stored.split('$');
        let (Some("demo-salted"), Some(salt_hex), Some(hash_hex), None) =
            (parts.next(), parts.next(), parts.next(), parts.next())
        else {
            return false;
        };
        let Ok(salt) = u64::from_str_radix(salt_hex, 16) else {
            return false;
        };
        let expected = format!("{:016x}", keyed_digest(salt, plain));
        constant_time_eq(expected.as_bytes(), hash_hex.as_bytes())
    }
}

fn next_salt() -> u64 {
    let seq = SALT_SEQ.fetch_add(1, Ordering::Relaxed);
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map_or(0, |d| d.as_nanos() as u64);
    let mut h = RandomState::new().build_hasher();
    h.write_u64(seq);
    h.write_u64(nanos);
    h.finish()
}

fn keyed_digest(salt: u64, plain: &str) -> u64 {
    let mut h = DefaultHasher::new();
    h.write_u64(salt);
    h.write(plain.as_bytes());
    h.finish()
}

fn constant_time_eq(a: &[u8], b: &[u8]) -> bool {
    a.len() == b.len() && a.iter().zip(b).fold(0u8, |acc, (x, y)| acc | (x ^ y)) == 0
}

#[cfg(test)]
mod tests {
    use super::DemoKeyDerivation;
    use crate::user::KeyDerivation;

    #[test]
    fn salted_hash_round_trips_and_rejects_wrong_password() {
        let kdf = DemoKeyDerivation;
        let stored = kdf.derive("c0rrect-Horse").expect("derive key");
        assert!(kdf.matches("c0rrect-Horse", &stored));
        assert!(!kdf.matches("wrong-Horse1!", &stored));
        assert!(!kdf.matches("c0rrect-Horse", "malformed"));
    }
}
