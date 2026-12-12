package conformance_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func resolvedFacts(lang rule.Language, pkg string, decls []conformance.Declaration, calls ...conformance.Call) conformance.LanguageFacts {
	return conformance.LanguageFacts{
		Language:               lang,
		Package:                pkg,
		DeclarationsAvailable:  true,
		CallsAvailable:         true,
		ResolvedCallsAvailable: true,
		FieldTypesAvailable:    true,
		Declarations:           decls,
		Calls:                  calls,
	}
}

func orderKnowledge(t *testing.T, keys ...string) vocab.UbiquitousLanguage {
	t.Helper()
	invs := make([]vocab.Invariant, 0, len(keys))
	for i, k := range keys {
		invs = append(invs, vocab.Invariant{Key: k, Statement: "Invariant " + k + " holds.", Line: 4 + i})
	}
	return oneContext(t, vocab.BoundedContext{
		Name: "ordering", Definition: "d", Line: 1,
		Aggregates: []vocab.Aggregate{{
			Name: "Order", Definition: "d", Identity: "OrderID", Line: 2,
			Invariants: invs,
		}},
		ValueObjects: []vocab.ValueObject{{Name: "OrderID", Definition: "d", Line: 10}},
	})
}

func runInvariantRule(t *testing.T, knowledge vocab.UbiquitousLanguage, files []conformance.ObservedFile, facts map[string]conformance.LanguageFacts) conformance.Assessment {
	t.Helper()
	return runOne(t, builtInRule(t, "invariant/enforced-at-every-mutation"), nil, files, facts, knowledge)
}

func TestInvariantEnforcedDirectlyWithResolvedCalls(t *testing.T) {
	const orderGo = "internal/order/order.go"
	knowledge := orderKnowledge(t, "items-valid")
	baseDecls := []conformance.Declaration{
		{Kind: "type", Name: "OrderID", Exported: true, StartLine: 1},
		{Kind: "struct", Name: "Order", Exported: true, StartLine: 2},
		{Kind: "func", Name: "New", Exported: true, StartLine: 5, Results: []string{"*Order", "error"}},
		{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 10, Results: []string{"error"}},
		{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 15, Results: []string{"error"}},
		{Kind: "struct", Name: "Validator", Exported: true, StartLine: 20},
		{Kind: "method", Name: "EnsureItemsValid", Owner: "Validator", Exported: true, StartLine: 21, Results: []string{"error"}},
		{Kind: "struct", Name: "Draft", Exported: true, StartLine: 25},
		{Kind: "method", Name: "Place", Owner: "Draft", Exported: true, StartLine: 26, Results: []string{"error"}},
	}
	ownCheck := declared(orderGo, "Order", "EnsureItemsValid")
	newCall := conformance.Call{Callee: "EnsureItemsValid", Line: 6, Enclosing: "New", Target: ownCheck}

	t.Run("direct resolved call on own root conforms", func(t *testing.T) {
		facts := map[string]conformance.LanguageFacts{
			orderGo: resolvedFacts(rule.LanguageGo, "order", baseDecls,
				newCall,
				conformance.Call{Callee: "EnsureItemsValid", Line: 11, Enclosing: "Place", EnclosingOwner: "Order", Target: ownCheck},
			),
		}
		a := runInvariantRule(t, knowledge, observed(orderGo), facts)
		if got := messagesOf(a); len(got) != 0 {
			t.Fatalf("unexpected violations: %v", got)
		}
	})

	t.Run("undetermined direct call keeps fallback parity", func(t *testing.T) {
		facts := map[string]conformance.LanguageFacts{
			orderGo: resolvedFacts(rule.LanguageGo, "order", baseDecls,
				newCall,
				conformance.Call{Callee: "EnsureItemsValid", Line: 11, Enclosing: "Place", EnclosingOwner: "Order", Target: undetermined("receiver type unknown")},
			),
		}
		a := runInvariantRule(t, knowledge, observed(orderGo), facts)
		if got := messagesOf(a); len(got) != 0 {
			t.Fatalf("undetermined direct call should fall back to callee match; got %v", got)
		}
	})

	rejectCases := []struct {
		name string
		call conformance.Call
	}{
		{
			name: "collaborator method of same name",
			call: conformance.Call{Callee: "EnsureItemsValid", Line: 11, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(orderGo, "Validator", "EnsureItemsValid")},
		},
		{
			name: "external method of same name",
			call: conformance.Call{Callee: "EnsureItemsValid", Line: 11, Enclosing: "Place", EnclosingOwner: "Order", Target: external("example.com/validator", "Validator", "EnsureItemsValid")},
		},
		{
			name: "local symbol of same name",
			call: conformance.Call{Callee: "EnsureItemsValid", Line: 11, Enclosing: "Place", EnclosingOwner: "Order", Target: conformance.Reference{Resolution: conformance.ResolutionLocal, Name: "EnsureItemsValid"}},
		},
		{
			name: "same-named method on another enclosing type",
			call: conformance.Call{Callee: "EnsureItemsValid", Line: 27, Enclosing: "Place", EnclosingOwner: "Draft", Target: ownCheck},
		},
	}
	for _, tc := range rejectCases {
		t.Run(tc.name, func(t *testing.T) {
			facts := map[string]conformance.LanguageFacts{
				orderGo: resolvedFacts(rule.LanguageGo, "order", baseDecls, newCall, tc.call),
			}
			a := runInvariantRule(t, knowledge, observed(orderGo), facts)
			got := messagesOf(a)
			want := "aggregate Order: command Place does not call EnsureItemsValid, so invariant items-valid is not enforced when it completes"
			if len(got) != 1 || got[0] != want {
				t.Fatalf("got %v, want [%q]", got, want)
			}
		})
	}
}

