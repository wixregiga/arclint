package sobekextension_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
	sobekextension "github.com/wixregiga/arclint/internal/infrastructure/extension/sobek"
)

// writeExtensions materializes files under <root>/.arclint/extensions.
func writeExtensions(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".arclint", "extensions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// fakeHost lends an in-memory tree; the Host struct is the real seam the
// engine injects, so this exercises the true extension-side contract.
func fakeHost(files map[string]string) sobekextension.Host {
	var infos []sobekextension.FileInfo
	var paths []string
	for p := range files {
		paths = append(paths, p)
	}
	// Deterministic order.
	for i := 0; i < len(paths); i++ {
		for j := i + 1; j < len(paths); j++ {
			if paths[j] < paths[i] {
				paths[i], paths[j] = paths[j], paths[i]
			}
		}
	}
	for _, p := range paths {
		base := p[strings.LastIndex(p, "/")+1:]
		e := ""
		if idx := strings.LastIndex(base, "."); idx >= 0 {
			e = base[idx:]
		}
		infos = append(infos, sobekextension.FileInfo{
			Path: p, Name: base, Stem: strings.TrimSuffix(base, e), Ext: e,
			Dir: strings.TrimSuffix(strings.TrimSuffix(p, base), "/"), Size: len(files[p]),
		})
	}
	return sobekextension.Host{
		Files: func(glob string) ([]sobekextension.FileInfo, error) { return infos, nil },
		Read: func(path string) (string, error) {
			content, ok := files[path]
			if !ok {
				return "", os.ErrNotExist
			}
			return content, nil
		},
		Imports: func(path string) []sobekextension.ImportInfo { return nil },
		Zones:   func() map[string][]string { return map[string][]string{} },
	}
}

const namingRule = `
import { defineRule, s } from "arclint";

export default defineRule({
  type: "stem-suffix",
  params: s.object({ suffix: s.string().default("Handler") }),
  check(ctx, params) {
    for (const f of ctx.files()) {
      if (!f.stem.endsWith(params.suffix as string)) {
        ctx.report({ path: f.path, message: "bad name: " + f.name, fixHint: "rename it" });
      }
    }
  },
});
`

func TestLoadAndCheckWithDefaults(t *testing.T) {
	root := writeExtensions(t, map[string]string{"naming.ts": namingRule})
	reg, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err != nil {
		t.Fatal(err)
	}
	rt := reg.Get("stem-suffix")
	if rt == nil {
		t.Fatal("rule type not registered")
	}
	// Empty params: the schema default must be applied host-side.
	params, err := rt.ValidateParams(nil)
	if err != nil {
		t.Fatal(err)
	}
	if params["suffix"] != "Handler" {
		t.Errorf("default not applied: %v", params)
	}
	host := fakeHost(map[string]string{
		"a/UserHandler.go": "package a",
		"a/broken.go":      "package a",
	})
	got, _, err := rt.Check(host, params, testLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != "a/broken.go" || got[0].FixHint == "" {
		t.Fatalf("violations: %+v", got)
	}
}

func TestParamsValidationRejectsBadTypes(t *testing.T) {
	root := writeExtensions(t, map[string]string{"naming.ts": namingRule})
	reg, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err != nil {
		t.Fatal(err)
	}
	rt := reg.Get("stem-suffix")
	if _, err := rt.ValidateParams(map[string]any{"suffix": 123}); err == nil {
		t.Error("numeric suffix accepted against string schema")
	}
	if _, err := rt.ValidateParams(map[string]any{"unknown": true}); err == nil {
		t.Error("unknown param accepted against additionalProperties:false")
	}
}

func TestBareImportRejected(t *testing.T) {
	// The binding must be USED, or TypeScript import elision drops the
	// import before resolution ever happens.
	root := writeExtensions(t, map[string]string{"bad.ts": `
import lodash from "lodash";
export default { helper: lodash };
`})
	_, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err == nil || !strings.Contains(err.Error(), "bare import") {
		t.Fatalf("expected bare-import rejection, got: %v", err)
	}
}

func TestRelativeImportsBundled(t *testing.T) {
	// Discovery is top-level only; shared helpers live in subdirectories
	// and are bundled via relative imports.
	root := writeExtensions(t, map[string]string{"rule.ts": `
import { defineRule } from "arclint";
import { LIMIT } from "./lib/helper";

export default defineRule({
  type: "uses-helper",
  check(ctx) {
    const files = ctx.files();
    if (files.length > LIMIT) {
      ctx.report({ path: files[0].path, message: "over limit " + LIMIT });
    }
  },
});
`})
	lib := filepath.Join(root, ".arclint", "extensions", "lib")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lib, "helper.ts"), []byte("export const LIMIT: number = 1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reg, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err != nil {
		t.Fatal(err)
	}
	rt := reg.Get("uses-helper")
	if rt == nil {
		t.Fatal("rule not registered")
	}
	params, _ := rt.ValidateParams(nil)
	got, _, err := rt.Check(fakeHost(map[string]string{"a.go": "package a", "b.go": "package b"}), params, testLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !strings.Contains(got[0].Message, "over limit 1") {
		t.Fatalf("violations: %+v", got)
	}
}

func TestTwoPhaseGuard(t *testing.T) {
	root := writeExtensions(t, map[string]string{"eager.ts": `
declare const __arclint: { report(v: unknown): void };
__arclint.report({ path: "x", message: "too early" });
export default {};
`})
	_, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err == nil || !strings.Contains(err.Error(), "registration phase") {
		t.Fatalf("expected registration-phase guard error, got: %v", err)
	}
}

func TestDeterministicClockAndRandom(t *testing.T) {
	src := `
import { defineRule } from "arclint";

export default defineRule({
  type: "det",
  check(ctx) {
    ctx.report({ path: "p", message: Date.now() + ":" + Math.random() + ":" + Math.random() });
  },
});
`
	messages := make([]string, 2)
	for i := 0; i < 2; i++ {
		root := writeExtensions(t, map[string]string{"det.ts": src})
		reg, err := sobekextension.LoadDir(root, sobekextension.Options{})
		if err != nil {
			t.Fatal(err)
		}
		rt := reg.Get("det")
		params, err := rt.ValidateParams(nil)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := rt.Check(fakeHost(nil), params, testLimit)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 {
			t.Fatalf("violations: %+v", got)
		}
		messages[i] = got[0].Message
	}
	if messages[0] != messages[1] {
		t.Errorf("Date.now/Math.random not deterministic across runs: %q vs %q", messages[0], messages[1])
	}
	if strings.Contains(messages[0], "undefined") {
		t.Errorf("override broke the API: %s", messages[0])
	}
}

func TestInterruptTimeout(t *testing.T) {
	root := writeExtensions(t, map[string]string{"spin.ts": `
import { defineRule } from "arclint";

export default defineRule({
  type: "spin",
  check() {
    for (;;) {}
  },
});
`})
	reg, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err != nil {
		t.Fatal(err)
	}
	rt := reg.Get("spin")
	params, _ := rt.ValidateParams(nil)
	start := time.Now()
	_, _, err = rt.Check(fakeHost(nil), params, 200*time.Millisecond)
	elapsed := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("expected timeout error, got: %v", err)
	}
	if elapsed > 3*time.Second {
		t.Errorf("interrupt took %s; the engine hung past the timeout", elapsed)
	}
}

func TestDuplicateTypeRejected(t *testing.T) {
	rule := `
import { defineRule } from "arclint";
export default defineRule({ type: "dup", check() {} });
`
	root := writeExtensions(t, map[string]string{"a.ts": rule, "b.ts": rule})
	_, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("expected duplicate-type error, got: %v", err)
	}
}

