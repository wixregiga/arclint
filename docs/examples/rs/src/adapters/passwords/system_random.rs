//! Pure-std random source adapter implementing [`crate::provisioning::RandomSource`].

use std::collections::hash_map::RandomState;
use std::hash::{BuildHasher, Hasher};
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use crate::provisioning::RandomSource;

static RAND_SEQ: AtomicU64 = AtomicU64::new(1);

/// Standard-library backed [`RandomSource`] mixing per-hasher OS seeds.
#[derive(Debug, Default, Clone)]
pub struct SystemRandom;

impl RandomSource for SystemRandom {
    fn next_below(&self, bound: usize) -> Result<usize, String> {
        if bound == 0 {
            return Err("bound must be positive".to_owned());
        }
        let seq = RAND_SEQ.fetch_add(1, Ordering::Relaxed);
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .map_or(0, |d| d.as_nanos() as u64);
        let mut hasher = RandomState::new().build_hasher();
        hasher.write_u64(seq);
        hasher.write_u64(nanos);
        Ok((hasher.finish() as usize) % bound)
    }
}

#[cfg(test)]
mod tests {
    use super::SystemRandom;
    use crate::provisioning::RandomSource;

    #[test]
    fn produces_values_within_bounds() {
        let rng = SystemRandom;
        for _ in 0..50 {
            let v = rng.next_below(16).expect("value within bound");
            assert!(v < 16);
        }
        assert!(rng.next_below(0).is_err());
    }
}