func TestInvariantDispatcherPureOneHopAcrossLanguages(t *testing.T) {
	knowledge := orderKnowledge(t, "items-valid", "total-bounded")

	t.Run("go unexported sequential", func(t *testing.T) {
		const f = "internal/order/order.go"
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
				{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
				{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
				{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 8, Results: []string{"error"}},
				{Kind: "method", Name: "ensureInvariants", Owner: "Order", Exported: false, StartLine: 13, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 20, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 24, Results: []string{"error"}},
			},
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "ensureInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 17, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
			),
		}
		if a := runInvariantRule(t, knowledge, observed(f), facts); len(a.Violations()) != 0 {
			t.Fatalf("unexpected violations: %v", messagesOf(a))
		}
	})

	t.Run("go unexported with stdlib errors.Join", func(t *testing.T) {
		const f = "internal/order/order.go"
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
				{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
				{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
				{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 8, Results: []string{"error"}},
				{Kind: "method", Name: "ensureInvariants", Owner: "Order", Exported: false, StartLine: 13, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 20, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 24, Results: []string{"error"}},
			},
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "ensureInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "Join", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: external("errors", "", "Join")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
			),
		}
		if a := runInvariantRule(t, knowledge, observed(f), facts); len(a.Violations()) != 0 {
			t.Fatalf("errors.Join in Go should be pure; got violations: %v", messagesOf(a))
		}
	})

	t.Run("go exported EnsureInvariants is not treated as an uncovered command", func(t *testing.T) {
		const f = "internal/order/order.go"
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
				{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
				{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
				{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 8, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureInvariants", Owner: "Order", Exported: true, StartLine: 13, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 20, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 24, Results: []string{"error"}},
			},
				conformance.Call{Callee: "EnsureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "EnsureInvariants")},
				conformance.Call{Callee: "EnsureInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureInvariants")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "EnsureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 17, Enclosing: "EnsureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
			),
		}
		if a := runInvariantRule(t, knowledge, observed(f), facts); len(a.Violations()) != 0 {
			t.Fatalf("exported EnsureInvariants should conform and not be flagged as command: %v", messagesOf(a))
		}
	})

	t.Run("typescript private, public, and #ensureInvariants", func(t *testing.T) {
		const f = "src/order/order.ts"
		for _, disp := range []struct {
			name     string
			exported bool
		}{
			{"ensureInvariants", false},
			{"ensureInvariants", true},
			{"#ensureInvariants", false},
		} {
			facts := map[string]conformance.LanguageFacts{
				f: resolvedFacts(rule.LanguageTypeScript, "", []conformance.Declaration{
					{Kind: "class", Name: "Order", Exported: true, StartLine: 1},
					{Kind: "method", Name: "constructor", Owner: "Order", Exported: true, StartLine: 2},
					{Kind: "method", Name: "place", Owner: "Order", Exported: true, StartLine: 6, Results: []string{"OrderError | void"}},
					{Kind: "method", Name: disp.name, Owner: "Order", Exported: disp.exported, StartLine: 10, Results: []string{"OrderError | void"}},
					{Kind: "method", Name: "ensureItemsValid", Owner: "Order", Exported: true, StartLine: 15, Results: []string{"OrderError | void"}},
					{Kind: "method", Name: "ensureTotalBounded", Owner: "Order", Exported: true, StartLine: 19, Results: []string{"OrderError | void"}},
				},
					conformance.Call{Callee: disp.name, Line: 3, Enclosing: "constructor", EnclosingOwner: "Order", Target: declared(f, "Order", disp.name)},
					conformance.Call{Callee: disp.name, Line: 7, Enclosing: "place", EnclosingOwner: "Order", Target: declared(f, "Order", disp.name)},
					conformance.Call{Callee: "ensureItemsValid", Line: 11, Enclosing: disp.name, EnclosingOwner: "Order", Target: declared(f, "Order", "ensureItemsValid")},
					conformance.Call{Callee: "ensureTotalBounded", Line: 12, Enclosing: disp.name, EnclosingOwner: "Order", Target: declared(f, "Order", "ensureTotalBounded")},
				),
			}
			if a := runInvariantRule(t, knowledge, observed(f), facts); len(a.Violations()) != 0 {
				t.Fatalf("typescript %s (exported=%v): %v", disp.name, disp.exported, messagesOf(a))
			}
		}
	})

	t.Run("python _ensure_invariants and ensure_invariants", func(t *testing.T) {
		const f = "src/order/order.py"
		for _, disp := range []struct {
			name     string
			exported bool
		}{
			{"_ensure_invariants", false},
			{"ensure_invariants", true},
		} {
			facts := map[string]conformance.LanguageFacts{
				f: resolvedFacts(rule.LanguagePython, "", []conformance.Declaration{
					{Kind: "class", Name: "Order", Exported: true, StartLine: 1},
					{Kind: "method", Name: "__init__", Owner: "Order", Exported: true, StartLine: 2},
					{Kind: "method", Name: "place", Owner: "Order", Exported: true, StartLine: 6, Results: []string{"OrderError | None"}},
					{Kind: "method", Name: disp.name, Owner: "Order", Exported: disp.exported, StartLine: 10, Results: []string{"OrderError | None"}},
					{Kind: "method", Name: "ensure_items_valid", Owner: "Order", Exported: true, StartLine: 15, Results: []string{"OrderError | None"}},
					{Kind: "method", Name: "ensure_total_bounded", Owner: "Order", Exported: true, StartLine: 19, Results: []string{"OrderError | None"}},
				},
					conformance.Call{Callee: disp.name, Line: 3, Enclosing: "__init__", EnclosingOwner: "Order", Target: declared(f, "Order", disp.name)},
					conformance.Call{Callee: disp.name, Line: 7, Enclosing: "place", EnclosingOwner: "Order", Target: declared(f, "Order", disp.name)},
					conformance.Call{Callee: "ensure_items_valid", Line: 11, Enclosing: disp.name, EnclosingOwner: "Order", Target: declared(f, "Order", "ensure_items_valid")},
					conformance.Call{Callee: "ensure_total_bounded", Line: 12, Enclosing: disp.name, EnclosingOwner: "Order", Target: declared(f, "Order", "ensure_total_bounded")},
				),
			}
			if a := runInvariantRule(t, knowledge, observed(f), facts); len(a.Violations()) != 0 {
				t.Fatalf("python %s (exported=%v): %v", disp.name, disp.exported, messagesOf(a))
			}
		}
	})

	t.Run("rust unexported and pub ensure_invariants with Ok and Result::Ok", func(t *testing.T) {
		const f = "src/order/order.rs"
		for _, tc := range []struct {
			name     string
			exported bool
			okRef    conformance.Reference
		}{
			{"unexported Ok", false, external("std::result", "", "Ok")},
			{"pub Result::Ok", true, external("core::result", "Result", "Ok")},
		} {
			facts := map[string]conformance.LanguageFacts{
				f: resolvedFacts(rule.LanguageRust, "order", []conformance.Declaration{
					{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
					{Kind: "method", Name: "new", Owner: "Order", Exported: true, StartLine: 3, Results: []string{"Result<Self, OrderError>"}},
					{Kind: "method", Name: "place", Owner: "Order", Exported: true, StartLine: 8, Results: []string{"Result<(), OrderError>"}},
					{Kind: "method", Name: "ensure_invariants", Owner: "Order", Exported: tc.exported, StartLine: 13, Results: []string{"Result<(), OrderError>"}},
					{Kind: "method", Name: "ensure_items_valid", Owner: "Order", Exported: true, StartLine: 20, Results: []string{"Result<(), OrderError>"}},
					{Kind: "method", Name: "ensure_total_bounded", Owner: "Order", Exported: true, StartLine: 24, Results: []string{"Result<(), OrderError>"}},
				},
					conformance.Call{Callee: "ensure_invariants", Line: 5, Enclosing: "new", EnclosingOwner: "Order", Target: declared(f, "Order", "ensure_invariants")},
					conformance.Call{Callee: "ensure_invariants", Line: 10, Enclosing: "place", EnclosingOwner: "Order", Target: declared(f, "Order", "ensure_invariants")},
					conformance.Call{Callee: "ensure_items_valid", Line: 14, Enclosing: "ensure_invariants", EnclosingOwner: "Order", Target: declared(f, "Order", "ensure_items_valid")},
					conformance.Call{Callee: "ensure_total_bounded", Line: 15, Enclosing: "ensure_invariants", EnclosingOwner: "Order", Target: declared(f, "Order", "ensure_total_bounded")},
					conformance.Call{Callee: "Ok", Line: 16, Enclosing: "ensure_invariants", EnclosingOwner: "Order", Target: tc.okRef},
				),
			}
			if a := runInvariantRule(t, knowledge, observed(f), facts); len(a.Violations()) != 0 {
				t.Fatalf("rust %s: %v", tc.name, messagesOf(a))
			}
		}
	})

	t.Run("cross-file within same go package", func(t *testing.T) {
		const rootGo = "internal/order/root.go"
		const cmdsGo = "internal/order/commands.go"
		facts := map[string]conformance.LanguageFacts{
			rootGo: resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
				{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
				{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
				{Kind: "method", Name: "ensureInvariants", Owner: "Order", Exported: false, StartLine: 10, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 17, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 21, Results: []string{"error"}},
			},
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(rootGo, "Order", "ensureInvariants")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 11, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(rootGo, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(rootGo, "Order", "EnsureTotalBounded")},
			),
			cmdsGo: resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
				{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 4, Results: []string{"error"}},
			},
				conformance.Call{Callee: "ensureInvariants", Line: 6, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(rootGo, "Order", "ensureInvariants")},
			),
		}
		if a := runInvariantRule(t, knowledge, observed(rootGo, cmdsGo), facts); len(a.Violations()) != 0 {
			t.Fatalf("cross-file dispatcher in same Go package failed: %v", messagesOf(a))
		}
	})

	t.Run("mixed direct and dispatcher commands on same root", func(t *testing.T) {
		const f = "internal/order/order.go"
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
				{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
				{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
				{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 8, Results: []string{"error"}},
				{Kind: "method", Name: "Archive", Owner: "Order", Exported: true, StartLine: 14, Results: []string{"error"}},
				{Kind: "method", Name: "ensureInvariants", Owner: "Order", Exported: false, StartLine: 20, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 25, Results: []string{"error"}},
				{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 29, Results: []string{"error"}},
			},
				// New calls pure ensureInvariants (which only enforces items-valid) + direct EnsureTotalBounded.
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 6, Enclosing: "New", Target: declared(f, "Order", "EnsureTotalBounded")},
				// Place calls both directly.
				conformance.Call{Callee: "EnsureItemsValid", Line: 9, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 11, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
				// Archive uses ensureInvariants + direct EnsureTotalBounded.
				conformance.Call{Callee: "ensureInvariants", Line: 15, Enclosing: "Archive", EnclosingOwner: "Order", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 17, Enclosing: "Archive", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
				// ensureInvariants itself only enforces items-valid.
				conformance.Call{Callee: "EnsureItemsValid", Line: 21, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
			),
		}
		if a := runInvariantRule(t, knowledge, observed(f), facts); len(a.Violations()) != 0 {
			t.Fatalf("mixed direct + dispatcher commands failed: %v", messagesOf(a))
		}
	})
}

