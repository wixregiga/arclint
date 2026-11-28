package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRustInitAndCheckEndToEnd proves `arclint init --languages rs` and
// `arclint check .` enforce Rust architectural boundaries across Cargo
// workspace crates, inline qualified paths, target/** exclusion, and
// #[cfg(test)] test isolation through the compiled binary.
func TestRustInitAndCheckEndToEnd(t *testing.T) {
	root := t.TempDir()
	stdout, stderr, code := runBin(t, root, os.Environ(), "init", "--languages", "rs")
	if code != 0 {
		t.Fatalf("arclint init --languages rs: exit %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	initRules := readFile(t, root, "rules.arclint.yaml")
	for _, want := range []string{"runtime: [rs]\n", `    - "target/**"`, "\n"} {
		if !strings.Contains(initRules, want) {
			t.Fatalf("rules.arclint.yaml lacks %q:\n%s", want, initRules)
		}
	}

	write(t, root, "rules.arclint.yaml", `runtime: [rs]
scan:
  unknown_imports: error
  exclude:
    - "target/**"

zones:
  domain:
    paths: "crates/domain/**"
  infra:
    paths: "crates/infra/**"
  app:
    paths: "crates/app/**"

rules:
  domain/isolated:
    on: domain
    imports:
      internal: []
      external: forbid
      stdlib: allow
  dependencies/layers:
    layers: [app, infra, domain]
  dependencies/acyclic:
    acyclic: {}
`)
	write(t, root, "Cargo.toml", `[workspace]
members = ["crates/*"]
resolver = "2"
`)
	write(t, root, "crates/domain/Cargo.toml", `[package]
name = "domain"
version = "0.1.0"

[dependencies]
serde_json = "1.0"
`)
	write(t, root, "crates/domain/src/lib.rs", `pub mod order;
#[cfg(test)]
mod unit_tests {
    use missing_test_crate::Mock;
    fn check() {
        let _ = serde_json::to_string(&1);
    }
}
`)
	// Violates domain/isolated via inline external qualified path without `use`.
	write(t, root, "crates/domain/src/order.rs", `pub fn encode() {
    let _ = serde_json::to_string(&42);
}
`)
	write(t, root, "crates/infra/Cargo.toml", `[package]
name = "infra"
version = "0.1.0"

[dependencies]
domain = { path = "../domain" }
`)
	write(t, root, "crates/infra/src/lib.rs", `use domain::order;
pub fn save() { order::encode(); }
`)
	write(t, root, "crates/app/Cargo.toml", `[package]
name = "app"
version = "0.1.0"

[dependencies]
infra = { path = "../infra" }
`)
	write(t, root, "crates/app/src/main.rs", `fn main() { infra::save(); }
`)
	// Should be skipped via scan.exclude: ["target/**"].
	write(t, root, "target/debug/build/out.rs", `use non_existent_generated_dep::Thing;
`)

	stdout, stderr, code = runBin(t, root, os.Environ(), "check", ".")
	if code != 1 {
		t.Fatalf("expected violation exit 1, got %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "crates/domain/src/order.rs:2") || !strings.Contains(stdout, "serde_json") {
		t.Errorf("expected inline serde_json violation on order.rs:2:\n%s", stdout)
	}
	if strings.Contains(stdout, "missing_test_crate") || strings.Contains(stdout, "target/debug") {
		t.Errorf("unexpected violation from #[cfg(test)] or target/**:\n%s", stdout)
	}

	// Remove the external call in domain; workspace check should now pass cleanly.
	write(t, root, "crates/domain/src/order.rs", "pub fn encode() {}\n")
	stdout, stderr, code = runBin(t, root, os.Environ(), "check", ".")
	if code != 0 {
		t.Fatalf("expected clean exit 0, got %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

// TestRustExampleIdentityAccessConforms verifies the runnable worked Rust
// example under docs/examples/rs passes every architectural and DDD contract
// rule with zero operational warnings and complete field-type resolution.
func TestRustExampleIdentityAccessConforms(t *testing.T) {
	exampleDir := filepath.Join(repoRoot(t), "docs/examples/rs")
	stdout, stderr, code := runBin(t, exampleDir, os.Environ(), "check", "--format", "json", ".")
	if code != 0 {
		t.Fatalf("arclint check docs/examples/rs: exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	var items []struct {
		Kind     string `json:"kind"`
		RuleID   string `json:"ruleId"`
		Message  string `json:"message"`
		Contract *struct {
			Status string `json:"status"`
			Checks []struct {
				RuleID  string `json:"ruleId"`
				Outcome string `json:"outcome"`
			} `json:"checks"`
		} `json:"contract"`
	}
	if err := json.Unmarshal([]byte(stdout), &items); err != nil {
		t.Fatalf("parse json output: %v\nstdout:\n%s", err, stdout)
	}

	fieldRules := map[string]bool{
		"entity/identity":                        true,
		"aggregate/root-only-references":         true,
		"domain_service/not-held-by-aggregates":  true,
	}
	checkedRules := map[string]bool{}
	contractCount := 0
	for _, it := range items {
		switch it.Kind {
		case "operational":
			t.Errorf("unexpected operational warning: %s (%s)", it.Message, it.RuleID)
		case "finding":
			t.Errorf("unexpected finding: %s (%s)", it.RuleID, it.Message)
		case "coverage":
			if it.Contract == nil {
				if fieldRules[it.RuleID] {
					t.Errorf("undetermined field-type coverage item: %s -> %s", it.RuleID, it.Message)
				}
				continue
			}
			contractCount++
			if it.Contract.Status != "structurally_checked" {
				t.Errorf("unexpected contract status %q: %+v", it.Contract.Status, it)
			}
			for _, chk := range it.Contract.Checks {
				checkedRules[chk.RuleID] = true
				if chk.Outcome != "conforms" {
					t.Errorf("contract check %s outcome = %q, want conforms", chk.RuleID, chk.Outcome)
				}
			}
		}
	}
	if contractCount != 21 {
		t.Errorf("contract coverage count = %d, want 21", contractCount)
	}
	for _, wantRule := range []string{
		"aggregate/invariants-enforced-by-root",
		"invariant/enforced-at-every-mutation",
		"invariant/verifying-tests-declared",
		"assertion/checked-by-its-operation",
		"assertion/verifying-tests-declared",
		"value_object/constructed-through-one-door",
	} {
		if !checkedRules[wantRule] {
			t.Errorf("expected rule %s in checked contract rules; got %v", wantRule, checkedRules)
		}
	}

	// Verify the compiled binary also checks all built-in role and boundary rules
	// cleanly in human output mode.
	stdout, stderr, code = runBin(t, exampleDir, os.Environ(), "check", ".")
	if code != 0 {
		t.Fatalf("arclint check .: exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "0 active finding(s)") || !strings.Contains(stdout, "32 rule(s) applied") {
		t.Fatalf("unexpected human check summary:\n%s", stdout)
	}
}
