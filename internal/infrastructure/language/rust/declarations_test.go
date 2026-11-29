package rust

import (
	"slices"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func produceFacts(t *testing.T, root string, files []conformance.ObservedFile, requested ...rule.Fact) map[string]conformance.LanguageFacts {
	t.Helper()
	got, err := NewProducer().Facts(root, files, requested)
	if err != nil {
		t.Fatalf("Producer.Facts: %v", err)
	}
	return got
}

func TestDeclarationsCallsAndInlineTests(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "ordering"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": `pub mod order;
`,
		"src/order.rs": `use std::collections::HashMap;

pub struct OrderId(pub String);

pub struct Order<T> {
    pub id: OrderId,
    lines: Vec<OrderLine>,
    meta: HashMap<String, T>,
}

pub enum OrderStatus {
    Draft,
    Confirmed,
}

pub type OrderAlias = OrderId;
pub const MAX_LINES: usize = 100;
static GLOBAL_FLAG: bool = true;

pub trait OrderRepository {
    fn save(&self, order: &Order<OrderStatus>) -> Result<(), String>;
}

impl<T> Order<T> {
    pub(crate) fn new(id: OrderId) -> Result<Self, String> {
        let mut o = Self { id, lines: vec![], meta: HashMap::new() };
        o.ensure_lines_bounded()?;
        Ok(o)
    }

    fn ensure_lines_bounded(&self) -> Result<(), String> {
        Ok(())
    }
}

pub(super) fn helper<R>(repo: &R) where R: OrderRepository {
    let _ = repo;
}

#[cfg(test)]
mod tests {
    use super::*;

    pub struct TestOnlyLeak {
        pub x: usize,
    }

    pub fn test_only_helper() {}

    #[test]
    fn creates_order() {
        test_only_helper();
    }

    #[tokio::test]
    async fn async_creates_order() {}

    mod nested {
        #[test]
        fn generic_test<T>() {}
    }
}
`,
		"src/only_tests.rs": `#![cfg(test)]

use std::fs;

pub fn invisible_prod() {}

#[test]
fn top_level_in_cfg_test_file() {}
`,
		"tests/integration_test.rs": `#[test]
fn integrates_order() {}
`,
	})

	// 1. Imports-only request must NOT populate Declarations, Calls, or DeclaredTests.
	importsOnly := produceFacts(t, root, files, rule.FactImports)
	if fa := importsOnly["src/order.rs"]; fa.DeclarationsAvailable || fa.CallsAvailable || len(fa.DeclaredTests) > 0 {
		t.Fatalf("imports-only unexpectedly populated decl facts: %+v", fa)
	}

	// 2. Declarations + Calls request extracts production facts and inline DeclaredTests,
	// while excluding #[cfg(test)] items from production Declarations, Calls, and Imports.
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls)
	ord := facts["src/order.rs"]
	if !ord.DeclarationsAvailable || !ord.CallsAvailable || ord.FieldTypesAvailable || ord.ResolvedCallsAvailable {
		t.Fatalf("unexpected availability flags: %+v", ord)
	}
	if len(ord.Imports) != 1 || ord.Imports[0].Path != "std::collections" {
		t.Fatalf("src/order.rs production imports = %+v, want only std::collections (no super::* from #[cfg(test)])", ord.Imports)
	}
	wantDecls := []struct {
		kind, name, owner string
		exported, generic bool
	}{
		{"struct", "OrderId", "", true, false},
		{"field", "0", "OrderId", true, false},
		{"struct", "Order", "", true, true},
		{"field", "id", "Order", true, false},
		{"field", "lines", "Order", false, false},
		{"field", "meta", "Order", false, false},
		{"enum", "OrderStatus", "", true, false},
		{"type", "OrderAlias", "", true, false},
		{"const", "MAX_LINES", "", true, false},
		{"var", "GLOBAL_FLAG", "", false, false},
		{"interface", "OrderRepository", "", true, false},
		{"method", "save", "OrderRepository", true, false},
		{"method", "new", "Order", true, false},
		{"method", "ensure_lines_bounded", "Order", false, false},
		{"func", "helper", "", true, true},
	}
	if len(ord.Declarations) != len(wantDecls) {
		t.Fatalf("src/order.rs decls (%d): %+v", len(ord.Declarations), ord.Declarations)
	}
	for i, w := range wantDecls {
		d := ord.Declarations[i]
		if d.Kind != w.kind || d.Name != w.name || d.Owner != w.owner || d.Exported != w.exported || d.Generic != w.generic {
			t.Errorf("decl[%d] = %+v, want %+v", i, d, w)
		}
	}
	var calls []string
	for _, c := range ord.Calls {
		calls = append(calls, c.EnclosingOwner+"."+c.Enclosing+"->"+c.Callee)
	}
	for _, wantCall := range []string{"Order.new->ensure_lines_bounded", "Order.new->Ok"} {
		if !slices.Contains(calls, wantCall) {
			t.Errorf("calls %v missing %q", calls, wantCall)
		}
	}
	for _, c := range ord.Calls {
		if c.Callee == "test_only_helper" {
			t.Errorf("call inside #[cfg(test)] leaked into production Calls: %+v", c)
		}
	}

	wantTests := []conformance.DeclaredTest{
		{Name: "creates_order", Module: "tests", Generic: false},
		{Name: "async_creates_order", Module: "tests", Generic: false},
		{Name: "generic_test", Module: "tests::nested", Generic: true},
	}
	if len(ord.DeclaredTests) != len(wantTests) {
		t.Fatalf("src/order.rs DeclaredTests = %+v, want %d", ord.DeclaredTests, len(wantTests))
	}
	for i, w := range wantTests {
		got := ord.DeclaredTests[i]
		if got.Name != w.Name || got.Module != w.Module || got.Generic != w.Generic || got.StartLine <= 0 {
			t.Errorf("test[%d] = %+v, want %+v", i, got, w)
		}
	}

	onlyTests := facts["src/only_tests.rs"]
	if len(onlyTests.Imports) != 0 || len(onlyTests.Declarations) != 0 || len(onlyTests.Calls) != 0 {
		t.Fatalf("#![cfg(test)] leaked into production facts: %+v", onlyTests)
	}
	if len(onlyTests.DeclaredTests) != 1 || onlyTests.DeclaredTests[0].Name != "top_level_in_cfg_test_file" || onlyTests.DeclaredTests[0].Module != "" {
		t.Fatalf("src/only_tests.rs DeclaredTests = %+v", onlyTests.DeclaredTests)
	}

	integ := facts["tests/integration_test.rs"]
	if len(integ.DeclaredTests) != 1 || integ.DeclaredTests[0].Name != "integrates_order" || integ.DeclaredTests[0].Module != "" {
		t.Fatalf("tests/integration_test.rs DeclaredTests = %+v", integ.DeclaredTests)
	}
}

func TestStandaloneTestFunctionsExcludedFromProductionFacts(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/domain.rs": `pub fn domain_op() {}

#[test]
fn reads_fixture() {
    use std::fs;
    let _ = fs::read_to_string("fixture");
    let _ = std::fs::read_to_string("fixture");
    domain_op();
}

#[tokio::test]
async fn async_fixture() {
    let _ = std::env::var("X");
}
`,
	})

	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls)
	dom := facts["src/domain.rs"]

	if len(dom.Imports) != 0 {
		t.Errorf("standalone test function imports leaked into production Imports: %+v", dom.Imports)
	}
	if len(dom.Declarations) != 1 || dom.Declarations[0].Kind != "func" || dom.Declarations[0].Name != "domain_op" {
		t.Errorf("production Declarations = %+v, want only domain_op", dom.Declarations)
	}
	if len(dom.Calls) != 0 {
		t.Errorf("standalone test function calls leaked into production Calls: %+v", dom.Calls)
	}

	wantTests := []string{"reads_fixture", "async_fixture"}
	if len(dom.DeclaredTests) != len(wantTests) {
		t.Fatalf("DeclaredTests = %+v, want %d", dom.DeclaredTests, len(wantTests))
	}
	for i, wantName := range wantTests {
		got := dom.DeclaredTests[i]
		if got.Name != wantName || got.Module != "" {
			t.Errorf("DeclaredTests[%d] = %+v, want {Name:%q Module:\"\"}", i, got, wantName)
		}
	}
}

func TestCfgPredicatesAndNonFunctionCalls(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/domain.rs": `pub const fn helper() -> usize { 1 }
pub const N: usize = helper();
pub static S: usize = helper();

pub fn outer() {
    struct Local;
    impl Local {
        fn run() {
            let _ = helper();
        }
    }
    let _ = Local;
}

#[cfg(/* comment */ test)]
fn comment_cfg_test() {
    let _ = std::fs::read("x");
}

#[cfg(not(not(test)))]
fn double_neg_test() {
    let _ = std::env::var("X");
}

#[cfg_attr(not(test), cfg(test))]
fn cfg_attr_excluded_in_prod() {
    let _ = std::process::Command::new("ls");
}

#[cfg(not(test))]
#[test]
fn never_runs() {}

#[cfg(any())]
#[test]
fn impossible() {}

#[cfg_attr(test, test)]
fn conditional_test() {}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls)
	dom := facts["src/domain.rs"]

	if len(dom.Imports) != 0 {
		t.Errorf("cfg predicates leaked imports: %+v", dom.Imports)
	}
	if len(dom.DeclaredTests) != 1 || dom.DeclaredTests[0].Name != "conditional_test" {
		t.Errorf("DeclaredTests = %+v, want only [conditional_test]", dom.DeclaredTests)
	}
	callsByOwner := map[string]int{}
	for _, c := range dom.Calls {
		if c.Callee == "helper" {
			callsByOwner[c.EnclosingOwner+":"+c.Enclosing]++
		}
	}
	if callsByOwner[":N"] != 1 || callsByOwner[":S"] != 1 || callsByOwner["Local:run"] != 1 {
		t.Errorf("helper calls = %+v, want :N, :S, Local:run", callsByOwner)
	}
}
