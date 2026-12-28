package rust

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func writeFiles(t *testing.T, files map[string]string) (string, []conformance.ObservedFile) {
	t.Helper()
	root := t.TempDir()
	var observed []conformance.ObservedFile
	for p, content := range files {
		abs := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		observed = append(observed, conformance.ObservedFile{Path: p, Size: int64(len(content))})
	}
	sort.Slice(observed, func(i, j int) bool { return observed[i].Path < observed[j].Path })
	return root, observed
}

func produce(t *testing.T, root string, files []conformance.ObservedFile) map[string]conformance.LanguageFacts {
	t.Helper()
	facts, err := NewProducer().Facts(root, files, nil)
	if err != nil {
		t.Fatalf("Facts: %v", err)
	}
	return facts
}

func TestQualifiedPathRetainedAsDependency(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "orders"
version = "0.1.0"
edition = "2024"

[dependencies]
serde = { version = "1.0", features = ["derive"] }
serde_json = "1.0"
time = "0.3"
`,
		"src/lib.rs": `pub mod domain;
pub mod infra;
`,
		"src/infra/mod.rs": `pub mod db;
`,
		"src/infra/db.rs": `pub fn save(_raw: &str) {}
`,
		"src/domain.rs": `#[derive(serde::Serialize)]
pub enum OrderStatus {
    Confirmed,
}

pub fn run<T: Iterator>(items: Vec<T::Item>) -> std::io::Result<()> {
    let _ = items;
    let _ = OrderStatus::Confirmed;
    let _ = Vec::<i32>::new();
    let _ = std::fs::read_to_string("x")?;
    let raw = serde_json::to_string(&OrderStatus::Confirmed);
    crate::infra::db::save(&raw);
    let _ = ::unknown_dep::call();
    mod time {
        pub fn now() {}
    }
    time::now();
    Ok(())
}
`,
	})
	facts := produce(t, root, files)
	fa, ok := facts["src/domain.rs"]
	if !ok || fa.ParseFailure != "" {
		t.Fatalf("src/domain.rs facts: %+v", fa)
	}

	type want struct {
		path  string
		class conformance.ImportClass
		tf    string
	}
	wants := []want{
		{"serde", conformance.ImportExternal, ""},
		{"std::io", conformance.ImportStdlib, ""},
		{"std::fs::read_to_string", conformance.ImportStdlib, ""},
		{"serde_json", conformance.ImportExternal, ""},
		{"crate::infra::db::save", conformance.ImportInternal, "src/infra/db.rs"},
		{"unknown_dep::call", conformance.ImportUnknown, ""},
	}
	if len(fa.Imports) != len(wants) {
		t.Fatalf("imports (%d): %+v", len(fa.Imports), fa.Imports)
	}
	for i, w := range wants {
		got := fa.Imports[i]
		if got.Path != w.path || got.Class != w.class || got.TargetFile != w.tf {
			t.Errorf("[%d] = {path=%q class=%s tf=%q td=%q line=%d}, want {path=%q class=%s tf=%q}",
				i, got.Path, got.Class, got.TargetFile, got.TargetDir, got.Line, w.path, w.class, w.tf)
		}
	}
}

func TestUseTreeFlatteningAndClassification(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "billing"
version = "0.1.0"
edition = "2024"

[dependencies]
uuid = "1.0"
serde-json = "1.0"
renamed_alias = { package = "real-dep", version = "0.2" }
`,
		"src/lib.rs": `pub mod model;
`,
		"src/model.rs": `use std::collections::{BTreeMap, HashMap as Map};
use core::fmt;
use alloc::vec::Vec;
use uuid::{self, Uuid};
use serde_json::Value;
use renamed_alias::Thing;
use missing_crate::Ghost;
extern crate alloc as my_alloc;
extern crate serde_json as sj;

pub fn check() {
    let _ = sj::json!({});
}
`,
	})
	facts := produce(t, root, files)
	fa := facts["src/model.rs"]
	if fa.ParseFailure != "" || !fa.ImportsAvailable || fa.Package != "billing" {
		t.Fatalf("src/model.rs header: %+v", fa)
	}
	type want struct {
		path  string
		class conformance.ImportClass
	}
	wants := []want{
		{"std::collections", conformance.ImportStdlib},
		{"core::fmt", conformance.ImportStdlib},
		{"alloc::vec", conformance.ImportStdlib},
		{"uuid", conformance.ImportExternal},
		{"serde_json", conformance.ImportExternal},
		{"real_dep", conformance.ImportExternal},
		{"missing_crate::Ghost", conformance.ImportUnknown},
		{"alloc", conformance.ImportStdlib},
		{"serde_json", conformance.ImportExternal},
		{"serde_json", conformance.ImportExternal},
	}
	if len(fa.Imports) != len(wants) {
		t.Fatalf("imports (%d): %+v", len(fa.Imports), fa.Imports)
	}
	for i, w := range wants {
		if fa.Imports[i].Path != w.path || fa.Imports[i].Class != w.class {
			t.Errorf("[%d] = %+v, want %+v", i, fa.Imports[i], w)
		}
	}
}

func TestCargoWorkspaceAndModuleTree(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[workspace]
members = ["crates/*"]
resolver = "2"

[workspace.dependencies]
order-domain = { path = "crates/order-domain" }
thiserror = "2.0"
`,
		"crates/order-domain/Cargo.toml": `[package]
name = "order-domain"
version = "0.1.0"

[dependencies]
thiserror = { workspace = true }
`,
		"crates/order-domain/src/lib.rs": `pub mod order;
#[path = "custom/alt_pricing.rs"]
pub mod pricing;
pub use order::Order;
`,
		"crates/order-domain/src/order/mod.rs": `pub mod line;
pub struct Order;
`,
		"crates/order-domain/src/order/line.rs": `use super::Order;
use thiserror::Error;
#[derive(Error)]
pub struct LineError;
pub fn parent() -> Order { Order }
`,
		"crates/order-domain/src/custom/alt_pricing.rs": `use crate::order::line::LineError;
pub fn fee() -> Option<LineError> { None }
`,
		"crates/order-app/Cargo.toml": `[package]
name = "order-app"
version = "0.1.0"

[dependencies]
order-domain = { workspace = true }
`,
		"crates/order-app/src/lib.rs": `pub fn handle() {}
`,
		"crates/order-app/src/main.rs": `use order_domain::Order;
use order_domain::pricing::fee;
use order_app::handle;

fn main() {
    let _ = fee();
    handle();
}
`,
	})
	facts := produce(t, root, files)

	lib := facts["crates/order-domain/src/lib.rs"]
	if lib.Package != "order_domain" {
		t.Fatalf("lib package = %q, want order_domain", lib.Package)
	}
	if len(lib.Imports) != 3 {
		t.Fatalf("lib imports (%d): %+v", len(lib.Imports), lib.Imports)
	}
	if lib.Imports[0].TargetFile != "crates/order-domain/src/order/mod.rs" ||
		lib.Imports[1].TargetFile != "crates/order-domain/src/custom/alt_pricing.rs" ||
		lib.Imports[2].TargetFile != "crates/order-domain/src/order/mod.rs" {
		t.Errorf("lib mod/reexport targets = %+v", lib.Imports)
	}

	line := facts["crates/order-domain/src/order/line.rs"]
	if line.Imports[0].TargetFile != "crates/order-domain/src/order/mod.rs" ||
		line.Imports[1].Class != conformance.ImportExternal || line.Imports[1].Path != "thiserror" {
		t.Errorf("line imports = %+v", line.Imports)
	}

	pricing := facts["crates/order-domain/src/custom/alt_pricing.rs"]
	if pricing.Imports[0].TargetFile != "crates/order-domain/src/order/line.rs" {
		t.Errorf("alt_pricing imports = %+v", pricing.Imports)
	}

	mainFile := facts["crates/order-app/src/main.rs"]
	if len(mainFile.Imports) != 3 {
		t.Fatalf("main imports (%d): %+v", len(mainFile.Imports), mainFile.Imports)
	}
	// order_domain::Order resolves through pub use re-export in lib.rs to order/mod.rs.
	if mainFile.Imports[0].TargetFile != "crates/order-domain/src/order/mod.rs" {
		t.Errorf("re-export Order target = %+v", mainFile.Imports[0])
	}
	if mainFile.Imports[1].TargetFile != "crates/order-domain/src/custom/alt_pricing.rs" {
		t.Errorf("pricing target = %+v", mainFile.Imports[1])
	}
	if mainFile.Imports[2].TargetFile != "crates/order-app/src/lib.rs" {
		t.Errorf("own lib crate target = %+v", mainFile.Imports[2])
	}
}

func TestCfgTestBlocksOmittedFromProductionImports(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "sample"
version = "0.1.0"

[dev-dependencies]
fake_repo = "0.1"
`,
		"src/lib.rs": `use core::fmt;

#[cfg(not(test))]
mod prod_only {
    use std::collections::BTreeMap;
}

#[cfg(test)]
mod tests;

#[cfg(test)]
mod inline_tests {
    use fake_repo::MockRepo;
    fn run() {
        let _ = std::fs::read_to_string("fixture");
    }
}

#[cfg(all(test, unix))]
fn unix_test_helper() {
    let _ = fake_repo::build();
}
`,
		"src/tests.rs": `#![cfg(test)]
use fake_repo::MockRepo;
`,
	})
	facts := produce(t, root, files)

	lib := facts["src/lib.rs"]
	if len(lib.Imports) != 2 {
		t.Fatalf("lib imports (%d): %+v", len(lib.Imports), lib.Imports)
	}
	if lib.Imports[0].Path != "core::fmt" || lib.Imports[1].Path != "std::collections" {
		t.Errorf("unexpected prod imports: %+v", lib.Imports)
	}

	testsFile := facts["src/tests.rs"]
	if len(testsFile.Imports) != 0 {
		t.Errorf("file with #![cfg(test)] should emit no production imports, got %+v", testsFile.Imports)
	}
}

