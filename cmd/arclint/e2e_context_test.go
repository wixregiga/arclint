package main

// The context command is the worksite call: one invocation answers
// what governs a set of paths and zones, and the bare form explains
// the repository. The JSON shape asserted here is the agent contract.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestContextWorksite(t *testing.T) {
	stdout, stderr, code := runBin(t, repoRoot(t), os.Environ(), "context",
		"internal/domain/rule/root.go", "internal/infrastructure/rule/yaml/yaml.go", "--format", "json")
	if code != 0 {
		t.Fatalf("context worksite: exit %d\nstderr: %s", code, stderr)
	}
	var ctx struct {
		Scope string
		Paths []struct {
			Path  string
			Zones []string
		}
		Zones []struct{ Name string }
		Rules []struct {
			Summary struct{ ID string }
			Via     []string
		}
	}
	if err := json.Unmarshal([]byte(stdout), &ctx); err != nil {
		t.Fatalf("context json: %v\n%s", err, stdout)
	}
	if len(ctx.Paths) != 2 {
		t.Fatalf("path bindings = %+v", ctx.Paths)
	}
	bound := map[string]bool{}
	for _, b := range ctx.Paths {
		for _, m := range b.Zones {
			bound[b.Path+"→"+m] = true
		}
	}
	if !bound["internal/domain/rule/root.go→domain"] || !bound["internal/infrastructure/rule/yaml/yaml.go→infrastructure"] {
		t.Errorf("bindings missing expected zones: %+v", ctx.Paths)
	}
	cards := map[string]bool{}
	for _, m := range ctx.Zones {
		if cards[m.Name] {
			t.Errorf("zone card %q duplicated", m.Name)
		}
		cards[m.Name] = true
	}
	if !cards["domain"] || !cards["infrastructure"] {
		t.Errorf("zone cards = %v", cards)
	}
	rules := map[string][]string{}
	for _, r := range ctx.Rules {
		rules[r.Summary.ID] = r.Via
	}
	// The boundary rule protecting infrastructure joins the union, and
	// the content rule binds through the domain path.
	if _, ok := rules["infrastructure/composition-only"]; !ok {
		t.Errorf("boundary rule missing from union: %v", rules)
	}
	if via := rules["domain/no-panic"]; len(via) == 0 || via[0] != "internal/domain/rule/root.go" {
		t.Errorf("content rule via = %v", via)
	}
}

func TestContextZoneScopeAndErrors(t *testing.T) {
	stdout, _, code := runBin(t, repoRoot(t), os.Environ(), "context", "--zone", "domain", "--format", "json")
	if code != 0 {
		t.Fatalf("context --zone: exit %d", code)
	}
	var ctx struct {
		Scope string
		Rules []struct {
			Summary struct{ ID string }
		}
	}
	if err := json.Unmarshal([]byte(stdout), &ctx); err != nil {
		t.Fatalf("json: %v", err)
	}
	if ctx.Scope != "zone domain" {
		t.Errorf("scope = %q", ctx.Scope)
	}
	ids := map[string]bool{}
	for _, r := range ctx.Rules {
		ids[r.Summary.ID] = true
	}
	if !ids["domain/stdlib-only"] {
		t.Errorf("zone scope misses the zone's own consumes rule: %v", ids)
	}

	_, stderr, code := runBin(t, repoRoot(t), os.Environ(), "context", "--zone", "ghost")
	if code != 2 || !strings.Contains(stderr, "not declared") {
		t.Errorf("unknown zone: exit %d, stderr %s", code, stderr)
	}
}

func TestContextRepositoryTeaches(t *testing.T) {
	stdout, _, code := runBin(t, repoRoot(t), os.Environ(), "context")
	if code != 0 {
		t.Fatalf("bare context: exit %d", code)
	}
	for _, want := range []string{
		"rule types in use:",
		"protected: restricts which Zones may import one Zone",
		"unknown imports: error",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("bare context missing %q:\n%.400s", want, stdout)
		}
	}
}

