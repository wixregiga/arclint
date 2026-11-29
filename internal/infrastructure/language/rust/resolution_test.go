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

func TestInlineModSameNamedTypesKeepDistinctFieldsAndMethods(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub struct RealRepo;
impl RealRepo {
    pub fn save(&self) {}
}

pub struct SafeStore;
impl SafeStore {
    pub fn save(&self) {}
}

pub trait LeftBase {
    fn ping(&self);
}

pub trait RightBase {
    fn ping(&self);
}

pub mod left {
    pub trait Store: super::LeftBase {}

    pub struct Holder {
        pub repo: super::RealRepo,
    }

    impl Holder {
        pub fn self_call(&self) {
            self.repo.save();
        }
        pub fn clone_holder(&self) -> Self {
            Holder { repo: super::RealRepo }
        }
        pub fn get_repo(&self) -> &super::RealRepo {
            &self.repo
        }
    }

    pub fn create(repo: super::RealRepo) -> Holder {
        Holder { repo }
    }
}

pub mod right {
    pub trait Store: super::RightBase {}

    pub struct Holder {
        pub repo: super::SafeStore,
    }

    impl Holder {
        pub fn self_call(&self) {
            self.repo.save();
        }
        pub fn clone_holder(&self) -> Self {
            Holder { repo: super::SafeStore }
        }
        pub fn get_repo(&self) -> &super::SafeStore {
            &self.repo
        }
    }

    pub fn create(repo: super::SafeStore) -> Holder {
        Holder { repo }
    }
}

pub fn drive<L: left::Store, R: right::Store>(
    left_holder: left::Holder,
    right_holder: right::Holder,
    l_store: &L,
    r_store: &R,
) {
    left_holder.repo.save();
    right_holder.repo.save();
    left_holder.clone_holder().repo.save();
    right_holder.clone_holder().repo.save();
    left_holder.get_repo().save();
    right_holder.get_repo().save();
    left::create(RealRepo).repo.save();
    right::create(SafeStore).repo.save();
    l_store.ping();
    r_store.ping();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls, rule.FactFieldTypes)
	lib := facts["src/lib.rs"]

	var holderFields []conformance.Reference
	for _, d := range lib.Declarations {
		if d.Kind == "field" && d.Owner == "Holder" && d.Name == "repo" {
			holderFields = append(holderFields, d.Type)
		}
	}
	if len(holderFields) != 2 || !holderFields[0].Declares("src/lib.rs", "RealRepo") || !holderFields[1].Declares("src/lib.rs", "SafeStore") {
		t.Fatalf("Holder.repo fields = %+v, want [RealRepo, SafeStore]", holderFields)
	}

	var selfSaveOwners []string
	for _, c := range lib.Calls {
		if c.EnclosingOwner == "Holder" && c.Enclosing == "self_call" && c.Callee == "save" {
			if !c.Target.Declares("src/lib.rs", c.Target.Owner) || c.Target.Name != "save" {
				t.Fatalf("Holder::self_call save = %+v", c)
			}
			selfSaveOwners = append(selfSaveOwners, c.Target.Owner)
		}
	}
	if len(selfSaveOwners) != 2 || selfSaveOwners[0] != "RealRepo" || selfSaveOwners[1] != "SafeStore" {
		t.Errorf("Holder::self_call save owners = %v, want [RealRepo SafeStore]", selfSaveOwners)
	}

	var driveSaves []conformance.Call
	var drivePings []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing != "drive" {
			continue
		}
		switch c.Callee {
		case "save":
			driveSaves = append(driveSaves, c)
		case "ping":
			drivePings = append(drivePings, c)
		}
	}
	wantSaveOwners := []string{
		"RealRepo", "SafeStore",
		"RealRepo", "SafeStore",
		"RealRepo", "SafeStore",
		"RealRepo", "SafeStore",
	}
	if len(driveSaves) != len(wantSaveOwners) {
		t.Fatalf("drive save count = %d, want %d; calls=%+v", len(driveSaves), len(wantSaveOwners), driveSaves)
	}
	for i, wantOwner := range wantSaveOwners {
		got := driveSaves[i]
		if !got.Target.Declares("src/lib.rs", wantOwner) || got.Target.Name != "save" {
			t.Errorf("drive save[%d] (line %d) target = %+v, want %s::save", i, got.Line, got.Target, wantOwner)
		}
	}
	wantPingOwners := []string{"LeftBase", "RightBase"}
	if len(drivePings) != len(wantPingOwners) {
		t.Fatalf("drive ping count = %d, want %d; calls=%+v", len(drivePings), len(wantPingOwners), drivePings)
	}
	for i, wantOwner := range wantPingOwners {
		got := drivePings[i]
		if !got.Target.Declares("src/lib.rs", wantOwner) || got.Target.Name != "ping" {
			t.Errorf("drive ping[%d] (line %d) target = %+v, want %s::ping", i, got.Line, got.Target, wantOwner)
		}
	}
}

func TestUntypedClosureParamsShadowOuterBindings(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub trait OrderRepository {
    fn save(&self);
}

pub struct Item;
impl Item {
    pub fn save(&self) {}
}

pub fn run(repo: &dyn OrderRepository, items: &[Item]) {
    items.iter().for_each(|repo| repo.save());
    items.iter().for_each(|mut repo| repo.save());
    items.iter().for_each(|&repo| repo.save());
    items.iter().enumerate().for_each(|(_, repo)| repo.save());
    let _typed = |repo: &dyn OrderRepository| repo.save();
    repo.save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	var saves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "run" && c.Callee == "save" {
			saves = append(saves, c)
		}
	}
	if len(saves) != 6 {
		t.Fatalf("save call count = %d, want 6; calls=%+v", len(saves), saves)
	}
	for i := 0; i < 4; i++ {
		if saves[i].Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("untyped closure save[%d] (line %d) target = %+v, want ResolutionUndetermined", i, saves[i].Line, saves[i].Target)
		}
	}
	for i := 4; i < 6; i++ {
		if !saves[i].Target.Declares("src/lib.rs", "OrderRepository") || saves[i].Target.Name != "save" {
			t.Errorf("typed/outer save[%d] (line %d) target = %+v, want OrderRepository::save", i, saves[i].Line, saves[i].Target)
		}
	}
}