func TestParseFailureReportedHonestly(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"src/broken.rs": "fn broken( {\n",
	})
	facts := produce(t, root, files)
	fa, ok := facts["src/broken.rs"]
	if !ok {
		t.Fatal("src/broken.rs not returned")
	}
	if !fa.ImportsAvailable || fa.ParseFailure == "" || fa.Supports(rule.FactImports) {
		t.Fatalf("expected honest parse failure with ImportsAvailable=true, got %+v", fa)
	}
}

func TestOnlyOwnedFilesClaimedAndParallelIsolation(t *testing.T) {
	sources := map[string]string{
		"notes.txt": "use std::io;\n",
		"Cargo.toml": `[package]
name = "fan"
version = "0.1.0"
`,
	}
	n := 4 * runtime.GOMAXPROCS(0)
	for i := range n {
		sources[fmt.Sprintf("src/m%03d.rs", i)] = fmt.Sprintf("use std::io;\npub fn f%d() {}\n", i)
	}
	root, files := writeFiles(t, sources)
	facts := produce(t, root, files)
	if _, ok := facts["notes.txt"]; ok {
		t.Error("notes.txt claimed; Rust owns only .rs")
	}
	for i := range n {
		rel := fmt.Sprintf("src/m%03d.rs", i)
		fa, ok := facts[rel]
		if !ok || !fa.ImportsAvailable || fa.ParseFailure != "" || len(fa.Imports) != 1 || fa.Imports[0].Path != "std::io" {
			t.Fatalf("%s facts = %+v", rel, fa)
		}
	}
}

func TestModRsSubmodulePubUseResolvesAsInternal(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "sample"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": "pub mod role;\n",
		"src/role/mod.rs": `pub mod role;
pub mod role_id;

pub use role::Role;
pub use role_id::RoleID;
`,
		"src/role/role_id.rs": "pub struct RoleID;\n",
		"src/role/role.rs":    "pub struct Role;\n",
		"src/use_case.rs":     "use crate::role::{Role, RoleID};\n",
	})
	facts := produce(t, root, files)

	roleMod := facts["src/role/mod.rs"]
	wantTargets := map[string]string{
		"role::Role":      "src/role/role.rs",
		"role_id::RoleID": "src/role/role_id.rs",
	}
	seenReexport := map[string]bool{}
	for _, imp := range roleMod.Imports {
		if imp.Class != conformance.ImportInternal {
			t.Errorf("src/role/mod.rs import %+v want ImportInternal", imp)
		}
		if wantFile, ok := wantTargets[imp.Path]; ok {
			if imp.TargetFile != wantFile {
				t.Errorf("re-export %q target = %q, want %q", imp.Path, imp.TargetFile, wantFile)
			}
			seenReexport[imp.Path] = true
		}
	}
	for k := range wantTargets {
		if !seenReexport[k] {
			t.Errorf("missing import classification for %q in %+v", k, roleMod.Imports)
		}
	}

	uc := facts["src/use_case.rs"]
	if len(uc.Imports) != 2 || uc.Imports[0].TargetFile != "src/role/role.rs" || uc.Imports[1].TargetFile != "src/role/role_id.rs" {
		t.Errorf("use_case imports = %+v, want role.rs and role_id.rs", uc.Imports)
	}
}

func TestQualifiedPathPreservesInlineModScope(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "sample"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs":   "pub mod core;\npub mod infra;\n",
		"src/infra.rs": "pub fn send() {}\n",
		"src/core.rs": `mod inner {
    pub fn run() {
        super::super::infra::send();
    }
}
`,
	})
	facts := produce(t, root, files)
	core := facts["src/core.rs"]
	var found bool
	for _, imp := range core.Imports {
		if imp.Path == "super::super::infra::send" {
			found = true
			if imp.Class != conformance.ImportInternal || imp.TargetFile != "src/infra.rs" {
				t.Errorf("super::super::infra::send = %+v, want internal target src/infra.rs", imp)
			}
		}
	}
	if !found {
		t.Errorf("missing super::super::infra::send import in %+v", core.Imports)
	}
}

func TestLibraryAndBinaryModuleTreesStaySeparate(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "demo"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": `pub mod domain;
#[path = "lib_cfg.rs"]
pub mod cfg;
pub fn helper() {}
`,
		"src/domain.rs":  "pub fn run() {}\n",
		"src/lib_cfg.rs": "pub fn load() {}\n",
		"src/bin_cfg.rs": "pub fn load() {}\n",
		"src/main.rs": `#[path = "bin_cfg.rs"]
mod cfg;

fn helper() {}

fn main() {
    crate::helper();
    crate::cfg::load();
    demo::helper();
    demo::domain::run();
}
`,
	})
	facts := produce(t, root, files)
	mainFacts := facts["src/main.rs"]
	want := map[string]string{
		"crate::helper":     "src/main.rs",
		"crate::cfg::load":  "src/bin_cfg.rs",
		"demo::helper":      "src/lib.rs",
		"demo::domain::run": "src/domain.rs",
	}
	seen := map[string]bool{}
	for _, imp := range mainFacts.Imports {
		if wantFile, ok := want[imp.Path]; ok {
			seen[imp.Path] = true
			if imp.Class != conformance.ImportInternal || imp.TargetFile != wantFile {
				t.Errorf("%s import = %+v, want internal target %q", imp.Path, imp, wantFile)
			}
		}
	}
	for p := range want {
		if !seen[p] {
			t.Errorf("missing %q in src/main.rs imports %+v", p, mainFacts.Imports)
		}
	}
}

func TestValueBindingsDoNotShadowQualifiedModulePaths(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "ns_test"
version = "0.1.0"
edition = "2021"

[dependencies]
serde_json = "1.0"
time = "0.3"
`,
		"src/lib.rs": `pub mod types_still_shadow;
pub mod values;
`,
		"src/values.rs": `fn std() {}
const serde_json: i32 = 1;
static time: i32 = 1;

pub fn param(std: i32) {
    let _ = std::fs::read_to_string("fixture");
    let _ = std;
}

pub fn local() {
    let std = 1;
    let _ = std::io::Error::other("x");
    let _ = std;
}

pub fn binders() {
    for serde_json in 0..1 {
        let _ = serde_json::from_str::<i32>("1");
        let _ = serde_json;
    }
    let f = |std: i32| {
        let _ = std::env::var("X");
        let _ = std;
    };
    let _ = f;
    match 1 {
        std => {
            let _ = std::net::TcpStream::connect("127.0.0.1:1");
            let _ = std;
        }
    }
}

pub fn const_param<const std: usize>() {
    std();
    let _ = serde_json;
    let _ = time;
    let _ = std::process::Command::new("ls");
    let _ = time::OffsetDateTime::now_utc();
}
`,
		"src/types_still_shadow.rs": `pub fn mod_shadows() {
    mod time {
        pub fn now() {}
    }
    time::now();
}

pub fn type_param_shadows<serde_json: Iterator>(_: serde_json::Item) {}
`,
	})
	facts := produce(t, root, files)

	values := facts["src/values.rs"]
	wantImports := map[string]conformance.ImportClass{
		"std::fs::read_to_string": conformance.ImportStdlib,
		"std::io":                 conformance.ImportStdlib,
		"std::env::var":           conformance.ImportStdlib,
		"std::net":                conformance.ImportStdlib,
		"std::process":            conformance.ImportStdlib,
		"serde_json":              conformance.ImportExternal,
		"time":                    conformance.ImportExternal,
	}
	seen := map[string]conformance.ImportClass{}
	for _, imp := range values.Imports {
		seen[imp.Path] = imp.Class
	}
	for path, wantClass := range wantImports {
		gotClass, ok := seen[path]
		if !ok || gotClass != wantClass {
			t.Errorf("src/values.rs missing or mismatched import %q: got=(%v, %s), want %s; all=%+v", path, ok, gotClass, wantClass, values.Imports)
		}
	}

	typesShadow := facts["src/types_still_shadow.rs"]
	if len(typesShadow.Imports) != 0 {
		t.Errorf("src/types_still_shadow.rs Imports = %+v, want empty (mod and type_param still shadow)", typesShadow.Imports)
	}
}

