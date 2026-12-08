package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestExtensionIncomingDependenciesEndToEnd(t *testing.T) {
	root := t.TempDir()
	write(t, root, "rules.arclint.yaml", `runtime: [ts]
zones:
  domain: domain/**
  adapter: adapter/**
rules:
  incoming:
    on: domain
    uses: incoming
`)
	write(t, root, "domain/order.ts", "export const order = 1;\n")
	write(t, root, "adapter/handler.ts", "import { order } from '../domain/order';\nimport '../elsewhere/other';\n")
	write(t, root, "elsewhere/other.ts", "export const other = 2;\n")
	program := `import { defineRule } from "arclint";
export default defineRule({ type: "incoming", check(ctx) {
  const subject = "domain/order.ts";
  const facts = ctx.facts(subject);
  if (!facts.importsAvailable || facts.imports.length !== 0) throw new Error("empty imports failed");
  if (facts.dependencies.length !== 1) throw new Error("wrong incident evidence");
  const edge = facts.dependencies[0];
  if (edge.sourcePath !== "adapter/handler.ts" || edge.line !== 1 ||
      edge.targetKind !== "file" || edge.targetPath !== subject ||
      edge.sourceZones.join() !== "adapter" || edge.targetZones.join() !== "domain" || !edge.targetObserved) {
    throw new Error("incoming evidence lost attributes");
  }
  if (ctx.facts(edge.sourcePath) !== null || ctx.imports(edge.sourcePath).length || ctx.zoneOf(edge.sourcePath).length) {
    throw new Error("evidence granted broader facts");
  }
  let denied = false;
  try { ctx.read(edge.sourcePath); } catch (_) { denied = true; }
  if (!denied) throw new Error("evidence granted content");
  ctx.report(%s);
}});`
	for _, tc := range []struct {
		name, report string
		accepted     bool
	}{
		{"evidence", `{subjectPath: subject, path: edge.sourcePath, line: edge.line, message: "forbidden importer"}`, true},
		{"wrong line", `{subjectPath: subject, path: edge.sourcePath, line: 2, message: "forged evidence"}`, false},
		{"wrong subject", `{subjectPath: edge.sourcePath, path: edge.sourcePath, line: 1, message: "forged subject"}`, false},
		{"missing subject", `{path: edge.sourcePath, line: 1, message: "missing subject"}`, false},
		{"target location", `{subjectPath: subject, path: "elsewhere/other.ts", line: 1, message: "forged path"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write(t, root, ".arclint/extensions/incoming.ts", fmt.Sprintf(program, tc.report))
			stdout, stderr, code := runBin(t, root, os.Environ(), "check", "--format", "json")
			if code != 1 {
				t.Fatalf("exit %d: %s\n%s", code, stdout, stderr)
			}
			var diagnostics []diagnosticDoc
			if err := json.Unmarshal([]byte(stdout), &diagnostics); err != nil {
				t.Fatal(err)
			}
			var violations, operational int
			for _, d := range diagnostics {
				if d.Kind == "violation" {
					violations++
					if d.Path != "adapter/handler.ts" || d.Line != 1 || d.Message != "forbidden importer" {
						t.Fatalf("lost import location: %+v", d)
					}
				}
				if d.Kind == "operational" {
					operational++
				}
			}
			if tc.accepted && (violations != 1 || operational != 0) || !tc.accepted && (violations != 0 || operational != 1) {
				t.Fatalf("evidence authorization: %s", stdout)
			}
		})
	}
}

// Exercise default facts through configuration, observation, the check's
// membership index, and the real sandbox. Targets never become subjects.
func TestExtensionDependencyObservationsEndToEnd(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".arclint/extensions/dependencies.ts", `
import { defineRule } from "arclint";
export default defineRule({
  type: "dependency-facts",
  check(ctx) {
    function assert(ok, message) { if (!ok) throw new Error(message); }
    function equal(actual, expected, message) {
      assert(JSON.stringify(actual) === JSON.stringify(expected), message + ": " + JSON.stringify(actual));
    }
    equal(ctx.files().map(f => f.path), ["src/empty.go", "src/kept.go", "src/kept.ts"], "Scope");
    const go = ctx.facts("src/kept.go");
    assert(go.importsAvailable && go.declarationsAvailable, "Go availability");
    equal(go.zones, ["source", "src"], "source Zones");
    equal(go.imports, [{path: "example.test/m/pkg", line: 2, class: "internal",
      targetDir: "pkg", targetFile: "", targetZones: ["package-a", "package-b"], targetObserved: true}], "package import");
    assert(go.decls.some(d => d.name === "Kept"), "declarations still present");
    const ts = ctx.facts("src/kept.ts");
    assert(ts.importsAvailable && ts.declarationsAvailable, "TypeScript availability");
    equal(ts.imports, [
      {path: "../dep/target", line: 1, class: "internal", targetDir: "dep",
       targetFile: "dep/target.ts", targetZones: ["dependency", "target"], targetObserved: true},
      {path: "./excluded", line: 2, class: "internal", targetDir: "src",
       targetFile: "src/excluded.ts", targetZones: ["source", "src"], targetObserved: true}
    ], "exact targets do not inherit sibling Zones");
    const empty = ctx.facts("src/empty.go");
    assert(empty.importsAvailable && empty.imports.length === 0, "observed empty imports");
    for (const target of [ts.imports[0].targetFile, ts.imports[1].targetFile, "pkg/a.go", "pkg/b.go"]) {
      assert(ctx.facts(target) === null, "target facts leaked: " + target);
      assert(ctx.imports(target).length === 0, "target imports leaked: " + target);
      assert(ctx.zoneOf(target).length === 0, "target membership lookup leaked: " + target);
      let denied = false;
      try { ctx.read(target); } catch (_) { denied = true; }
      assert(denied, "target content leaked: " + target);
    }
    equal(ctx.zones()["target"], [], "target Zone must have no selected files");
    equal(ctx.zones()["src"], ["src/empty.go", "src/kept.go", "src/kept.ts"], "excluded Zone members");
    // Returned metadata is detached from the shared membership index.
    go.zones.push("invented");
    ts.imports[0].targetZones.push("invented");
    equal(ctx.facts("src/kept.go").zones, ["source", "src"], "source membership immutable");
    equal(ctx.facts("src/kept.ts").imports[0].targetZones, ["dependency", "target"], "target membership immutable");
    ctx.report({path: "src/kept.go", message: "dependency facts and Scope preserved"});
  }
});
`)
	write(t, root, "rules.arclint.yaml", `runtime: [go, ts]
zones:
  src: src/**
  source: src/**
  dependency: dep/**
  target: dep/target.ts
  sibling: dep/sibling.ts
  package-a: pkg/a.go
  package-b: pkg/b.go
  outside: elsewhere/**
rules:
  dependencies:
    on: src
    uses: dependency-facts
    exclude:
      paths: [src/excluded.ts]
      reason: deliberately outside the extension's subjects
`)
	write(t, root, "go.mod", "module example.test/m\n\ngo 1.24\n")
	write(t, root, "src/kept.go", "package src\nimport _ \"example.test/m/pkg\"\nfunc Kept() {}\n")
	write(t, root, "src/empty.go", "package src\n")
	write(t, root, "src/kept.ts", "import { target } from '../dep/target';\nimport './excluded';\nexport const kept = target;\n")
	write(t, root, "src/excluded.ts", "export const excluded = 1;\n")
	write(t, root, "dep/target.ts", "export const target = 1;\n")
	write(t, root, "dep/sibling.ts", "export const sibling = 1;\n")
	write(t, root, "pkg/a.go", "package pkg\n")
	write(t, root, "pkg/b.go", "package pkg\n")

	stdout, stderr, code := runBin(t, root, os.Environ(), "check", "--format", "json")
	if code != 1 {
		t.Fatalf("exit %d, want probe report\n%s\n%s", code, stdout, stderr)
	}
	var diagnostics []diagnosticDoc
	if err := json.Unmarshal([]byte(stdout), &diagnostics); err != nil {
		t.Fatal(err)
	}
	var reports int
	for _, d := range diagnostics {
		if d.Kind == "operational" {
			t.Fatalf("facts probe failed: %+v", d)
		}
		if d.Kind == "violation" {
			if d.Path != "src/kept.go" || d.Message != "dependency facts and Scope preserved" {
				t.Fatalf("unexpected finding: %+v", d)
			}
			reports++
		}
	}
	if reports != 1 {
		t.Fatalf("wanted one successful probe report: %s", stdout)
	}
	// Files outside the selected Scope and its observed import targets do
	// not enter this Rule's supplied facts.
	write(t, root, "elsewhere/unselected.txt", "outside the supplied facts")
	after, afterStderr, afterCode := runBin(t, root, os.Environ(), "check", "--format", "json")
	if afterCode != code || after != stdout {
		t.Fatalf("file outside the supplied facts changed extension behavior:\nbefore: %s\nafter (%d): %s\n%s", stdout, afterCode, after, afterStderr)
	}

	// Knowing the resolved target does not authorize reporting against it,
	// whether excluded explicitly or outside the Rule's selected Zone.
	write(t, root, ".arclint/extensions/dependencies.ts", `
import { defineRule } from "arclint";
export default defineRule({
  type: "dependency-facts",
  check(ctx) {
    for (const imp of ctx.facts("src/kept.ts").imports) {
      ctx.report({path: imp.targetFile, message: "must be rejected"});
    }
  }
});
`)
	stdout, stderr, code = runBin(t, root, os.Environ(), "check", "--format", "json")
	if code != 1 {
		t.Fatalf("exit %d, want Scope breach\n%s\n%s", code, stdout, stderr)
	}
	if err := json.Unmarshal([]byte(stdout), &diagnostics); err != nil {
		t.Fatal(err)
	}
	breaches := map[string]bool{}
	for _, d := range diagnostics {
		if d.Kind == "violation" {
			t.Fatalf("out-of-Scope target became a finding: %+v", d)
		}
		if d.Kind == "operational" && d.Severity == "error" && d.RuleID == "dependencies" {
			breaches[d.Path] = true
		}
	}
	if len(breaches) != 2 || !breaches["dep/target.ts"] || !breaches["src/excluded.ts"] {
		t.Fatalf("wanted both target Scope breaches: %s", stdout)
	}
}

func TestExtensionRustFactsAndInlineTestIsolationEndToEnd(t *testing.T) {
	root := t.TempDir()
	write(t, root, "rules.arclint.yaml", `runtime: [rs]
zones:
  domain: src/domain/**
  adapter: src/adapter/**
rules:
  incoming:
    on: domain
    uses: rust-facts
`)
	write(t, root, "Cargo.toml", `[package]
name = "shop"
version = "0.1.0"
edition = "2021"
`)
	write(t, root, "src/lib.rs", "pub mod adapter;\npub mod domain;\n")
	write(t, root, "src/domain/mod.rs", "pub mod order;\n")
	write(t, root, "src/domain/order.rs", `pub struct Order {
    pub id: u64,
}

impl Order {
    pub fn total(&self) -> u64 {
        self.id
    }
}

#[cfg(test)]
mod tests {
    use std::fs;

    #[test]
    fn inline_helper() {
        let _ = fs::read_to_string("x");
    }
}
`)
	write(t, root, "src/adapter/mod.rs", "pub mod handler;\n")
	write(t, root, "src/adapter/handler.rs", `use crate::domain::order::Order;

pub fn handle(order: &Order) -> u64 {
    order.total()
}
`)
	write(t, root, ".arclint/extensions/rust-facts.ts", `import { defineRule } from "arclint";
export default defineRule({
  type: "rust-facts",
  check(ctx) {
    function assert(ok, message) { if (!ok) throw new Error(message); }
    const subject = "src/domain/order.rs";
    const facts = ctx.facts(subject);
    assert(facts !== null, "missing domain order facts");
    assert(facts.importsAvailable === true, "importsAvailable must be true");
    assert(facts.declarationsAvailable === true, "declarationsAvailable must be true");
    assert(JSON.stringify(facts.zones) === JSON.stringify(["domain"]), "wrong zones: " + JSON.stringify(facts.zones));
    assert(facts.imports.length === 0, "inline test imports leaked: " + JSON.stringify(facts.imports));
    assert(facts.decls.some(d => d.name === "Order"), "missing Order decl");
    assert(facts.decls.some(d => d.name === "total"), "missing total decl");
    assert(!facts.decls.some(d => d.name === "inline_helper"), "inline test decl leaked");
    const edge = facts.dependencies.find(d => d.sourcePath === "src/adapter/handler.rs");
    assert(edge !== undefined, "missing incoming edge from handler.rs");
    assert(edge.line === 1 && edge.targetKind === "file" && edge.targetPath === subject &&
      JSON.stringify(edge.sourceZones) === JSON.stringify(["adapter"]) &&
      JSON.stringify(edge.targetZones) === JSON.stringify(["domain"]) &&
      edge.targetObserved === true, "incoming edge attributes mismatch: " + JSON.stringify(edge));
    assert(ctx.facts("src/adapter/handler.rs") === null, "out-of-scope facts leaked");
    let denied = false;
    try { ctx.read("src/adapter/handler.rs"); } catch (_) { denied = true; }
    assert(denied, "out-of-scope read did not throw");
    ctx.report({subjectPath: subject, path: edge.sourcePath, line: edge.line, message: "rust incoming adapter"});
  }
});
`)

	stdout, stderr, code := runBin(t, root, os.Environ(), "check", "--format", "json")
	if code != 1 {
		t.Fatalf("exit %d: %s\n%s", code, stdout, stderr)
	}
	var diagnostics []diagnosticDoc
	if err := json.Unmarshal([]byte(stdout), &diagnostics); err != nil {
		t.Fatal(err)
	}
	var violations, operational int
	for _, d := range diagnostics {
		if d.Kind == "operational" {
			operational++
		}
		if d.Kind == "violation" {
			violations++
			if d.Path != "src/adapter/handler.rs" || d.Line != 1 || d.Message != "rust incoming adapter" {
				t.Fatalf("unexpected violation: %+v", d)
			}
		}
	}
	if operational != 0 || violations != 1 {
		t.Fatalf("wanted 0 operational and 1 violation, got %d operational and %d violations:\n%s", operational, violations, stdout)
	}
}

func TestExtensionDeclarativeFactsEndToEnd(t *testing.T) {
	root := t.TempDir()
	write(t, root, "rules.arclint.yaml", `runtime: [go]
zones:
  src: src/**
rules:
  src/narrow:
    on: src
    uses: narrow-probe
  src/omitted:
    on: src
    uses: default-probe
`)
	write(t, root, "go.mod", "module example.test/facts\n\ngo 1.24\n")
	write(t, root, "src/order.go", `package src
import "fmt"
func Place() { fmt.Println("ok") }
`)
	write(t, root, ".arclint/extensions/probes.ts", `import { defineRule } from "arclint";
export default [
  defineRule({
    type: "narrow-probe",
    facts: ["file_tree", "imports"],
    check(ctx) {
      const f = ctx.facts("src/order.go");
      if (!f) throw new Error("missing facts");
      ctx.report({
        path: "src/order.go",
        message: JSON.stringify({
          files: ctx.files().length,
          zones: ctx.zones().src.length,
          imp: f.importsAvailable,
          decl: f.declarationsAvailable,
          calls: f.callsAvailable,
          res: f.resolvedCallsAvailable,
          ft: f.fieldTypesAvailable,
          declsLen: f.decls.length,
          callsLen: f.calls.length,
        }),
      });
    },
  }),
  defineRule({
    type: "default-probe",
    check(ctx) {
      const f = ctx.facts("src/order.go");
      if (!f) throw new Error("missing facts");
      ctx.report({
        path: "src/order.go",
        message: JSON.stringify({
          imp: f.importsAvailable,
          decl: f.declarationsAvailable,
          calls: f.callsAvailable,
          res: f.resolvedCallsAvailable,
          ft: f.fieldTypesAvailable,
          declsLen: f.decls.length,
          callsLen: f.calls.length,
        }),
      });
    },
  }),
];
`)

	narrowRuleOut, stderr, code := runBin(t, root, os.Environ(), "rules", "src/narrow", "--no-color")
	if code != 0 || !strings.Contains(narrowRuleOut, "facts:       file_tree, imports\n") {
		t.Fatalf("rules src/narrow: exit %d\nstdout:\n%s\nstderr:\n%s", code, narrowRuleOut, stderr)
	}
	defaultRuleOut, stderr, code := runBin(t, root, os.Environ(), "rules", "src/omitted", "--no-color")
	if code != 0 || !strings.Contains(defaultRuleOut, "facts:       file_tree, imports, declarations, calls, resolved_calls, field_types\n") {
		t.Fatalf("rules src/omitted: exit %d\nstdout:\n%s\nstderr:\n%s", code, defaultRuleOut, stderr)
	}

	stdout, stderr, code := runBin(t, root, os.Environ(), "check", "--format", "json")
	if code != 1 {
		t.Fatalf("check: exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	var diagnostics []diagnosticDoc
	if err := json.Unmarshal([]byte(stdout), &diagnostics); err != nil {
		t.Fatal(err)
	}
	gotByRule := map[string]string{}
	for _, d := range diagnostics {
		if d.Kind == "violation" {
			gotByRule[d.RuleID] = d.Message
		}
	}
	wantNarrow := `{"files":1,"zones":1,"imp":true,"decl":false,"calls":false,"res":false,"ft":false,"declsLen":0,"callsLen":0}`
	if gotByRule["src/narrow"] != wantNarrow {
		t.Errorf("src/narrow reported %s, want %s", gotByRule["src/narrow"], wantNarrow)
	}
	wantDefault := `{"imp":true,"decl":true,"calls":true,"res":true,"ft":true,"declsLen":1,"callsLen":1}`
	if gotByRule["src/omitted"] != wantDefault {
		t.Errorf("src/omitted reported %s, want %s", gotByRule["src/omitted"], wantDefault)
	}

	// Rule Test harness must observe the fixture with the same declared facts.
	fixture, err := json.Marshal(map[string]any{
		"rule": "src/narrow",
		"files": map[string]string{
			"src/order.go": "package src\nimport \"fmt\"\nfunc Place() { fmt.Println(\"ok\") }\n",
		},
		"expect": []map[string]any{{
			"kind":    "violation",
			"path":    "src/order.go",
			"message": wantNarrow,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, ".arclint/tests/narrow.yaml", string(fixture))
	stdout, stderr, code = runBin(t, root, os.Environ(), "rules", "test", "--format", "json")
	if code != 0 {
		t.Fatalf("rules test: exit %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	// Invalid facts declaration fails at registration as a configuration error (exit 2).
	write(t, root, ".arclint/extensions/probes.ts", `import { defineRule } from "arclint";
export default [
  defineRule({ type: "narrow-probe", facts: ["resolved_calls"], check() {} }),
  defineRule({ type: "default-probe", check() {} }),
];
`)
	_, stderr, code = runBin(t, root, os.Environ(), "check")
	if code != 2 || !strings.Contains(stderr, `fact "resolved_calls" requires "calls"`) {
		t.Fatalf("invalid facts exit = %d, stderr = %s; want exit 2 naming prerequisite", code, stderr)
	}
}