func TestInvariantDispatcherAntiGamingRejections(t *testing.T) {
	knowledge := orderKnowledge(t, "items-valid", "total-bounded")
	const f = "internal/order/order.go"

	baseDecls := []conformance.Declaration{
		{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
		{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
		{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 8, Results: []string{"error"}},
		{Kind: "method", Name: "ensureInvariants", Owner: "Order", Exported: false, StartLine: 13, Results: []string{"error"}},
		{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 20, Results: []string{"error"}},
		{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 24, Results: []string{"error"}},
		{Kind: "method", Name: "normalize", Owner: "Order", Exported: false, StartLine: 28},
		{Kind: "func", Name: "helper", Exported: false, StartLine: 32, Results: []string{"error"}},
		{Kind: "struct", Name: "Helper", Exported: true, StartLine: 36},
		{Kind: "method", Name: "ensureInvariants", Owner: "Helper", Exported: false, StartLine: 37, Results: []string{"error"}},
	}

	t.Run("pure dispatcher missing one invariant reports missing ensure method", func(t *testing.T) {
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", baseDecls,
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "ensureInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
			),
		}
		a := runInvariantRule(t, knowledge, observed(f), facts)
		vs := a.Violations()
		if len(vs) != 2 {
			t.Fatalf("got %d violations %v, want 2 (New and Place missing total-bounded)", len(vs), messagesOf(a))
		}
		wantMsgs := []string{
			"aggregate Order: constructor New calls ensureInvariants, which does not call EnsureTotalBounded, so invariant total-bounded is not enforced when it completes",
			"aggregate Order: command Place calls ensureInvariants, which does not call EnsureTotalBounded, so invariant total-bounded is not enforced when it completes",
		}
		for i, want := range wantMsgs {
			if vs[i].Message() != want {
				t.Errorf("violation %d message = %q, want %q", i, vs[i].Message(), want)
			}
		}
		if wantRem := "call EnsureTotalBounded from ensureInvariants (or directly from Place) and fail the operation when it fails"; vs[1].Remediation() != wantRem {
			t.Errorf("remediation = %q, want %q", vs[1].Remediation(), wantRem)
		}
	})

	t.Run("empty pure dispatcher fails every invariant", func(t *testing.T) {
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", baseDecls,
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "ensureInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "ensureInvariants")},
			),
		}
		a := runInvariantRule(t, knowledge, observed(f), facts)
		if got := messagesOf(a); len(got) != 4 {
			t.Fatalf("got %d violations %v, want 4", len(got), got)
		}
	})

	impureCases := []struct {
		name      string
		lang      rule.Language
		file      string
		dispName  string
		extraCall conformance.Call
		wantCall  string
	}{
		{
			name:      "other root method",
			lang:      rule.LanguageGo,
			file:      f,
			dispName:  "ensureInvariants",
			extraCall: conformance.Call{Callee: "normalize", Line: 16, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "normalize")},
			wantCall:  "Order.normalize",
		},
		{
			name:      "package helper",
			lang:      rule.LanguageGo,
			file:      f,
			dispName:  "ensureInvariants",
			extraCall: conformance.Call{Callee: "helper", Line: 16, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "", "helper")},
			wantCall:  "helper",
		},
		{
			name:      "go fmt.Errorf",
			lang:      rule.LanguageGo,
			file:      f,
			dispName:  "ensureInvariants",
			extraCall: conformance.Call{Callee: "Errorf", Line: 16, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: external("fmt", "", "Errorf")},
			wantCall:  "fmt.Errorf",
		},
		{
			name:      "go errors.Join inside python dispatcher",
			lang:      rule.LanguagePython,
			file:      "src/order/order.py",
			dispName:  "_ensure_invariants",
			extraCall: conformance.Call{Callee: "Join", Line: 16, Enclosing: "_ensure_invariants", EnclosingOwner: "Order", Target: external("errors", "", "Join")},
			wantCall:  "errors.Join",
		},
		{
			name:      "rust std result Err",
			lang:      rule.LanguageRust,
			file:      "src/order/order.rs",
			dispName:  "ensure_invariants",
			extraCall: conformance.Call{Callee: "Err", Line: 16, Enclosing: "ensure_invariants", EnclosingOwner: "Order", Target: external("std::result", "", "Err")},
			wantCall:  "std::result.Err",
		},
		{
			name:      "local call inside dispatcher",
			lang:      rule.LanguageGo,
			file:      f,
			dispName:  "ensureInvariants",
			extraCall: conformance.Call{Callee: "localHelper", Line: 16, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: conformance.Reference{Resolution: conformance.ResolutionLocal, Name: "localHelper"}},
			wantCall:  "localHelper",
		},
		{
			name:      "undetermined call inside dispatcher",
			lang:      rule.LanguageGo,
			file:      f,
			dispName:  "ensureInvariants",
			extraCall: conformance.Call{Callee: "mystery", Line: 16, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: undetermined("unknown callee")},
			wantCall:  "mystery",
		},
		{
			name:      "recursive self-call",
			lang:      rule.LanguageGo,
			file:      f,
			dispName:  "ensureInvariants",
			extraCall: conformance.Call{Callee: "ensureInvariants", Line: 16, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "ensureInvariants")},
			wantCall:  "Order.ensureInvariants",
		},
	}

	for _, tc := range impureCases {
		t.Run("impure dispatcher: "+tc.name, func(t *testing.T) {
			k := orderKnowledge(t, "items-valid")
			ensureName := "EnsureItemsValid"
			ctorName := "New"
			cmdName := "Place"
			cmdRet := "error"
			switch tc.lang {
			case rule.LanguagePython:
				ensureName, ctorName, cmdName, cmdRet = "ensure_items_valid", "__init__", "place", "OrderError | None"
			case rule.LanguageRust:
				ensureName, ctorName, cmdName, cmdRet = "ensure_items_valid", "new", "place", "Result<(), OrderError>"
			}
			decls := []conformance.Declaration{
				{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
				{Kind: "method", Name: ctorName, Owner: "Order", Exported: true, StartLine: 3, Results: []string{"Order"}},
				{Kind: "method", Name: cmdName, Owner: "Order", Exported: true, StartLine: 8, Results: []string{cmdRet}},
				{Kind: "method", Name: tc.dispName, Owner: "Order", Exported: false, StartLine: 13, Results: []string{cmdRet}},
				{Kind: "method", Name: ensureName, Owner: "Order", Exported: true, StartLine: 20, Results: []string{cmdRet}},
				{Kind: "method", Name: "normalize", Owner: "Order", Exported: false, StartLine: 28},
				{Kind: "func", Name: "helper", Exported: false, StartLine: 32, Results: []string{cmdRet}},
			}
			if tc.lang == rule.LanguageGo {
				decls[1] = conformance.Declaration{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}}
			}
			facts := map[string]conformance.LanguageFacts{
				tc.file: resolvedFacts(tc.lang, "order", decls,
					conformance.Call{Callee: tc.dispName, Line: 5, Enclosing: ctorName, EnclosingOwner: func() string {
						if tc.lang == rule.LanguageGo {
							return ""
						}
						return "Order"
					}(), Target: declared(tc.file, "Order", tc.dispName)},
					conformance.Call{Callee: ensureName, Line: 5, Enclosing: ctorName, EnclosingOwner: func() string {
						if tc.lang == rule.LanguageGo {
							return ""
						}
						return "Order"
					}(), Target: declared(tc.file, "Order", ensureName)},
					conformance.Call{Callee: tc.dispName, Line: 10, Enclosing: cmdName, EnclosingOwner: "Order", Target: declared(tc.file, "Order", tc.dispName)},
					conformance.Call{Callee: ensureName, Line: 14, Enclosing: tc.dispName, EnclosingOwner: "Order", Target: declared(tc.file, "Order", ensureName)},
					tc.extraCall,
				),
			}
			a := runInvariantRule(t, k, observed(tc.file), facts)
			vs := a.Violations()
			wantMsg := fmt.Sprintf("aggregate Order: command %s calls %s, which is not a pure invariant dispatcher (calls %s), so invariant items-valid is not enforced when it completes", cmdName, tc.dispName, tc.wantCall)
			wantRem := fmt.Sprintf("keep %s limited to the root's own ensure methods (or call %s directly from %s)", tc.dispName, ensureName, cmdName)
			if len(vs) != 1 || vs[0].Message() != wantMsg || vs[0].Remediation() != wantRem {
				t.Fatalf("got %d violations:\nmsg: %v\nwant: %q\nrem: %v\nwantRem: %q", len(vs), messagesOf(a), wantMsg, func() string {
					if len(vs) > 0 {
						return vs[0].Remediation()
					}
					return ""
				}(), wantRem)
			}
		})
	}

	t.Run("2-hop forwarding through helper rejects", func(t *testing.T) {
		decls := append([]conformance.Declaration(nil), baseDecls...)
		// Place -> helper -> ensureInvariants -> Ensure*
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", decls,
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "helper", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "", "helper")},
				conformance.Call{Callee: "ensureInvariants", Line: 33, Enclosing: "helper", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 17, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
			),
		}
		a := runInvariantRule(t, knowledge, observed(f), facts)
		if got := messagesOf(a); len(got) != 2 {
			t.Fatalf("2-hop helper -> dispatcher must fail both invariants on Place; got %v", got)
		}
	})

	t.Run("non-reserved helper name is rejected", func(t *testing.T) {
		decls := []conformance.Declaration{
			{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
			{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
			{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 8, Results: []string{"error"}},
			{Kind: "method", Name: "checkInvariants", Owner: "Order", Exported: false, StartLine: 13, Results: []string{"error"}},
			{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 20, Results: []string{"error"}},
			{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 24, Results: []string{"error"}},
		}
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", decls,
				conformance.Call{Callee: "checkInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "checkInvariants")},
				conformance.Call{Callee: "checkInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "checkInvariants")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "checkInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 17, Enclosing: "checkInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
			),
		}
		a := runInvariantRule(t, knowledge, observed(f), facts)
		if got := messagesOf(a); len(got) != 4 {
			t.Fatalf("non-reserved dispatcher name must fail; got %v", got)
		}
	})

	t.Run("cross-type dispatcher spoofing is rejected", func(t *testing.T) {
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", baseDecls,
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "ensureInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Helper", "ensureInvariants")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 17, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 38, Enclosing: "ensureInvariants", EnclosingOwner: "Helper", Target: declared(f, "Order", "EnsureItemsValid")},
			),
		}
		a := runInvariantRule(t, knowledge, observed(f), facts)
		got := messagesOf(a)
		if len(got) != 2 || !strings.Contains(got[0], "command Place does not call Ensure") {
			t.Fatalf("cross-type dispatcher must be rejected without dispatcher credit; got %v", got)
		}
	})

	t.Run("undetermined dispatcher hop is rejected", func(t *testing.T) {
		facts := map[string]conformance.LanguageFacts{
			f: resolvedFacts(rule.LanguageGo, "order", baseDecls,
				conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
				conformance.Call{Callee: "ensureInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: undetermined("receiver type unknown")},
				conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
				conformance.Call{Callee: "EnsureTotalBounded", Line: 17, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
			),
		}
		a := runInvariantRule(t, knowledge, observed(f), facts)
		got := messagesOf(a)
		if len(got) != 2 || !strings.Contains(got[0], "command Place does not call Ensure") {
			t.Fatalf("undetermined dispatcher hop must be rejected; got %v", got)
		}
	})

	t.Run("dispatcher file without resolved_calls is treated as impure", func(t *testing.T) {
		const rootGo = "internal/order/root.go"
		const cmdsGo = "internal/order/commands.go"
		rootUnresolved := resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
			{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
			{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
			{Kind: "method", Name: "ensureInvariants", Owner: "Order", Exported: false, StartLine: 10, Results: []string{"error"}},
			{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 17, Results: []string{"error"}},
			{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 21, Results: []string{"error"}},
		},
			conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New"},
			conformance.Call{Callee: "EnsureItemsValid", Line: 11, Enclosing: "ensureInvariants", EnclosingOwner: "Order"},
			conformance.Call{Callee: "EnsureTotalBounded", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order"},
		)
		rootUnresolved.ResolvedCallsAvailable = false
		facts := map[string]conformance.LanguageFacts{
			rootGo: rootUnresolved,
			cmdsGo: resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
				{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 4, Results: []string{"error"}},
			},
				conformance.Call{Callee: "ensureInvariants", Line: 6, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(rootGo, "Order", "ensureInvariants")},
			),
		}
		a := runInvariantRule(t, knowledge, observed(rootGo, cmdsGo), facts)
		got := messagesOf(a)
		if len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), "unresolved calls") {
			t.Fatalf("dispatcher without resolved_calls must be treated as impure; got %v", got)
		}
	})
}