func TestImportAliasesExpandedBeforeQualifiedPathSuppression(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "orders"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": `pub mod infra;
pub mod std_alias;
pub mod chained;
pub mod reexport_item;
pub mod self_alias;
pub mod extern_alias;
pub mod extern_self_alias;
pub mod crate_alias;
pub mod rebind;
pub mod shadowed_outer;
pub mod shadowed_inner;
pub mod direct_no_dup;
`,
		"src/infra.rs": `pub fn save() {}
`,
		"src/std_alias.rs": `use std as sys;

pub fn load() {
    let _ = sys::fs::read_to_string("x");
}
`,
		"src/chained.rs": `use std as a;
use a::fs as f;

pub fn load() {
    let _ = f::read_to_string("x");
}
`,
		"src/reexport_item.rs": `use std as sys;
use sys::fs::read_to_string;

pub fn load() {
    let _ = read_to_string("x");
}
`,
		"src/self_alias.rs": `use std as sys;
use self::sys::net as n;

pub fn connect() {
    let _ = n::TcpStream::connect("127.0.0.1:1");
}
`,
		"src/extern_alias.rs": `extern crate std as sys;

pub fn run() {
    let _ = sys::process::Command::new("ls");
}
`,
		"src/extern_self_alias.rs": `extern crate self as root_crate;

pub fn save() {
    root_crate::infra::save();
}
`,
		"src/crate_alias.rs": `use crate as root;

pub fn save() {
    root::infra::save();
}
`,
		"src/rebind.rs": `use std as sys;

pub fn rebind() {
    use sys::fs as sys;
    let _ = sys::read_to_string("x");
}
`,
		"src/shadowed_outer.rs": `use std as sys;

pub fn mod_shadows() {
    mod sys {
        pub fn read_to_string(_: &str) {}
    }
    sys::read_to_string("x");
}

pub fn struct_shadows() {
    struct sys;
    impl sys {
        fn read_to_string(_: &str) {}
    }
    sys::read_to_string("x");
}
`,
		"src/shadowed_inner.rs": `pub struct sys;

pub fn inner_alias() {
    use std as sys;
    let _ = sys::fs::read_to_string("x");
}
`,
		"src/direct_no_dup.rs": `use std::fs;
use crate::infra;

pub fn save() {
    let _ = fs::read_to_string("x");
    infra::save();
}
`,
	})
	facts := produce(t, root, files)

	hasImport := func(rel string, class conformance.ImportClass, path, targetFile string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Class == class && imp.Path == path && (targetFile == "" || imp.TargetFile == targetFile) {
				return true
			}
		}
		return false
	}
	countImports := func(rel string, class conformance.ImportClass, path, targetFile string) int {
		n := 0
		for _, imp := range facts[rel].Imports {
			if imp.Class == class && imp.Path == path && (targetFile == "" || imp.TargetFile == targetFile) {
				n++
			}
		}
		return n
	}

	if !hasImport("src/std_alias.rs", conformance.ImportStdlib, "std::fs::read_to_string", "") {
		t.Errorf("src/std_alias.rs Imports = %+v, want std::fs::read_to_string", facts["src/std_alias.rs"].Imports)
	}
	if n := countImports("src/chained.rs", conformance.ImportStdlib, "std::fs", ""); n != 1 {
		t.Errorf("src/chained.rs std::fs count = %d, want 1; imports = %+v", n, facts["src/chained.rs"].Imports)
	}
	if hasImport("src/chained.rs", conformance.ImportStdlib, "std::fs::read_to_string", "") {
		t.Errorf("src/chained.rs unexpectedly duplicated std::fs::read_to_string: %+v", facts["src/chained.rs"].Imports)
	}
	if !hasImport("src/reexport_item.rs", conformance.ImportStdlib, "std::fs::read_to_string", "") {
		t.Errorf("src/reexport_item.rs Imports = %+v, want std::fs::read_to_string", facts["src/reexport_item.rs"].Imports)
	}
	if !hasImport("src/self_alias.rs", conformance.ImportStdlib, "std::net", "") {
		t.Errorf("src/self_alias.rs Imports = %+v, want std::net", facts["src/self_alias.rs"].Imports)
	}
	if !hasImport("src/extern_alias.rs", conformance.ImportStdlib, "std::process", "") {
		t.Errorf("src/extern_alias.rs Imports = %+v, want std::process", facts["src/extern_alias.rs"].Imports)
	}
	if !hasImport("src/extern_self_alias.rs", conformance.ImportInternal, "crate::infra::save", "src/infra.rs") {
		t.Errorf("src/extern_self_alias.rs Imports = %+v, want TargetFile src/infra.rs", facts["src/extern_self_alias.rs"].Imports)
	}
	if !hasImport("src/crate_alias.rs", conformance.ImportInternal, "crate::infra::save", "src/infra.rs") {
		t.Errorf("src/crate_alias.rs Imports = %+v, want TargetFile src/infra.rs", facts["src/crate_alias.rs"].Imports)
	}
	if !hasImport("src/rebind.rs", conformance.ImportStdlib, "std::fs", "") {
		t.Errorf("src/rebind.rs Imports = %+v, want std::fs", facts["src/rebind.rs"].Imports)
	}
	if len(facts["src/shadowed_outer.rs"].Imports) != 1 || facts["src/shadowed_outer.rs"].Imports[0].Path != "std" {
		t.Errorf("src/shadowed_outer.rs Imports = %+v, want only [std]", facts["src/shadowed_outer.rs"].Imports)
	}
	if !hasImport("src/shadowed_inner.rs", conformance.ImportStdlib, "std::fs::read_to_string", "") {
		t.Errorf("src/shadowed_inner.rs Imports = %+v, want std::fs::read_to_string", facts["src/shadowed_inner.rs"].Imports)
	}
	if n := countImports("src/direct_no_dup.rs", conformance.ImportStdlib, "std::fs", ""); n != 1 {
		t.Errorf("src/direct_no_dup.rs std::fs count = %d, want 1; imports = %+v", n, facts["src/direct_no_dup.rs"].Imports)
	}
	if len(facts["src/direct_no_dup.rs"].Imports) != 2 || countImports("src/direct_no_dup.rs", conformance.ImportInternal, "crate::infra", "src/infra.rs") != 1 {
		t.Errorf("src/direct_no_dup.rs Imports = %+v, want exactly [std::fs, src/infra.rs]", facts["src/direct_no_dup.rs"].Imports)
	}
}

func TestImportAliasEdgeCasesAndStdlibGlob(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "aliases"
version = "0.1.0"
edition = "2021"
`,
		"src/lib.rs": `pub mod infra;
pub mod caller_scope;
pub mod self_in_fn;
pub mod grouped;
pub mod raw_ident;
pub mod deep_chain;
pub mod stdlib_glob;
`,
		"src/infra.rs": `pub fn save() {}
`,
		"src/caller_scope.rs": `use std as sys;

pub fn f() {
    use core as std;
    let _ = sys::fs::read_dir(".");
    let _ = std::option::Option::<i32>::None;
}
`,
		"src/self_in_fn.rs": `use std as sys;

pub fn f() {
    let _ = self::sys::fs::read_dir(".");
}
`,
		"src/grouped.rs": `use {crate as root, root::infra as db};

pub fn run() {
    db::save();
}
`,
		"src/raw_ident.rs": `use std as r#sys;

pub fn run() {
    let _ = sys::fs::read_dir(".");
}
`,
		"src/deep_chain.rs": `use std as a;
use a as b;
use b as c;
use c as d;
use d as e;
use e as f;
use f as g;
use g as h;
use h as i;
use i as j;

pub fn run() {
    let _ = j::fs::read_dir(".");
}
`,
		"src/stdlib_glob.rs": `use std::*;

pub fn run() {
    let _ = fs::read("x");
}
`,
	})
	facts := produce(t, root, files)

	has := func(rel string, class conformance.ImportClass, path, tf string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Class == class && imp.Path == path && (tf == "" || imp.TargetFile == tf) {
				return true
			}
		}
		return false
	}

	if !has("src/caller_scope.rs", conformance.ImportStdlib, "std::fs::read_dir", "") {
		t.Errorf("caller_scope.rs missing std::fs::read_dir; got %+v", facts["src/caller_scope.rs"].Imports)
	}
	if has("src/caller_scope.rs", conformance.ImportStdlib, "core::fs::read_dir", "") {
		t.Errorf("caller_scope.rs falsely expanded sys via local core alias: %+v", facts["src/caller_scope.rs"].Imports)
	}
	if !has("src/self_in_fn.rs", conformance.ImportStdlib, "std::fs::read_dir", "") {
		t.Errorf("self_in_fn.rs missing std::fs::read_dir; got %+v", facts["src/self_in_fn.rs"].Imports)
	}
	if !has("src/grouped.rs", conformance.ImportInternal, "crate::infra", "src/infra.rs") {
		t.Errorf("grouped.rs missing TargetFile src/infra.rs; got %+v", facts["src/grouped.rs"].Imports)
	}
	if !has("src/raw_ident.rs", conformance.ImportStdlib, "std::fs::read_dir", "") {
		t.Errorf("raw_ident.rs missing std::fs::read_dir; got %+v", facts["src/raw_ident.rs"].Imports)
	}
	if !has("src/deep_chain.rs", conformance.ImportStdlib, "std::fs::read_dir", "") {
		t.Errorf("deep_chain.rs missing std::fs::read_dir; got %+v", facts["src/deep_chain.rs"].Imports)
	}
	if !has("src/stdlib_glob.rs", conformance.ImportStdlib, "std::fs::read", "") {
		t.Errorf("stdlib_glob.rs missing std::fs::read; got %+v", facts["src/stdlib_glob.rs"].Imports)
	}
}

