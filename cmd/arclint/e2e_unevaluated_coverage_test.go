package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

type unevalLangFixture struct {
	name             string
	runtime          string
	indepFiles       map[string]string
	indepImportFiles map[string]string
	indepOneFiles    map[string]string
	domainFiles      map[string]string
	domainWorksite   string
	reverseCoreFile  string
}

var unevalFixtures = []unevalLangFixture{
	{
		name:    "go",
		runtime: "go",
		indepFiles: map[string]string{
			"go.mod": "module example.test/sources\n\ngo 1.26\n",
			"src/adapters/outbound/sources/simplex/adapter.go":   "package simplex\n\nfunc Name() string { return \"simplex\" }\n",
			"src/adapters/outbound/sources/directory/adapter.go": "package directory\n\nfunc DirName() string { return \"directory\" }\n",
		},
		indepImportFiles: map[string]string{
			"go.mod": "module example.test/sources\n\ngo 1.26\n",
			"src/adapters/outbound/sources/simplex/adapter.go":   "package simplex\n\nfunc Name() string { return \"simplex\" }\n",
			"src/adapters/outbound/sources/directory/adapter.go": "package directory\n\nimport \"example.test/sources/src/adapters/outbound/sources/simplex\"\n\nfunc DirName() string { return simplex.Name() }\n",
		},
		indepOneFiles: map[string]string{
			"go.mod": "module example.test/sources\n\ngo 1.26\n",
			"src/adapters/outbound/sources/simplex/adapter.go": "package simplex\n\nfunc Name() string { return \"simplex\" }\n",
		},
		domainFiles: map[string]string{
			"go.mod": "module example.test/shop\n\ngo 1.26\n",
			"src/core/order.go": `package core

type OrderID string

type Order struct{ id OrderID }

func NewOrder(id OrderID) Order {
	o := Order{id: id}
	_ = o.EnsureHasId()
	return o
}

func (o Order) EnsureHasId() error { return nil }
`,
			"src/secondary/sec.go": "package secondary\n\nfunc Helper() string { return \"ok\" }\n",
		},
		domainWorksite: "src/core/order.go",
		reverseCoreFile: `package core

import "example.test/shop/src/secondary"

type OrderID string

type Order struct{ id OrderID }

func NewOrder(id OrderID) Order {
	_ = secondary.Helper()
	return Order{id: id}
}

func (o Order) EnsureHasId() error { return nil }
`,
	},
	{
		name:    "typescript",
		runtime: "ts",
		indepFiles: map[string]string{
			"package.json":  `{"name": "sources", "version": "0.1.0"}`,
			"tsconfig.json": `{"compilerOptions": {"target": "ES2022", "module": "ESNext", "moduleResolution": "bundler"}}`,
			"src/adapters/outbound/sources/simplex/adapter.ts":   `export function name(): string { return "simplex"; }` + "\n",
			"src/adapters/outbound/sources/directory/adapter.ts": `export function dirName(): string { return "directory"; }` + "\n",
		},
		indepImportFiles: map[string]string{
			"package.json":  `{"name": "sources", "version": "0.1.0"}`,
			"tsconfig.json": `{"compilerOptions": {"target": "ES2022", "module": "ESNext", "moduleResolution": "bundler"}}`,
			"src/adapters/outbound/sources/simplex/adapter.ts":   `export function name(): string { return "simplex"; }` + "\n",
			"src/adapters/outbound/sources/directory/adapter.ts": "import { name } from \"../simplex/adapter\";\nexport function dirName(): string { return name(); }\n",
		},
		indepOneFiles: map[string]string{
			"package.json":  `{"name": "sources", "version": "0.1.0"}`,
			"tsconfig.json": `{"compilerOptions": {"target": "ES2022", "module": "ESNext", "moduleResolution": "bundler"}}`,
			"src/adapters/outbound/sources/simplex/adapter.ts": `export function name(): string { return "simplex"; }` + "\n",
		},
		domainFiles: map[string]string{
			"package.json":  `{"name": "shop", "version": "0.1.0"}`,
			"tsconfig.json": `{"compilerOptions": {"target": "ES2022", "module": "ESNext", "moduleResolution": "bundler"}}`,
			"src/core/order.ts": `export type OrderID = string;

export class Order {
  constructor(private readonly id: OrderID) {
    this.ensureHasId();
  }

  ensureHasId(): void {}
}
`,
			"src/secondary/sec.ts": `export function helper(): string { return "ok"; }` + "\n",
		},
		domainWorksite: "src/core/order.ts",
		reverseCoreFile: `import { helper } from "../secondary/sec";

export type OrderID = string;

export class Order {
  constructor(private readonly id: OrderID) {
    helper();
    this.ensureHasId();
  }

  ensureHasId(): void {}
}
`,
	},
	{
		name:    "python",
		runtime: "py",
		indepFiles: map[string]string{
			"src/__init__.py":                                    "",
			"src/adapters/__init__.py":                           "",
			"src/adapters/outbound/__init__.py":                  "",
			"src/adapters/outbound/sources/__init__.py":          "",
			"src/adapters/outbound/sources/simplex/__init__.py":  "",
			"src/adapters/outbound/sources/directory/__init__.py": "",
			"src/adapters/outbound/sources/simplex/adapter.py":   "def name() -> str:\n    return \"simplex\"\n",
			"src/adapters/outbound/sources/directory/adapter.py": "def dir_name() -> str:\n    return \"directory\"\n",
		},
		indepImportFiles: map[string]string{
			"src/__init__.py":                                    "",
			"src/adapters/__init__.py":                           "",
			"src/adapters/outbound/__init__.py":                  "",
			"src/adapters/outbound/sources/__init__.py":          "",
			"src/adapters/outbound/sources/simplex/__init__.py":  "",
			"src/adapters/outbound/sources/directory/__init__.py": "",
			"src/adapters/outbound/sources/simplex/adapter.py":   "def name() -> str:\n    return \"simplex\"\n",
			"src/adapters/outbound/sources/directory/adapter.py": "from src.adapters.outbound.sources.simplex.adapter import name\n\ndef dir_name() -> str:\n    return name()\n",
		},
		indepOneFiles: map[string]string{
			"src/__init__.py":                                   "",
			"src/adapters/__init__.py":                          "",
			"src/adapters/outbound/__init__.py":                 "",
			"src/adapters/outbound/sources/__init__.py":         "",
			"src/adapters/outbound/sources/simplex/__init__.py": "",
			"src/adapters/outbound/sources/simplex/adapter.py":  "def name() -> str:\n    return \"simplex\"\n",
		},
		domainFiles: map[string]string{
			"src/__init__.py":           "",
			"src/core/__init__.py":      "",
			"src/secondary/__init__.py": "",
			"src/core/order.py": `class OrderID(str):
    pass


class Order:
    def __init__(self, id: OrderID) -> None:
        self.id: OrderID = id
        self.ensure_has_id()

    def ensure_has_id(self) -> None:
        pass
`,
			"src/secondary/sec.py": "def helper() -> str:\n    return \"ok\"\n",
		},
		domainWorksite: "src/core/order.py",
		reverseCoreFile: `from src.secondary.sec import helper


class OrderID(str):
    pass


class Order:
    def __init__(self, id: OrderID) -> None:
        self.id: OrderID = id
        helper()
        self.ensure_has_id()

    def ensure_has_id(self) -> None:
        pass
`,
	},
	{
		name:    "rust",
		runtime: "rs",
		indepFiles: map[string]string{
			"Cargo.toml": "[package]\nname = \"sources\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[lib]\npath = \"src/lib.rs\"\n",
			"src/lib.rs": "pub mod adapters;\n",
			"src/adapters/mod.rs":                                "pub mod outbound;\n",
			"src/adapters/outbound/mod.rs":                       "pub mod sources;\n",
			"src/adapters/outbound/sources/mod.rs":               "pub mod simplex;\npub mod directory;\n",
			"src/adapters/outbound/sources/simplex/mod.rs":       "pub mod adapter;\n",
			"src/adapters/outbound/sources/simplex/adapter.rs":   "pub fn name() -> &'static str { \"simplex\" }\n",
			"src/adapters/outbound/sources/directory/mod.rs":     "pub mod adapter;\n",
			"src/adapters/outbound/sources/directory/adapter.rs": "pub fn dir_name() -> &'static str { \"directory\" }\n",
		},
		indepImportFiles: map[string]string{
			"Cargo.toml": "[package]\nname = \"sources\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[lib]\npath = \"src/lib.rs\"\n",
			"src/lib.rs": "pub mod adapters;\n",
			"src/adapters/mod.rs":                                "pub mod outbound;\n",
			"src/adapters/outbound/mod.rs":                       "pub mod sources;\n",
			"src/adapters/outbound/sources/mod.rs":               "pub mod simplex;\npub mod directory;\n",
			"src/adapters/outbound/sources/simplex/mod.rs":       "pub mod adapter;\n",
			"src/adapters/outbound/sources/simplex/adapter.rs":   "pub fn name() -> &'static str { \"simplex\" }\n",
			"src/adapters/outbound/sources/directory/mod.rs":     "pub mod adapter;\n",
			"src/adapters/outbound/sources/directory/adapter.rs": "use crate::adapters::outbound::sources::simplex::adapter;\n\npub fn dir_name() -> &'static str { adapter::name() }\n",
		},
		indepOneFiles: map[string]string{
			"Cargo.toml": "[package]\nname = \"sources\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[lib]\npath = \"src/lib.rs\"\n",
			"src/lib.rs": "pub mod adapters;\n",
			"src/adapters/mod.rs":                          "pub mod outbound;\n",
			"src/adapters/outbound/mod.rs":                 "pub mod sources;\n",
			"src/adapters/outbound/sources/mod.rs":         "pub mod simplex;\n",
			"src/adapters/outbound/sources/simplex/mod.rs": "pub mod adapter;\n",
			"src/adapters/outbound/sources/simplex/adapter.rs": "pub fn name() -> &'static str { \"simplex\" }\n",
		},
		domainFiles: map[string]string{
			"Cargo.toml": "[package]\nname = \"shop\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[lib]\npath = \"src/lib.rs\"\n",
			"src/lib.rs": "pub mod core;\npub mod secondary;\n",
			"src/core/mod.rs": `pub mod order;
`,
			"src/core/order.rs": `pub type OrderID = String;

pub struct Order {
    id: OrderID,
}

impl Order {
    pub fn new(id: OrderID) -> Self {
        let o = Self { id };
        o.ensure_has_id();
        o
    }

    pub fn ensure_has_id(&self) {}
}
`,
			"src/secondary/mod.rs": "pub mod sec;\n",
			"src/secondary/sec.rs": "pub fn helper() -> &'static str { \"ok\" }\n",
		},
		domainWorksite: "src/core/order.rs",
		reverseCoreFile: `use crate::secondary::sec;

pub type OrderID = String;

pub struct Order {
    id: OrderID,
}

impl Order {
    pub fn new(id: OrderID) -> Self {
        let _ = sec::helper();
        let o = Self { id };
        o.ensure_has_id();
        o
    }

    pub fn ensure_has_id(&self) {}
}
`,
	},
}

