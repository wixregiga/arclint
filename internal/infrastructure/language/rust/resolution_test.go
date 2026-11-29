package rust

import (
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func findField(decls []conformance.Declaration, owner, name string) (conformance.Declaration, bool) {
	for _, d := range decls {
		if d.Kind == "field" && d.Owner == owner && d.Name == name {
			return d, true
		}
	}
	return conformance.Declaration{}, false
}

func findDecl(decls []conformance.Declaration, kind, owner, name string) (conformance.Declaration, bool) {
	for _, d := range decls {
		if d.Kind == kind && d.Owner == owner && d.Name == name {
			return d, true
		}
	}
	return conformance.Declaration{}, false
}

func findCall(calls []conformance.Call, owner, enclosing, callee string) (conformance.Call, bool) {
	for _, c := range calls {
		if c.EnclosingOwner == owner && c.Enclosing == enclosing && c.Callee == callee {
			return c, true
		}
	}
	return conformance.Call{}, false
}

func TestFieldTypesAndResolvedCalls(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "shop"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": `pub mod order;
pub mod repo;
pub mod service;
`,
		"src/order.rs": `pub struct OrderId(pub String);
pub struct OrderLine(pub String);

pub type AliasedId = OrderId;

pub enum Status {
    Draft,
    Active(String),
}

pub struct Order<'a, T> {
    pub id: &'a AliasedId,
    opt_id: Option<OrderId>,
    lines: Vec<OrderLine>,
    callback: fn(OrderLine) -> bool,
    status: Status,
    extra: T,
}

impl<'a, T> Order<'a, T> {
    pub fn create(id: &'a AliasedId, extra: T) -> Result<Self, String> {
        let mut o = Self {
            id,
            opt_id: Some(OrderId("x".to_owned())),
            lines: Vec::new(),
            callback: always_ok,
            status: Status::Active("go".to_owned()),
            extra,
        };
        o.ensure_valid()?;
        let _ = o.save_bad(crate::repo::OrderRepository::save);
        Ok(o)
    }

    fn ensure_valid(&self) -> Result<(), String> {
        Ok(())
    }

    pub fn call_repo(&self, repo: &dyn crate::repo::OrderRepository) -> Result<(), String> {
        repo.save(self)
    }

    pub fn call_generic_repo<R>(&self, repo: &R) -> Result<(), String>
    where
        R: crate::repo::OrderRepository,
    {
        <R as crate::repo::OrderRepository>::save(repo, self)
    }
}

fn always_ok(_: OrderLine) -> bool { true }
`,
		"src/repo.rs": `pub trait Store {
    fn put(&self);
}

pub trait OrderRepository: Store {
    fn save<T>(&self, order: &crate::order::Order<'_, T>) -> Result<(), String>;
}
`,
		"src/service.rs": `use std::sync::Arc;
use crate::order::OrderLine;
use crate::repo::OrderRepository;

pub struct AppService<R: OrderRepository> {
    repo: Arc<dyn OrderRepository>,
    generic_repo: R,
    held_line: Option<OrderLine>,
}

impl<R: OrderRepository> AppService<R> {
    pub fn execute(&self) {
        self.repo.put();
        self.generic_repo.put();
    }
}
`,
	})

	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls, rule.FactFieldTypes)
	ord := facts["src/order.rs"]
	if !ord.FieldTypesAvailable || !ord.ResolvedCallsAvailable {
		t.Fatalf("resolution flags missing: %+v", ord)
	}

	// Field id: &'a AliasedId -> follows ref + type alias to OrderId.
	if f, ok := findField(ord.Declarations, "Order", "id"); !ok || !f.Type.Declares("src/order.rs", "OrderId") {
		t.Errorf("Order.id Type = %+v, want OrderId in src/order.rs", f.Type)
	}
	// Field opt_id: Option<OrderId> -> unwraps Option in Type and Holds.
	if f, ok := findField(ord.Declarations, "Order", "opt_id"); !ok || !f.Type.Declares("src/order.rs", "OrderId") {
		t.Errorf("Order.opt_id Type = %+v, want OrderId", f.Type)
	}
	// Field lines: Vec<OrderLine> -> Type is std::Vec, Holds includes OrderLine.
	if f, ok := findField(ord.Declarations, "Order", "lines"); !ok || f.Type.Name != "Vec" || len(f.Holds) < 2 || !f.Holds[1].Declares("src/order.rs", "OrderLine") {
		t.Errorf("Order.lines Type/Holds = %+v / %+v", f.Type, f.Holds)
	}
	// Field callback: fn(OrderLine) -> bool -> Local, Holds must NOT include OrderLine.
	if f, ok := findField(ord.Declarations, "Order", "callback"); !ok || f.Type.Resolution != conformance.ResolutionLocal || len(f.Holds) != 0 {
		t.Errorf("Order.callback = %+v, want Local with empty Holds", f)
	}
	// Field extra: unconstrained type param T -> ResolutionUndetermined with non-empty Reason.
	if f, ok := findField(ord.Declarations, "Order", "extra"); !ok || f.Type.Resolution != conformance.ResolutionUndetermined || f.Type.Reason == "" {
		t.Errorf("Order.extra = %+v, want undetermined with reason", f)
	}

	// Method create returns Result<Self, String> -> Type unwraps Result + Self to Order.
	if m, ok := findDecl(ord.Declarations, "method", "Order", "create"); !ok || !m.Type.Declares("src/order.rs", "Order") {
		t.Errorf("Order::create Type = %+v, want Order", m.Type)
	}
	// Method ensure_valid returns Result<(), String> -> Local "()".
	if m, ok := findDecl(ord.Declarations, "method", "Order", "ensure_valid"); !ok || m.Type.Resolution != conformance.ResolutionLocal {
		t.Errorf("Order::ensure_valid Type = %+v, want Local", m.Type)
	}

	// Call o.ensure_valid() inside Order::create -> Target declared Order.ensure_valid, Receiver Order.
	if c, ok := findCall(ord.Calls, "Order", "create", "ensure_valid"); !ok || !c.Target.Declares("src/order.rs", "Order") || c.Target.Name != "ensure_valid" || !c.Receiver.Declares("src/order.rs", "Order") {
		t.Errorf("o.ensure_valid() = %+v", c)
	}
	// Call Status::Active(...) -> enum variant resolves to Status.
	if c, ok := findCall(ord.Calls, "Order", "create", "Active"); !ok || !c.Target.Declares("src/order.rs", "Status") {
		t.Errorf("Status::Active = %+v", c)
	}
	// Call repo.save(...) in Order::call_repo -> Target & Receiver reach OrderRepository.
	if c, ok := findCall(ord.Calls, "Order", "call_repo", "save"); !ok || !c.Target.Declares("src/repo.rs", "OrderRepository") || !c.Receiver.Declares("src/repo.rs", "OrderRepository") {
		t.Errorf("repo.save = %+v", c)
	}
	// Qualified <R as OrderRepository>::save -> Target reaches OrderRepository.save.
	if c, ok := findCall(ord.Calls, "Order", "call_generic_repo", "save"); !ok || !c.Target.Declares("src/repo.rs", "OrderRepository") {
		t.Errorf("<R as OrderRepository>::save = %+v", c)
	}

	svc := facts["src/service.rs"]
	// AppService.repo (Arc<dyn OrderRepository>) -> Holds reaches OrderRepository.
	if f, ok := findField(svc.Declarations, "AppService", "repo"); !ok || len(f.Holds) == 0 || !f.Holds[0].Declares("src/repo.rs", "OrderRepository") {
		t.Errorf("AppService.repo = %+v, want OrderRepository", f)
	}
	// Promoted supertrait call self.repo.put() and self.generic_repo.put() -> Receiver OrderRepository, Target Store.put.
	for _, callee := range []string{"put"} {
		found := 0
		for _, c := range svc.Calls {
			if c.Callee == callee && c.Receiver.Declares("src/repo.rs", "OrderRepository") && c.Target.Declares("src/repo.rs", "Store") {
				found++
			}
		}
		if found != 2 {
			t.Errorf("supertrait put calls resolved = %d, want 2; calls=%+v", found, svc.Calls)
		}
	}

	// Ensure a parse failure reports ParseFailure honestly without claiming FieldTypesAvailable.
	badRoot, badFiles := writeFiles(t, map[string]string{
		"src/broken.rs": `pub struct Broken {`,
	})
	badFacts := produceFacts(t, badRoot, badFiles, rule.FactDeclarations, rule.FactFieldTypes, rule.FactResolvedCalls)
	bf := badFacts["src/broken.rs"]
	if bf.ParseFailure == "" || bf.DeclarationsAvailable || bf.FieldTypesAvailable || !strings.Contains(bf.ParseFailure, "syntax error") {
		t.Errorf("broken parse facts = %+v", bf)
	}
}

func TestSuperImportContainersIfBranchesAndStdCollectionsResolve(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "sample"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": "pub mod role;\n",
		"src/role/mod.rs": `pub mod item;
pub mod role;
pub mod role_id;

pub use item::Item;
pub use role::Role;
pub use role_id::RoleID;
`,
		"src/role/role_id.rs": `pub struct RoleID;
impl RoleID {
    pub fn create() -> Self { RoleID }
}
`,
		"src/role/item.rs": `pub struct Item;
impl Item {
    pub fn matches(&self, want: &str) -> bool { !want.is_empty() }
    pub fn check(&self) -> bool { true }
}
`,
		"src/role/role.rs": `use std::collections::HashSet;
use super::{Item, RoleID};

pub struct Role {
    pub id: RoleID,
    items: Vec<Item>,
}

impl Role {
    pub fn new(id: RoleID) -> Self {
        let _ = RoleID::create();
        Self { id, items: Vec::new() }
    }

    pub fn scan(&self, want: &str, opt: Option<usize>) -> Result<(), String> {
        let mut seen = HashSet::with_capacity(self.items.len());
        seen.insert(want);
        for item in &self.items {
            if item.matches(want) {
                return Ok(());
            }
        }
        let _ = self.items.iter().position(|item| item.matches(want));
        if let Some(idx) = opt {
            let _ = self.items[idx].check();
        }
        let _ = opt.is_some_and(|i| self.items[i].check());
        Err(String::new())
    }
}
`,
	})

	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls, rule.FactFieldTypes)
	rf := facts["src/role/role.rs"]
	if f, ok := findField(rf.Declarations, "Role", "id"); !ok || !f.Type.Declares("src/role/role_id.rs", "RoleID") {
		t.Errorf("Role.id Type = %+v, want src/role/role_id.rs RoleID", f.Type)
	}
	if c, ok := findCall(rf.Calls, "Role", "new", "create"); !ok || !c.Target.Declares("src/role/role_id.rs", "RoleID") {
		t.Errorf("RoleID::create() = %+v", c)
	}
	for _, tc := range []struct {
		callee   string
		resolved int
		undet    int
	}{
		{"matches", 1, 1},
		{"check", 2, 0},
		{"Ok", 1, 0},
		{"Err", 1, 0},
		{"insert", 0, 1},
	} {
		gotResolved, gotUndet := 0, 0
		for _, c := range rf.Calls {
			if c.Callee != tc.callee {
				continue
			}
			if c.Target.Resolution == conformance.ResolutionUndetermined {
				gotUndet++
			} else {
				gotResolved++
			}
		}
		if gotResolved != tc.resolved || gotUndet != tc.undet {
			t.Errorf("%s calls: resolved=%d undet=%d, want resolved=%d undet=%d; all=%+v",
				tc.callee, gotResolved, gotUndet, tc.resolved, tc.undet, rf.Calls)
		}
	}
}

func TestUndeterminedReceiverDoesNotGuessStdlib(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub fn drive() {
    let x = unknown_val();
    let _ = x.get();
    let _ = x.read();
    let _ = x.clone();
    let _ = x.unwrap();
    let _ = x.iter();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]
	for _, callee := range []string{"get", "read", "clone", "unwrap", "iter"} {
		c, ok := findCall(lib.Calls, "", "drive", callee)
		if !ok {
			t.Fatalf("missing call %s", callee)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("%s on undetermined receiver = %+v, want ResolutionUndetermined", callee, c.Target)
		}
	}
}

func TestGenericRepoAndCustomWrapperNotShadowedByStd(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub struct Order;
pub struct Option<T>(pub T);

pub struct Repo<T> {
    item: T,
}

impl<T> Repo<T> {
    pub fn get(&self) -> &T { &self.item }
    pub fn read(&self) -> &T { &self.item }
}

pub struct Holder {
    repo: Repo<Order>,
    wrapped: Option<Order>,
}

impl Holder {
    pub fn run(&self) {
        let _ = self.repo.get();
        let _ = self.repo.read();
    }
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls, rule.FactFieldTypes)
	lib := facts["src/lib.rs"]

	// Custom generic Repo<Order> must NOT be unwrapped as std wrapper, and Hold.wrapped (custom Option) must stay Option.
	if f, ok := findField(lib.Declarations, "Holder", "repo"); !ok || !f.Type.Declares("src/lib.rs", "Repo") {
		t.Errorf("Holder.repo Type = %+v, want Repo", f.Type)
	}
	if f, ok := findField(lib.Declarations, "Holder", "wrapped"); !ok || !f.Type.Declares("src/lib.rs", "Option") {
		t.Errorf("Holder.wrapped Type = %+v, want local Option (not unwrapped std::Option)", f.Type)
	}
	for _, callee := range []string{"get", "read"} {
		c, ok := findCall(lib.Calls, "Holder", "run", callee)
		if !ok || !c.Target.Declares("src/lib.rs", "Repo") || c.Target.Name != callee {
			t.Errorf("repo.%s() = %+v, want Repo::%s", callee, c, callee)
		}
	}
}

func TestUnobservedDeclaredMethodIsUndetermined(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `#[derive(Clone)]
pub struct Token;

impl Token {
    pub fn copy_self(&self) {
        let _ = self.clone();
        let _ = self.generated_only();
    }
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]
	for _, callee := range []string{"clone", "generated_only"} {
		c, ok := findCall(lib.Calls, "Token", "copy_self", callee)
		if !ok {
			t.Fatalf("missing call %s", callee)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("Token.%s() = %+v, want ResolutionUndetermined", callee, c.Target)
		}
	}
}

func TestExternalCallsAndFieldsRespectUnresolvedIsUndetermined(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `use std::collections::HashSet;

pub trait Ext {
    fn custom(&self);
}

pub fn run(mut vec: Vec<i32>, ext: std::time::Duration) {
    vec.push(1);
    let _ = vec.pop().unwrap_or(0);
    vec.custom();
    let _ = [1, 2].len();
    let _ = ext.inner.check();
    HashSet::with_capacity(4).insert(1);
    let _ = ::bare();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	if c, ok := findCall(lib.Calls, "", "run", "push"); !ok || c.Target.Resolution != conformance.ResolutionExternal {
		t.Errorf("vec.push() = %+v, want ResolutionExternal", c.Target)
	}
	if c, ok := findCall(lib.Calls, "", "run", "with_capacity"); !ok || c.Target.Resolution != conformance.ResolutionExternal {
		t.Errorf("HashSet::with_capacity() = %+v, want ResolutionExternal", c.Target)
	}
	for _, callee := range []string{"unwrap_or", "custom", "len", "check", "insert", "bare"} {
		c, ok := findCall(lib.Calls, "", "run", callee)
		if !ok {
			t.Fatalf("missing call %s", callee)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("%s target = %+v, want ResolutionUndetermined", callee, c.Target)
		}
	}
}

func TestInlineModUseScopesAreIsolated(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub mod x;
pub mod y;

pub mod a {
    use crate::x::Alpha as Target;
    pub struct Holder {
        pub field: Target,
    }
    pub fn make() {
        Target::build();
    }
}

pub mod b {
    use crate::y::Beta as Target;
    pub struct Holder {
        pub field: Target,
    }
    pub fn make() {
        Target::build();
    }
}
`,
		"src/x.rs": `pub struct Alpha;
impl Alpha {
    pub fn build() {}
}
`,
		"src/y.rs": `pub struct Beta;
impl Beta {
    pub fn build() {}
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls, rule.FactFieldTypes)
	lib := facts["src/lib.rs"]

	var gotFields []conformance.Reference
	for _, d := range lib.Declarations {
		if d.Kind == "field" && d.Owner == "Holder" && d.Name == "field" {
			gotFields = append(gotFields, d.Type)
		}
	}
	if len(gotFields) != 2 || !gotFields[0].Declares("src/x.rs", "Alpha") || !gotFields[1].Declares("src/y.rs", "Beta") {
		t.Errorf("inline mod fields = %+v, want [src/x.rs:Alpha, src/y.rs:Beta]", gotFields)
	}

	var gotCalls []conformance.Reference
	for _, c := range lib.Calls {
		if c.Enclosing == "make" && c.Callee == "build" {
			gotCalls = append(gotCalls, c.Target)
		}
	}
	if len(gotCalls) != 2 || !gotCalls[0].Declares("src/x.rs", "Alpha") || !gotCalls[1].Declares("src/y.rs", "Beta") {
		t.Errorf("inline mod build calls = %+v, want [src/x.rs:Alpha::build, src/y.rs:Beta::build]", gotCalls)
	}
}

func TestUndeclaredSingleLetterNotAssumedTypeParam(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub struct Bad {
    pub f: X,
}

pub struct Good<Elem> {
    pub f: Elem,
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactFieldTypes)
	lib := facts["src/lib.rs"]

	bad, ok := findField(lib.Declarations, "Bad", "f")
	if !ok || bad.Type.Resolution != conformance.ResolutionUndetermined || !strings.Contains(bad.Type.Reason, "neither declared") {
		t.Errorf("Bad.f = %+v, want undetermined with neither declared", bad.Type)
	}
	good, ok := findField(lib.Declarations, "Good", "f")
	if !ok || good.Type.Resolution != conformance.ResolutionUndetermined || !strings.Contains(good.Type.Reason, "unconstrained type parameter") {
		t.Errorf("Good.f = %+v, want undetermined unconstrained type parameter", good.Type)
	}
}

func TestBinaryCrateRelativeCallResolvesToBinaryNotLibrary(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": "[package]\nname = \"demo\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"src/lib.rs": "pub fn helper() {}\n",
		"src/main.rs": `pub fn helper() {}

fn main() {
    crate::helper();
    demo::helper();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	mainFile := facts["src/main.rs"]

	var crateRef, demoRef conformance.Reference
	for _, c := range mainFile.Calls {
		if c.Enclosing != "main" || c.Callee != "helper" {
			continue
		}
		switch c.Line {
		case 4:
			crateRef = c.Target
		case 5:
			demoRef = c.Target
		}
	}
	if !crateRef.Declares("src/main.rs", "helper") {
		t.Errorf("crate::helper target = %+v, want src/main.rs:helper", crateRef)
	}
	if !demoRef.Declares("src/lib.rs", "helper") {
		t.Errorf("demo::helper target = %+v, want src/lib.rs:helper", demoRef)
	}
}