func TestCargoTargetsReexportsAndCfgTestMod(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[workspace]
members = ["crates/app"]

[workspace.dependencies]
leaf = { path = "crates/leaf" }
shared_ws = { path = "crates/shared_ws" }
same = "0.1"

[package]
name = "root_pkg"
version = "0.1.0"
edition = "2021"

[dependencies]
backend = { path = "crates/backend" }
test = { path = "crates/local_test" }
shared_ws.workspace = true
same.workspace = true
mid = { path = "crates/mid" }
`,
		"crates/backend/Cargo.toml": `[package]
name = "backend"
version = "0.1.0"
edition = "2021"

[lib]
name = "actual_lib"
`,
		"crates/backend/src/lib.rs":    "pub fn save() {}\n",
		"crates/local_test/Cargo.toml": "[package]\nname = \"local_test\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"crates/local_test/src/lib.rs": "pub fn ping() {}\n",
		"crates/shared_ws/Cargo.toml":  "[package]\nname = \"shared_ws\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"crates/shared_ws/src/lib.rs":  "pub fn emit() {}\n",
		"crates/mid/Cargo.toml":        "[package]\nname = \"mid\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\nleaf.workspace = true\n",
		"crates/mid/src/lib.rs":        "pub fn run() { leaf::done(); }\n",
		"crates/leaf/Cargo.toml":       "[package]\nname = \"leaf\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"crates/leaf/src/lib.rs":       "pub fn done() {}\n",
		"crates/app/Cargo.toml":        "[package]\nname = \"app\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"crates/app/src/lib.rs":        "pub fn helper() {}\n",
		"src/lib.rs": `pub mod empty;
pub mod real_backend;
pub mod facade;
pub mod common;
pub mod sub;
pub mod service;
pub mod r#rawmod;
pub mod std_fac;
pub mod consumer;
#[path = "lib_dual.rs"]
pub mod dual;
#[cfg(test)]
mod tests;

pub fn root_call() {
    actual_lib::save();
    test::ping();
    shared_ws::emit();
}
`,
		"src/main.rs":                  "pub mod common;\n#[path = \"bin_dual.rs\"]\npub mod dual;\nfn main() {}\n",
		"src/lib_dual.rs":              "pub fn hit() {}\n",
		"src/bin_dual.rs":              "pub fn hit() {}\n",
		"src/common.rs":                "pub fn both() { crate::dual::hit(); }\n",
		"src/empty.rs":                 "pub fn other() {}\n",
		"src/real_backend/mod.rs":      "pub mod impls;\npub fn save() {}\n",
		"src/real_backend/impls.rs":    "pub fn save() {}\n",
		"src/facade.rs":                "pub use crate::empty::*;\npub use crate::real_backend::*;\n",
		"src/sub/mod.rs":               "mod same;\nuse same::save;\npub fn call() { save(); }\n",
		"src/sub/same.rs":              "pub fn save() {}\n",
		"src/service.rs":               "mod inline {\n    #[path = \"actual.rs\"]\n    pub mod inner;\n}\npub mod inline_extern {\n    extern crate core as std;\n    pub fn k() { let _ = std::mem::size_of::<i32>(); }\n}\npub fn prod() { let _ = std::fs::read(\"x\"); }\n",
		"src/service/inline/actual.rs": "pub fn ok() {}\n",
		"src/rawmod.rs":                "pub fn raw() {}\n",
		"src/std_fac.rs":               "pub use std::fs;\n",
		"src/tests.rs":                 "use std::fs;\n#[test]\nfn t() { let _ = fs::read_to_string(\"a\"); }\n",
		"examples/demo.rs":             "pub fn ex() { crate::empty::other(); }\n",
		"src/consumer.rs":              "use crate::facade::*;\npub fn use_reexport() {\n    crate::facade::save();\n    impls::save();\n    crate::std_fac::fs::read_to_string(\"x\");\n}\n",
	})
	facts := produce(t, root, files)

	has := func(rel string, class conformance.ImportClass, path, tf string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Class == class && (path == "" || imp.Path == path) && (tf == "" || imp.TargetFile == tf) {
				return true
			}
		}
		return false
	}

	if !has("src/lib.rs", conformance.ImportInternal, "", "crates/backend/src/lib.rs") {
		t.Errorf("missing [lib] name actual_lib -> crates/backend/src/lib.rs: %+v", facts["src/lib.rs"].Imports)
	}
	if !has("src/lib.rs", conformance.ImportInternal, "", "crates/local_test/src/lib.rs") {
		t.Errorf("missing local `test` dep -> crates/local_test/src/lib.rs: %+v", facts["src/lib.rs"].Imports)
	}
	if !has("src/lib.rs", conformance.ImportInternal, "", "crates/shared_ws/src/lib.rs") {
		t.Errorf("root workspace dep.workspace=true failed: %+v", facts["src/lib.rs"].Imports)
	}
	if !has("src/lib.rs", conformance.ImportInternal, "rawmod", "src/rawmod.rs") {
		t.Errorf("mod r#rawmod failed: %+v", facts["src/lib.rs"].Imports)
	}
	if !has("crates/mid/src/lib.rs", conformance.ImportInternal, "", "crates/leaf/src/lib.rs") {
		t.Errorf("implicit workspace member leaf.workspace=true failed: %+v", facts["crates/mid/src/lib.rs"].Imports)
	}
	if !has("src/common.rs", conformance.ImportInternal, "", "src/lib_dual.rs") || !has("src/common.rs", conformance.ImportInternal, "", "src/bin_dual.rs") {
		t.Errorf("shared common.rs missing lib or bin edge: %+v", facts["src/common.rs"].Imports)
	}
	if !has("src/sub/mod.rs", conformance.ImportInternal, "", "src/sub/same.rs") {
		t.Errorf("local mod same lost to dep same: %+v", facts["src/sub/mod.rs"].Imports)
	}
	if !has("src/service.rs", conformance.ImportInternal, "", "src/service/inline/actual.rs") {
		t.Errorf("inline #[path] failed: %+v", facts["src/service.rs"].Imports)
	}
	if !has("src/service.rs", conformance.ImportStdlib, "std::fs::read", "") {
		t.Errorf("inline extern crate corrupted outer std::fs: %+v", facts["src/service.rs"].Imports)
	}
	if has("examples/demo.rs", conformance.ImportInternal, "", "src/empty.rs") {
		t.Errorf("examples/demo.rs resolved crate:: to lib.rs tree: %+v", facts["examples/demo.rs"].Imports)
	}
	if !has("src/consumer.rs", conformance.ImportInternal, "crate::facade::save", "src/real_backend/mod.rs") {
		t.Errorf("glob re-export crate::facade::save missed src/real_backend/mod.rs: %+v", facts["src/consumer.rs"].Imports)
	}
	if !has("src/consumer.rs", conformance.ImportInternal, "impls::save", "src/real_backend/impls.rs") {
		t.Errorf("use crate::facade::*; impls::save missed src/real_backend/impls.rs: %+v", facts["src/consumer.rs"].Imports)
	}
	if !has("src/consumer.rs", conformance.ImportStdlib, "std::fs::read_to_string", "") {
		t.Errorf("pub use std::fs facade missed std::fs::read_to_string: %+v", facts["src/consumer.rs"].Imports)
	}
	if len(facts["src/tests.rs"].Imports) != 0 {
		t.Errorf("#[cfg(test)] mod tests leaked src/tests.rs Imports = %+v", facts["src/tests.rs"].Imports)
	}
	testsFacts, err := NewProducer().Facts(root, files, []rule.Fact{rule.FactDeclarations})
	if err != nil {
		t.Fatalf("Facts decls: %v", err)
	}
	if len(testsFacts["src/tests.rs"].DeclaredTests) != 1 || testsFacts["src/tests.rs"].DeclaredTests[0].Name != "t" {
		t.Errorf("src/tests.rs DeclaredTests = %+v, want [t]", testsFacts["src/tests.rs"].DeclaredTests)
	}
}

func TestModPathAttributesRawEscapedAndOpaque(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": "[package]\nname = \"pathmod\"\nversion = \"0.1.0\"\nedition = \"2021\"\n",
		"src/lib.rs": "pub mod domain;\n",
		"src/domain/mod.rs": `pub mod caller;
#[path = r"../io.rs"]
pub mod backend;
#[path = r#"../raw_hash.rs"#]
pub mod raw_hash;
#[path = "\x2e./escaped.rs"]
pub mod escaped;
#[path = concat!("../", "io.rs")]
pub mod macro_mod;
#[cfg_attr(all(), path = "../cond_io.rs")]
pub mod cond_backend;
#[cfg_attr(unix, path = "../unix.rs")]
pub mod plat;
#[path = "missing_file.rs"]
pub mod missing_mod;
`,
		"src/domain/caller.rs": `pub fn touch() {
    super::backend::write();
    super::cond_backend::write();
    super::plat::read_plat();
    super::macro_mod::decoy();
    super::missing_mod::decoy();
}
`,
		"src/io.rs":                  "pub fn write() {}\n",
		"src/cond_io.rs":             "pub fn write() {}\n",
		"src/unix.rs":                "pub fn read_plat() {}\n",
		"src/raw_hash.rs":            "pub fn hash() {}\n",
		"src/escaped.rs":             "pub fn esc() {}\n",
		"src/domain/backend.rs":      "pub fn decoy() {}\n",
		"src/domain/cond_backend.rs": "pub fn decoy() {}\n",
		"src/domain/plat.rs":         "pub fn decoy() {}\n",
		"src/domain/raw_hash.rs":     "pub fn decoy() {}\n",
		"src/domain/escaped.rs":      "pub fn decoy() {}\n",
		"src/domain/macro_mod.rs":    "pub fn decoy() {}\n",
		"src/domain/missing_mod.rs":  "pub fn decoy() {}\n",
	})
	facts := produce(t, root, files)

	has := func(file, path, tf string) bool {
		for _, imp := range facts[file].Imports {
			if imp.Class == conformance.ImportInternal && imp.Path == path && imp.TargetFile == tf {
				return true
			}
		}
		return false
	}
	if !has("src/domain/mod.rs", "backend", "src/io.rs") || has("src/domain/mod.rs", "backend", "src/domain/backend.rs") {
		t.Errorf("r\"../io.rs\" mod attribute wrong: %+v", facts["src/domain/mod.rs"].Imports)
	}
	if !has("src/domain/mod.rs", "cond_backend", "src/cond_io.rs") || has("src/domain/mod.rs", "cond_backend", "src/domain/cond_backend.rs") {
		t.Errorf("#[cfg_attr(all(), path = ...)] mod attribute wrong: %+v", facts["src/domain/mod.rs"].Imports)
	}
	if !has("src/domain/mod.rs", "plat", "src/unix.rs") {
		t.Errorf("#[cfg_attr(unix, path = ...)] missing src/unix.rs: %+v", facts["src/domain/mod.rs"].Imports)
	}
	if !has("src/domain/caller.rs", "super::backend::write", "src/io.rs") || has("src/domain/caller.rs", "super::backend::write", "src/domain/backend.rs") {
		t.Errorf("super::backend::write call escaped via decoy: %+v", facts["src/domain/caller.rs"].Imports)
	}
	if !has("src/domain/caller.rs", "super::cond_backend::write", "src/cond_io.rs") || has("src/domain/caller.rs", "super::cond_backend::write", "src/domain/cond_backend.rs") {
		t.Errorf("super::cond_backend::write call escaped via decoy: %+v", facts["src/domain/caller.rs"].Imports)
	}
	if !has("src/domain/caller.rs", "super::plat::read_plat", "src/unix.rs") {
		t.Errorf("super::plat::read_plat missed src/unix.rs: %+v", facts["src/domain/caller.rs"].Imports)
	}
	if has("src/domain/mod.rs", "macro_mod", "src/domain/macro_mod.rs") || has("src/domain/caller.rs", "super::macro_mod::decoy", "src/domain/macro_mod.rs") {
		t.Errorf("opaque #[path = concat!(...)] fell back to decoy: mod=%+v caller=%+v", facts["src/domain/mod.rs"].Imports, facts["src/domain/caller.rs"].Imports)
	}
	if has("src/domain/mod.rs", "missing_mod", "src/domain/missing_mod.rs") || has("src/domain/caller.rs", "super::missing_mod::decoy", "src/domain/missing_mod.rs") {
		t.Errorf("missing literal #[path] fell back to decoy: mod=%+v caller=%+v", facts["src/domain/mod.rs"].Imports, facts["src/domain/caller.rs"].Imports)
	}
	if !has("src/domain/mod.rs", "raw_hash", "src/raw_hash.rs") || has("src/domain/mod.rs", "raw_hash", "src/domain/raw_hash.rs") {
		t.Errorf("r#\"../raw_hash.rs\"# mod attribute wrong: %+v", facts["src/domain/mod.rs"].Imports)
	}
	if !has("src/domain/mod.rs", "escaped", "src/escaped.rs") || has("src/domain/mod.rs", "escaped", "src/domain/escaped.rs") {
		t.Errorf("escaped mod attribute wrong: %+v", facts["src/domain/mod.rs"].Imports)
	}

	// Rust 2015 crate without explicit edition resolves leading `::dep::call()` internally.
	ed2015Root, ed2015Files := writeFiles(t, map[string]string{
		"Cargo.toml":    "[package]\nname = \"legacy2015\"\nversion = \"0.1.0\"\n",
		"src/lib.rs":    "pub mod dep;\npub mod caller;\n",
		"src/dep.rs":    "pub fn call() {}\n",
		"src/caller.rs": "pub fn run() { ::dep::call(); }\n",
	})
	ed2015Facts := produce(t, ed2015Root, ed2015Files)
	found2015 := false
	for _, imp := range ed2015Facts["src/caller.rs"].Imports {
		if imp.Class == conformance.ImportInternal && imp.TargetFile == "src/dep.rs" {
			found2015 = true
		}
	}
	if !found2015 {
		t.Errorf("Rust 2015 ::dep::call() missed internal dep.rs edge: %+v", ed2015Facts["src/caller.rs"].Imports)
	}
}

func TestTupleFieldsCratePrefixAndMultiPathModules(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "edgeprobe"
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

pub fn call_second() {
    crate::second::go();
}

pub fn call_backend() {
    crate::backend::go();
}
`,
		"src/a.rs": `pub struct W1(crate::b::Y);
pub struct W2(pub crate::b::Y);
pub struct W3(crate::b::Y<crate::c::Z>);
pub enum E {
    V(crate::b::Y),
}
`,
		"src/b.rs":       "pub struct Y<T = ()>(pub T);\n",
		"src/c.rs":       "pub struct Z;\n",
		"src/actual.rs":  "pub fn go() {}\n",
		"src/backend.rs": "pub fn go() {}\n",
		"src/alt.rs":     "pub fn go() {}\n",
	})
	facts := produce(t, root, files)

	hasTarget := func(file, targetFile string) bool {
		for _, imp := range facts[file].Imports {
			if imp.Class == conformance.ImportInternal && imp.TargetFile == targetFile {
				return true
			}
		}
		return false
	}
	if !hasTarget("src/a.rs", "src/b.rs") || !hasTarget("src/a.rs", "src/c.rs") {
		t.Errorf("tuple fields missed crate:: internal edges: %+v", facts["src/a.rs"].Imports)
	}
	if !hasTarget("src/lib.rs", "src/actual.rs") {
		t.Errorf("lib.rs missed actual.rs edge via second module: %+v", facts["src/lib.rs"].Imports)
	}
	// Specifically verify crate::second::go() resolves to src/actual.rs (not unknown).
	foundSecond := false
	backendTargets := map[string]bool{}
	for _, imp := range facts["src/lib.rs"].Imports {
		if imp.Path == "crate::second::go" && imp.Class == conformance.ImportInternal && imp.TargetFile == "src/actual.rs" {
			foundSecond = true
		}
		if imp.Path == "crate::backend::go" && imp.Class == conformance.ImportInternal {
			backendTargets[imp.TargetFile] = true
		}
	}
	if !foundSecond {
		t.Errorf("crate::second::go() missed src/actual.rs internal edge: %+v", facts["src/lib.rs"].Imports)
	}
	if !backendTargets["src/alt.rs"] || !backendTargets["src/backend.rs"] {
		t.Errorf("crate::backend::go() must emit both conditional edges, got %+v (%+v)", backendTargets, facts["src/lib.rs"].Imports)
	}
}