func TestIndependentUnevaluatedReportsCoverageAcrossLanguages(t *testing.T) {
	const baseRules = `runtime: [%s]
rules:
  sources/independent:
    rationale: "Source adapters never import each other."
    independent: ["src/adapters/outbound/sources/*"]
`
	const zonedRules = `runtime: [%s]
zones:
  outbound: src/adapters/outbound/**
rules:
  sources/independent:
    rationale: "Source adapters never import each other."
    independent: ["src/adapters/outbound/sources/*"]
`
	for _, fx := range unevalFixtures {
		t.Run(fx.name, func(t *testing.T) {
			// Happy path: 2 sibling folders without owning Zone -> clean passes with no coverage gap.
			cleanRoot := t.TempDir()
			write(t, cleanRoot, "rules.arclint.yaml", sprintfRuntime(baseRules, fx.runtime))
			for p, c := range fx.indepFiles {
				write(t, cleanRoot, p, c)
			}
			stdout, stderr, code := runBin(t, cleanRoot, os.Environ(), "check", ".")
			if code != 0 || stderr != "" {
				t.Fatalf("clean check failed (exit=%d): %s\n%s", code, stdout, stderr)
			}
			if strings.Contains(stdout, "sources/independent: not evaluated") {
				t.Fatalf("clean 2-folder check emitted unevaluated coverage:\n%s", stdout)
			}

			// Violation path: 2 sibling folders without owning Zone -> cross-folder import fails exit 1.
			badRoot := t.TempDir()
			write(t, badRoot, "rules.arclint.yaml", sprintfRuntime(baseRules, fx.runtime))
			for p, c := range fx.indepImportFiles {
				write(t, badRoot, p, c)
			}
			stdout, stderr, code = runBin(t, badRoot, os.Environ(), "check", ".")
			if code != 1 || !strings.Contains(stdout, "sources/independent") || !strings.Contains(stdout, "is independent of sibling Folder") {
				t.Fatalf("cross-import check (exit=%d):\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}

			// Zone-skip path (issue #203 Case 1): outbound Zone owns sources/* -> not evaluated with Zone diagnostic in human + JSON.
			zonedRoot := t.TempDir()
			write(t, zonedRoot, "rules.arclint.yaml", sprintfRuntime(zonedRules, fx.runtime))
			for p, c := range fx.indepImportFiles {
				write(t, zonedRoot, p, c)
			}
			wantZonedMsg := `rule sources/independent: not evaluated: matched 0 sibling folder(s) (at least 2 required); 2 candidate folder(s) skipped because declared Zone(s) ["outbound"] own them`
			stdout, stderr, code = runBin(t, zonedRoot, os.Environ(), "check", ".")
			if code != 0 || stderr != "" {
				t.Fatalf("zoned check failed (exit=%d): %s\n%s", code, stdout, stderr)
			}
			if !strings.Contains(stdout, "coverage: "+wantZonedMsg+"\n") {
				t.Fatalf("zoned human output lacks %q:\n%s", wantZonedMsg, stdout)
			}

			jsonOut, stderr, code := runBin(t, zonedRoot, os.Environ(), "check", ".", "--format", "json")
			if code != 0 || stderr != "" {
				t.Fatalf("zoned json check failed (exit=%d): %s\n%s", code, jsonOut, stderr)
			}
			var docs []diagnosticDoc
			if err := json.Unmarshal([]byte(jsonOut), &docs); err != nil {
				t.Fatalf("json: %v\n%s", err, jsonOut)
			}
			sawCoverage := false
			for _, d := range docs {
				if d.Kind == "coverage" && d.RuleID == "sources/independent" && d.Message == wantZonedMsg {
					sawCoverage = true
				}
			}
			if !sawCoverage {
				t.Fatalf("zoned JSON lacks coverage %q: %+v", wantZonedMsg, docs)
			}

			// Single sibling folder path: 1 folder matched -> not evaluated diagnostic.
			oneRoot := t.TempDir()
			write(t, oneRoot, "rules.arclint.yaml", sprintfRuntime(baseRules, fx.runtime))
			for p, c := range fx.indepOneFiles {
				write(t, oneRoot, p, c)
			}
			wantOneMsg := "rule sources/independent: not evaluated: matched 1 sibling folder(s); at least 2 are required"
			stdout, stderr, code = runBin(t, oneRoot, os.Environ(), "check", ".")
			if code != 0 || stderr != "" {
				t.Fatalf("one-folder check failed (exit=%d): %s\n%s", code, stdout, stderr)
			}
			if !strings.Contains(stdout, "coverage: "+wantOneMsg+"\n") {
				t.Fatalf("one-folder output lacks %q:\n%s", wantOneMsg, stdout)
			}
		})
	}
}

func TestCodeLessContextRelationsReportedAcrossCheckContextAndShow(t *testing.T) {
	const rulesTemplate = `runtime: [%s]
zones:
  core: "src/core/**"
  secondary: "src/secondary/**"
`
	const domainDoc = `version: 1
project: shop
contexts:
  external_upstream:
    definition: "External upstream product whose model sits outside this repository."
  external_peer:
    definition: "External peer product with no code in this repository."
  core:
    definition: "Core domain translating upstream concepts at an isolating boundary."
    aggregates:
      Order:
        definition: "One customer order."
        identity: OrderID
        invariants:
          has-id: "An Order always carries its OrderID."
    value_objects:
      OrderID:
        definition: "Order identifier."
  secondary:
    definition: "Supporting context holding code in this repository without named contracts."
relations:
  - from: external_upstream
    to: core
    kind: anticorruption_layer
    description: "Core translates upstream models at an isolating boundary."
  - from: external_upstream
    to: external_peer
    kind: conformist
    description: "External peer conforms to external upstream."
  - from: core
    to: secondary
    kind: conformist
    description: "Secondary conforms to core."
`
	wantExtCore := "relation external_upstream -> core (anticorruption_layer) is not evaluated: context external_upstream holds no code in this repository"
	wantExtPeer := "relation external_upstream -> external_peer (conformist) is not evaluated: contexts external_upstream and external_peer hold no code in this repository"

	for _, fx := range unevalFixtures {
		t.Run(fx.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "rules.arclint.yaml", sprintfRuntime(rulesTemplate, fx.runtime))
			write(t, root, "domain.arclint.yaml", domainDoc)
			for p, c := range fx.domainFiles {
				write(t, root, p, c)
			}

			// 1. arclint check . (human)
			stdout, stderr, code := runBin(t, root, os.Environ(), "check", ".")
			if code != 0 || stderr != "" {
				t.Fatalf("check failed (exit=%d): %s\n%s", code, stdout, stderr)
			}
			for _, want := range []string{
				"coverage: " + wantExtCore + "\n",
				"coverage: " + wantExtPeer + "\n",
				"contracts: external_upstream: holds no code in this repository\n",
				"contracts: external_peer: holds no code in this repository\n",
				"contracts: secondary: 0 invariant(s), 0 assertion(s); 0 structurally checked\n  no named contracts to check; coverage is not established\n",
				"0 active finding(s)",
			} {
				if !strings.Contains(stdout, want) {
					t.Errorf("check human output lacks %q:\n%s", want, stdout)
				}
			}
			for _, forbid := range []string{
				"relation core -> secondary",
				"contracts: external_upstream: 0 invariant(s)",
				"contracts: external_peer: 0 invariant(s)",
			} {
				if strings.Contains(stdout, forbid) {
					t.Errorf("check human output unexpectedly contained %q:\n%s", forbid, stdout)
				}
			}

			// 2. arclint check . --format json
			jsonOut, stderr, code := runBin(t, root, os.Environ(), "check", ".", "--format", "json")
			if code != 0 || stderr != "" {
				t.Fatalf("check json failed (exit=%d): %s\n%s", code, jsonOut, stderr)
			}
			var checkDocs []diagnosticDoc
			if err := json.Unmarshal([]byte(jsonOut), &checkDocs); err != nil {
				t.Fatalf("check json: %v\n%s", err, jsonOut)
			}
			seen := map[string]bool{}
			for _, d := range checkDocs {
				if d.Kind == "violation" && d.Status == "active" {
					t.Fatalf("unexpected active violation: %+v", d)
				}
				if d.Kind == "coverage" {
					seen[d.Message] = true
				}
			}
			for _, want := range []string{
				wantExtCore,
				wantExtPeer,
				"context external_upstream: holds no code in this repository",
				"context external_peer: holds no code in this repository",
				"context secondary: no named invariants or assertions; coverage is not established",
			} {
				if !seen[want] {
					t.Errorf("check json lacks coverage %q in %+v", want, checkDocs)
				}
			}
			if seen["context external_upstream: no named invariants or assertions; coverage is not established"] ||
				seen["context external_peer: no named invariants or assertions; coverage is not established"] {
				t.Errorf("check json emitted misleading invariants message for code-less context: %+v", checkDocs)
			}

			// 3. arclint context (repo scope + worksite scope, human + json)
			for _, args := range [][]string{
				{"context"},
				{"context", fx.domainWorksite},
			} {
				ctxOut, stderr, code := runBin(t, root, os.Environ(), args...)
				if code != 0 || stderr != "" {
					t.Fatalf("%v failed (exit=%d): %s\n%s", args, code, ctxOut, stderr)
				}
				if !strings.Contains(ctxOut, "    coverage: "+wantExtCore+"\n") {
					t.Errorf("%v human output lacks coverage %q:\n%s", args, wantExtCore, ctxOut)
				}
				jsonArgs := append(append([]string(nil), args...), "--format", "json")
				ctxJSON, stderr, code := runBin(t, root, os.Environ(), jsonArgs...)
				if code != 0 || stderr != "" {
					t.Fatalf("%v failed (exit=%d): %s\n%s", jsonArgs, code, ctxJSON, stderr)
				}
				var parsed struct {
					Domain struct {
						Relations []struct {
							From     string `json:"from"`
							To       string `json:"to"`
							Kind     string `json:"kind"`
							Coverage string `json:"coverage"`
						} `json:"relations"`
					} `json:"domain"`
				}
				if err := json.Unmarshal([]byte(ctxJSON), &parsed); err != nil {
					t.Fatalf("%v json: %v\n%s", jsonArgs, err, ctxJSON)
				}
				foundExtCore := false
				for _, rel := range parsed.Domain.Relations {
					if rel.From == "external_upstream" && rel.To == "core" {
						foundExtCore = true
						if rel.Coverage != wantExtCore {
							t.Errorf("%v json coverage = %q, want %q", jsonArgs, rel.Coverage, wantExtCore)
						}
					}
					if rel.From == "core" && rel.To == "secondary" && rel.Coverage != "" {
						t.Errorf("%v json code-holding relation had coverage %q", jsonArgs, rel.Coverage)
					}
				}
				if !foundExtCore {
					t.Errorf("%v json missing external_upstream -> core: %+v", jsonArgs, parsed.Domain.Relations)
				}
			}

			// 4. arclint domain show (code-less context + code-holding context, human + json)
			for _, ctxName := range []string{"external_upstream", "core"} {
				showOut, stderr, code := runBin(t, root, os.Environ(), "domain", "show", ctxName)
				if code != 0 || stderr != "" {
					t.Fatalf("domain show %s failed (exit=%d): %s\n%s", ctxName, code, showOut, stderr)
				}
				if !strings.Contains(showOut, "    coverage: "+wantExtCore+"\n") {
					t.Errorf("domain show %s lacks coverage %q:\n%s", ctxName, wantExtCore, showOut)
				}
				showJSON, stderr, code := runBin(t, root, os.Environ(), "domain", "show", ctxName, "--format", "json")
				if code != 0 || stderr != "" {
					t.Fatalf("domain show %s json failed (exit=%d): %s\n%s", ctxName, code, showJSON, stderr)
				}
				var parsed struct {
					Relations []struct {
						From     string `json:"from"`
						To       string `json:"to"`
						Coverage string `json:"coverage"`
					} `json:"relations"`
				}
				if err := json.Unmarshal([]byte(showJSON), &parsed); err != nil {
					t.Fatalf("domain show %s json: %v\n%s", ctxName, err, showJSON)
				}
				for _, rel := range parsed.Relations {
					if rel.From == "external_upstream" && rel.To == "core" && rel.Coverage != wantExtCore {
						t.Errorf("domain show %s json coverage = %q, want %q", ctxName, rel.Coverage, wantExtCore)
					}
					if rel.From == "core" && rel.To == "secondary" && rel.Coverage != "" {
						t.Errorf("domain show %s json code-holding relation carried coverage %q", ctxName, rel.Coverage)
					}
				}
			}

			// 5. Existing relation enforcement between code-holding contexts still triggers on reverse import.
			write(t, root, fx.domainWorksite, fx.reverseCoreFile)
			stdout, stderr, code = runBin(t, root, os.Environ(), "check", ".")
			if code != 1 || !strings.Contains(stdout, "context_relation/imports-follow-influence") ||
				!strings.Contains(stdout, "context core imports context secondary") {
				t.Fatalf("reverse import between code-holding contexts (exit=%d):\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
			}
		})
	}
}

func sprintfRuntime(template, runtime string) string {
	return strings.Replace(template, "%s", runtime, 1)
}