// TestContextWorksiteScopesDomain pins the progressive disclosure of
// the recorded domain: a worksite lists what is declared in it apart
// from what it uses, says so in the headline, and reports the
// unanchored contracts loudly; --full restores the whole model.
func TestContextWorksiteScopesDomain(t *testing.T) {
	stdout, stderr, code := runBin(t, repoRoot(t), os.Environ(), "context", "internal/domain/rule/root.go")
	if code != 0 {
		t.Fatalf("context worksite: exit %d\nstderr: %s", code, stderr)
	}
	for _, want := range []string{
		"project domain (domain.arclint.yaml): 1 of 6 contexts,",
		" declared here; ",
		" entries used here, ",
		"  declared here, context rule:\n",
		"  used here, context rule:\n",
		"    value object RuleID, identity of Rule: internal/domain/rule/root.go:",
		"  undetermined here: ",
		"    aggregates: Rule (RuleID; Zone, Pattern)\n",
		"    invariants:\n",
		"  unanchored contracts: 5 missing\n",
		"    missing: invariant unique-qualified-id of Rule (context rule)\n",
		"      expected method EnsureUniqueQualifiedId (go) or ensureUniqueQualifiedId (typescript) on Rule\n",
		"    arclint check reports each as a Violation of the built-in rule of its block\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("scoped context missing %q:\n%s", want, stdout)
		}
	}
	for _, absent := range []string{"declared here, context agent:", "declared here, context vocabulary:", "declared here, context adoption:", "declared here, context conformance:", "declared here, context distribution:"} {
		if strings.Contains(stdout, absent) {
			t.Errorf("scoped context leaks %q:\n%s", absent, stdout)
		}
	}

	full, stderr, code := runBin(t, repoRoot(t), os.Environ(), "context", "internal/domain/rule/root.go", "--full")
	if code != 0 {
		t.Fatalf("context --full: exit %d\nstderr: %s", code, stderr)
	}
	if strings.Contains(full, "--full") {
		t.Errorf("a full listing must not point at --full:\n%s", full)
	}
	for _, want := range []string{"context agent:", "context vocabulary:", "context rule:", "context adoption:", "context conformance:", "context distribution:", "unanchored contracts: 5 missing"} {
		if !strings.Contains(full, want) {
			t.Errorf("full context missing %q:\n%s", want, full)
		}
	}

	stdout, stderr, code = runBin(t, repoRoot(t), os.Environ(), "context", "internal/domain/rule/root.go", "--format", "json")
	if code != 0 {
		t.Fatalf("context worksite json: exit %d\nstderr: %s", code, stderr)
	}
	var ctx struct {
		Domain struct {
			Scoped   bool
			Located  bool
			Counts   struct{ Contexts, Invariants int }
			Shown    struct{ Contexts, Invariants int }
			Contexts []struct {
				Name       string
				Invariants []struct {
					Key    string
					Owner  string
					Anchor string
					Source string
				}
			}
			Unanchored []struct {
				Kind, Context, Owner, Key, Expected string
			}
		}
	}
	if err := json.Unmarshal([]byte(stdout), &ctx); err != nil {
		t.Fatalf("context json: %v\n%s", err, stdout)
	}
	d := ctx.Domain
	if !d.Scoped || !d.Located {
		t.Fatalf("scoped=%v located=%v", d.Scoped, d.Located)
	}
	if d.Counts.Contexts != 6 || d.Shown.Contexts != 1 || d.Shown.Invariants != 6 {
		t.Fatalf("counts %+v shown %+v", d.Counts, d.Shown)
	}
	if len(d.Contexts) != 1 || d.Contexts[0].Name != "rule" {
		t.Fatalf("contexts = %+v", d.Contexts)
	}
	for _, inv := range d.Contexts[0].Invariants {
		if inv.Key == "constraint-accepts-scope" {
			if inv.Owner != "Rule" || inv.Anchor != "found" || !strings.HasPrefix(inv.Source, "internal/domain/rule/root.go:") {
				t.Errorf("scope invariant not anchored at the root: %+v", inv)
			}
			continue
		}
		if inv.Owner != "Rule" || inv.Anchor != "missing" || inv.Source != "" {
			t.Errorf("invariant = %+v", inv)
		}
	}
	if len(d.Unanchored) != 5 {
		t.Fatalf("unanchored = %+v", d.Unanchored)
	}
	for _, u := range d.Unanchored {
		if u.Kind != "invariant" || u.Context != "rule" || u.Owner != "Rule" || u.Key == "" || !strings.HasPrefix(u.Expected, "method ") {
			t.Errorf("unanchored entry = %+v", u)
		}
	}
}

