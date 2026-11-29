//! PasswordGenerator domain service and RandomSource port.

use std::fmt;
use std::sync::Arc;

use crate::user::{Password, UserError};

const LETTERS: &[u8] = b"abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ";
const DIGITS: &[u8] = b"23456789";
const SYMBOLS: &[u8] = b"!@#$%^&*-_=+?";
const GENERATED_LEN: usize = 16;

/// Outbound port supplying uniformly random indices in `[0, bound)`.
pub trait RandomSource: fmt::Debug + Send + Sync {
    /// Returns a uniform integer in `0..bound`.
    fn next_below(&self, bound: usize) -> Result<usize, String>;
}

/// Domain service that proposes strong initial passwords.
#[derive(Debug, Clone)]
pub struct PasswordGenerator {
    random: Arc<dyn RandomSource>,
}

impl PasswordGenerator {
    /// Constructs a generator over `random`.
    pub fn new(random: Arc<dyn RandomSource>) -> Self {
        Self { random }
    }

    /// Proposes a 16-character password containing letters, digits, and symbols.
    pub fn generate_strong_password(&self) -> Result<Password, UserError> {
        let mut all = Vec::with_capacity(LETTERS.len() + DIGITS.len() + SYMBOLS.len());
        all.extend_from_slice(LETTERS);
        all.extend_from_slice(DIGITS);
        all.extend_from_slice(SYMBOLS);

        let mut buf = Vec::with_capacity(GENERATED_LEN);
        for _ in 0..GENERATED_LEN {
            buf.push(self.pick(&all)?);
        }

        let positions = self.distinct_positions(3, GENERATED_LEN)?;
        for (idx, class) in [LETTERS, DIGITS, SYMBOLS].iter().enumerate() {
            buf[positions[idx]] = self.pick(class)?;
        }

        let text = String::from_utf8(buf).map_err(|err| UserError::EncryptionFailed(err.to_string()))?;
        let password = Password::new(&text)?;
        self.assert_not_weak(&password)?;
        Ok(password)
    }

    /// Checks assertion `not-weak` on [`Self::generate_strong_password`].
    pub fn assert_not_weak(&self, password: &Password) -> Result<(), UserError> {
        Password::new(password.reveal()).map(|_| ())
    }

    fn pick(&self, alphabet: &[u8]) -> Result<u8, UserError> {
        let idx = self
            .random
            .next_below(alphabet.len())
            .map_err(UserError::EncryptionFailed)?;
        if idx >= alphabet.len() {
            return Err(UserError::EncryptionFailed(format!(
                "random source returned {idx} outside 0..{}",
                alphabet.len()
            )));
        }
        Ok(alphabet[idx])
    }

    fn distinct_positions(&self, count: usize, size: usize) -> Result<Vec<usize>, UserError> {
        let mut out = Vec::with_capacity(count);
        while out.len() < count {
            let pos = self
                .random
                .next_below(size)
                .map_err(UserError::EncryptionFailed)?;
            if pos >= size {
                return Err(UserError::EncryptionFailed(format!(
                    "random source returned {pos} outside 0..{size}"
                )));
            }
            if !out.contains(&pos) {
                out.push(pos);
            }
        }
        Ok(out)
    }
}

#[cfg(test)]
mod tests {
    use std::sync::atomic::{AtomicUsize, Ordering};
    use std::sync::Arc;

    use super::{PasswordGenerator, RandomSource};
    use crate::user::Password;

    #[derive(Debug)]
    struct CounterRandom(AtomicUsize);

    impl RandomSource for CounterRandom {
        fn next_below(&self, bound: usize) -> Result<usize, String> {
            let n = self.0.fetch_add(1, Ordering::Relaxed);
            Ok((n * 7 + 3) % bound)
        }
    }

    #[derive(Debug)]
    struct OutOfRangeRandom;

    impl RandomSource for OutOfRangeRandom {
        fn next_below(&self, bound: usize) -> Result<usize, String> {
            Ok(bound)
        }
    }

    #[test]
    fn proposes_strong_passwords() {
        let generator = PasswordGenerator::new(Arc::new(CounterRandom(AtomicUsize::new(0))));
        for _ in 0..200 {
            let password = generator
                .generate_strong_password()
                .expect("strong password");
            assert_eq!(password.reveal().chars().count(), 16);
            assert!(Password::new(password.reveal()).is_ok());
            assert!(generator.assert_not_weak(&password).is_ok());
        }
    }

    #[test]
    fn refuses_out_of_range_random_source() {
        let generator = PasswordGenerator::new(Arc::new(OutOfRangeRandom));
        assert!(generator.generate_strong_password().is_err());
    }
}
