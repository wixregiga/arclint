//! Value object representing a tenant's registered name.

use std::fmt;

use super::tenant::TenantError;

/// Validated name a subscribing organisation registers under (1..=100 chars).
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct TenantName {
    value: String,
}

impl TenantName {
    /// Enforces `length-within-bounds`: trimmed length is 1 to 100 characters.
    // ANCHOR: value-door
    pub fn new(text: &str) -> Result<Self, TenantError> {
        let trimmed = text.trim();
        if trimmed.is_empty() {
            return Err(TenantError::TenantNameBlank);
        }
        if trimmed.chars().count() > 100 {
            return Err(TenantError::TenantNameTooLong);
        }
        Ok(Self {
            value: trimmed.to_owned(),
        })
    }
    // ANCHOR_END: value-door

    /// Borrowed name string.
    pub fn as_str(&self) -> &str {
        &self.value
    }
}

impl fmt::Display for TenantName {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.value)
    }
}

#[cfg(test)]
mod tests {
    use super::TenantName;
    use crate::tenant::TenantError;

    #[test]
    fn refuses_blank_or_overlong_tenant_name() {
        assert_eq!(TenantName::new("   "), Err(TenantError::TenantNameBlank));
        let too_long = "a".repeat(101);
        assert_eq!(
            TenantName::new(&too_long),
            Err(TenantError::TenantNameTooLong)
        );
        let valid = TenantName::new("  SaaSOvation  ").expect("valid name");
        assert_eq!(valid.as_str(), "SaaSOvation");
    }
}