func TestRealpathDedupAndDtsIgnored(t *testing.T) {
	root := writeExtensions(t, map[string]string{
		"a.ts":         namingRule,
		"arclint.d.ts": "declare module \"arclint\" {}",
	})
	dir := filepath.Join(root, ".arclint", "extensions")
	if err := os.Symlink(filepath.Join(dir, "a.ts"), filepath.Join(dir, "b.ts")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	// b.ts resolves to a.ts's real path: without dedup this would be a
	// duplicate-type registration error.
	reg, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if reg.Get("stem-suffix") == nil || len(reg.Types()) != 1 {
		t.Fatalf("registered types: %d", len(reg.Types()))
	}
}

func TestMissingDirIsEmptyRegistry(t *testing.T) {
	reg, err := sobekextension.LoadDir(t.TempDir(), sobekextension.Options{})
	if err != nil || !reg.Empty() {
		t.Fatalf("empty registry expected, got %v / %v", reg, err)
	}
}

func TestSDKInit(t *testing.T) {
	root := t.TempDir()
	files, err := sobekextension.SDKInit(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("files: %v", files)
	}
	dts, err := os.ReadFile(filepath.Join(root, ".arclint", "extensions", "arclint.d.ts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{`declare module "arclint"`, "defineRule", "FileInfo", "ViolationInput", "export const s"} {
		if !strings.Contains(string(dts), marker) {
			t.Errorf("arclint.d.ts lacks %q", marker)
		}
	}
	if _, err := os.Stat(filepath.Join(root, ".arclint", "extensions", "tsconfig.json")); err != nil {
		t.Error(err)
	}
}

const forbidContentRule = `
import { defineRule, s } from "arclint";

export default defineRule({
  type: "forbid-content",
  description: "report lines matching a configured pattern",
  capability: "exact",
  params: s.object({
    pattern: s.string().describe("RegExp source matched against each line"),
  }),
  check(ctx, params) {
    const re = new RegExp(String(params.pattern));
    for (const file of ctx.files()) {
      const lines = ctx.read(file.path).split("\n");
      lines.forEach((line, index) => {
        if (re.test(line)) {
          ctx.report({
            path: file.path,
            line: index + 1,
            message: "forbidden content matching /" + params.pattern + "/",
            fixHint: "remove the content",
          });
        }
      });
    }
  },
});
`

// ctx.read must use Observations content, not the repository root the
// evaluator loads extensions from: Rule Tests supply fixture bytes that
// differ from (or are absent on) disk.
func TestEvaluatorReadUsesObservationContent(t *testing.T) {
	root := writeExtensions(t, map[string]string{"forbid.ts": forbidContentRule})
	// Production file is clean; a root-based read would find no match.
	if err := os.MkdirAll(filepath.Join(root, "m"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "m", "a.go"), []byte("package m\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	eval, err := sobekextension.NewEvaluator(root)
	if err != nil {
		t.Fatalf("NewEvaluator: %v", err)
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{
		{Path: "m/a.go", Size: 1},
	}, nil)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	// Fixture-shaped content that the production file does not have.
	obs = obs.WithContent(conformance.NewMapContent(map[string]string{
		"m/a.go": "package m\nfunc f() { panic(\"x\") }\n",
	}))

	findings, err := evaluate(eval, "forbid-content", map[string]any{
		"pattern": `\bpanic\(`,
	}, extensionFacts(t, []string{"m/a.go"}, obs), vocab.UbiquitousLanguage{})
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want one from fixture content", findings)
	}
	if findings[0].Path != "m/a.go" || findings[0].Line != 2 {
		t.Errorf("finding = %+v, want m/a.go:2", findings[0])
	}

	// Missing production path still reads fixture content.
	missingRoot := writeExtensions(t, map[string]string{"forbid.ts": forbidContentRule})
	evalMissing, err := sobekextension.NewEvaluator(missingRoot)
	if err != nil {
		t.Fatalf("NewEvaluator missing: %v", err)
	}
	findings, err = evaluate(evalMissing, "forbid-content", map[string]any{
		"pattern": `\bpanic\(`,
	}, extensionFacts(t, []string{"m/a.go"}, obs), vocab.UbiquitousLanguage{})
	if err != nil {
		t.Fatalf("Evaluate missing production file: %v", err)
	}
	if len(findings) != 1 {
		t.Fatalf("missing production file: findings = %+v, want fixture-driven match", findings)
	}
}

const domainProbeRule = `
import { defineRule } from "arclint";

export default defineRule({
  type: "domain-probe",
  check(ctx) {
    const domain = ctx.domain();
    for (const bound of domain.contexts) {
      for (const a of bound.aggregates) {
        ctx.report({ path: "domain", message: a.name + " identified by " + a.identity });
        for (const e of a.entities) {
          ctx.report({ path: "domain", message: e.name + " in " + a.name });
        }
      }
    }
  },
});
`

// ctx.domain() exposes the recorded model read-only: a consuming rule
// can report from aggregate and entity names, and an empty model
// produces no findings and no error (declaration alone never creates
// diagnostics).
func TestEvaluatorDomainExposesRecordedModel(t *testing.T) {
	root := writeExtensions(t, map[string]string{"domain.ts": domainProbeRule})
	eval, err := sobekextension.NewEvaluator(root)
	if err != nil {
		t.Fatalf("NewEvaluator: %v", err)
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{
		{Path: "m/a.go", Size: 1},
	}, nil)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}

	lang, err := vocab.NewUbiquitousLanguage("shop", "", []vocab.BoundedContext{{
		Name:       "ordering",
		Definition: "Taking orders.",
		Aggregates: []vocab.Aggregate{{
			Name:       "Order",
			Definition: "A deal.",
			Identity:   "OrderID",
			Entities:   []vocab.Entity{{Name: "OrderLine", Definition: "One item of an Order."}},
		}},
	}}, nil)
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage: %v", err)
	}
	findings, err := evaluate(eval, "domain-probe", nil, extensionFacts(t, []string{"m/a.go"}, obs), lang)
	if err != nil {
		t.Fatalf("Evaluate with model: %v", err)
	}
	if len(findings) != 2 {
		t.Fatalf("findings = %+v, want one per aggregate and entity", findings)
	}
	got := map[string]bool{}
	for _, f := range findings {
		got[f.Message] = true
	}
	if !got["Order identified by OrderID"] || !got["OrderLine in Order"] {
		t.Errorf("domain findings = %v, want the aggregate and its entity", got)
	}

	empty, err := evaluate(eval, "domain-probe", nil, extensionFacts(t, []string{"m/a.go"}, obs), vocab.UbiquitousLanguage{})
	if err != nil {
		t.Fatalf("Evaluate empty model: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty model findings = %+v, want none", empty)
	}
}

const domainLineProbeRule = `
import { defineRule } from "arclint";

export default defineRule({
  type: "domain-line-probe",
  check(ctx) {
    const domain = ctx.domain();
    for (const bound of domain.contexts) {
      ctx.report({ path: "m/a.go", line: bound.line, message: "context " + bound.name });
      for (const a of bound.aggregates) {
        ctx.report({ path: "m/a.go", line: a.line, message: "aggregate " + a.name });
        for (const e of a.entities) {
          ctx.report({ path: "m/a.go", line: e.line, message: "entity " + e.name });
        }
        for (const i of a.invariants) {
          ctx.report({ path: "m/a.go", line: i.line, message: "invariant " + i.key + " of " + a.name });
        }
        for (const s of a.assertions) {
          ctx.report({ path: "m/a.go", line: s.line, message: "assertion " + s.key + " on " + s.on });
        }
      }
      for (const v of bound.valueObjects) {
        ctx.report({ path: "m/a.go", line: v.line, message: "value object " + v.name });
        for (const i of v.invariants) {
          ctx.report({ path: "m/a.go", line: i.line, message: "invariant " + i.key + " of " + v.name });
        }
      }
      for (const e of bound.events) {
        ctx.report({ path: "m/a.go", line: e.line, message: "event " + e.name + " raised by " + e.raisedBy });
      }
      for (const q of bound.questions) {
        ctx.report({ path: "m/a.go", line: q.line, message: "question " + q.key });
      }
    }
    for (const r of domain.relations) {
      ctx.report({ path: "m/a.go", line: r.line, message: "relation " + r.from + " -> " + r.to });
    }
  },
});
`

// Every recorded entry carries its line across the JS boundary, so an
// extension can anchor a finding at the context, term, invariant, or
// relation it is about.
func TestEvaluatorDomainCarriesRecordedLines(t *testing.T) {
	root := writeExtensions(t, map[string]string{"lines.ts": domainLineProbeRule})
	eval, err := sobekextension.NewEvaluator(root)
	if err != nil {
		t.Fatalf("NewEvaluator: %v", err)
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{
		{Path: "m/a.go", Size: 1},
	}, nil)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	lang, err := vocab.NewUbiquitousLanguage("boxoffice", "", []vocab.BoundedContext{
		{
			Name:       "catalog",
			Definition: "What is on sale.",
			Line:       3,
			Aggregates: []vocab.Aggregate{{
				Name:       "Event",
				Definition: "A show.",
				Identity:   "EventID",
				Line:       5,
				Entities:   []vocab.Entity{{Name: "Venue", Definition: "A hall.", Line: 8}},
				Invariants: []vocab.Invariant{{Key: "sells-published", Statement: "An Event sells only once published.", Line: 10}},
				Assertions: []vocab.Assertion{{Key: "tiers-priced", On: "Publish", Statement: "Tiers are priced.", Line: 12}},
			}},
			ValueObjects: []vocab.ValueObject{{
				Name:       "Price",
				Definition: "Whole cents.",
				Line:       14,
				Invariants: []vocab.Invariant{{Key: "never-negative", Statement: "A Price is never negative.", Line: 16}},
			}},
			Events:    []vocab.DomainEvent{{Name: "EventPublished", Definition: "The draft went on sale.", RaisedBy: "Event", Line: 18}},
			Questions: []vocab.Question{{Key: "resale", Text: "Can a ticket be resold?", Line: 20}},
		},
		{Name: "ordering", Definition: "The deals struck.", Line: 24},
	}, []vocab.ContextRelation{
		{From: "catalog", To: "ordering", Kind: vocab.RelationCustomerSupplier, Line: 31},
	})
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage: %v", err)
	}
	findings, err := evaluate(eval, "domain-line-probe", nil, extensionFacts(t, []string{"m/a.go"}, obs), lang)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	want := map[string]int{
		"context catalog":                      3,
		"aggregate Event":                      5,
		"entity Venue":                         8,
		"invariant sells-published of Event":   10,
		"assertion tiers-priced on Publish":    12,
		"value object Price":                   14,
		"invariant never-negative of Price":    16,
		"event EventPublished raised by Event": 18,
		"question resale":                      20,
		"context ordering":                     24,
		"relation catalog -> ordering":         31,
	}
	if len(findings) != len(want) {
		t.Fatalf("findings = %+v, want one per recorded entry", findings)
	}
	for _, f := range findings {
		line, known := want[f.Message]
		if !known {
			t.Errorf("unexpected finding %+v", f)
			continue
		}
		if f.Line != line {
			t.Errorf("%s: line = %d, want %d", f.Message, f.Line, line)
		}
	}
}