func TestConditionalReexportsDeterminismAndUnion(t *testing.T) {
	filesContent := map[string]string{
		"src/lib.rs": `#[cfg(feature = "alpha")]
#[path = "facade_a.rs"]
pub mod facade;

#[cfg(not(feature = "alpha"))]
#[path = "facade_b.rs"]
pub mod facade;

pub mod a;
pub mod b;

use crate::facade::StdThing;
use crate::facade::target;

pub fn drive() {
    target();
    let _: Option<StdThing> = None;
}
`,
		"src/facade_a.rs": `pub use crate::a::target;
pub use std::fs::File as StdThing;
`,
		"src/facade_b.rs": `pub use crate::b::target;
pub use std::net::TcpStream as StdThing;
`,
		"src/a.rs": "pub fn target() {}\n",
		"src/b.rs": "pub fn target() {}\n",
	}

	for iter := 0; iter < 16; iter++ {
		root, files := writeFiles(t, filesContent)
		facts := produce(t, root, files)
		var internalTargets = map[string]bool{}
		var stdPaths = map[string]bool{}
		for _, imp := range facts["src/lib.rs"].Imports {
			if imp.Path == "crate::facade::target" && imp.Class == conformance.ImportInternal {
				internalTargets[imp.TargetFile] = true
			}
			if imp.Path == "crate::facade::StdThing" && imp.Class == conformance.ImportStdlib {
				stdPaths[imp.Path] = true
			}
			if imp.Class == conformance.ImportStdlib && (imp.Path == "std::fs" || imp.Path == "std::net") {
				stdPaths[imp.Path] = true
			}
		}
		if !internalTargets["src/a.rs"] || !internalTargets["src/b.rs"] {
			t.Fatalf("iter %d: crate::facade::target missed conditional re-export edge, got %+v (%+v)", iter, internalTargets, facts["src/lib.rs"].Imports)
		}
		if !stdPaths["std::fs"] || !stdPaths["std::net"] {
			t.Fatalf("iter %d: crate::facade::StdThing missed conditional stdlib re-export edge, got %+v (%+v)", iter, stdPaths, facts["src/lib.rs"].Imports)
		}
	}
}

