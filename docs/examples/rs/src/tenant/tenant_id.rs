//! Globally unique identity of a Tenant.

use std::collections::hash_map::RandomState;
use std::fmt;
use std::hash::{BuildHasher, Hasher};
use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

use super::tenant::TenantError;

const BASE32_ALPHABET: &[u8; 32] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
const TOKEN_LEN: usize = 26;
static SEQUENCE: AtomicU64 = AtomicU64::new(1);

/// Globally unique 26-character base32 identity of a [`super::Tenant`].
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct TenantID {
    value: String,
}

impl TenantID {
    /// Mints a fresh 26-character base32 tenant identity.
    pub fn new() -> Self {
        let mut bits_hi = random_u64();
        let mut bits_lo = random_u64();
        let mut buf = String::with_capacity(TOKEN_LEN);
        for step in 0..TOKEN_LEN {
            let chunk = if step < 12 {
                let idx = (bits_hi & 0x1F) as usize;
                bits_hi >>= 5;
                idx
            } else {
                let idx = (bits_lo & 0x1F) as usize;
                bits_lo >>= 5;
                if step == 12 {
                    bits_lo ^= random_u64();
                }
                idx
            };
            buf.push(BASE32_ALPHABET[chunk] as char);
        }
        Self { value: buf }
    }

    /// Parses a 26-character uppercase base32 string into a [`TenantID`].
    pub fn parse(text: &str) -> Result<Self, TenantError> {
        if text.len() != TOKEN_LEN
            || !text
                .bytes()
                .all(|b| matches!(b, b'A'..=b'Z' | b'2'..=b'7'))
        {
            return Err(TenantError::TenantIDMalformed);
        }
        Ok(Self {
            value: text.to_owned(),
        })
    }

    /// String representation of the tenant identity.
    pub fn as_str(&self) -> &str {
        &self.value
    }
}

impl Default for TenantID {
    fn default() -> Self {
        Self::new()
    }
}

impl fmt::Display for TenantID {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.value)
    }
}

fn random_u64() -> u64 {
    let seq = SEQUENCE.fetch_add(1, Ordering::Relaxed);
    let nanos = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map_or(0, |d| d.as_nanos() as u64);
    let mut hasher = RandomState::new().build_hasher();
    hasher.write_u64(seq);
    hasher.write_u64(nanos);
    hasher.finish()
}

#[cfg(test)]
mod tests {
    use super::TenantID;
    use crate::tenant::TenantError;

    #[test]
    fn refuses_malformed_tenant_id() {
        assert_eq!(TenantID::parse("short"), Err(TenantError::TenantIDMalformed));
        assert_eq!(
            TenantID::parse("aaaaaaaaaaaaaaaaaaaaaaaaaa"),
            Err(TenantError::TenantIDMalformed)
        );
        let generated = TenantID::new();
        assert_eq!(TenantID::parse(generated.as_str()), Ok(generated));
    }
}