const caseProbeRule = `
import { defineRule } from "arclint";

export default defineRule({
  type: "case-probe",
  check(ctx) {
    const terms = ["Rule", "Order Line", "OrderLine", "order-line", "HTTP Server", "HTTPServer", "invoice_v2"];
    const cases = ["flatcase", "snake_case", "kebab-case", "camelCase", "PascalCase"] as const;
    for (const term of terms) {
      for (const c of cases) {
        ctx.report({ path: "probe.txt", message: term + "|" + c + "|" + ctx.caseTerm(term, c) });
      }
    }
  },
});
`

// TestCaseTermParity proves ctx.caseTerm IS the casing implementation
// the yaml expansion uses: every sample rendered through the JS runtime
// must match rule.CaseTerm exactly. The platform invariant under test:
// whatever the ruleset grammar can express, the extension SDK can see.
func TestCaseTermParity(t *testing.T) {
	root := writeExtensions(t, map[string]string{"case_probe.ts": caseProbeRule})
	reg, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err != nil {
		t.Fatal(err)
	}
	rt := reg.Get("case-probe")
	if rt == nil {
		t.Fatal("rule type not registered")
	}
	host := fakeHost(map[string]string{"probe.txt": ""})
	host.CaseTerm = rule.CaseTerm
	got, _, err := rt.Check(host, map[string]any{}, testLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 7*5 {
		t.Fatalf("reported %d renderings, want %d", len(got), 7*5)
	}
	for _, v := range got {
		parts := strings.SplitN(v.Message, "|", 3)
		if len(parts) != 3 {
			t.Fatalf("malformed probe message %q", v.Message)
		}
		want, err := rule.CaseTerm(parts[0], parts[1])
		if err != nil {
			t.Fatalf("rule.CaseTerm(%q, %q): %v", parts[0], parts[1], err)
		}
		if parts[2] != want {
			t.Errorf("ctx.caseTerm(%q, %q) = %q, host wants %q", parts[0], parts[1], parts[2], want)
		}
	}
}

const caseErrorRule = `
import { defineRule } from "arclint";

export default defineRule({
  type: "case-error-probe",
  check(ctx) {
    ctx.caseTerm("Order", "SCREAMING" as never);
  },
});
`

// TestCaseTermRejectsUnknownCaseInRuntime proves the JS surface fails
// loudly on cases the host does not publish, never silently guessing.
func TestCaseTermRejectsUnknownCaseInRuntime(t *testing.T) {
	root := writeExtensions(t, map[string]string{"case_error.ts": caseErrorRule})
	reg, err := sobekextension.LoadDir(root, sobekextension.Options{})
	if err != nil {
		t.Fatal(err)
	}
	rt := reg.Get("case-error-probe")
	if rt == nil {
		t.Fatal("rule type not registered")
	}
	host := fakeHost(map[string]string{"probe.txt": ""})
	host.CaseTerm = rule.CaseTerm
	if _, _, err := rt.Check(host, map[string]any{}, testLimit); err == nil {
		t.Error("unknown term case accepted by ctx.caseTerm")
	}
}

const domainSourceProbeRule = `
import { defineRule } from "arclint";

export default defineRule({
  type: "domain-source-probe",
  check(ctx) {
    ctx.report({ path: "domain", message: "recorded in " + ctx.domain().source });
  },
});
`

// ctx.domain().source is the project's domain file, whether or not the
// project has recorded anything in it yet, so an extension anchors a
// finding about a recorded term in the file the project actually uses.
func TestEvaluatorDomainSourceIsTheProjectsRecording(t *testing.T) {
	root := writeExtensions(t, map[string]string{"source.ts": domainSourceProbeRule})
	eval, err := sobekextension.NewEvaluator(root)
	if err != nil {
		t.Fatalf("NewEvaluator: %v", err)
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{{Path: "m/a.go", Size: 1}}, nil)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	recording, err := vocab.NewDomainRecording("docs/model.cml")
	if err != nil {
		t.Fatalf("NewDomainRecording: %v", err)
	}
	recorded, err := vocab.NewUbiquitousLanguage("shop", "", []vocab.BoundedContext{{Name: "ordering", Definition: "Taking orders."}}, nil)
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage: %v", err)
	}
	recorded.Recording = recording
	for name, lang := range map[string]vocab.UbiquitousLanguage{
		"a recorded language":        recorded,
		"a language not yet written": {Recording: recording},
	} {
		findings, err := evaluate(eval, "domain-source-probe", nil, extensionFacts(t, []string{"m/a.go"}, obs), lang)
		if err != nil {
			t.Fatalf("%s: Evaluate: %v", name, err)
		}
		if len(findings) != 1 || findings[0].Message != "recorded in docs/model.cml" {
			t.Errorf("%s: findings = %+v, want one naming docs/model.cml", name, findings)
		}
	}
}