func TestMacroTokenTreePathsAndGuards(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "macro_paths"
version = "0.1.0"
edition = "2021"

[dependencies]
my_crate = "1.0"
other_crate = "1.0"
serde = "1.0"
`,
		"src/lib.rs": `pub mod domain;
pub mod infra;
pub mod prims;
pub mod prim_glob;
pub mod metavars;
pub mod turbo_ufcs;
pub mod guards;
`,
		"src/domain.rs": `pub trait B {}
`,
		"src/infra.rs": `pub struct Item;
pub struct A;
pub struct Boxed<T>(pub T);
pub struct Helper;
impl Helper {
    pub fn run() {}
}
pub fn save() {}
`,
		"src/prims.rs": `#[my_attr(i64::from(1), u64::MAX, bool::then(true, || 1))]
pub fn with_attr() {}

pub fn all_prims() {
    let _ = params![
        i8::MIN,
        i16::MAX,
        i32::from(1),
        i64::from(1),
        i128::from(1),
        isize::MIN,
        u8::MAX,
        u16::MAX,
        u32::MAX,
        u64::MAX,
        u128::MAX,
        usize::MAX,
        f32::NAN,
        f64::EPSILON,
        bool::then(true, || 1),
        char::MAX,
        str::len("a"),
    ];
}
`,
		"src/prim_glob.rs": `use std::*;

pub fn run() {
    let _ = params![i64::from(1), bool::then(true, || 1)];
}
`,
		"src/metavars.rs": `macro_rules! m {
    ($t:ty, $serde:ty, $($x:expr),*) => {
        vec![
            $t::from(1),
            $serde::from(1),
            $($crate::infra::save($x)),*,
            ::$t::call(),
            i64::from(1),
            Vec::<$t>::new(),
            <$t as $serde>::run(),
        ]
    };
}

pub fn inv() {
    let _ = vec![
        $t::from(x),
        $serde::from(x),
        $crate::infra::save(),
        $crate::infra::Helper::<i64>::run(),
    ];
}
`,
		"src/turbo_ufcs.rs": `pub fn all() {
    let _ = vec![
        Vec::<i64>::new(),
        std::collections::HashMap::<String, Vec<crate::infra::Item>>::new(),
        Vec::<Vec<Vec<i32>>>::new(),
        crate::infra::Boxed::<::other_crate::C>::step::<u32>::finish(),
        foo::<{ 1 > 0 }>::bar(),
        foo::<fn() -> i32>::bar(),
        <T as Trait>::method(),
        <crate::infra::A as crate::domain::B>::method(),
        <i64 as From<i32>>::from(1),
        <Vec<i64>>::new(),
        <[u8]>::len(b),
        <<T as A>::Item as B>::call(),
        <::my_crate::A as ::other_crate::B>::call(),
        <T as Trait>::Item::<crate::infra::Item>::new(),
    ];
    let _ = cfg_if! {
        #[allow(dead_code)] <T as Trait>::method()
    };
    let _ = foo!(a < <T as Trait>::method());
}
`,
		"src/guards.rs": `pub fn run() {
    foo!(x > ::my_crate::MAX);
    foo!(x >> ::my_crate::SHIFT);
    foo!(a < b && c > ::my_crate::MAX);
    foo!(a < b, c > ::my_crate::MAX);
    foo!(a << 1, b > ::my_crate::MAX);
    foo!(a << 1, b >> ::my_crate::SHIFT);
    foo!(arr[0] < x, y > ::my_crate::MAX);
    foo!(<T as Trait>::val > ::my_crate::MAX);
    foo!(Vec::<i64>::len(&v) > ::my_crate::MAX);
    foo!(fn() -> ::my_crate::Ret);
    cfg_if! { if #[cfg(unix)] { #[allow(dead_code)] ::my_crate::run(); } }
    foo!(x > ::unknown_dep::MAX);
    cfg_if! { if #[cfg(unix)] { #[allow(dead_code)] ::unknown_dep::run(); } }
}
`,
	})
	facts := produce(t, root, files)

	for _, rel := range []string{"src/prims.rs", "src/prim_glob.rs", "src/metavars.rs", "src/turbo_ufcs.rs"} {
		fa, ok := facts[rel]
		if !ok || fa.ParseFailure != "" {
			t.Fatalf("%s parse failure: %+v", rel, fa)
		}
		for _, imp := range fa.Imports {
			if imp.Class == conformance.ImportUnknown {
				t.Errorf("%s emitted false ImportUnknown: %+v", rel, imp)
			}
		}
	}

	has := func(rel string, class conformance.ImportClass, path, tf string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Class == class && (path == "" || imp.Path == path) && (tf == "" || imp.TargetFile == tf) {
				return true
			}
		}
		return false
	}
	hasAtLine := func(rel string, line int, class conformance.ImportClass, path string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Line == line && imp.Class == class && imp.Path == path {
				return true
			}
		}
		return false
	}

	if !hasAtLine("src/prim_glob.rs", 1, conformance.ImportStdlib, "std") || !hasAtLine("src/prim_glob.rs", 4, conformance.ImportStdlib, "std::i64::from") {
		t.Errorf("src/prim_glob.rs expected std on line 1 and std::i64::from on line 4; got %+v", facts["src/prim_glob.rs"].Imports)
	}
	if len(facts["src/prim_glob.rs"].Imports) != 2 {
		t.Errorf("src/prim_glob.rs expected only std and std::i64::from; got %+v", facts["src/prim_glob.rs"].Imports)
	}
	if len(facts["src/prims.rs"].Imports) != 0 {
		t.Errorf("src/prims.rs expected no imports; got %+v", facts["src/prims.rs"].Imports)
	}

	if has("src/metavars.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/metavars.rs falsely emitted external serde from $serde; got %+v", facts["src/metavars.rs"].Imports)
	}
	if !hasAtLine("src/metavars.rs", 6, conformance.ImportInternal, "crate::infra::save") {
		t.Errorf("src/metavars.rs missing $crate::infra::save on line 6; got %+v", facts["src/metavars.rs"].Imports)
	}
	if !hasAtLine("src/metavars.rs", 19, conformance.ImportInternal, "crate::infra::save") {
		t.Errorf("src/metavars.rs missing $crate::infra::save on line 19; got %+v", facts["src/metavars.rs"].Imports)
	}
	if !hasAtLine("src/metavars.rs", 20, conformance.ImportInternal, "crate::infra::Helper") {
		t.Errorf("src/metavars.rs missing $crate::infra::Helper on line 20; got %+v", facts["src/metavars.rs"].Imports)
	}
	for _, line := range []int{6, 19, 20} {
		found := false
		for _, imp := range facts["src/metavars.rs"].Imports {
			if imp.Line == line && imp.Class == conformance.ImportInternal && imp.TargetFile == "src/infra.rs" {
				found = true
			}
		}
		if !found {
			t.Errorf("src/metavars.rs line %d missing TargetFile src/infra.rs; got %+v", line, facts["src/metavars.rs"].Imports)
		}
	}

	if !has("src/turbo_ufcs.rs", conformance.ImportStdlib, "std::collections", "") {
		t.Errorf("src/turbo_ufcs.rs missing std::collections; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}
	if !has("src/turbo_ufcs.rs", conformance.ImportInternal, "crate::infra::Item", "src/infra.rs") {
		t.Errorf("src/turbo_ufcs.rs missing crate::infra::Item -> src/infra.rs; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}
	if !has("src/turbo_ufcs.rs", conformance.ImportInternal, "crate::infra::Boxed", "src/infra.rs") {
		t.Errorf("src/turbo_ufcs.rs missing crate::infra::Boxed -> src/infra.rs; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}
	if !has("src/turbo_ufcs.rs", conformance.ImportExternal, "other_crate", "") {
		t.Errorf("src/turbo_ufcs.rs missing other_crate; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}
	if !has("src/turbo_ufcs.rs", conformance.ImportInternal, "crate::infra::A", "src/infra.rs") {
		t.Errorf("src/turbo_ufcs.rs missing crate::infra::A -> src/infra.rs; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}
	if !has("src/turbo_ufcs.rs", conformance.ImportInternal, "crate::domain::B", "src/domain.rs") {
		t.Errorf("src/turbo_ufcs.rs missing crate::domain::B -> src/domain.rs; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}
	if !has("src/turbo_ufcs.rs", conformance.ImportExternal, "my_crate", "") {
		t.Errorf("src/turbo_ufcs.rs missing my_crate; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}
	if !hasAtLine("src/turbo_ufcs.rs", 15, conformance.ImportExternal, "my_crate") || !hasAtLine("src/turbo_ufcs.rs", 15, conformance.ImportExternal, "other_crate") {
		t.Errorf("src/turbo_ufcs.rs line 15 missing my_crate or other_crate; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}
	if !hasAtLine("src/turbo_ufcs.rs", 16, conformance.ImportInternal, "crate::infra::Item") {
		t.Errorf("src/turbo_ufcs.rs line 16 missing crate::infra::Item; got %+v", facts["src/turbo_ufcs.rs"].Imports)
	}

	guards := facts["src/guards.rs"]
	if guards.ParseFailure != "" {
		t.Fatalf("src/guards.rs parse failure: %+v", guards)
	}
	for line := 2; line <= 12; line++ {
		if !hasAtLine("src/guards.rs", line, conformance.ImportExternal, "my_crate") {
			t.Errorf("src/guards.rs line %d lost my_crate external dependency; got %+v", line, guards.Imports)
		}
	}
	if !hasAtLine("src/guards.rs", 13, conformance.ImportUnknown, "unknown_dep::MAX") {
		t.Errorf("src/guards.rs line 13 lost unknown_dep::MAX; got %+v", guards.Imports)
	}
	if !hasAtLine("src/guards.rs", 14, conformance.ImportUnknown, "unknown_dep::run") {
		t.Errorf("src/guards.rs line 14 lost unknown_dep::run; got %+v", guards.Imports)
	}
}

func TestMacroTokenTreeLocalBindingsShadowDependencies(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "macro_local_bindings"
version = "0.1.0"
edition = "2021"

[dependencies]
serde = "1.0"
other_crate = "1.0"
`,
		"src/lib.rs": `pub mod local;
pub mod facade;
pub mod use_alias;
pub mod dollar_crate_alias;
pub mod grouped_use;
pub mod mod_and_struct;
pub mod extern_alias;
pub mod explicit_global;
pub mod self_rebind;
pub mod cfg_if_shadow;
pub mod no_leak;
pub mod anti_bypass_macro;
pub mod anti_bypass_cfg_if;
pub mod inline_mod_reset;
pub mod inline_mod_reset_macro;
`,
		"src/local/mod.rs": `pub mod sub;
pub fn run() {}
`,
		"src/local/sub.rs": `pub fn run() {}
`,
		"src/facade.rs": `pub use crate::local::*;
`,
		"src/use_alias.rs": `macro_rules! m_use_alias {
    () => {{ use crate::local as serde; serde::run(); }};
}
`,
		"src/dollar_crate_alias.rs": `macro_rules! m_dollar_crate_alias {
    () => { use $crate::local as serde; serde::sub::run(); };
}
`,
		"src/grouped_use.rs": `macro_rules! m_grouped_use {
    () => {{ use crate::local::{self as serde, sub as other_crate}; serde::run(); other_crate::run(); }};
}
`,
		"src/mod_and_struct.rs": `macro_rules! m_mod_and_struct {
    () => {{ mod serde { pub fn run() {} } serde::run(); struct other_crate; other_crate::new(); }};
}
`,
		"src/extern_alias.rs": `macro_rules! m_extern_alias {
    () => {{ extern crate core as serde; serde::mem::size_of::<i32>(); }};
}
`,
		"src/explicit_global.rs": `macro_rules! m_explicit_global {
    () => {{ use crate::local as serde; ::serde::run(); }};
}
`,
		"src/self_rebind.rs": `macro_rules! m_self_rebind {
    () => {{ use serde::de as serde; serde::Deserialize::deserialize(); }};
}
`,
		"src/cfg_if_shadow.rs": `pub fn f() {
    cfg_if! { if #[cfg(unix)] { use crate::local as serde; serde::run(); } }
}
`,
		"src/no_leak.rs": `macro_rules! m_inner {
    () => {{ use crate::local as serde; serde::run(); }};
}
pub fn outer() {
    serde::Serialize::serialize();
}
`,
		"src/anti_bypass_macro.rs": `macro_rules! m_bypass {
    () => {{
        use crate as root;
        root::local::sub::run();
        use std as sys;
        let _ = sys::fs::read("x");
        extern crate serde as s;
        let _ = s::from_str("x");
        use std::*;
        let _ = fs::read("x");
        use crate::facade::*;
        sub::run();
    }};
}
`,
		"src/anti_bypass_cfg_if.rs": `pub fn f() {
    cfg_if! { if #[cfg(unix)] {
        use crate as root;
        root::local::sub::run();
        use std as sys;
        let _ = sys::fs::read("x");
        extern crate serde as s;
        let _ = s::from_str("x");
        use std::*;
        let _ = fs::read("x");
        use crate::facade::*;
        sub::run();
    } }
}
`,
		"src/inline_mod_reset.rs": `pub fn f() {
    cfg_if! { if #[cfg(unix)] {
        mod serde {
            pub fn run() {
                serde::from_str("x");
                super::super::local::run();
            }
        }
        serde::run();
    } }
}
`,
		"src/inline_mod_reset_macro.rs": `macro_rules! m_inline_mod_reset {
    () => {
        mod serde {
            pub fn run() {
                serde::from_str("x");
            }
        }
        serde::run();
    };
}
`,
	})
	facts := produce(t, root, files)

	has := func(rel string, class conformance.ImportClass, path, tf string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Class == class && (path == "" || imp.Path == path) && (tf == "" || imp.TargetFile == tf) {
				return true
			}
		}
		return false
	}

	if has("src/use_alias.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/use_alias.rs falsely emitted external serde: %+v", facts["src/use_alias.rs"].Imports)
	}
	if !has("src/use_alias.rs", conformance.ImportInternal, "crate::local::run", "src/local/mod.rs") {
		t.Errorf("src/use_alias.rs missing internal crate::local::run -> src/local/mod.rs: %+v", facts["src/use_alias.rs"].Imports)
	}

	if has("src/dollar_crate_alias.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/dollar_crate_alias.rs falsely emitted external serde: %+v", facts["src/dollar_crate_alias.rs"].Imports)
	}
	if !has("src/dollar_crate_alias.rs", conformance.ImportInternal, "crate::local::sub::run", "src/local/sub.rs") {
		t.Errorf("src/dollar_crate_alias.rs missing internal crate::local::sub::run -> src/local/sub.rs: %+v", facts["src/dollar_crate_alias.rs"].Imports)
	}

	if has("src/grouped_use.rs", conformance.ImportExternal, "serde", "") || has("src/grouped_use.rs", conformance.ImportExternal, "other_crate", "") {
		t.Errorf("src/grouped_use.rs falsely emitted external dep: %+v", facts["src/grouped_use.rs"].Imports)
	}
	if !has("src/grouped_use.rs", conformance.ImportInternal, "crate::local::run", "src/local/mod.rs") {
		t.Errorf("src/grouped_use.rs missing internal crate::local::run -> src/local/mod.rs: %+v", facts["src/grouped_use.rs"].Imports)
	}
	if !has("src/grouped_use.rs", conformance.ImportInternal, "crate::local::sub::run", "src/local/sub.rs") {
		t.Errorf("src/grouped_use.rs missing internal crate::local::sub::run -> src/local/sub.rs: %+v", facts["src/grouped_use.rs"].Imports)
	}

	if has("src/mod_and_struct.rs", conformance.ImportExternal, "serde", "") || has("src/mod_and_struct.rs", conformance.ImportExternal, "other_crate", "") {
		t.Errorf("src/mod_and_struct.rs falsely emitted external dep: %+v", facts["src/mod_and_struct.rs"].Imports)
	}

	if has("src/extern_alias.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/extern_alias.rs falsely emitted external serde: %+v", facts["src/extern_alias.rs"].Imports)
	}
	if !has("src/extern_alias.rs", conformance.ImportStdlib, "core::mem::size_of", "") {
		t.Errorf("src/extern_alias.rs missing stdlib core::mem::size_of: %+v", facts["src/extern_alias.rs"].Imports)
	}

	if !has("src/explicit_global.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/explicit_global.rs lost explicit ::serde external dependency: %+v", facts["src/explicit_global.rs"].Imports)
	}

	if !has("src/self_rebind.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/self_rebind.rs missing external serde: %+v", facts["src/self_rebind.rs"].Imports)
	}

	if has("src/cfg_if_shadow.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/cfg_if_shadow.rs falsely emitted external serde: %+v", facts["src/cfg_if_shadow.rs"].Imports)
	}
	if !has("src/cfg_if_shadow.rs", conformance.ImportInternal, "crate::local::run", "src/local/mod.rs") {
		t.Errorf("src/cfg_if_shadow.rs missing internal crate::local::run -> src/local/mod.rs: %+v", facts["src/cfg_if_shadow.rs"].Imports)
	}

	if !has("src/no_leak.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/no_leak.rs lost outer external serde: %+v", facts["src/no_leak.rs"].Imports)
	}
	if !has("src/no_leak.rs", conformance.ImportInternal, "crate::local::run", "src/local/mod.rs") {
		t.Errorf("src/no_leak.rs missing internal crate::local::run -> src/local/mod.rs: %+v", facts["src/no_leak.rs"].Imports)
	}

	for _, rel := range []string{"src/anti_bypass_macro.rs", "src/anti_bypass_cfg_if.rs"} {
		if !has(rel, conformance.ImportInternal, "crate::local::sub::run", "src/local/sub.rs") {
			t.Errorf("%s missing root::local::sub::run -> src/local/sub.rs: %+v", rel, facts[rel].Imports)
		}
		if !has(rel, conformance.ImportStdlib, "std::fs::read", "") {
			t.Errorf("%s missing std::fs::read: %+v", rel, facts[rel].Imports)
		}
		if !has(rel, conformance.ImportExternal, "serde", "") {
			t.Errorf("%s missing external serde via extern crate alias: %+v", rel, facts[rel].Imports)
		}
		if !has(rel, conformance.ImportInternal, "sub::run", "src/local/sub.rs") {
			t.Errorf("%s missing wildcard sub::run -> src/local/sub.rs: %+v", rel, facts[rel].Imports)
		}
		stdFsReadCount := 0
		for _, imp := range facts[rel].Imports {
			if imp.Class == conformance.ImportStdlib && imp.Path == "std::fs::read" {
				stdFsReadCount++
			}
		}
		if stdFsReadCount != 2 {
			t.Errorf("%s expected 2 std::fs::read entries (alias + glob), got %d: %+v", rel, stdFsReadCount, facts[rel].Imports)
		}
	}

	hasAtLine := func(rel string, line int, class conformance.ImportClass, path, tf string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Line == line && imp.Class == class && (path == "" || imp.Path == path) && (tf == "" || imp.TargetFile == tf) {
				return true
			}
		}
		return false
	}

	if !hasAtLine("src/inline_mod_reset.rs", 5, conformance.ImportExternal, "serde", "") {
		t.Errorf("src/inline_mod_reset.rs line 5 lost external serde inside inline mod: %+v", facts["src/inline_mod_reset.rs"].Imports)
	}
	if !hasAtLine("src/inline_mod_reset.rs", 6, conformance.ImportInternal, "super::super::local::run", "src/local/mod.rs") {
		t.Errorf("src/inline_mod_reset.rs line 6 missing super::super::local::run -> src/local/mod.rs: %+v", facts["src/inline_mod_reset.rs"].Imports)
	}
	if hasAtLine("src/inline_mod_reset.rs", 9, conformance.ImportExternal, "serde", "") {
		t.Errorf("src/inline_mod_reset.rs line 9 falsely emitted external serde outside inline mod: %+v", facts["src/inline_mod_reset.rs"].Imports)
	}

	if !hasAtLine("src/inline_mod_reset_macro.rs", 5, conformance.ImportExternal, "serde", "") {
		t.Errorf("src/inline_mod_reset_macro.rs line 5 lost external serde inside inline mod: %+v", facts["src/inline_mod_reset_macro.rs"].Imports)
	}
	if hasAtLine("src/inline_mod_reset_macro.rs", 8, conformance.ImportExternal, "serde", "") {
		t.Errorf("src/inline_mod_reset_macro.rs line 8 falsely emitted external serde outside inline mod: %+v", facts["src/inline_mod_reset_macro.rs"].Imports)
	}
}

