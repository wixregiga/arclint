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
