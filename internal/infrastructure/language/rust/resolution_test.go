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
	if !ok || !mk.Target.Declares("src/widget.rs", "Widget") || mk.Target.Name != "make" {
		t.Errorf("call_ufcs make() Target = %+v, want src/widget.rs:Widget::make", mk.Target)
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

func TestConservativeUndeterminedForSpecializedCompetingAndBlockLocalItems(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub trait Repository {
    fn save(&self);
}

pub struct Widget;
impl Widget {
    pub fn save(&self) {}
}

pub struct Holder<T>(pub std::marker::PhantomData<T>);
impl Holder<u8> {
    pub fn make(&self) -> Widget { Widget }
}
impl Holder<u16> {
    pub fn make(&self) -> Widget { Widget }
}

pub trait Factory {
    fn make(&self) -> Widget { Widget }
}

pub struct Competing;
impl Competing {
    pub fn make(&mut self) -> Widget { Widget }
}
impl Factory for Competing {}

pub fn outer_fn() -> Widget { Widget }

pub const OUTER_CONST: Widget = Widget;

pub fn check_conservative(h: &Holder<u8>, c: &mut Competing, r: &dyn Repository) {
    let _ = h.make();
    let _ = Holder::<u8>::make(h);
    let _ = c.make();

    {
        type Thing = Widget;
        let t: &Thing = &Widget;
        t.save();
    }
    {
        struct Thing;
        impl Thing {
            fn save(&self) {}
        }
        let t: Thing = Thing;
        t.save();
    }
    {
        fn outer_fn() -> Widget { Widget }
        outer_fn().save();
    }
    {
        const OUTER_CONST: Widget = Widget;
        OUTER_CONST.save();
    }
    {
        mod sub {
            pub struct Widget;
        }
        use sub::Widget;
        let _w: Widget = Widget;
    }
    r.save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	// Specialized and competing-adjustment calls remain conservatively undetermined.
	for _, callee := range []string{"make", "outer_fn"} {
		for _, c := range lib.Calls {
			if c.Enclosing == "check_conservative" && c.Callee == callee && c.Target.Resolution != conformance.ResolutionUndetermined {
				t.Errorf("%s Target = %+v, want ResolutionUndetermined", callee, c.Target)
			}
		}
	}
	var saveCalls []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "check_conservative" && c.Callee == "save" {
			saveCalls = append(saveCalls, c)
		}
	}
	if len(saveCalls) != 5 {
		t.Fatalf("check_conservative save count = %d, want 5: %+v", len(saveCalls), saveCalls)
	}
	for i := 0; i < 4; i++ {
		if saveCalls[i].Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("block-local save[%d] = %+v, want ResolutionUndetermined (must not leak module items)", i, saveCalls[i].Target)
		}
	}
	if !saveCalls[4].Target.Declares("src/lib.rs", "Repository") {
		t.Errorf("unshadowed r.save() = %+v, want Repository::save", saveCalls[4].Target)
	}
}