func TestMacroTokenTreeCfgTestExclusion(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "macro_cfg_test"
version = "0.1.0"
edition = "2021"

[dependencies]
serde = "1.0"
other_crate = "1.0"
`,
		"src/lib.rs": `pub mod local;
pub mod outer_cfg;
pub mod inner_cfg;
pub mod cfg_if_branch;
pub mod cfg_not_test;
pub mod expr_attr;
`,
		"src/local/mod.rs": `pub fn run() {}
`,
		"src/outer_cfg.rs": `macro_rules! m {
    () => {
        #[cfg(test)]
        mod tests {
            use serde::Serialize;
        }
        #[cfg(test)]
        use crate::local as serde;
        #[cfg(test)]
        #[derive(other_crate::Derive)]
        struct TestOnly;
        #[test]
        fn unit_t() {
            other_crate::call();
        }
        #[tokio::test]
        async fn async_t() {
            other_crate::call();
        }
        pub fn prod() {
            serde::from_str("x");
        }
    };
}
`,
		"src/inner_cfg.rs": `macro_rules! m_inner_cfg {
    () => {{
        #![cfg(test)]
        use serde::Serialize;
        serde::from_str("x");
    }};
}
`,
		"src/cfg_if_branch.rs": `pub fn f() {
    cfg_if! {
        if #[cfg(test)] {
            use serde::Serialize;
        } else if #[cfg(not(test))] {
            crate::local::run();
        }
    }
}
`,
		"src/cfg_not_test.rs": `macro_rules! m_prod {
    () => {
        #[cfg(not(test))]
        mod prod {
            use serde::Serialize;
        }
    };
}
`,
		"src/expr_attr.rs": `pub fn f() {
    let _ = vec![#[cfg(test)] serde::from_str("x"), crate::local::run()];
}
`,
	})
	facts := produce(t, root, files)

	has := func(rel string, class conformance.ImportClass, path, tf string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Class == class && (path == "" || imp.Path == path) && (tf == "" || imp.TargetFile == tf) {
				return true
			}
		}
		return false
	}

	if !has("src/outer_cfg.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/outer_cfg.rs lost production serde::from_str: %+v", facts["src/outer_cfg.rs"].Imports)
	}
	if has("src/outer_cfg.rs", conformance.ImportExternal, "other_crate", "") {
		t.Errorf("src/outer_cfg.rs leaked test-only other_crate: %+v", facts["src/outer_cfg.rs"].Imports)
	}
	if has("src/outer_cfg.rs", conformance.ImportInternal, "", "src/local/mod.rs") {
		t.Errorf("src/outer_cfg.rs leaked #[cfg(test)] use crate::local: %+v", facts["src/outer_cfg.rs"].Imports)
	}
	if len(facts["src/outer_cfg.rs"].Imports) != 1 {
		t.Errorf("src/outer_cfg.rs expected only production serde, got %+v", facts["src/outer_cfg.rs"].Imports)
	}

	if len(facts["src/inner_cfg.rs"].Imports) != 0 {
		t.Errorf("src/inner_cfg.rs expected no imports under #![cfg(test)], got %+v", facts["src/inner_cfg.rs"].Imports)
	}

	if has("src/cfg_if_branch.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/cfg_if_branch.rs leaked #[cfg(test)] serde: %+v", facts["src/cfg_if_branch.rs"].Imports)
	}
	if !has("src/cfg_if_branch.rs", conformance.ImportInternal, "crate::local::run", "src/local/mod.rs") {
		t.Errorf("src/cfg_if_branch.rs lost #[cfg(not(test))] crate::local::run: %+v", facts["src/cfg_if_branch.rs"].Imports)
	}

	if !has("src/cfg_not_test.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/cfg_not_test.rs lost #[cfg(not(test))] serde: %+v", facts["src/cfg_not_test.rs"].Imports)
	}

	if has("src/expr_attr.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/expr_attr.rs leaked #[cfg(test)] expr serde: %+v", facts["src/expr_attr.rs"].Imports)
	}
	if !has("src/expr_attr.rs", conformance.ImportInternal, "crate::local::run", "src/local/mod.rs") {
		t.Errorf("src/expr_attr.rs lost crate::local::run: %+v", facts["src/expr_attr.rs"].Imports)
	}
}

func TestMacroTokenTreeLocalReviewRegressions(t *testing.T) {
	root, files := writeFiles(t, map[string]string{
		"Cargo.toml": `[package]
name = "macro_review_regressions"
version = "0.1.0"
edition = "2021"

[dependencies]
serde = "1.0"
time = "0.3"
other_crate = "1.0"
`,
		"src/lib.rs": `pub mod local;
pub mod double_ref;
pub mod grouped_use_prefix;
pub mod metavar_mod;
pub mod self_alias_in_mod;
pub mod cfg_block_and_macro;
pub mod vis_metavar_fn;
pub mod cfg_const_and_fnptr;
pub mod cfg_generic_comma;
`,
		"src/local/mod.rs": `pub struct Item;
pub fn run() {}
`,
		"src/double_ref.rs": `macro_rules! m_ref {
    () => {
        let _ = Vec::<&&str>::new();
        let _ = <&&str as Trait>::foo();
    };
}
`,
		"src/grouped_use_prefix.rs": `macro_rules! m_use {
    () => {
        use std::{time::Duration};
        use serde::{Serialize, Deserialize};
    };
}
`,
		"src/metavar_mod.rs": `macro_rules! m_mod {
    ($name:ident) => {
        use std::io as time;
        mod $name {
            pub fn f() {
                time::OffsetDateTime::now_utc();
                super::super::local::run();
            }
        }
    };
}
`,
		"src/self_alias_in_mod.rs": `macro_rules! m_self {
    () => {
        mod sub {
            use std as s;
            pub fn f() {
                self::s::thread::yield_now();
            }
        }
    };
}
`,
		"src/cfg_block_and_macro.rs": `pub fn f() {
    cfg_if! { if #[cfg(unix)] {
        #[cfg(test)]
        if true {}
        std::thread::yield_now();
        #[cfg(test)]
        generate_tests! {}
        fn prod() {
            serde::run();
        }
    } }
}
`,
		"src/vis_metavar_fn.rs": `macro_rules! m_vis {
    ($vis:vis) => {
        #[cfg(test)]
        $vis fn t() {
            other_crate::call();
        }
        #[test]
        $vis fn t2() {
            other_crate::call();
        }
        fn prod() {
            std::thread::yield_now();
        }
    };
}
`,
		"src/cfg_const_and_fnptr.rs": `macro_rules! m_items {
    () => {
        #[cfg(test)]
        const X: Result<(), serde::Error> = Ok(());
        struct T(#[cfg(test)] fn(), std::time::Duration);
    };
}
`,
		"src/cfg_generic_comma.rs": `macro_rules! m_field {
    () => {
        #[cfg(test)]
        mod serde {}
        struct S {
            #[cfg(test)]
            a: Result<u8, serde::Err>,
            b: crate::local::Item,
        }
    };
}
`,
	})
	facts := produce(t, root, files)

	has := func(rel string, class conformance.ImportClass, path, tf string) bool {
		for _, imp := range facts[rel].Imports {
			if imp.Class == class && (path == "" || imp.Path == path) && (tf == "" || imp.TargetFile == tf) {
				return true
			}
		}
		return false
	}

	for _, imp := range facts["src/double_ref.rs"].Imports {
		if imp.Class == conformance.ImportUnknown {
			t.Errorf("src/double_ref.rs emitted ImportUnknown: %+v", imp)
		}
	}

	if has("src/grouped_use_prefix.rs", conformance.ImportExternal, "time", "") {
		t.Errorf("src/grouped_use_prefix.rs falsely emitted external time: %+v", facts["src/grouped_use_prefix.rs"].Imports)
	}
	if !has("src/grouped_use_prefix.rs", conformance.ImportStdlib, "std::time", "") {
		t.Errorf("src/grouped_use_prefix.rs missing std::time: %+v", facts["src/grouped_use_prefix.rs"].Imports)
	}
	if !has("src/grouped_use_prefix.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/grouped_use_prefix.rs missing external serde: %+v", facts["src/grouped_use_prefix.rs"].Imports)
	}

	if !has("src/metavar_mod.rs", conformance.ImportExternal, "time", "") {
		t.Errorf("src/metavar_mod.rs lost external time inside mod $name: %+v", facts["src/metavar_mod.rs"].Imports)
	}
	if !has("src/metavar_mod.rs", conformance.ImportInternal, "super::super::local::run", "src/local/mod.rs") {
		t.Errorf("src/metavar_mod.rs lost super::super::local::run -> src/local/mod.rs: %+v", facts["src/metavar_mod.rs"].Imports)
	}

	if !has("src/self_alias_in_mod.rs", conformance.ImportStdlib, "std::thread::yield_now", "") {
		t.Errorf("src/self_alias_in_mod.rs missing std::thread::yield_now: %+v", facts["src/self_alias_in_mod.rs"].Imports)
	}
	if has("src/self_alias_in_mod.rs", conformance.ImportInternal, "", "src/self_alias_in_mod.rs") {
		t.Errorf("src/self_alias_in_mod.rs misclassified self::s::thread::yield_now as internal: %+v", facts["src/self_alias_in_mod.rs"].Imports)
	}

	if !has("src/cfg_block_and_macro.rs", conformance.ImportStdlib, "std::thread::yield_now", "") {
		t.Errorf("src/cfg_block_and_macro.rs lost std::thread::yield_now after #[cfg(test)] if: %+v", facts["src/cfg_block_and_macro.rs"].Imports)
	}
	if !has("src/cfg_block_and_macro.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/cfg_block_and_macro.rs lost serde after #[cfg(test)] braced macro: %+v", facts["src/cfg_block_and_macro.rs"].Imports)
	}

	if has("src/vis_metavar_fn.rs", conformance.ImportExternal, "other_crate", "") {
		t.Errorf("src/vis_metavar_fn.rs leaked test-only other_crate: %+v", facts["src/vis_metavar_fn.rs"].Imports)
	}
	if !has("src/vis_metavar_fn.rs", conformance.ImportStdlib, "std::thread::yield_now", "") {
		t.Errorf("src/vis_metavar_fn.rs lost prod std::thread::yield_now: %+v", facts["src/vis_metavar_fn.rs"].Imports)
	}

	if has("src/cfg_const_and_fnptr.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/cfg_const_and_fnptr.rs leaked #[cfg(test)] const serde: %+v", facts["src/cfg_const_and_fnptr.rs"].Imports)
	}
	if !has("src/cfg_const_and_fnptr.rs", conformance.ImportStdlib, "std::time", "") {
		t.Errorf("src/cfg_const_and_fnptr.rs lost std::time after #[cfg(test)] fn(): %+v", facts["src/cfg_const_and_fnptr.rs"].Imports)
	}

	if has("src/cfg_generic_comma.rs", conformance.ImportExternal, "serde", "") {
		t.Errorf("src/cfg_generic_comma.rs leaked #[cfg(test)] Result<u8, serde::Err>: %+v", facts["src/cfg_generic_comma.rs"].Imports)
	}
	if !has("src/cfg_generic_comma.rs", conformance.ImportInternal, "crate::local::Item", "src/local/mod.rs") {
		t.Errorf("src/cfg_generic_comma.rs lost crate::local::Item: %+v", facts["src/cfg_generic_comma.rs"].Imports)
	}
}
