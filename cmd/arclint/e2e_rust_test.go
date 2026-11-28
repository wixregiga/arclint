package main

import (
	"os"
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