func TestResolverSoundnessBlockersAndExpressionEdges(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `pub mod wrapper_impls;
pub mod double_ref_clone;
pub mod blanket_impls;
pub mod generic_alias;
pub mod ns_and_wildcard;
pub mod expr_edges;
`,
		"src/wrapper_impls.rs": `pub mod p_only {
    pub trait P {
        fn ping(&self);
    }

    pub struct S;
    impl P for S {
        fn ping(&self) {}
    }

    impl<T> P for Box<T> {
        fn ping(&self) {}
    }

    pub fn call_box(x: Box<S>) {
        x.ping();
    }

    pub fn call_s(s: S) {
        s.ping();
    }
}

pub mod with_other {
    use super::p_only::P;

    pub trait Other {
        fn ping(&self);
    }

    impl<T: P> Other for Box<T> {
        fn ping(&self) {}
    }

    pub fn call_dyn_p(p: &dyn P) {
        p.ping();
    }
}

pub trait LocalLookup {
    fn role_of_id(&self) -> u8;
}

pub trait RoleRepository {
    fn role_of_id(&self) -> u8;
    fn save(&self);
}

impl<T: ?Sized> LocalLookup for Box<T> {
    fn role_of_id(&self) -> u8 { 1 }
}

pub struct Role;
impl Role {
    pub fn consult(&self, repo: Box<dyn RoleRepository>) {
        let _ = repo.role_of_id();
        repo.save();
    }
}
`,
		"src/double_ref_clone.rs": `pub struct Item;
impl Clone for Item {
    fn clone(&self) -> Self { Item }
}

pub fn via_single_ref(r: &Item) -> Item { r.clone() }
pub fn via_double_ref<'a>(r: &'a &'a Item) -> &'a Item { r.clone() }
pub fn via_deref_ref<'a>(r: &'a &'a Item) -> Item { (*r).clone() }
pub fn via_box(b: Box<Item>) -> Box<Item> { b.clone() }
pub fn via_deref_box(b: Box<Item>) -> Item { (*b).clone() }
`,
		"src/blanket_impls.rs": `pub mod trait_def {
    pub trait Bound {
        fn ping(&self);
    }

    pub trait Other {
        fn ping(&self);
    }

    impl<T: Bound> Other for T {
        fn ping(&self) {}
    }
}

pub struct A;
impl A {
    pub fn ping(&self) {}
}
impl trait_def::Bound for A {
    fn ping(&self) {}
}

pub mod with_other {
    #[allow(unused_imports)]
    use super::trait_def::Other;
    use super::A;

    pub fn call_blocked(a: A) {
        a.ping();
    }
}

pub mod without_other {
    use super::A;

    pub fn call_allowed(a: A) {
        a.ping();
    }
}
`,
		"src/generic_alias.rs": `pub struct T;
impl T {
    pub fn ping(&self) {}
}

pub struct A;
impl A {
    pub fn ping(&self) {}
}

pub type Alias<T = A> = T;

pub struct Holder {
    pub alias: Alias,
}

pub fn check(h: Holder) {
    h.alias.ping();
}
`,
		"src/ns_and_wildcard.rs": `pub mod funcs {
    pub fn target() {}
}

pub mod items {
    pub struct Box<T>(pub T);
    impl<T> Box<T> {
        pub fn save(&self) {}
    }
}

use funcs::target;
use items::*;

#[allow(non_camel_case_types)]
pub struct target {
    pub x: i32,
}

pub struct Uses {
    pub f: target,
    pub b: Box<u8>,
}

pub fn drive(u: Uses) {
    target();
    u.b.save();
}
`,
		"src/expr_edges.rs": `use std::ops::{Neg, Not};

pub struct A;
impl A {
    pub fn ping(&self) {}
}

pub struct B;
impl B {
    pub fn ping(&self) {}
}

impl Not for A {
    type Output = B;
    fn not(self) -> B { B }
}

impl Neg for A {
    type Output = B;
    fn neg(self) -> B { B }
}

pub struct IterWrap;
impl IterWrap {
    pub fn ping(&self) {}
}

impl IntoIterator for IterWrap {
    type Item = B;
    type IntoIter = std::iter::Empty<B>;
    fn into_iter(self) -> Self::IntoIter { std::iter::empty() }
}

pub trait ClosureExt {
    fn ping(&self);
}

impl<F: Fn() -> A> ClosureExt for F {
    fn ping(&self) {}
}

pub fn check_exprs(a: A, w: IterWrap) {
    (|| A {}).ping();
    (!a).ping();
    for item in w {
        item.ping();
    }
}

pub mod inner_closure {
    use super::A;

    pub fn call_in_closure() {
        let f = || {
            A {}.ping();
        };
        f();
    }
}

pub fn check_neg(a: A) {
    (-a).ping();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactImports, rule.FactDeclarations, rule.FactFieldTypes, rule.FactCalls, rule.FactResolvedCalls)

	assertUndet := func(file, owner, fnName, callee string) {
		t.Helper()
		c, ok := findCall(facts[file].Calls, owner, fnName, callee)
		if !ok {
			t.Fatalf("%s %s:%s missing %s() call", file, owner, fnName, callee)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined || c.Target.Reason == "" {
			t.Errorf("%s %s:%s %s() Target = %+v, want ResolutionUndetermined", file, owner, fnName, callee, c.Target)
		}
	}
	assertDeclCall := func(file, owner, fnName, callee, wantOwner string) {
		t.Helper()
		c, ok := findCall(facts[file].Calls, owner, fnName, callee)
		if !ok {
			t.Fatalf("%s %s:%s missing %s() call", file, owner, fnName, callee)
		}
		if !c.Target.Declares(file, wantOwner) || c.Target.Name != callee {
			t.Errorf("%s %s:%s %s() Target = %+v, want %s:%s::%s", file, owner, fnName, callee, c.Target, file, wantOwner, callee)
		}
	}

	// 1 & 2. Wrapper trait impls block wrapper receivers without attaching to inner bound P or dropping impls.
	assertUndet("src/wrapper_impls.rs", "", "call_box", "ping")
	assertDeclCall("src/wrapper_impls.rs", "", "call_dyn_p", "ping", "P")
	assertDeclCall("src/wrapper_impls.rs", "", "call_s", "ping", "S")
	assertUndet("src/wrapper_impls.rs", "Role", "consult", "role_of_id")
	assertDeclCall("src/wrapper_impls.rs", "Role", "consult", "save", "RoleRepository")

	// 2b. Clone on &Item resolves to Item::clone; &&Item and Box<Item> stay undetermined; *deref recovers Item::clone.
	assertDeclCall("src/double_ref_clone.rs", "", "via_single_ref", "clone", "Item")
	assertUndet("src/double_ref_clone.rs", "", "via_double_ref", "clone")
	assertDeclCall("src/double_ref_clone.rs", "", "via_deref_ref", "clone", "Item")
	assertUndet("src/double_ref_clone.rs", "", "via_box", "clone")
	assertDeclCall("src/double_ref_clone.rs", "", "via_deref_box", "clone", "Item")

	// 3. Blanket trait impls block concrete dispatch when in scope and allow it when not in scope.
	assertUndet("src/blanket_impls.rs", "", "call_blocked", "ping")
	assertDeclCall("src/blanket_impls.rs", "", "call_allowed", "ping", "A")

	// 4. Generic type aliases never resolve uninstantiated type parameters to unrelated module items.
	if f, ok := findField(facts["src/generic_alias.rs"].Declarations, "Holder", "alias"); !ok || !f.Type.Declares("src/generic_alias.rs", "Alias") {
		t.Errorf("generic_alias Holder.alias Type = %+v, want Declared(Alias)", f.Type)
	}
	assertUndet("src/generic_alias.rs", "", "check", "ping")

	// 5. Type/value namespaces stay distinct and declared wildcard shadows std prelude Box.
	if f, ok := findField(facts["src/ns_and_wildcard.rs"].Declarations, "Uses", "f"); !ok || !f.Type.Declares("src/ns_and_wildcard.rs", "target") {
		t.Errorf("ns_and_wildcard Uses.f Type = %+v, want struct target", f.Type)
	}
	if f, ok := findField(facts["src/ns_and_wildcard.rs"].Declarations, "Uses", "b"); !ok || !f.Type.Declares("src/ns_and_wildcard.rs", "Box") {
		t.Errorf("ns_and_wildcard Uses.b Type = %+v, want custom items::Box (not std Box)", f.Type)
	}
	if c, ok := findCall(facts["src/ns_and_wildcard.rs"].Calls, "", "drive", "target"); !ok || !c.Target.Declares("src/ns_and_wildcard.rs", "target") || c.Target.Owner != "" {
		t.Errorf("ns_and_wildcard drive target() = %+v, want funcs::target", c.Target)
	}
	assertDeclCall("src/ns_and_wildcard.rs", "", "drive", "save", "Box")

	// 6. Closure return value, unary !/-, and non-std IntoIterator stay undetermined, while calls inside closure body resolve.
	var exprPings []conformance.Call
	for _, c := range facts["src/expr_edges.rs"].Calls {
		if c.Enclosing == "check_exprs" && c.Callee == "ping" {
			exprPings = append(exprPings, c)
		}
	}
	if len(exprPings) != 3 {
		t.Fatalf("check_exprs ping count = %d, want 3: %+v", len(exprPings), exprPings)
	}
	for i, name := range []string{"(|| A {}).ping()", "(!a).ping()", "for item in w { item.ping() }"} {
		if exprPings[i].Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("%s = %+v, want ResolutionUndetermined", name, exprPings[i].Target)
		}
	}
	assertDeclCall("src/expr_edges.rs", "", "call_in_closure", "ping", "A")
	assertUndet("src/expr_edges.rs", "", "check_neg", "ping")
}

func TestLeadingColonColonAndMultiTargetResolution(t *testing.T) {
	// Leading :: must resolve against the external prelude even when local `mod std` shadows `std`.
	absRoot, absFiles := writeFiles(t, map[string]string{
		"Cargo.toml": "[package]\nname = \"abs\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"src/lib.rs": `pub mod caller;
pub mod std {
    pub mod env {
        pub fn args() {}
    }
    pub mod collections {
        pub struct HashMap<K, V>(pub K, pub V);
    }
}
use ::std::env::args as ext_args;
pub use ::std::env::args as abs_args;

pub struct Holder {
    pub ext_map: ::std::collections::HashMap<String, u32>,
    pub local_map: std::collections::HashMap<String, u32>,
}

pub fn call_paths() {
    let _ = ::std::env::args();
    let _ = std::env::args();
    let _ = ext_args();
}
`,
		"src/caller.rs": `pub fn call_reexport() {
    let _ = crate::abs_args();
}
`,
	})
	absFacts := produceFacts(t, absRoot, absFiles, rule.FactDeclarations, rule.FactFieldTypes, rule.FactCalls, rule.FactResolvedCalls)

	if f, ok := findField(absFacts["src/lib.rs"].Declarations, "Holder", "ext_map"); !ok ||
		f.Type.Resolution != conformance.ResolutionExternal || f.Type.Package != "std::collections" || f.Type.Name != "HashMap" {
		t.Errorf("Holder.ext_map Type = %+v, want External(std::collections::HashMap)", f.Type)
	}
	if f, ok := findField(absFacts["src/lib.rs"].Declarations, "Holder", "local_map"); !ok ||
		!f.Type.Declares("src/lib.rs", "HashMap") {
		t.Errorf("Holder.local_map Type = %+v, want Declared(src/lib.rs::HashMap)", f.Type)
	}
	var argsCalls []conformance.Call
	for _, c := range absFacts["src/lib.rs"].Calls {
		if c.Enclosing == "call_paths" && c.Callee == "args" {
			argsCalls = append(argsCalls, c)
		}
	}
	if len(argsCalls) != 2 {
		t.Fatalf("call_paths args() count = %d, want 2: %+v", len(argsCalls), argsCalls)
	}
	if argsCalls[0].Target.Resolution != conformance.ResolutionExternal || argsCalls[0].Target.Package != "std::env::args" || argsCalls[0].Target.Name != "args" {
		t.Errorf("::std::env::args() Target = %+v, want External(std::env::args)", argsCalls[0].Target)
	}
	if !argsCalls[1].Target.Declares("src/lib.rs", "args") {
		t.Errorf("std::env::args() Target = %+v, want Declared(src/lib.rs::args)", argsCalls[1].Target)
	}
	if c, ok := findCall(absFacts["src/lib.rs"].Calls, "", "call_paths", "ext_args"); !ok ||
		c.Target.Resolution != conformance.ResolutionExternal || c.Target.Package != "std::env::args" || c.Target.Name != "args" {
		t.Errorf("ext_args() Target = %+v, want External(std::env::args)", c.Target)
	}
	if c, ok := findCall(absFacts["src/caller.rs"].Calls, "", "call_reexport", "abs_args"); !ok ||
		c.Target.Resolution != conformance.ResolutionExternal || c.Target.Package != "std::env::args" || c.Target.Name != "args" {
		t.Errorf("crate::abs_args() Target = %+v, want External(std::env::args)", c.Target)
	}

	// Rust 2015 crate without explicit edition resolves ::dep::call() against crate root mod dep.
	ed2015Root, ed2015Files := writeFiles(t, map[string]string{
		"Cargo.toml":    "[package]\nname = \"legacy2015\"\nversion = \"0.1.0\"\n",
		"src/lib.rs":    "pub mod dep;\npub mod caller;\n",
		"src/dep.rs":    "pub fn call() {}\n",
		"src/caller.rs": "pub fn run() { ::dep::call(); }\n",
	})
	ed2015Facts := produceFacts(t, ed2015Root, ed2015Files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	if c, ok := findCall(ed2015Facts["src/caller.rs"].Calls, "", "run", "call"); !ok ||
		!c.Target.Declares("src/dep.rs", "call") {
		t.Errorf("Rust 2015 ::dep::call() Target = %+v, want Declared(src/dep.rs::call)", c.Target)
	}

	// Shared common.rs across lib and bin targets must stay undetermined where targets diverge
	// (including lib-only inherent methods) and agree only where both targets resolve identically.
	multiRoot, multiFiles := writeFiles(t, map[string]string{
		"Cargo.toml": "[package]\nname = \"multitarget\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"src/lib.rs": `pub mod common;
pub mod lib_impl;
#[path = "dep.rs"]
pub mod dep;
#[path = "shared.rs"]
pub mod shared;
pub fn call_lib_only(s: &shared::SharedType) {
    let _ = s.to_string();
}
`,
		"src/main.rs": `pub mod common;
#[path = "dep_bin.rs"]
pub mod dep;
#[path = "shared.rs"]
pub mod shared;
fn main() {}
`,
		"src/lib_impl.rs": `use crate::shared::SharedType;
impl SharedType {
    pub fn to_string(&self) -> String { String::new() }
}
`,
		"src/dep.rs": `pub trait Ambig {
    fn only(&self);
}
impl Ambig for crate::shared::SharedType {
    fn only(&self) {}
}
pub fn call() {}
`,
		"src/dep_bin.rs": `pub trait Ambig {
    fn only(&self);
}
impl Ambig for crate::shared::SharedType {
    fn only(&self) {}
}
pub fn call() {}
`,
		"src/shared.rs": `pub struct SharedType;
impl std::fmt::Display for SharedType {
    fn fmt(&self, _f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result { Ok(()) }
}
pub fn helper() {}
`,
		"src/common.rs": `use crate::dep::call as aliased_call;
use crate::dep::Ambig;

pub struct CommonHolder {
    pub shared_f: crate::shared::SharedType,
}

pub fn run(s: crate::shared::SharedType) {
    crate::dep::call();
    aliased_call();
    crate::shared::helper();
    s.only();
    let _ = s.to_string();
}
`,
	})
	multiFacts := produceFacts(t, multiRoot, multiFiles, rule.FactDeclarations, rule.FactFieldTypes, rule.FactCalls, rule.FactResolvedCalls)

	if f, ok := findField(multiFacts["src/common.rs"].Declarations, "CommonHolder", "shared_f"); !ok ||
		!f.Type.Declares("src/shared.rs", "SharedType") {
		t.Errorf("CommonHolder.shared_f Type = %+v, want Declared(src/shared.rs::SharedType)", f.Type)
	}
	if c, ok := findCall(multiFacts["src/common.rs"].Calls, "", "run", "call"); !ok ||
		c.Target.Resolution != conformance.ResolutionUndetermined {
		t.Errorf("shared common.rs crate::dep::call() = %+v, want ResolutionUndetermined", c.Target)
	}
	if c, ok := findCall(multiFacts["src/common.rs"].Calls, "", "run", "aliased_call"); !ok ||
		c.Target.Resolution != conformance.ResolutionUndetermined {
		t.Errorf("shared common.rs aliased_call() = %+v, want ResolutionUndetermined", c.Target)
	}
	if c, ok := findCall(multiFacts["src/common.rs"].Calls, "", "run", "only"); !ok ||
		c.Target.Resolution != conformance.ResolutionUndetermined {
		t.Errorf("shared common.rs trait call s.only() = %+v, want ResolutionUndetermined", c.Target)
	}
	if c, ok := findCall(multiFacts["src/common.rs"].Calls, "", "run", "to_string"); !ok ||
		c.Target.Resolution != conformance.ResolutionUndetermined {
		t.Errorf("shared common.rs lib-only inherent s.to_string() = %+v, want ResolutionUndetermined", c.Target)
	}
	if c, ok := findCall(multiFacts["src/lib.rs"].Calls, "", "call_lib_only", "to_string"); !ok ||
		!c.Target.Declares("src/lib_impl.rs", "SharedType") || c.Target.Name != "to_string" {
		t.Errorf("lib-only call_lib_only s.to_string() = %+v, want Declared(src/lib_impl.rs::SharedType::to_string)", c.Target)
	}
	if c, ok := findCall(multiFacts["src/common.rs"].Calls, "", "run", "helper"); !ok ||
		!c.Target.Declares("src/shared.rs", "helper") {
		t.Errorf("shared common.rs crate::shared::helper() = %+v, want Declared(src/shared.rs::helper)", c.Target)
	}
}

func TestRustGenericReturnAndFieldSubstitution(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "generic_ret"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": `pub struct T;

impl T {
    pub fn save(&self) {}
}

pub trait Repository {
    fn save(&self);
}

#[derive(Debug)]
pub struct Widget;

impl Widget {
    pub fn save(&self) {}
}

impl Repository for Widget {
    fn save(&self) {}
}

pub fn identity<T: Repository>(x: T) -> T {
    x.save();
    x
}

pub fn wrap_opt<T: Repository>(x: T) -> Option<T> {
    Some(x)
}

pub fn wrap_vec<T: Repository>(x: T) -> Vec<T> {
    vec![x]
}

pub fn wrap_box<T: Repository>(x: T) -> Box<T> {
    Box::new(x)
}

pub fn make_widget<T: Repository>(_x: T) -> Result<Widget, T> {
    Ok(Widget)
}

pub fn make_opaque() -> impl Repository {
    Widget
}

pub struct Svc;

impl Svc {
    pub fn pass<T: Repository>(&self, x: T) -> T {
        x
    }
}

pub struct GenericSvc<T: Repository> {
    pub repo: T,
}

impl<T: Repository> GenericSvc<T> {
    pub fn get(&self) -> &T {
        &self.repo
    }

    pub fn self_field(&self) {
        self.repo.save();
    }
}

pub struct BorrowedSvc<'a, T: Repository> {
    pub repo: &'a T,
}

pub fn call_identity_outside() {
    let v = identity(Widget);
    v.save();
}

pub fn call_svc_pass() {
    let svc = Svc;
    svc.pass(Widget).save();
}

pub fn call_gsvc_get() {
    let gsvc = GenericSvc { repo: Widget };
    gsvc.get().save();
}

pub fn call_gsvc_unannotated_field() {
    let gsvc = GenericSvc { repo: Widget };
    gsvc.repo.save();
}

pub fn generic_caller_unwrap<T: Repository>() {
    wrap_opt(Widget).unwrap().save();
}

pub fn generic_caller_if_let<T: Repository>() {
    if let Some(opt_val) = wrap_opt(Widget) {
        opt_val.save();
    }
}

pub fn generic_caller_for_loop<T: Repository>() {
    for vec_val in wrap_vec(Widget) {
        vec_val.save();
    }
}

pub fn generic_caller_box<T: Repository>() {
    wrap_box(Widget).save();
}

pub fn concrete_ok() {
    make_widget(Widget).unwrap().save();
}

pub fn concrete_err() {
    if let Err(err_val) = make_widget(Widget) {
        err_val.save();
    }
}

pub fn concrete_opaque() {
    make_opaque().save();
}

pub fn concrete_field(s: GenericSvc<Widget>) {
    s.repo.save();
}

pub fn concrete_ref_field(r: &GenericSvc<Widget>) {
    r.repo.save();
}

pub fn concrete_let_field() {
    let typed: GenericSvc<Widget> = GenericSvc { repo: Widget };
    typed.repo.save();
}

pub fn borrowed_field(b: BorrowedSvc<'_, Widget>) {
    b.repo.save();
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	// Inside the generic function/impl body, bounded type parameter calls still resolve to Repository::save.
	if c, ok := findCall(lib.Calls, "", "identity", "save"); !ok ||
		!c.Target.Declares("src/lib.rs", "Repository") || c.Target.Name != "save" {
		t.Errorf("identity::x.save() = %+v, want Declared(Repository::save)", c.Target)
	}
	if c, ok := findCall(lib.Calls, "GenericSvc", "self_field", "save"); !ok ||
		!c.Target.Declares("src/lib.rs", "Repository") || c.Target.Name != "save" {
		t.Errorf("GenericSvc::self_field self.repo.save() = %+v, want Declared(Repository::save)", c.Target)
	}

	// Unsubstituted generic returns and wrapper/field escapes must remain ResolutionUndetermined.
	for _, tc := range []struct {
		owner  string
		caller string
	}{
		{"", "call_identity_outside"},
		{"", "call_svc_pass"},
		{"", "call_gsvc_get"},
		{"", "call_gsvc_unannotated_field"},
		{"", "generic_caller_unwrap"},
		{"", "generic_caller_if_let"},
		{"", "generic_caller_for_loop"},
		{"", "generic_caller_box"},
		{"", "concrete_err"},
	} {
		c, ok := findCall(lib.Calls, tc.owner, tc.caller, "save")
		if !ok {
			t.Fatalf("%s.%s save() call not found", tc.owner, tc.caller)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("%s.%s save() = %+v, want ResolutionUndetermined", tc.owner, tc.caller, c.Target)
		}
	}

	// Concrete Result payload, opaque impl Trait, and substituted generic struct fields resolve cleanly.
	for _, tc := range []struct {
		caller string
		target string
	}{
		{"concrete_ok", "Widget"},
		{"concrete_opaque", "Repository"},
		{"concrete_field", "Widget"},
		{"concrete_ref_field", "Widget"},
		{"concrete_let_field", "Widget"},
		{"borrowed_field", "Widget"},
	} {
		c, ok := findCall(lib.Calls, "", tc.caller, "save")
		if !ok {
			t.Fatalf("%s save() call not found", tc.caller)
		}
		if !c.Target.Declares("src/lib.rs", tc.target) || c.Target.Name != "save" {
			t.Errorf("%s save() = %+v, want Declared(%s::save)", tc.caller, c.Target, tc.target)
		}
	}
}

func TestTupleFieldsCratePrefixAndConditionalModAndUFCS(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "soundness_round2"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": `pub mod a;
pub mod b;
pub mod c;
#[path = "actual.rs"]
pub mod first;
#[path = "actual.rs"]
pub mod second;
#[cfg_attr(feature = "alt", path = "alt.rs")]
pub mod backend;

pub trait T {
    fn go(&self);
    fn def(&self) {}
}

pub struct A;

impl A {
    pub fn make() -> Self {
        A
    }
}

impl T for A {
    fn go(&self) {}
}

pub struct DefaultA;

impl T for DefaultA {
    fn go(&self) {}
}

pub fn call_second() {
    crate::second::go();
}

pub fn call_backend() {
    crate::backend::go();
}

pub fn call_some_unwrap() {
    let o = Some(A::make());
    o.unwrap();
}

pub fn call_ok_unwrap() {
    let r: Result<A, ()> = Ok(A::make());
    r.unwrap();
}

pub fn call_ok_inferred() {
    let r = Ok::<A, ()>(A::make());
    r.unwrap();
}

pub fn call_qualified_some_unwrap() {
    Option::Some(A::make()).unwrap();
}

pub fn call_ufcs(a: &A) {
    <A as T>::go(a);
}

pub fn call_trait_ufcs(a: &A) {
    T::go(a);
}

pub fn call_default_ufcs(d: &DefaultA) {
    <DefaultA as T>::def(d);
}

pub fn call_generic_ufcs<R: T>(r: &R) {
    <R as T>::go(r);
}

pub fn call_generic_trait_ufcs<R: T>(r: &R) {
    T::go(r);
}
`,
		"src/a.rs": `pub struct W1(crate::b::Y);
pub struct W3(crate::b::Y<crate::c::Z>);
pub enum E {
    V(crate::b::Y),
}
`,
		"src/b.rs":       "pub struct Y<P = ()>(pub P);\n",
		"src/c.rs":       "pub struct Z;\n",
		"src/actual.rs":  "pub fn go() {}\n",
		"src/backend.rs": "pub fn go() {}\n",
		"src/alt.rs":     "pub fn go() {}\n",
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactFieldTypes, rule.FactCalls, rule.FactResolvedCalls)

	// 1. Tuple struct/enum fields prefixed with `crate::` resolve Type and Holds (without false Exported).
	aFacts := facts["src/a.rs"]
	if f, ok := findField(aFacts.Declarations, "W1", "0"); !ok ||
		f.Exported ||
		!f.Type.Declares("src/b.rs", "Y") ||
		len(f.Holds) != 1 || !f.Holds[0].Declares("src/b.rs", "Y") {
		t.Errorf("W1.0 = %+v, want unexported Type/Holds src/b.rs::Y", f)
	}
	if f, ok := findField(aFacts.Declarations, "W3", "0"); !ok ||
		f.Exported ||
		!f.Type.Declares("src/b.rs", "Y") ||
		len(f.Holds) != 2 || !f.Holds[0].Declares("src/b.rs", "Y") || !f.Holds[1].Declares("src/c.rs", "Z") {
		t.Errorf("W3.0 = %+v, want Holds [src/b.rs::Y, src/c.rs::Z]", f)
	}
	if f, ok := findField(aFacts.Declarations, "E", "V.0"); !ok ||
		!f.Exported ||
		!f.Type.Declares("src/b.rs", "Y") ||
		len(f.Holds) != 1 || !f.Holds[0].Declares("src/b.rs", "Y") {
		t.Errorf("E.V.0 = %+v, want exported Type/Holds src/b.rs::Y", f)
	}

	lib := facts["src/lib.rs"]
	// 2. Second module alias targeting actual.rs resolves calls to src/actual.rs::go.
	if c, ok := findCall(lib.Calls, "", "call_second", "go"); !ok ||
		!c.Target.Declares("src/actual.rs", "go") {
		t.Errorf("call_second crate::second::go() = %+v, want Declared(src/actual.rs::go)", c.Target)
	}
	// 3. Conditional cfg_attr module with multiple target files stays ResolutionUndetermined.
	if c, ok := findCall(lib.Calls, "", "call_backend", "go"); !ok ||
		c.Target.Resolution != conformance.ResolutionUndetermined {
		t.Errorf("call_backend crate::backend::go() = %+v, want ResolutionUndetermined", c.Target)
	}
	// 4. Some/Ok variant constructors return Option/Result receivers for downstream .unwrap().
	for _, tc := range []struct {
		caller string
		owner  string
	}{
		{"call_some_unwrap", "Option"},
		{"call_ok_unwrap", "Result"},
		{"call_ok_inferred", "Result"},
		{"call_qualified_some_unwrap", "Option"},
	} {
		c, ok := findCall(lib.Calls, "", tc.caller, "unwrap")
		if !ok {
			t.Fatalf("%s unwrap() call not found", tc.caller)
		}
		if c.Receiver.Resolution != conformance.ResolutionExternal || c.Receiver.Name != tc.owner {
			t.Errorf("%s unwrap() Receiver = %+v, want External(%s)", tc.caller, c.Receiver, tc.owner)
		}
		if c.Target.Resolution != conformance.ResolutionExternal || c.Target.Owner != tc.owner || c.Target.Name != "unwrap" {
			t.Errorf("%s unwrap() Target = %+v, want External(%s::unwrap)", tc.caller, c.Target, tc.owner)
		}
	}
	// 5. Concrete UFCS <A as T>::go and T::go(&a) resolve to A::go; default method resolves to T::def; generic resolves to T::go.
	for _, tc := range []struct {
		caller string
		callee string
		owner  string
	}{
		{"call_ufcs", "go", "A"},
		{"call_trait_ufcs", "go", "A"},
		{"call_default_ufcs", "def", "T"},
		{"call_generic_ufcs", "go", "T"},
		{"call_generic_trait_ufcs", "go", "T"},
	} {
		c, ok := findCall(lib.Calls, "", tc.caller, tc.callee)
		if !ok {
			t.Fatalf("%s %s() call not found", tc.caller, tc.callee)
		}
		if !c.Target.Declares("src/lib.rs", tc.owner) || c.Target.Name != tc.callee {
			t.Errorf("%s %s() Target = %+v, want Declared(src/lib.rs::%s::%s)", tc.caller, tc.callee, c.Target, tc.owner, tc.callee)
		}
	}
}

func TestAuditRoundTwoRegressions(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `#[cfg(feature = "alpha")]
#[path = "facade_a.rs"]
pub mod facade;

#[cfg(not(feature = "alpha"))]
#[path = "facade_b.rs"]
pub mod facade;

pub mod a;
pub mod b;

pub fn drive_reexport() {
    crate::facade::target();
}

pub mod single {
    #[cfg(feature = "alpha")]
    pub fn conflict() {}
    #[cfg(not(feature = "alpha"))]
    pub use crate::b::target as conflict;
}

pub fn drive_conflict() {
    crate::single::conflict();
}

use std::borrow::Cow;
use std::cell::UnsafeCell;
use std::pin::Pin;
use std::rc::Rc;
use std::sync::{Arc, Weak};

pub struct Repo;
impl Repo {
    pub fn save(&self) {}
}

pub trait Repository {
    fn find(&self);
}

#[derive(Clone)]
pub struct Widget;
impl Widget {
    pub fn clone(&self) -> Repo { Repo }
    pub fn eq(&self, _other: &Self) -> Repo { Repo }
    pub fn as_ref(&self) -> Repo { Repo }
    pub fn to_mut(&self) -> Repo { Repo }
    pub fn get(&self) -> Repo { Repo }
    pub fn custom(&self) -> Repo { Repo }
}

pub fn wrapper_calls(
    arc_w: Arc<Widget>,
    box_w: Box<Widget>,
    _rc_w: Rc<Widget>,
    mut pin_w: Pin<&mut Widget>,
    mut cow_w: Cow<'_, Widget>,
    weak_w: Weak<Widget>,
    cell_w: UnsafeCell<Widget>,
    single_ref: &Widget,
    double_ref: &&Widget,
) {
    let _ = arc_w.clone();
    let _ = double_ref.clone();
    let _ = box_w.eq(&Widget);
    let _ = pin_w.as_mut();
    let _ = cow_w.to_mut();
    let _ = weak_w.strong_count();
    let _ = cell_w.get();
    arc_w.custom().save();
    single_ref.clone().save();
}

pub fn range_index_calls(
    repos: Vec<Repo>,
    dyn_repos: Vec<Box<dyn Repository>>,
    by_range: std::collections::HashMap<std::ops::Range<usize>, Repo>,
    idx: Option<usize>,
) {
    let slice_dyn = &dyn_repos[..];
    let _ = slice_dyn.len();
    let s2 = &repos[0..1];
    let _ = s2.len();
    let r = std::ops::RangeInclusive::new(0usize, 1usize);
    let s3 = &repos[r];
    let _ = s3.len();
    let r2 = 0..1;
    let s4 = &repos[r2];
    let _ = s4.len();
    let s5 = &repos[..];
    s5[0].save();
    for item in &repos[0..] {
        item.save();
    }
    if let Ok(i) = idx.ok_or(()) {
        repos[i].save();
    }
    by_range[&(0..1)].save();
}

pub trait T {
    fn go(&self);
    fn take(self);
}
pub struct A;
impl T for A {
    fn go(&self) {}
    fn take(self) {}
}
impl T for &A {
    fn go(&self) {}
    fn take(self) {}
}

pub fn trait_ref_calls(owned: A, ref_a: &A) {
    T::go(&owned);
    T::go(ref_a);
    T::go(&ref_a);
    T::take(ref_a);
}

pub trait UnitUnwrap {
    fn unwrap(self);
}
impl UnitUnwrap for () {
    fn unwrap(self) {}
}

pub fn aliased_drop_call() {
    use std::mem::drop as Some;
    Some(Repo).unwrap();
}
`,
		"src/facade_a.rs": "pub use crate::a::target;\n",
		"src/facade_b.rs": "pub use crate::b::target;\n",
		"src/a.rs":        "pub fn target() {}\n",
		"src/b.rs":        "pub fn target() {}\n",
	})
	facts := produceFacts(t, root, files, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	assertUndetCall := func(fnName, callee string) {
		t.Helper()
		c, ok := findCall(lib.Calls, "", fnName, callee)
		if !ok {
			t.Fatalf("%s missing %s() call", fnName, callee)
		}
		if c.Target.Resolution != conformance.ResolutionUndetermined || c.Target.Reason == "" {
			t.Errorf("%s %s() Target = %+v, want ResolutionUndetermined", fnName, callee, c.Target)
		}
	}

	// 1. Conditional multi-target re-export and conditional local-vs-reexport conflict stay undetermined.
	assertUndetCall("drive_reexport", "target")
	assertUndetCall("drive_conflict", "conflict")

	// 2. Stdlib wrapper and nested-ref methods must not fall through to inner Widget methods.
	for _, c := range lib.Calls {
		if c.Enclosing != "wrapper_calls" {
			continue
		}
		switch c.Callee {
		case "eq", "as_mut", "to_mut":
			if c.Target.Resolution != conformance.ResolutionUndetermined {
				t.Errorf("wrapper_calls %s() Target = %+v, want ResolutionUndetermined", c.Callee, c.Target)
			}
		case "strong_count":
			if c.Target.Resolution != conformance.ResolutionExternal || c.Target.Owner != "Weak" {
				t.Errorf("wrapper_calls strong_count() Target = %+v, want External(Weak::strong_count)", c.Target)
			}
		case "get":
			if c.Target.Resolution != conformance.ResolutionExternal || c.Target.Owner != "UnsafeCell" {
				t.Errorf("wrapper_calls get() Target = %+v, want External(UnsafeCell::get)", c.Target)
			}
		case "custom":
			if !c.Target.Declares("src/lib.rs", "Widget") || c.Target.Name != "custom" {
				t.Errorf("wrapper_calls custom() Target = %+v, want Declared(Widget::custom)", c.Target)
			}
		case "save":
			if !c.Target.Declares("src/lib.rs", "Repo") || c.Target.Name != "save" {
				t.Errorf("wrapper_calls save() Target = %+v, want Declared(Repo::save)", c.Target)
			}
		}
	}
	// Verify specifically that single_ref.clone() resolved to Widget::clone while arc_w.clone() did not.
	var clones []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "wrapper_calls" && c.Callee == "clone" {
			clones = append(clones, c)
		}
	}
	if len(clones) != 3 {
		t.Fatalf("wrapper_calls clone count = %d, want 3: %+v", len(clones), clones)
	}
	if clones[0].Target.Resolution != conformance.ResolutionUndetermined ||
		clones[1].Target.Resolution != conformance.ResolutionUndetermined ||
		!clones[2].Target.Declares("src/lib.rs", "Widget") {
		t.Errorf("wrapper_calls clones = %+v, want [undet, undet, Widget::clone]", clones)
	}

	// 3. Range indexing yields undetermined slice type for .len(), preserves element indexing/iteration & map indexing.
	var saves int
	for _, c := range lib.Calls {
		if c.Enclosing != "range_index_calls" {
			continue
		}
		switch c.Callee {
		case "len":
			if c.Receiver.Resolution != conformance.ResolutionUndetermined || c.Target.Resolution != conformance.ResolutionUndetermined {
				t.Errorf("range_index_calls slice len() = %+v, want undetermined receiver and target", c)
			}
		case "save":
			saves++
			if !c.Target.Declares("src/lib.rs", "Repo") || c.Target.Name != "save" {
				t.Errorf("range_index_calls save() Target = %+v, want Declared(Repo::save)", c.Target)
			}
		}
	}
	if saves != 4 {
		t.Errorf("range_index_calls Repo::save count = %d, want 4", saves)
	}

	// 4. Trait-qualified T::go/T::take guard against impl T for &A.
	var gos []conformance.Call
	for _, c := range lib.Calls {
		if c.Enclosing == "trait_ref_calls" && c.Callee == "go" {
			gos = append(gos, c)
		}
	}
	if len(gos) != 3 {
		t.Fatalf("trait_ref_calls go count = %d, want 3: %+v", len(gos), gos)
	}
	if !gos[0].Target.Declares("src/lib.rs", "A") ||
		!gos[1].Target.Declares("src/lib.rs", "A") ||
		gos[2].Target.Resolution != conformance.ResolutionUndetermined {
		t.Errorf("trait_ref_calls go = %+v, want [A::go, A::go, undet]", gos)
	}
	assertUndetCall("trait_ref_calls", "take")

	// 5. Aliased std::mem::drop as Some must NOT produce Option return type.
	cSome, ok := findCall(lib.Calls, "", "aliased_drop_call", "Some")
	if !ok || cSome.Target.Resolution != conformance.ResolutionExternal || cSome.Target.Package != "std::mem::drop" || cSome.Target.Name != "drop" {
		t.Errorf("aliased_drop_call Some() = %+v, want External(std::mem::drop::drop)", cSome)
	}
	cUnwrap, ok := findCall(lib.Calls, "", "aliased_drop_call", "unwrap")
	if !ok || cUnwrap.Target.Resolution != conformance.ResolutionUndetermined {
		t.Errorf("aliased_drop_call unwrap() = %+v, want ResolutionUndetermined (must not treat std::mem::drop as Option::Some)", cUnwrap)
	}
}

func TestAsyncFnAndAwaitReturnTypes(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/lib.rs": `use std::future::IntoFuture;

pub trait Repository {
    fn save(&self);
}

pub struct Factory;
impl Factory {
    pub async fn make(&self, r: Box<dyn Repository>) -> Box<dyn Repository> {
        r
    }
    pub async fn make_unit(&self) {}
}

pub trait AsyncFactory {
    #[allow(async_fn_in_trait)]
    async fn create(&self, r: Box<dyn Repository>) -> Box<dyn Repository>;
}

pub async fn make_repo(r: Box<dyn Repository>) -> Box<dyn Repository> {
    r
}

pub async fn make_result(r: Box<dyn Repository>) -> Result<Box<dyn Repository>, ()> {
    Ok(r)
}

fn dummy_repo() -> Box<dyn Repository> {
    loop {}
}

pub async fn unawaited_fn() {
    let _ = make_repo(dummy_repo()).into_future();
}

pub async fn unawaited_bound_fn() {
    let fut = make_repo(dummy_repo());
    let _ = fut.into_future();
}

pub async fn unawaited_method(f: &Factory) {
    let _ = f.make(dummy_repo()).into_future();
    let _ = f.make_unit().into_future();
}

pub async fn unawaited_trait<F: AsyncFactory>(af: &F) {
    let _ = af.create(dummy_repo()).into_future();
}

pub async fn unawaited_block() {
    let _ = (async { dummy_repo() }).into_future();
}

pub async fn awaited_fn() {
    make_repo(dummy_repo()).await.save();
}

pub async fn awaited_bound_fn() {
    let fut = make_repo(dummy_repo());
    fut.await.save();
}

pub async fn awaited_method(f: &Factory) {
    f.make(dummy_repo()).await.save();
}

pub async fn awaited_trait<F: AsyncFactory>(af: &F) {
    af.create(dummy_repo()).await.save();
}

pub async fn awaited_block() {
    (async { dummy_repo() }).await.save();
}

pub async fn awaited_try() -> Result<(), ()> {
    make_result(dummy_repo()).await?.save();
    Ok(())
}
`,
	})
	facts := produceFacts(t, root, files, rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls)
	lib := facts["src/lib.rs"]

	// Unawaited async calls and blocks produce undetermined future receivers, never the output Repository.
	for _, fnName := range []string{"unawaited_fn", "unawaited_bound_fn", "unawaited_trait", "unawaited_block"} {
		c, ok := findCall(lib.Calls, "", fnName, "into_future")
		if !ok {
			t.Fatalf("%s missing into_future() call", fnName)
		}
		if c.Receiver.Resolution != conformance.ResolutionUndetermined || c.Target.Resolution != conformance.ResolutionUndetermined {
			t.Errorf("%s into_future() = %+v, want undetermined receiver and target", fnName, c)
		}
	}
	var methodFutures int
	for _, c := range lib.Calls {
		if c.Enclosing == "unawaited_method" && c.Callee == "into_future" {
			methodFutures++
			if c.Receiver.Resolution != conformance.ResolutionUndetermined || c.Target.Resolution != conformance.ResolutionUndetermined {
				t.Errorf("unawaited_method into_future() = %+v, want undetermined receiver and target", c)
			}
		}
	}
	if methodFutures != 2 {
		t.Errorf("unawaited_method into_future() count = %d, want 2", methodFutures)
	}

	// .await unwraps the future output so downstream calls (including after .await?) resolve to Repository::save.
	for _, fnName := range []string{"awaited_fn", "awaited_bound_fn", "awaited_method", "awaited_trait", "awaited_block", "awaited_try"} {
		c, ok := findCall(lib.Calls, "", fnName, "save")
		if !ok {
			t.Fatalf("%s missing save() call", fnName)
		}
		if !c.Target.Declares("src/lib.rs", "Repository") || c.Target.Name != "save" {
			t.Errorf("%s save() Target = %+v, want Declared(src/lib.rs::Repository::save)", fnName, c.Target)
		}
	}
}