func TestTryUnwrapsResultSelfToDeclaredType(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub struct Tenant;

impl Tenant {
    pub fn new() -> Result<Self, String> {
        Ok(Tenant)
    }

    pub fn offer(&self) {}
}

pub fn run() -> Result<(), String> {
    let t = Tenant::new()?;
    t.offer();
    Ok(())
}

pub fn run_unwrap() {
    let t = Tenant::new().unwrap();
    t.offer();
    let raw = Tenant::new();
    let _ = raw.is_ok();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	for _, fnName := range []string{"run", "run_unwrap"} {
		c, ok := findCall(lib.Calls, "", fnName, "offer")
		if !ok {
			t.Fatalf("%s missing offer() call", fnName)
		}
		if !c.Target.Declares("src/lib.rs", "Tenant") || c.Target.Name != "offer" {
			t.Errorf("%s t.offer() Target = %+v, want Tenant::offer", fnName, c.Target)
		}
		if !c.Receiver.Declares("src/lib.rs", "Tenant") {
			t.Errorf("%s t.offer() Receiver = %+v, want Tenant", fnName, c.Receiver)
		}
	}

	rawCall, ok := findCall(lib.Calls, "", "run_unwrap", "is_ok")
	if !ok {
		t.Fatal("run_unwrap missing is_ok() call")
	}
	if rawCall.Target.Resolution != conformance.ResolutionExternal || rawCall.Target.Package != "std" || rawCall.Target.Owner != "Result" || rawCall.Target.Name != "is_ok" {
		t.Errorf("raw.is_ok() Target = %+v, want External(std, Result, is_ok)", rawCall.Target)
	}
	if rawCall.Receiver.Resolution != conformance.ResolutionExternal || rawCall.Receiver.Package != "std" || rawCall.Receiver.Name != "Result" {
		t.Errorf("raw.is_ok() Receiver = %+v, want External(std, '', Result)", rawCall.Receiver)
	}
}

func TestStaticAndConstReceiversResolveDeclaredType(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `use std::sync::atomic::{AtomicU64, Ordering};

static SEQ: AtomicU64 = AtomicU64::new(1);

pub struct Repo;
impl Repo {
    pub fn save(&self) {}
}

static GLOBAL_REPO: Repo = Repo;

pub fn drive() {
    let _ = SEQ.fetch_add(1, Ordering::Relaxed);
    GLOBAL_REPO.save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	fetch, ok := findCall(lib.Calls, "", "drive", "fetch_add")
	if !ok {
		t.Fatal("missing SEQ.fetch_add call")
	}
	if fetch.Receiver.Resolution != conformance.ResolutionExternal || fetch.Receiver.Package != "std::sync::atomic" || fetch.Receiver.Name != "AtomicU64" {
		t.Errorf("SEQ.fetch_add Receiver = %+v, want External(std::sync::atomic, '', AtomicU64)", fetch.Receiver)
	}
	if fetch.Target.Resolution != conformance.ResolutionExternal || fetch.Target.Package != "std::sync::atomic" || fetch.Target.Owner != "AtomicU64" || fetch.Target.Name != "fetch_add" {
		t.Errorf("SEQ.fetch_add Target = %+v, want External(std::sync::atomic, AtomicU64, fetch_add)", fetch.Target)
	}

	save, ok := findCall(lib.Calls, "", "drive", "save")
	if !ok {
		t.Fatal("missing GLOBAL_REPO.save call")
	}
	if !save.Receiver.Declares("src/lib.rs", "Repo") {
		t.Errorf("GLOBAL_REPO.save Receiver = %+v, want Declared(src/lib.rs, Repo)", save.Receiver)
	}
	if !save.Target.Declares("src/lib.rs", "Repo") || save.Target.Name != "save" {
		t.Errorf("GLOBAL_REPO.save Target = %+v, want Declared(src/lib.rs, Repo, save)", save.Target)
	}
}

func TestConditionalPatternBindingsStayScopedToBranch(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub trait Repository {
    fn save(&self);
}

pub struct Widget;
impl Widget {
    pub fn save(&self) {}
}

pub fn run(repo: &dyn Repository, opt: Option<Widget>) {
    if let Some(repo) = opt {
        repo.save();
    } else {
        repo.save();
    }
    while let Some(repo) = opt {
        repo.save();
    }
    repo.save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	var saves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "run" && c.Callee == "save" {
			saves = append(saves, c)
		}
	}
	wantOwners := []string{"Widget", "Repository", "Widget", "Repository"}
	if len(saves) != len(wantOwners) {
		t.Fatalf("save count = %d, want %d; calls=%+v", len(saves), len(wantOwners), saves)
	}
	for i, wantOwner := range wantOwners {
		if !saves[i].Target.Declares("src/lib.rs", wantOwner) || saves[i].Target.Name != "save" {
			t.Errorf("conditional save[%d] (line %d) Target = %+v, want %s::save", i, saves[i].Line, saves[i].Target, wantOwner)
		}
	}
}

func TestMatchArmPatternBindingsShadowOuterVariables(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub trait Repository {
    fn save(&self);
    fn ready(&self) -> bool;
}

pub struct Widget;
impl Widget {
    pub fn save(&self) {}
    pub fn ready(&self) -> bool { true }
}

pub struct MyErr;
impl MyErr {
    pub fn save(&self) {}
}

pub enum UnknownOpt {
    Some(Widget),
    None,
}

pub fn run(
    repo: &dyn Repository,
    opt: Option<Widget>,
    unknown_opt: UnknownOpt,
    res: Result<&dyn Repository, MyErr>,
) {
    match opt {
        Some(repo) if repo.ready() => repo.save(),
        None => repo.save(),
    }
    match unknown_opt {
        UnknownOpt::Some(repo) => repo.save(),
        UnknownOpt::None => {}
    }
    match res {
        Ok(_) => {}
        Err(repo) => repo.save(),
    }
    repo.save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	ready, ok := findCall(lib.Calls, "", "run", "ready")
	if !ok {
		t.Fatal("missing match guard ready() call")
	}
	if !ready.Target.Declares("src/lib.rs", "Widget") || ready.Target.Name != "ready" {
		t.Errorf("match guard repo.ready() Target = %+v, want Widget::ready", ready.Target)
	}

	var saves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "run" && c.Callee == "save" {
			saves = append(saves, c)
		}
	}
	if len(saves) != 5 {
		t.Fatalf("match save count = %d, want 5; calls=%+v", len(saves), saves)
	}
	for _, tc := range []struct {
		idx   int
		owner string
		undet bool
	}{
		{0, "Widget", false},
		{1, "Repository", false},
		{2, "", true},
		{3, "MyErr", false},
		{4, "Repository", false},
	} {
		got := saves[tc.idx]
		if tc.undet {
			if got.Target.Resolution != conformance.ResolutionUndetermined {
				t.Errorf("match save[%d] (line %d) Target = %+v, want ResolutionUndetermined", tc.idx, got.Line, got.Target)
			}
			continue
		}
		if !got.Target.Declares("src/lib.rs", tc.owner) || got.Target.Name != "save" {
			t.Errorf("match save[%d] (line %d) Target = %+v, want %s::save", tc.idx, got.Line, got.Target, tc.owner)
		}
	}
}

func TestLocalCallableShadowsModuleFunction(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub trait Repository {
    fn save(&self);
}

pub struct Widget;
impl Widget {
    pub fn save(&self) {}
}

pub fn make() -> Box<dyn Repository> {
    unimplemented!()
}

pub fn shadowed_param(make: fn() -> Widget) {
    let value = make();
    value.save();
}

pub fn shadowed_local() {
    let make = || Widget;
    let value = make();
    value.save();
}

pub fn unshadowed() {
    let value = make();
    value.save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	for _, fnName := range []string{"shadowed_param", "shadowed_local"} {
		mk, ok := findCall(lib.Calls, "", fnName, "make")
		if !ok {
			t.Fatalf("%s missing make() call", fnName)
		}
		if mk.Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("%s make() Target = %+v, want ResolutionUndetermined", fnName, mk.Target)
		}
		sv, ok := findCall(lib.Calls, "", fnName, "save")
		if !ok {
			t.Fatalf("%s missing save() call", fnName)
		}
		if sv.Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("%s value.save() Target = %+v, want ResolutionUndetermined", fnName, sv.Target)
		}
	}

	mk, ok := findCall(lib.Calls, "", "unshadowed", "make")
	if !ok {
		t.Fatal("unshadowed missing make() call")
	}
	if !mk.Target.Declares("src/lib.rs", "make") || mk.Target.Owner != "" {
		t.Errorf("unshadowed make() Target = %+v, want src/lib.rs:make", mk.Target)
	}
	sv, ok := findCall(lib.Calls, "", "unshadowed", "save")
	if !ok {
		t.Fatal("unshadowed missing save() call")
	}
	if !sv.Target.Declares("src/lib.rs", "Repository") || sv.Target.Name != "save" {
		t.Errorf("unshadowed value.save() Target = %+v, want Repository::save", sv.Target)
	}
}

func TestBlockLocalUsesStayScopedToEnclosingBlock(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub mod alt;
pub mod repo;
pub mod ui;

use crate::ui::Widget as Thing;

pub fn uses_module_alias_before(thing: &Thing) {
    thing.save();
}

pub fn local_use_fn() {
    use crate::repo::Repository as Thing;
    let t: &Thing = todo!();
    t.save();
    {
        use crate::alt::Alt as Thing;
        let a: &Thing = todo!();
        a.save();
    }
    let t2: &Thing = todo!();
    t2.save();
}

pub fn uses_module_alias_after(thing: &Thing) {
    thing.save();
}
`,
		"src/ui.rs": `pub struct Widget;
impl Widget {
    pub fn save(&self) {}
}
`,
		"src/repo.rs": `pub struct Repository;
impl Repository {
    pub fn save(&self) {}
}
`,
		"src/alt.rs": `pub struct Alt;
impl Alt {
    pub fn save(&self) {}
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	imported := map[string]string{}
	for _, imp := range lib.Imports {
		imported[imp.Path] = imp.TargetFile
	}
	for rawPath, wantTarget := range map[string]string{
		"crate::ui::Widget":       "src/ui.rs",
		"crate::repo::Repository": "src/repo.rs",
		"crate::alt::Alt":         "src/alt.rs",
	} {
		if imported[rawPath] != wantTarget {
			t.Errorf("src/lib.rs Imports = %+v, want %q -> %q", lib.Imports, rawPath, wantTarget)
		}
	}

	for _, fnName := range []string{"uses_module_alias_before", "uses_module_alias_after"} {
		sv, ok := findCall(lib.Calls, "", fnName, "save")
		if !ok {
			t.Fatalf("%s missing save() call", fnName)
		}
		if !sv.Target.Declares("src/ui.rs", "Widget") || sv.Target.Name != "save" {
			t.Errorf("%s thing.save() Target = %+v, want src/ui.rs:Widget::save", fnName, sv.Target)
		}
	}

	var localSaves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "local_use_fn" && c.Callee == "save" {
			localSaves = append(localSaves, c)
		}
	}
	wantLocal := []struct {
		file  string
		owner string
	}{
		{"src/repo.rs", "Repository"},
		{"src/alt.rs", "Alt"},
		{"src/repo.rs", "Repository"},
	}
	if len(localSaves) != len(wantLocal) {
		t.Fatalf("local_use_fn save count = %d, want %d; calls=%+v", len(localSaves), len(wantLocal), localSaves)
	}
	for i, w := range wantLocal {
		got := localSaves[i]
		if !got.Target.Declares(w.file, w.owner) || got.Target.Name != "save" {
			t.Errorf("local_use_fn save[%d] (line %d) Target = %+v, want %s:%s::save", i, got.Line, got.Target, w.file, w.owner)
		}
	}
}

func TestTraitImplMethodSelectionRespectsTraitScopeAndAmbiguity(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub mod a;
pub mod b;
pub mod prelude;
pub mod repo;
pub mod use_a;
pub mod use_a_anon;
pub mod use_b;
pub mod use_blocks;
pub mod use_both_anon;
pub mod use_none;
pub mod use_outer_inner;
pub mod use_own_and_default;
pub mod use_prelude;
pub mod widget;
`,
		"src/repo.rs": `pub struct Repo;
impl Repo {
    pub fn save(&self) {}
}

pub struct Safe;
impl Safe {
    pub fn save(&self) {}
}
`,
		"src/a.rs": `pub trait Maker {
    fn make(&self) -> crate::repo::Repo;
    fn default_repo(&self) -> crate::repo::Repo {
        crate::repo::Repo
    }
}
`,
		"src/b.rs": `pub trait Maker {
    fn make(&self) -> crate::repo::Safe;
    fn default_repo(&self) -> crate::repo::Safe {
        crate::repo::Safe
    }
}
`,
		"src/prelude.rs": `pub use crate::a::Maker as _;
`,
		"src/widget.rs": `pub struct Widget;

impl crate::a::Maker for Widget {
    fn make(&self) -> crate::repo::Repo {
        crate::repo::Repo
    }
}

impl crate::b::Maker for Widget {
    fn make(&self) -> crate::repo::Safe {
        crate::repo::Safe
    }
}

pub struct OwnWidget;

impl OwnWidget {
    pub fn make(&self) -> crate::repo::Safe {
        crate::repo::Safe
    }
}

impl crate::a::Maker for OwnWidget {
    fn make(&self) -> crate::repo::Repo {
        crate::repo::Repo
    }
}

pub struct DefaultWidget;

impl crate::a::Maker for DefaultWidget {
    fn make(&self) -> crate::repo::Repo {
        crate::repo::Repo
    }
}
`,
		"src/use_a.rs": `use crate::a::Maker;
use crate::widget::Widget;

pub fn call_method(w: &Widget) {
    w.make().save();
}

pub fn call_assoc(w: &Widget) {
    Widget::make(w).save();
}
`,
		"src/use_a_anon.rs": `use crate::a::Maker as _;
use crate::widget::Widget;

pub fn call_anon(w: &Widget) {
    w.make().save();
}
`,
		"src/use_prelude.rs": `use crate::prelude::*;
use crate::widget::Widget;

pub fn call_prelude(w: &Widget) {
    w.make().save();
}
`,
		"src/use_b.rs": `use crate::b::Maker;
use crate::widget::Widget;

pub fn call_b(w: &Widget) {
    w.make().save();
}
`,
		"src/use_both_anon.rs": `use crate::a::Maker as _;
use crate::b::Maker as _;
use crate::widget::Widget;

pub fn call_both(w: &Widget) {
    w.make().save();
}
`,
		"src/use_outer_inner.rs": `use crate::a::Maker;
use crate::widget::Widget;

pub fn call_outer_inner(w: &Widget) {
    {
        use crate::b::Maker;
        w.make();
    }
    w.make().save();
}
`,
		"src/use_none.rs": `use crate::widget::{DefaultWidget, Widget};

pub fn call_unimported(w: &Widget) {
    w.make().save();
}

pub fn call_ufcs(w: &Widget) {
    <Widget as crate::a::Maker>::make(w).save();
}

pub fn call_default_unimported(d: &DefaultWidget) {
    d.default_repo();
}
`,
		"src/use_blocks.rs": `use crate::widget::Widget;

pub fn call_blocks(w: &Widget) {
    {
        use crate::a::Maker;
        w.make().save();
    }
    {
        use crate::b::Maker;
        w.make().save();
    }
    w.make();
}
`,
		"src/use_own_and_default.rs": `use crate::a::Maker;
use crate::widget::{DefaultWidget, OwnWidget};

pub fn call_inherent_wins(o: &OwnWidget) {
    o.make().save();
}

pub fn call_default_method(d: &DefaultWidget) {
    d.default_repo().save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)

	assertSaveTarget := func(file, fnName, wantOwner string) {
		t.Helper()
		sv, ok := findCall(facts[file].Calls, "", fnName, "save")
		if !ok {
			t.Fatalf("%s:%s missing save() call", file, fnName)
		}
		if !sv.Target.Declares("src/repo.rs", wantOwner) || sv.Target.Name != "save" {
			t.Errorf("%s:%s save() Target = %+v, want src/repo.rs:%s::save", file, fnName, sv.Target, wantOwner)
		}
	}
	assertUndetermined := func(file, fnName, callee string) {
		t.Helper()
		c, ok := findCall(facts[file].Calls, "", fnName, callee)
		if !ok {
			t.Fatalf("%s:%s missing %s() call", file, fnName, callee)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined || c.Target.Reason == "" {
			t.Errorf("%s:%s %s() Target = %+v, want ResolutionUndetermined with reason", file, fnName, callee, c.Target)
		}
	}

	// 1-4: single trait in scope via named `use`, `as _`, wildcard re-export `as _`, or alternate trait.
	assertSaveTarget("src/use_a.rs", "call_method", "Repo")
	assertSaveTarget("src/use_a.rs", "call_assoc", "Repo")
	assertSaveTarget("src/use_a_anon.rs", "call_anon", "Repo")
	assertSaveTarget("src/use_prelude.rs", "call_prelude", "Repo")
	assertSaveTarget("src/use_b.rs", "call_b", "Safe")

	// 5: both traits in scope via `as _` -> ambiguous make() and save() remain undetermined.
	assertUndetermined("src/use_both_anon.rs", "call_both", "make")
	assertUndetermined("src/use_both_anon.rs", "call_both", "save")

	// 6: outer `use a::Maker` + inner block `use b::Maker` conflicts inside inner block, resolves outside.
	var outerInnerMakes []conformance.Call
	for _, c := range facts["src/use_outer_inner.rs"].Calls {
		if c.Enclosing == "call_outer_inner" && c.Callee == "make" {
			outerInnerMakes = append(outerInnerMakes, c)
		}
	}
	if len(outerInnerMakes) != 2 {
		t.Fatalf("call_outer_inner make() count = %d, want 2; calls=%+v", len(outerInnerMakes), facts["src/use_outer_inner.rs"].Calls)
	}
	if outerInnerMakes[0].Target.Resolution != conformance.ResolutionUndetermined || outerInnerMakes[0].Target.Reason == "" {
		t.Errorf("inner conflicting block make() Target = %+v, want ResolutionUndetermined", outerInnerMakes[0].Target)
	}
	assertSaveTarget("src/use_outer_inner.rs", "call_outer_inner", "Repo")

	// 7: neither trait in scope -> unimported method undetermined; explicit UFCS resolves both trait call and return.
	assertUndetermined("src/use_none.rs", "call_unimported", "make")
	assertUndetermined("src/use_none.rs", "call_unimported", "save")
	mk, ok := findCall(facts["src/use_none.rs"].Calls, "", "call_ufcs", "make")
	if !ok || !mk.Target.Declares("src/a.rs", "Maker") || mk.Target.Name != "make" {
		t.Errorf("call_ufcs make() Target = %+v, want src/a.rs:Maker::make", mk.Target)
	}
	assertSaveTarget("src/use_none.rs", "call_ufcs", "Repo")
	assertUndetermined("src/use_none.rs", "call_default_unimported", "default_repo")

	// 8: sibling block-local trait imports stay isolated per block.
	var blockSaves []conformance.Call
	for _, c := range facts["src/use_blocks.rs"].Calls {
		if c.Enclosing == "call_blocks" && c.Callee == "save" {
			blockSaves = append(blockSaves, c)
		}
	}
	if len(blockSaves) != 2 {
		t.Fatalf("call_blocks save() count = %d, want 2; calls=%+v", len(blockSaves), facts["src/use_blocks.rs"].Calls)
	}
	if !blockSaves[0].Target.Declares("src/repo.rs", "Repo") || !blockSaves[1].Target.Declares("src/repo.rs", "Safe") {
		t.Errorf("call_blocks save() Targets = [%+v, %+v], want [Repo, Safe]", blockSaves[0].Target, blockSaves[1].Target)
	}
	var blockMakes []conformance.Call
	for _, c := range facts["src/use_blocks.rs"].Calls {
		if c.Enclosing == "call_blocks" && c.Callee == "make" {
			blockMakes = append(blockMakes, c)
		}
	}
	if len(blockMakes) != 3 || blockMakes[2].Target.Resolution != conformance.ResolutionUndetermined {
		t.Errorf("call_blocks make() Targets = %+v, want 3rd make() undetermined outside blocks", blockMakes)
	}

	// 9: inherent methods win over in-scope trait impls, and default trait methods resolve return types when trait is in scope.
	assertSaveTarget("src/use_own_and_default.rs", "call_inherent_wins", "Safe")
	assertSaveTarget("src/use_own_and_default.rs", "call_default_method", "Repo")
}

func TestInlineModuleReexportsResolveTypesCallsAndImports(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub mod agg;
pub mod api;
pub mod repo;

pub mod facade {
    pub use crate::repo::Repository;
}

pub mod nested {
    pub mod inner {
        pub use crate::repo::Repository;
    }
}

pub mod glob_facade {
    pub use crate::repo::*;
}

pub mod shadowed_facade {
    pub struct Local;
    impl Local {
        pub fn touch(&self) {}
    }
    pub use crate::repo::*;
}
`,
		"src/repo.rs": `pub trait Repository {
    fn save(&self);
}

pub struct Local;
impl Local {
    pub fn touch(&self) {}
}
`,
		"src/api.rs": `pub mod facade {
    pub use crate::repo::Repository;
}

pub fn call_local_facade(repo: &facade::Repository) {
    repo.save();
}
`,
		"src/agg.rs": `use crate::facade::Repository;

pub fn save_via_facade(repo: &Repository) {
    repo.save();
}

pub fn save_via_nested(repo: &crate::nested::inner::Repository) {
    repo.save();
}

pub fn save_via_glob(repo: &crate::glob_facade::Repository) {
    repo.save();
}

pub fn local_beats_glob(local: &crate::shadowed_facade::Local) {
    local.touch();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)

	agg := facts["src/agg.rs"]
	var facadeImp *conformance.Import
	for i := range agg.Imports {
		if agg.Imports[i].Path == "crate::facade::Repository" {
			facadeImp = &agg.Imports[i]
			break
		}
	}
	if facadeImp == nil || facadeImp.TargetFile != "src/repo.rs" {
		t.Fatalf("use crate::facade::Repository Import = %+v, want TargetFile src/repo.rs", agg.Imports)
	}

	for _, fnName := range []string{"save_via_facade", "save_via_nested", "save_via_glob"} {
		sv, ok := findCall(agg.Calls, "", fnName, "save")
		if !ok {
			t.Fatalf("%s missing save() call", fnName)
		}
		if !sv.Target.Declares("src/repo.rs", "Repository") || sv.Target.Name != "save" {
			t.Errorf("%s save() Target = %+v, want src/repo.rs:Repository::save", fnName, sv.Target)
		}
		if !sv.Receiver.Declares("src/repo.rs", "Repository") {
			t.Errorf("%s save() Receiver = %+v, want src/repo.rs:Repository", fnName, sv.Receiver)
		}
	}

	touch, ok := findCall(agg.Calls, "", "local_beats_glob", "touch")
	if !ok {
		t.Fatal("local_beats_glob missing touch() call")
	}
	if !touch.Target.Declares("src/lib.rs", "Local") || touch.Target.Name != "touch" {
		t.Errorf("local_beats_glob touch() Target = %+v, want src/lib.rs:Local::touch", touch.Target)
	}

	api := facts["src/api.rs"]
	apiSave, ok := findCall(api.Calls, "", "call_local_facade", "save")
	if !ok {
		t.Fatal("call_local_facade missing save() call")
	}
	if !apiSave.Target.Declares("src/repo.rs", "Repository") || apiSave.Target.Name != "save" {
		t.Errorf("call_local_facade save() Target = %+v, want src/repo.rs:Repository::save", apiSave.Target)
	}
}

func TestSpecializedInherentAndTraitImplsStayDistinct(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub mod repo {
    pub trait Repository {
        fn save(&self);
    }

    pub struct Widget;
    impl Widget {
        pub fn save(&self) {}
    }
}

pub struct Holder<T>(pub std::marker::PhantomData<T>);
pub type ByteHolder = Holder<u8>;

impl Holder<u8> {
    pub fn new() -> Self {
        Self(std::marker::PhantomData)
    }

    pub fn make(&self) -> Box<dyn crate::repo::Repository> {
        todo!()
    }

    pub fn inside_self(&self) {
        self.make().save();
        Self::make(self).save();
    }
}

impl Holder<u16> {
    pub fn make(&self) -> crate::repo::Widget {
        crate::repo::Widget
    }
}

pub trait Getter {
    fn get(&self) -> Box<dyn crate::repo::Repository>;
}

pub struct OnlyU8<T>(pub std::marker::PhantomData<T>);

impl OnlyU8<u8> {
    pub fn get(&self) -> crate::repo::Widget {
        crate::repo::Widget
    }
}

impl<T> Getter for OnlyU8<T> {
    fn get(&self) -> Box<dyn crate::repo::Repository> {
        todo!()
    }
}

pub trait SpecTrait {
    fn fetch(&self) -> Box<dyn crate::repo::Repository>;
}

pub struct SpecBox<T>(pub std::marker::PhantomData<T>);

impl SpecTrait for SpecBox<u8> {
    fn fetch(&self) -> Box<dyn crate::repo::Repository> {
        todo!()
    }
}

impl SpecTrait for SpecBox<u16> {
    fn fetch(&self) -> crate::repo::Widget {
        crate::repo::Widget
    }
}

pub fn call_u8(h: &Holder<u8>) {
    h.make().save();
}

pub fn call_u16(h: &Holder<u16>) {
    h.make().save();
}

pub fn call_alias(bh: &ByteHolder) {
    bh.make().save();
}

pub fn call_boxed(b: Box<Holder<u8>>) {
    b.make().save();
}

pub fn call_generic<T>(h: &Holder<T>) {
    h.make().save();
}

pub fn call_assoc_u8(h: &Holder<u8>) {
    Holder::<u8>::make(h).save();
}

pub fn call_assoc_u16(h: &Holder<u16>) {
    Holder::<u16>::make(h).save();
}

pub fn call_bracketed_u8(h: &Holder<u8>) {
    <Holder<u8>>::make(h).save();
}

pub fn call_bare_assoc(h: &Holder<u8>) {
    Holder::make(h);
}

pub fn call_new_self() {
    let h = Holder::<u8>::new();
    h.make().save();
}

pub fn call_only_u8(x: &OnlyU8<u8>) {
    x.get().save();
}

pub fn call_only_u16(x: &OnlyU8<u16>) {
    x.get().save();
}

pub fn call_only_generic<T>(x: &OnlyU8<T>) {
    x.get();
}

pub fn call_spec_trait_u8(x: &SpecBox<u8>) {
    x.fetch().save();
}

pub fn call_spec_trait_u16(x: &SpecBox<u16>) {
    x.fetch().save();
}

pub fn call_spec_trait_generic<T>(x: &SpecBox<T>) {
    x.fetch();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	assertMethodSave := func(owner, fnName, wantSaveOwner string) {
		t.Helper()
		sv, ok := findCall(lib.Calls, owner, fnName, "save")
		if !ok {
			t.Fatalf("%s:%s missing save() call", owner, fnName)
		}
		if !sv.Target.Declares("src/lib.rs", wantSaveOwner) || sv.Target.Name != "save" {
			t.Errorf("%s:%s save() Target = %+v, want src/lib.rs:%s::save", owner, fnName, sv.Target, wantSaveOwner)
		}
	}
	assertUndetermined := func(fnName, callee string) {
		t.Helper()
		c, ok := findCall(lib.Calls, "", fnName, callee)
		if !ok {
			t.Fatalf("%s missing %s() call", fnName, callee)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined || c.Target.Reason == "" {
			t.Errorf("%s %s() Target = %+v, want ResolutionUndetermined with reason", fnName, callee, c.Target)
		}
	}

	assertMethodSave("", "call_u8", "Repository")
	assertMethodSave("", "call_u16", "Widget")
	assertMethodSave("", "call_alias", "Repository")
	assertMethodSave("", "call_boxed", "Repository")
	assertMethodSave("", "call_assoc_u8", "Repository")
	assertMethodSave("", "call_assoc_u16", "Widget")
	assertMethodSave("", "call_bracketed_u8", "Repository")
	assertMethodSave("", "call_new_self", "Repository")

	// Both `self.make().save()` and `Self::make(self).save()` inside impl Holder<u8> resolve to Repository::save.
	var insideSaves []conformance.Call
	for _, c := range lib.Calls {
		if c.EnclosingOwner == "Holder" && c.Enclosing == "inside_self" && c.Callee == "save" {
			insideSaves = append(insideSaves, c)
		}
	}
	if len(insideSaves) != 2 {
		t.Fatalf("Holder::inside_self save() count = %d, want 2; calls=%+v", len(insideSaves), lib.Calls)
	}
	for i, sv := range insideSaves {
		if !sv.Target.Declares("src/lib.rs", "Repository") || sv.Target.Name != "save" {
			t.Errorf("Holder::inside_self save[%d] Target = %+v, want Repository::save", i, sv.Target)
		}
	}

	assertUndetermined("call_generic", "make")
	assertUndetermined("call_generic", "save")
	assertUndetermined("call_bare_assoc", "make")

	// Specialized inherent vs generic trait fallback.
	assertMethodSave("", "call_only_u8", "Widget")
	assertMethodSave("", "call_only_u16", "Repository")
	assertUndetermined("call_only_generic", "get")

	// Disjoint specialized trait impls.
	assertMethodSave("", "call_spec_trait_u8", "Repository")
	assertMethodSave("", "call_spec_trait_u16", "Widget")
	assertUndetermined("call_spec_trait_generic", "fetch")
}

func TestBindingsShadowPreludeFunctionDropAndTypeOnlyItems(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub trait Repository {
    fn save(&self);
}

pub struct Braced {
    pub x: i32,
}

pub enum Status {
    Active,
}

pub struct Aggregate;

impl Aggregate {
    pub fn run_param(&self, drop: &dyn Repository) {
        drop.save();
    }

    pub fn run_local(&self, repo: &dyn Repository) {
        let drop = repo;
        drop.save();
    }

    pub fn run_match(&self, opt: Option<&dyn Repository>) {
        match opt {
            Some(drop) => drop.save(),
            None => {}
        }
    }

    pub fn run_braced_and_enum(&self, Braced: &dyn Repository, Status: &dyn Repository) {
        Braced.save();
        Status.save();
    }

    pub fn run_unshadowed_drop(&self, x: i32) {
        drop(x);
    }
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	for _, fnName := range []string{"run_param", "run_local", "run_match"} {
		sv, ok := findCall(lib.Calls, "Aggregate", fnName, "save")
		if !ok {
			t.Fatalf("Aggregate::%s missing save() call", fnName)
		}
		if !sv.Target.Declares("src/lib.rs", "Repository") || sv.Target.Name != "save" {
			t.Errorf("Aggregate::%s save() Target = %+v, want src/lib.rs:Repository::save", fnName, sv.Target)
		}
		if !sv.Receiver.Declares("src/lib.rs", "Repository") {
			t.Errorf("Aggregate::%s save() Receiver = %+v, want src/lib.rs:Repository", fnName, sv.Receiver)
		}
	}

	var beSaves []conformance.Call
	for _, c := range lib.Calls {
		if c.EnclosingOwner == "Aggregate" && c.Enclosing == "run_braced_and_enum" && c.Callee == "save" {
			beSaves = append(beSaves, c)
		}
	}
	if len(beSaves) != 2 {
		t.Fatalf("Aggregate::run_braced_and_enum save() count = %d, want 2; calls=%+v", len(beSaves), lib.Calls)
	}
	for i, sv := range beSaves {
		if !sv.Target.Declares("src/lib.rs", "Repository") || sv.Target.Name != "save" {
			t.Errorf("Aggregate::run_braced_and_enum save[%d] Target = %+v, want Repository::save", i, sv.Target)
		}
	}

	dr, ok := findCall(lib.Calls, "Aggregate", "run_unshadowed_drop", "drop")
	if !ok {
		t.Fatal("Aggregate::run_unshadowed_drop missing drop() call")
	}
	if dr.Target.Resolution != conformance.ResolutionExternal || dr.Target.Package != "std" || dr.Target.Name != "drop" {
		t.Errorf("Aggregate::run_unshadowed_drop drop() Target = %+v, want External std drop", dr.Target)
	}
}

func TestMethodCallRespectsReceiverAdjustmentOrder(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub trait Repository {
    fn save(&self);
}

pub struct Object;
impl Object {
    pub fn save(&self) {}
}

pub trait Factory {
    fn make(&self) -> Object {
        Object
    }
}

pub struct Widget;

impl Widget {
    pub fn make(&mut self) -> Box<dyn Repository> {
        todo!()
    }

    pub fn inside_ref(&self) {
        self.make().save();
    }

    pub fn inside_mut(&mut self) {
        self.make().save();
    }
}

impl Factory for Widget {}

pub trait ConsumeFactory {
    fn make(self) -> Object where Self: Sized;
}

pub struct ByValWidget;

impl ByValWidget {
    pub fn make(&self) -> Box<dyn Repository> {
        todo!()
    }
}

impl ConsumeFactory for ByValWidget {
    fn make(self) -> Object {
        Object
    }
}

pub fn on_val(mut w: Widget) {
    w.make().save();
}

pub fn on_ref(w: &Widget) {
    w.make().save();
}

pub fn on_mut(w: &mut Widget) {
    w.make().save();
}

pub fn on_reborrow_ref(mut w: Widget) {
    (&w).make().save();
}

pub fn on_reborrow_mut(mut w: Widget) {
    (&mut w).make().save();
}

pub fn on_deref(w: &mut Widget) {
    (*w).make().save();
}

pub fn on_box(w: Box<Widget>) {
    w.make().save();
}

pub fn on_ufcs(w: &mut Widget) {
    Widget::make(w).save();
}

pub fn by_val(w: ByValWidget) {
    w.make().save();
}

pub fn by_ref(w: &ByValWidget) {
    w.make().save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	assertSave := func(owner, fnName, wantOwner string) {
		t.Helper()
		sv, ok := findCall(lib.Calls, owner, fnName, "save")
		if !ok {
			t.Fatalf("%s:%s missing save() call", owner, fnName)
		}
		if !sv.Target.Declares("src/lib.rs", wantOwner) || sv.Target.Name != "save" {
			t.Errorf("%s:%s save() Target = %+v, want src/lib.rs:%s::save", owner, fnName, sv.Target, wantOwner)
		}
	}

	assertSave("", "on_val", "Object")
	assertSave("", "on_ref", "Object")
	assertSave("", "on_mut", "Repository")
	assertSave("", "on_reborrow_ref", "Object")
	assertSave("", "on_reborrow_mut", "Repository")
	assertSave("", "on_deref", "Object")
	assertSave("", "on_ufcs", "Repository")
	assertSave("Widget", "inside_ref", "Object")
	assertSave("Widget", "inside_mut", "Repository")
	assertSave("", "by_val", "Object")
	assertSave("", "by_ref", "Repository")

	// Deref-wrapped Box<Widget> with competing receiver adjustments stays undetermined.
	for _, callee := range []string{"make", "save"} {
		c, ok := findCall(lib.Calls, "", "on_box", callee)
		if !ok {
			t.Fatalf("on_box missing %s() call", callee)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined || c.Target.Reason == "" {
			t.Errorf("on_box %s() Target = %+v, want ResolutionUndetermined with reason", callee, c.Target)
		}
	}
}

func TestEnumVariantPayloadsEmittedAsResolvedFields(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub struct OrderID(pub String);
pub struct PricingService;

pub enum Order {
    Draft,
    Active {
        id: OrderID,
        service: PricingService,
    },
    Pending(OrderID, Box<PricingService>),
    #[cfg(test)]
    TestOnly(PricingService),
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactFieldTypes)
	lib := facts["src/lib.rs"]
	if !lib.FieldTypesAvailable {
		t.Fatalf("FieldTypesAvailable = false: %+v", lib)
	}

	wantFields := map[string]string{
		"Active.id":      "OrderID",
		"Active.service": "PricingService",
		"Pending.0":      "OrderID",
		"Pending.1":      "PricingService",
	}
	seen := map[string]bool{}
	for _, d := range lib.Declarations {
		if d.Kind != "field" || d.Owner != "Order" {
			continue
		}
		seen[d.Name] = true
		wantType, ok := wantFields[d.Name]
		if !ok {
			t.Errorf("unexpected enum field declaration on Order: %+v", d)
			continue
		}
		if !d.Type.Declares("src/lib.rs", wantType) {
			t.Errorf("Order.%s Type = %+v, want %s", d.Name, d.Type, wantType)
		}
		hasHold := false
		for _, h := range d.Holds {
			if h.Declares("src/lib.rs", wantType) {
				hasHold = true
				break
			}
		}
		if !hasHold {
			t.Errorf("Order.%s Holds = %+v, want %s", d.Name, d.Holds, wantType)
		}
		if !d.Exported {
			t.Errorf("Order.%s Exported = false, want true (inherits pub enum)", d.Name)
		}
	}
	for name := range wantFields {
		if !seen[name] {
			t.Errorf("missing Order.%s field declaration in %+v", name, lib.Declarations)
		}
	}
}

func TestCfgTestTupleFieldsExcludedFromProductionFacts(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub mod order;
pub mod svc;
`,
		"src/order.rs": `pub struct OrderID;
impl OrderID {
    pub fn id(&self) {}
}

pub struct PricingService;

pub struct Order(#[cfg(test)] pub crate::svc::PricingService, pub u8);

pub struct Multi(
    u8,
    #[cfg(test)]
    #[allow(dead_code)]
    PricingService,
    OrderID,
);

pub struct Named {
    #[cfg(test)]
    svc: crate::svc::PricingService,
    id: OrderID,
}

pub enum OrderState {
    Pending(#[cfg(test)] crate::svc::PricingService, OrderID),
    #[cfg(test)]
    TestOnly(PricingService),
}

pub fn check_multi(m: &Multi) {
    m.1.id();
}
`,
		"src/svc.rs": `pub struct PricingService;
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactFieldTypes, rule.FactCalls, rule.FactResolvedCalls)
	order := facts["src/order.rs"]

	for _, imp := range order.Imports {
		if imp.TargetFile == "src/svc.rs" {
			t.Errorf("unexpected production import of test-only svc module: %+v", imp)
		}
	}

	assertOnlyFields := func(owner string, want map[string]struct {
		external bool
		name     string
		exported bool
	}) {
		t.Helper()
		seen := map[string]bool{}
		for _, d := range order.Declarations {
			if d.Kind != "field" || d.Owner != owner {
				continue
			}
			seen[d.Name] = true
			spec, ok := want[d.Name]
			if !ok {
				t.Errorf("unexpected production field %s.%s: %+v", owner, d.Name, d)
				continue
			}
			if spec.external {
				if d.Type.Resolution != conformance.ResolutionExternal || d.Type.Name != spec.name {
					t.Errorf("%s.%s Type = %+v, want external %s", owner, d.Name, d.Type, spec.name)
				}
			} else if !d.Type.Declares("src/order.rs", spec.name) {
				t.Errorf("%s.%s Type = %+v, want declared %s", owner, d.Name, d.Type, spec.name)
			}
			if d.Exported != spec.exported {
				t.Errorf("%s.%s Exported = %v, want %v", owner, d.Name, d.Exported, spec.exported)
			}
		}
		for name := range want {
			if !seen[name] {
				t.Errorf("missing %s.%s field declaration", owner, name)
			}
		}
	}

	assertOnlyFields("Order", map[string]struct {
		external bool
		name     string
		exported bool
	}{
		"0": {external: true, name: "u8", exported: true},
	})
	assertOnlyFields("Multi", map[string]struct {
		external bool
		name     string
		exported bool
	}{
		"0": {external: true, name: "u8", exported: false},
		"1": {external: false, name: "OrderID", exported: false},
	})
	assertOnlyFields("Named", map[string]struct {
		external bool
		name     string
		exported bool
	}{
		"id": {external: false, name: "OrderID", exported: false},
	})
	assertOnlyFields("OrderState", map[string]struct {
		external bool
		name     string
		exported bool
	}{
		"Pending.0": {external: false, name: "OrderID", exported: true},
	})

	idCall, ok := findCall(order.Calls, "", "check_multi", "id")
	if !ok {
		t.Fatalf("check_multi missing id() call: %+v", order.Calls)
	}
	if !idCall.Target.Declares("src/order.rs", "OrderID") || idCall.Target.Name != "id" {
		t.Errorf("check_multi m.1.id() Target = %+v, want src/order.rs:OrderID::id", idCall.Target)
	}
}

func TestBlockLocalTypeAndItemDeclarationsHonoredDuringResolution(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub mod facade {
    pub struct Thing;
    impl Thing {
        pub fn save(&self) {}
    }
}

pub trait Repository {
    fn save(&self);
}

pub trait SafeMaker {
    fn make(&self) -> Widget;
}

pub struct Widget;
impl Widget {
    pub fn save(&self) {}
    pub fn make(&mut self) -> Box<dyn Repository> {
        todo!()
    }
}
impl SafeMaker for Widget {
    fn make(&self) -> Widget {
        Widget
    }
}

pub struct Object;
impl Object {
    pub fn make() -> Box<dyn Repository> {
        todo!()
    }
}

pub struct Holder<T>(pub T);
impl Holder<u8> {
    pub fn check(&self) -> Widget {
        Widget
    }
}
impl Holder<u16> {
    pub fn check(&self) -> Box<dyn Repository> {
        todo!()
    }
}

pub type Thing = dyn Repository;
pub type Safe = Widget;
pub type ModHolder = Holder<u8>;

pub struct RepoImpl;
impl Repository for RepoImpl {
    fn save(&self) {}
}

pub fn helper() -> Box<dyn Repository> {
    todo!()
}

pub const ITEM: &dyn Repository = &RepoImpl;

pub struct Aggregate;
impl Aggregate {
    pub fn shadow_module_alias(&self, widget: &Widget) {
        type Thing = Widget;
        let thing: &Thing = widget;
        thing.save();
    }
}

pub fn reverse_shadow(repo: &dyn Repository) {
    type Safe = dyn Repository;
    let s: &Safe = repo;
    s.save();
}

pub fn forward_and_chain(w: &Widget) {
    let t: &First = w;
    t.save();
    type First = Second;
    type Second = Widget;
}

pub fn nested_lexical_scope(w: &Widget) {
    type Alias = Safe;
    {
        type Safe = dyn Repository;
        let x: &Alias = w;
        x.save();
    }
}

pub fn block_type_and_use_shadowing(w: &Widget, r: &dyn Repository) {
    {
        use crate::Thing as Alias;
        {
            type Alias = Widget;
            let a: &Alias = w;
            a.save();
        }
        let outer: &Alias = r;
        outer.save();
    }
    {
        type Alias = dyn Repository;
        {
            use crate::Widget as Alias;
            let b: &Alias = w;
            b.save();
        }
        let outer: &Alias = r;
        outer.save();
    }
}

pub fn generic_param_shadowed_by_block_type<T: Repository>(w: &Widget, repo: &T) {
    type T = Widget;
    let t: &T = w;
    t.save();
    let _ = repo;
}

pub fn lifetime_and_ref_alias_order(w: &Widget) {
    {
        type RefW<'a> = &'a Widget;
        let x: RefW<'_> = w;
        x.save();
    }
    {
        type RefWidget = &Widget;
        let r: RefWidget = w;
        r.make().save();
    }
}

pub fn specialized_local_aliases(h: &Holder<u8>) {
    {
        type SafeHolder = Holder<u8>;
        let _ = SafeHolder::check(h);
        SafeHolder::check(h).save();
    }
    {
        type Byte = u8;
        let local_h: &Holder<Byte> = h;
        local_h.check().save();
    }
    {
        type ViaModAlias = ModHolder;
        ViaModAlias::check(h).save();
    }
}

pub fn std_generic_local_alias(w: &Widget) {
    type OptW = Option<Widget>;
    let o: OptW = Some(Widget);
    o.unwrap().save();
    let _ = w;
}

pub fn opaque_local_items_become_undetermined() {
    {
        struct Thing;
        let t: Thing = Thing;
        t.save();
    }
    {
        type Thing<T> = T;
        let t: Thing<Widget> = Widget;
        t.save();
    }
    {
        mod facade {
            pub struct Thing;
        }
        use facade::Thing;
        let t: Thing = Thing;
        t.save();
    }
}

pub fn value_items_and_namespace_separation() {
    {
        fn helper() -> Widget {
            Widget
        }
        helper().save();
    }
    {
        type helper = Widget;
        helper().save();
    }
    {
        const ITEM: &Widget = &Widget;
        ITEM.save();
    }
    {
        type MyAlias = Widget;
        fn nested(t: &MyAlias) {
            t.save();
        }
        nested(&Widget);
    }
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	assertCallOwner := func(owner, fnName, callee, wantOwner string) {
		t.Helper()
		c, ok := findCall(lib.Calls, owner, fnName, callee)
		if !ok {
			t.Fatalf("%s:%s missing %s() call in %+v", owner, fnName, callee, lib.Calls)
		}
		if !c.Target.Declares("src/lib.rs", wantOwner) || c.Target.Name != callee {
			t.Errorf("%s:%s %s() Target = %+v, want src/lib.rs:%s::%s", owner, fnName, callee, c.Target, wantOwner, callee)
		}
	}

	assertCallOwner("Aggregate", "shadow_module_alias", "save", "Widget")
	assertCallOwner("", "reverse_shadow", "save", "Repository")
	assertCallOwner("", "forward_and_chain", "save", "Widget")
	assertCallOwner("", "nested_lexical_scope", "save", "Widget")
	assertCallOwner("", "generic_param_shadowed_by_block_type", "save", "Widget")
	assertCallOwner("", "std_generic_local_alias", "save", "Widget")
	assertCallOwner("", "nested", "save", "Widget")

	var specChecks, specSaves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "specialized_local_aliases" && c.Callee == "check" {
			specChecks = append(specChecks, c)
		}
		if c.Enclosing == "specialized_local_aliases" && c.Callee == "save" {
			specSaves = append(specSaves, c)
		}
	}
	if len(specChecks) != 4 || len(specSaves) != 3 {
		t.Fatalf("specialized_local_aliases check/save counts = %d/%d, want 4/3: %+v", len(specChecks), len(specSaves), lib.Calls)
	}
	for i, c := range specChecks {
		if !c.Target.Declares("src/lib.rs", "Holder") {
			t.Errorf("specialized_local_aliases check()[%d] Target = %+v, want Holder::check", i, c.Target)
		}
	}
	for i, c := range specSaves {
		if !c.Target.Declares("src/lib.rs", "Widget") {
			t.Errorf("specialized_local_aliases save()[%d] Target = %+v, want Widget::save", i, c.Target)
		}
	}

	// Verify both inner (Widget) and outer (Repository) save() calls in block_type_and_use_shadowing.
	var shadowSaves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "block_type_and_use_shadowing" && c.Callee == "save" {
			shadowSaves = append(shadowSaves, c)
		}
	}
	if len(shadowSaves) != 4 {
		t.Fatalf("block_type_and_use_shadowing save() count = %d, want 4: %+v", len(shadowSaves), shadowSaves)
	}
	wantOwners := []string{"Widget", "Repository", "Widget", "Repository"}
	for i, wantOwner := range wantOwners {
		if !shadowSaves[i].Target.Declares("src/lib.rs", wantOwner) {
			t.Errorf("block_type_and_use_shadowing save()[%d] Target = %+v, want %s::save", i, shadowSaves[i].Target, wantOwner)
		}
	}

	// Verify lifetime alias and reference alias preserve autoref order: SafeMaker::make (&self) beats Widget::make (&mut self), returning Widget.
	var lrSaves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "lifetime_and_ref_alias_order" && c.Callee == "save" {
			lrSaves = append(lrSaves, c)
		}
	}
	if len(lrSaves) != 2 {
		t.Fatalf("lifetime_and_ref_alias_order save() count = %d, want 2: %+v", len(lrSaves), lrSaves)
	}
	for i, c := range lrSaves {
		if !c.Target.Declares("src/lib.rs", "Widget") {
			t.Errorf("lifetime_and_ref_alias_order save()[%d] Target = %+v, want Widget::save", i, c.Target)
		}
	}

	// Verify all 3 save() calls in opaque_local_items_become_undetermined stay undetermined (never Repository/facade).
	var opaqueSaves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "opaque_local_items_become_undetermined" && c.Callee == "save" {
			opaqueSaves = append(opaqueSaves, c)
		}
	}
	if len(opaqueSaves) != 3 {
		t.Fatalf("opaque_local_items_become_undetermined save() count = %d, want 3: %+v", len(opaqueSaves), opaqueSaves)
	}
	for i, c := range opaqueSaves {
		if c.Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("opaque_local_items_become_undetermined save()[%d] Target = %+v, want ResolutionUndetermined", i, c.Target)
		}
	}

	// Verify value-namespace vs type-namespace calls in value_items_and_namespace_separation.
	var valSaves []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "value_items_and_namespace_separation" && c.Callee == "save" {
			valSaves = append(valSaves, c)
		}
	}
	if len(valSaves) != 3 {
		t.Fatalf("value_items_and_namespace_separation save() count = %d, want 3: %+v", len(valSaves), valSaves)
	}
	wantValOwners := []string{"Widget", "Repository", "Widget"}
	for i, wantOwner := range wantValOwners {
		if !valSaves[i].Target.Declares("src/lib.rs", wantOwner) {
			t.Errorf("value_items_and_namespace_separation save()[%d] Target = %+v, want %s::save", i, valSaves[i].Target, wantOwner)
		}
	}
}