func TestInvariantDispatcherContractCoverageIsolated(t *testing.T) {
	knowledge := orderKnowledge(t, "items-valid", "total-bounded", "currency-set")
	const f = "internal/order/order.go"
	facts := resolvedFacts(rule.LanguageGo, "order", []conformance.Declaration{
		{Kind: "struct", Name: "Order", Exported: true, StartLine: 1},
		{Kind: "func", Name: "New", Exported: true, StartLine: 3, Results: []string{"*Order", "error"}},
		{Kind: "method", Name: "Place", Owner: "Order", Exported: true, StartLine: 8, Results: []string{"error"}},
		{Kind: "method", Name: "ensureInvariants", Owner: "Order", Exported: false, StartLine: 13, Results: []string{"error"}},
		{Kind: "method", Name: "EnsureItemsValid", Owner: "Order", Exported: true, StartLine: 20, Results: []string{"error"}},
		{Kind: "method", Name: "EnsureTotalBounded", Owner: "Order", Exported: true, StartLine: 24, Results: []string{"error"}},
		{Kind: "method", Name: "EnsureCurrencySet", Owner: "Order", Exported: true, StartLine: 28, Results: []string{"error"}},
	},
		conformance.Call{Callee: "ensureInvariants", Line: 5, Enclosing: "New", Target: declared(f, "Order", "ensureInvariants")},
		conformance.Call{Callee: "ensureInvariants", Line: 10, Enclosing: "Place", EnclosingOwner: "Order", Target: declared(f, "Order", "ensureInvariants")},
		conformance.Call{Callee: "EnsureItemsValid", Line: 14, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureItemsValid")},
		conformance.Call{Callee: "EnsureTotalBounded", Line: 16, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureTotalBounded")},
		conformance.Call{Callee: "EnsureCurrencySet", Line: 18, Enclosing: "ensureInvariants", EnclosingOwner: "Order", Target: declared(f, "Order", "EnsureCurrencySet")},
	)
	obs, err := conformance.NewObservations(observed(f), map[string]conformance.LanguageFacts{f: facts})
	if err != nil {
		t.Fatal(err)
	}
	var rules []rule.Rule
	for _, id := range conformance.ContractRuleIDs() {
		rules = append(rules, builtInRule(t, id))
	}
	a, err := conformance.Run(conformance.Request{Rules: rules, Knowledge: knowledge, Observations: obs})
	if err != nil {
		t.Fatal(err)
	}
	wantCarrier := map[string]int{
		"items-valid":   20,
		"total-bounded": 24,
		"currency-set":  28,
	}
	if len(a.Contracts()) != 3 {
		t.Fatalf("got %d contracts, want 3", len(a.Contracts()))
	}
	for _, c := range a.Contracts() {
		if c.Status() != "structurally_checked" {
			t.Errorf("contract %s status = %q, want structurally_checked (checks=%+v)", c.Key(), c.Status(), c.Checks())
		}
		at, ok := c.Carrier()
		if !ok || at.Path != f || at.Line != wantCarrier[c.Key()] {
			t.Errorf("contract %s carrier = %+v (%v), want %s:%d", c.Key(), at, ok, f, wantCarrier[c.Key()])
		}
	}
}