// TestContextOutsideDomainSaysSo pins the empty-scope headline: a path
// that declares and uses nothing recorded still names the whole model
// and the flag that shows it.
func TestContextOutsideDomainSaysSo(t *testing.T) {
	stdout, stderr, code := runBin(t, repoRoot(t), os.Environ(), "context", "cmd/arclint/main.go")
	if code != 0 {
		t.Fatalf("context main.go: exit %d\nstderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "project domain (domain.arclint.yaml): nothing recorded is declared or used here; --full shows the whole model (6 contexts ·") {
		t.Fatalf("empty-scope headline missing:\n%s", stdout)
	}
	if strings.Contains(stdout, "  context ") || strings.Contains(stdout, "unanchored contracts:") {
		t.Fatalf("empty scope must list nothing:\n%s", stdout)
	}
}

// TestContextZoneNamedForContextKeepsItWhole pins the Zone route
// into the domain: a Zone whose name matches a recorded context
// keeps that context whole.
func TestContextZoneNamedForContextKeepsItWhole(t *testing.T) {
	stdout, stderr, code := runBin(t, repoRoot(t), os.Environ(), "context", "--zone", "rule", "--format", "json")
	if code != 0 {
		t.Fatalf("context --zone rule: exit %d\nstderr: %s", code, stderr)
	}
	type context struct {
		Name       string
		Aggregates []struct {
			Name     string
			Identity string
			Entities []string
		}
		ValueObjects []string
		Invariants   []struct{ Key string }
	}
	var ctx struct {
		Domain struct {
			Scoped   bool
			Contexts []context
		}
	}
	if err := json.Unmarshal([]byte(stdout), &ctx); err != nil {
		t.Fatalf("context json: %v\n%s", err, stdout)
	}
	if !ctx.Domain.Scoped {
		t.Fatalf("zone scope must be scoped: %+v", ctx.Domain)
	}
	var ruleCtx *context
	for i := range ctx.Domain.Contexts {
		if ctx.Domain.Contexts[i].Name == "rule" {
			ruleCtx = &ctx.Domain.Contexts[i]
		}
	}
	if ruleCtx == nil {
		t.Fatalf("context rule missing: %+v", ctx.Domain.Contexts)
	}
	if len(ruleCtx.Aggregates) != 1 || ruleCtx.Aggregates[0].Name != "Rule" || ruleCtx.Aggregates[0].Identity != "RuleID" || len(ruleCtx.Aggregates[0].Entities) != 2 {
		t.Fatalf("context rule is not whole: %+v", *ruleCtx)
	}
	if len(ruleCtx.ValueObjects) != 17 || len(ruleCtx.Invariants) != 13 {
		t.Fatalf("context rule is not whole: %d value objects, %d invariants in %+v", len(ruleCtx.ValueObjects), len(ruleCtx.Invariants), *ruleCtx)
	}
}

func TestCompletionZoneNames(t *testing.T) {
	stdout, _, code := runBin(t, repoRoot(t), os.Environ(), "__complete", "context", "--zone", "")
	if code != 0 || !strings.Contains(stdout, "domain\t") {
		t.Errorf("--zone completion: exit %d\n%s", code, stdout)
	}
	stdout, _, code = runBin(t, repoRoot(t), os.Environ(), "__complete", "context", "--zone", "domain,")
	if code != 0 || !strings.Contains(stdout, "domain,application\t") {
		t.Errorf("--zone comma completion: exit %d\n%s", code, stdout)
	}
}

func TestContextSurfacesExtensionWithAndRationale(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".arclint/extensions/ext.ts", `import { defineRule, s } from "arclint";
export default [
  defineRule({
    type: "forbid-packages",
    params: s.object({ packages: s.array(s.string()) }),
    check() {},
  }),
  defineRule({
    type: "layout-check",
    check() {},
  }),
];
`)
	write(t, root, "rules.arclint.yaml", `runtime: [go]
zones:
  domain: domain/**
rules:
  domain/no-io:
    rationale: "Domain performs no I/O; adapters do."
    on: domain
    uses: forbid-packages
    with:
      packages: [os, net]
  repo/layout:
    rationale: "Keep repository files organized."
    uses: layout-check
`)
	write(t, root, "domain/order.go", "package domain\n")

	for _, mode := range []string{"plain", "default"} {
		args := []string{"context", "domain/order.go"}
		if mode == "plain" {
			args = append(args, "--no-color")
		}
		stdout, stderr, code := runBin(t, root, os.Environ(), args...)
		if code != 0 {
			t.Fatalf("context (%s): exit %d\nstderr: %s", mode, code, stderr)
		}
		for _, want := range []string{
			"    with: packages: [os, net]\n",
			"    rationale: Domain performs no I/O; adapters do.\n",
			"    rationale: Keep repository files organized.\n",
		} {
			if !strings.Contains(stdout, want) {
				t.Errorf("context (%s) missing %q:\n%s", mode, want, stdout)
			}
		}
	}

	stdout, stderr, code := runBin(t, root, os.Environ(), "context", "domain/order.go", "--format", "json")
	if code != 0 {
		t.Fatalf("context json: exit %d\nstderr: %s", code, stderr)
	}
	var doc struct {
		Rules []struct {
			Summary map[string]any
		}
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	byID := map[string]map[string]any{}
	for _, r := range doc.Rules {
		byID[r.Summary["ID"].(string)] = r.Summary
	}
	noIO := byID["domain/no-io"]
	if noIO["Rationale"] != "Domain performs no I/O; adapters do." {
		t.Errorf("JSON Rationale = %v", noIO["Rationale"])
	}
	pkgs, ok := noIO["With"].(map[string]any)["packages"].([]any)
	if !ok || len(pkgs) != 2 || pkgs[0] != "os" || pkgs[1] != "net" {
		t.Errorf("JSON With = %v", noIO["With"])
	}
	if _, present := byID["repo/layout"]["With"]; present {
		t.Errorf("JSON With should be omitted when absent: %v", byID["repo/layout"])
	}
}