const domainDescriptionProbeRule = `
import { defineRule } from "arclint";

export default defineRule({
  type: "domain-description-probe",
  check(ctx) {
    const domain = ctx.domain();
    ctx.report({
      path: domain.source || "domain",
      line: domain.descriptionLine ?? 0,
      message: (domain.description || "<none>") + ":" + String(domain.descriptionLine ?? 0),
    });
  },
});
`

func TestEvaluatorDomainExposesOptionalDescription(t *testing.T) {
	root := writeExtensions(t, map[string]string{"description.ts": domainDescriptionProbeRule})
	eval, err := sobekextension.NewEvaluator(root)
	if err != nil {
		t.Fatalf("NewEvaluator: %v", err)
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{{Path: "m/a.go", Size: 1}}, nil)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	recording, err := vocab.NewDomainRecording("domain.arclint.yaml")
	if err != nil {
		t.Fatalf("NewDomainRecording: %v", err)
	}

	withDesc, err := vocab.NewUbiquitousLanguage("shop", "Order tracking for ticket buyers.", []vocab.BoundedContext{{Name: "ordering", Definition: "Taking orders."}}, nil)
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage(withDesc): %v", err)
	}
	withDesc.Recording = recording
	withDesc.DescriptionLine = 3

	findings, err := evaluate(eval, "domain-description-probe", nil, extensionFacts(t, []string{"m/a.go"}, obs), withDesc)
	if err != nil {
		t.Fatalf("Evaluate(withDesc): %v", err)
	}
	if len(findings) != 1 || findings[0].Line != 3 || findings[0].Message != "Order tracking for ticket buyers.:3" {
		t.Fatalf("withDesc findings = %+v, want line 3 with description text", findings)
	}

	withoutDesc, err := vocab.NewUbiquitousLanguage("shop", "", []vocab.BoundedContext{{Name: "ordering", Definition: "Taking orders."}}, nil)
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage(withoutDesc): %v", err)
	}
	withoutDesc.Recording = recording

	findings, err = evaluate(eval, "domain-description-probe", nil, extensionFacts(t, []string{"m/a.go"}, obs), withoutDesc)
	if err != nil {
		t.Fatalf("Evaluate(withoutDesc): %v", err)
	}
	if len(findings) != 1 || findings[0].Line != 0 || findings[0].Message != "<none>:0" {
		t.Fatalf("withoutDesc findings = %+v, want empty description at line 0", findings)
	}
}
