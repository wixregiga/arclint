#!/usr/bin/env python3
"""Offline unit tests for the Rust oracle comparator."""
from __future__ import annotations

import json
from pathlib import Path
import sys
import tempfile
from typing import Any, Callable
import unittest
from unittest import mock

try:
    import compare
except ImportError:  # pragma: no cover - fallback when invoked directly under -I
    sys.path.insert(0, str(Path(__file__).resolve().parent))
    import compare


def build_synthetic_suite() -> tuple[
    list[dict[str, Any]],
    list[dict[str, Any]],
    Path,
    Callable[[dict[str, Any]], list[dict[str, Any]]],
    Callable[[Path], str],
]:
    root = Path("/tmp/arclint_rust_oracle_fixture").resolve()
    role_file = (root / "src/role/role.rs").resolve()
    other_file = (root / "src/role/role_id.rs").resolve()
    ext_vec = Path("/tmp/rustlib/src/rust/library/alloc/src/vec/mod.rs").resolve()
    ext_str = Path("/tmp/rustlib/src/rust/library/core/src/str/mod.rs").resolve()
    ext_string = Path("/tmp/rustlib/src/rust/library/alloc/src/string.rs").resolve()
    ext_slice = Path("/tmp/rustlib/src/rust/library/core/src/slice/mod.rs").resolve()
    ext_atomic = Path("/tmp/rustlib/src/rust/library/core/src/sync/atomic.rs").resolve()
    ext_serde = Path("/tmp/.cargo/registry/src/index/serde-1.0.210/src/de/mod.rs").resolve()

    files = {
        role_file: (
            "pub struct Role {\n"
            "    pub id: RoleID,\n"
            "}\n"
            "pub enum RoleError {\n"
            "    DuplicateMember(String),\n"
            "}\n"
            "pub mod a {\n"
            "    pub fn hit() {}\n"
            "}\n"
            "pub mod b {\n"
            "    pub fn hit() {}\n"
            "}\n"
            "impl Role {\n"
            "    pub fn assign_user(&mut self) {\n"
            "        let local_name = \"ok\";\n"
            "        let _ = Self::build().trim();\n"
            "    }\n"
            "}\n"
            "pub fn run() {}\n"
        ),
        other_file: "pub struct RoleID(u64);\n",
        ext_vec: (
            "pub struct Vec<T> { _p: T }\n"
            "impl<T> Vec<T> {\n"
            "    pub fn new() -> Self { todo!() }\n"
            "    pub fn push(&mut self, v: T) {}\n"
            "}\n"
        ),
        ext_str: "impl str {\n    pub fn trim(&self) -> &str { self }\n}\n",
        ext_string: "pub struct String;\nimpl String {\n    pub fn new() -> Self { String }\n}\n",
        ext_slice: "impl<T> [T] {\n    pub const fn iter(&self) {}\n    pub fn contains(&self, x: &T) -> bool { false }\n}\n",
        ext_atomic: (
            "pub struct Atomic<T> { _v: T }\n"
            "pub type DirectAlias = Atomic<u32>;\n"
            "macro_rules! atomic_int {\n"
            "    ($int_ty:ty, $atomic_ty:ident) => {\n"
            "        pub type $atomic_ty = Atomic<$int_ty>;\n"
            "        impl $atomic_ty {\n"
            "            pub const fn new(v: $int_ty) -> Self { loop {} }\n"
            "        }\n"
            "    };\n"
            "}\n"
            "atomic_int!(u64, AtomicU64);\n"
        ),
        ext_serde: "pub trait Deserialize {\n    fn deserialize();\n}\n",
    }

    declarations = [
        {"File": "src/role/role.rs", "Owner": "", "Name": "Role", "Kind": "struct", "Line": 0, "EndLine": 2},
        {"File": "src/role/role.rs", "Owner": "", "Name": "RoleError", "Kind": "enum", "Line": 3, "EndLine": 5},
        {"File": "src/role/role.rs", "Owner": "", "Name": "hit", "Kind": "func", "Line": 7, "EndLine": 7},
        {"File": "src/role/role.rs", "Owner": "", "Name": "hit", "Kind": "func", "Line": 10, "EndLine": 10},
        {"File": "src/role/role.rs", "Owner": "Role", "Name": "assign_user", "Kind": "method", "Line": 13, "EndLine": 16},
        {"File": "src/role/role.rs", "Owner": "", "Name": "run", "Kind": "func", "Line": 18, "EndLine": 18},
        {"File": "src/role/role_id.rs", "Owner": "", "Name": "RoleID", "Kind": "struct", "Line": 0, "EndLine": 0},
    ]

    queries = [
        {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "declared", "File": "src/role/role.rs", "Package": "", "Owner": "Role", "Name": "assign_user", "Reason": ""},
        },
        {
            "File": "src/role/role.rs", "Line": 14, "Character": 12,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "external", "File": "", "Package": "std", "Owner": "Vec", "Name": "push", "Reason": ""},
        },
        {
            "File": "src/role/role.rs", "Line": 14, "Character": 4,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "declared", "File": "src/role/role.rs", "Package": "", "Owner": "", "Name": "Role", "Reason": ""},
        },
        {
            "File": "src/role/role.rs", "Line": 1, "Character": 12,
            "Method": "textDocument/definition", "Kind": "holds",
            "Expected": {"Resolution": "declared", "File": "src/role/role_id.rs", "Package": "", "Owner": "", "Name": "RoleID", "Reason": ""},
        },
    ]

    def query_fn(q: dict[str, Any]) -> list[dict[str, Any]]:
        key = (q["Kind"], q["Line"])
        if key == ("call", 14) and q["Expected"]["Resolution"] == "declared":
            return [{"targetUri": role_file.as_uri(), "targetSelectionRange": {"start": {"line": 13, "character": 11}}}]
        if key == ("call", 14) and q["Expected"]["Resolution"] == "external":
            return [{"uri": ext_vec.as_uri(), "range": {"start": {"line": 3, "character": 11}}}]
        if key == ("receiver", 14):
            return [{"uri": role_file.as_uri(), "range": {"start": {"line": 0, "character": 11}}}]
        if key == ("holds", 1):
            return [{"uri": other_file.as_uri(), "range": {"start": {"line": 0, "character": 11}}}]
        return []

    def reader(path: Path) -> str:
        resolved = path.resolve()
        if resolved not in files:
            raise FileNotFoundError(str(resolved))
        return files[resolved]

    return queries, declarations, root, query_fn, reader


class UTF16OffsetTests(unittest.TestCase):
    def test_unicode_and_bounds(self) -> None:
        line = "// café 中 🦀 pub struct Crab;"
        prefix = "// café 中 "
        self.assertEqual(compare.utf16_offset_to_byte(line, -2), 0)
        self.assertEqual(compare.utf16_offset_to_byte(line, len(prefix)), len(prefix.encode("utf-8")))
        self.assertEqual(compare.utf16_offset_to_byte(line, len(prefix) + 1), len(prefix.encode("utf-8")))
        self.assertEqual(compare.utf16_offset_to_byte(line, len(prefix) + 3), len((prefix + "🦀 ").encode("utf-8")))


class EndpointPrecisionTests(unittest.TestCase):
    def setUp(self) -> None:
        self.queries, self.declarations, self.root, _, self.reader = build_synthetic_suite()
        self.decl_index = compare.build_decl_index(self.declarations)
        self.role_file = (self.root / "src/role/role.rs").resolve()
        self.other_file = (self.root / "src/role/role_id.rs").resolve()
        self.ext_str = Path("/tmp/rustlib/src/rust/library/core/src/str/mod.rs").resolve()
        self.ext_string = Path("/tmp/rustlib/src/rust/library/alloc/src/string.rs").resolve()
        self.ext_slice = Path("/tmp/rustlib/src/rust/library/core/src/slice/mod.rs").resolve()
        self.ext_atomic = Path("/tmp/rustlib/src/rust/library/core/src/sync/atomic.rs").resolve()
        self.ext_vec = Path("/tmp/rustlib/src/rust/library/alloc/src/vec/mod.rs").resolve()
        self.ext_serde = Path("/tmp/.cargo/registry/src/index/serde-1.0.210/src/de/mod.rs").resolve()

    def test_declared_disambiguation_enum_and_owner(self) -> None:
        # Unambiguous method matches by line & owner.
        q_method = self.queries[0]
        loc_method = [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 13, "character": 11}}}]
        self.assertTrue(
            compare.compare_query(q_method, loc_method, self.root, self.reader, self.decl_index)["agreed"]
        )

        # Enum variant constructor within enum span agrees.
        q_enum = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "declared", "File": "src/role/role.rs", "Package": "", "Owner": "", "Name": "RoleError", "Reason": ""},
        }
        loc_variant = [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 4, "character": 4}}}]
        self.assertTrue(
            compare.compare_query(q_enum, loc_variant, self.root, self.reader, self.decl_index)["agreed"]
        )

        # Same-named `a::hit` vs `b::hit` in the same file is marked ambiguous (not agreed).
        q_hit = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "declared", "File": "src/role/role.rs", "Package": "", "Owner": "", "Name": "hit", "Reason": ""},
        }
        loc_b_hit = [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 10, "character": 11}}}]
        res_hit = compare.compare_query(q_hit, loc_b_hit, self.root, self.reader, self.decl_index)
        self.assertFalse(res_hit["agreed"])
        self.assertEqual(res_hit["status"], "ambiguous")

    def test_external_owner_and_deref_rules(self) -> None:
        # String::trim resolves to `impl str { fn trim }` -> allowed stdlib deref.
        q_trim = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "external", "File": "", "Package": "std", "Owner": "String", "Name": "trim", "Reason": ""},
        }
        loc_trim = [{"uri": self.ext_str.as_uri(), "range": {"start": {"line": 1, "character": 11}}}]
        self.assertTrue(compare.compare_query(q_trim, loc_trim, self.root, self.reader)["agreed"])

        # String::new MUST NOT satisfy expected std Vec::new.
        q_vec_new = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "external", "File": "", "Package": "std", "Owner": "Vec", "Name": "new", "Reason": ""},
        }
        loc_string_new = [{"uri": self.ext_string.as_uri(), "range": {"start": {"line": 2, "character": 11}}}]
        self.assertFalse(compare.compare_query(q_vec_new, loc_string_new, self.root, self.reader)["agreed"])

        # Third-party crate match.
        q_serde = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "external", "File": "", "Package": "serde", "Owner": "Deserialize", "Name": "deserialize", "Reason": ""},
        }
        loc_serde = [{"uri": self.ext_serde.as_uri(), "range": {"start": {"line": 1, "character": 7}}}]
        self.assertTrue(compare.compare_query(q_serde, loc_serde, self.root, self.reader)["agreed"])

    def test_local_rejects_file_level_fn(self) -> None:
        q_local_ok = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "local", "File": "", "Package": "", "Owner": "", "Name": "local_name", "Reason": ""},
        }
        loc_local = [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 14, "character": 12}}}]
        self.assertTrue(
            compare.compare_query(q_local_ok, loc_local, self.root, self.reader, self.decl_index)["agreed"]
        )

        # File-level `pub fn run()` must NOT count as local `run`.
        q_local_run = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "local", "File": "", "Package": "", "Owner": "", "Name": "run", "Reason": ""},
        }
        loc_fn_run = [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 18, "character": 7}}}]
        self.assertFalse(
            compare.compare_query(q_local_run, loc_fn_run, self.root, self.reader, self.decl_index)["agreed"]
        )

    def test_slice_deref_and_stdlib_type_alias(self) -> None:
        # Vec::iter / Vec::contains resolve through `impl<T> [T]` in core/slice.
        for name, line in (("iter", 1), ("contains", 2)):
            q = {
                "File": "src/role/role.rs", "Line": 14, "Character": 8,
                "Method": "textDocument/definition", "Kind": "call",
                "Expected": {"Resolution": "external", "File": "", "Package": "std", "Owner": "Vec", "Name": name, "Reason": ""},
            }
            loc = [{"uri": self.ext_slice.as_uri(), "range": {"start": {"line": line, "character": 17}}}]
            self.assertTrue(compare.compare_query(q, loc, self.root, self.reader)["agreed"])

        # Literal same-file stdlib type alias resolves to `struct Atomic` as agreed;
        # macro-generated `AtomicU64` is classified as lsp_unsupported rather than agreed.
        loc_atomic = [{"uri": self.ext_atomic.as_uri(), "range": {"start": {"line": 0, "character": 11}}}]
        q_direct = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "external", "File": "", "Package": "std::sync::atomic", "Owner": "", "Name": "DirectAlias", "Reason": ""},
        }
        self.assertTrue(compare.compare_query(q_direct, loc_atomic, self.root, self.reader)["agreed"])

        q_atomic = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "external", "File": "", "Package": "std::sync::atomic", "Owner": "", "Name": "AtomicU64", "Reason": ""},
        }
        res_atomic = compare.compare_query(q_atomic, loc_atomic, self.root, self.reader)
        self.assertFalse(res_atomic["agreed"])
        self.assertEqual(res_atomic["status"], "lsp_unsupported")

        q_wrong_alias = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "external", "File": "", "Package": "std::sync::atomic", "Owner": "", "Name": "NotAnAlias", "Reason": ""},
        }
        res_wrong = compare.compare_query(q_wrong_alias, loc_atomic, self.root, self.reader)
        self.assertEqual(res_wrong["status"], "disagreed")

        # Adversarial probes: macro-generated aliases never count as agreed, and unrelated/ignored/two-armWrong targets stay rejected.
        probe_path = Path("/tmp/rustlib/src/rust/library/core/src/probe_alias.rs").resolve()
        probe_text = (
            "pub struct Original<T> { _v: T }\n"
            "pub struct Wrong;\n"
            "macro_rules! alias {\n"
            "    (select, $n:ident) => {\n"
            "        pub type $n = Original<u64>;\n"
            "    };\n"
            "    ($n:ident, $ignored:ident) => {\n"
            "        pub type $n = Original<u64>;\n"
            "    };\n"
            "    (other, $n:ident) => {\n"
            "        pub type $n = Wrong;\n"
            "    };\n"
            "}\n"
            "alias!(Actual, Wrong);\n"
            "alias!(select, Selected);\n"
            "macro_rules! atomic_shape {\n"
            "    ($cfg:meta, $align:expr, $int_ty:ident $alias_ty:ident) => {\n"
            "        pub type $alias_ty = Original<$int_ty>;\n"
            "    };\n"
            "}\n"
            "atomic_shape!(target_has_atomic = \"64\", 8, u64 AtomicU64Alias);\n"
        )
        probe_reader = lambda p: probe_text if p.resolve() == probe_path else self.reader(p)
        loc_orig = [{"uri": probe_path.as_uri(), "range": {"start": {"line": 0, "character": 11}}}]
        loc_wrong = [{"uri": probe_path.as_uri(), "range": {"start": {"line": 1, "character": 11}}}]
        for name, loc, want_status in (
            ("Actual", loc_orig, "lsp_unsupported"),
            ("Selected", loc_orig, "lsp_unsupported"),
            ("AtomicU64Alias", loc_orig, "lsp_unsupported"),
            ("Wrong", loc_orig, "disagreed"),
            ("u64", loc_orig, "disagreed"),
            ("Selected", loc_wrong, "disagreed"),
        ):
            q_probe = {
                "File": "src/role/role.rs", "Line": 14, "Character": 8,
                "Method": "textDocument/typeDefinition", "Kind": "receiver",
                "Expected": {"Resolution": "external", "File": "", "Package": "core", "Owner": "", "Name": name, "Reason": ""},
            }
            res_probe = compare.compare_query(q_probe, loc, self.root, probe_reader)
            self.assertFalse(res_probe["agreed"], msg=f"probe {name} at {loc} unexpectedly agreed: {res_probe}")
            self.assertEqual(res_probe["status"], want_status, msg=f"probe {name} at {loc}: {res_probe}")
        q_wrong_plain = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "external", "File": "", "Package": "core", "Owner": "", "Name": "NotInMacro", "Reason": ""},
        }
        self.assertEqual(compare.compare_query(q_wrong_plain, loc_orig, self.root, probe_reader)["status"], "disagreed")

        shadow_text = (
            "pub struct Original<T>(T);\n"
            "pub struct Other<T>(T);\n"
            "macro_rules! alias {\n"
            "    ($name:ident) => {\n"
            "        pub type $name = Original<u32>;\n"
            "    };\n"
            "}\n"
            "alias!(Between);\n"
            "macro_rules! alias {\n"
            "    ($name:ident) => {\n"
            "        pub type $name = Other<u32>;\n"
            "    };\n"
            "}\n"
            "alias!(AfterShadow);\n"
        )
        shadow_reader = lambda p: shadow_text if p.resolve() == probe_path else self.reader(p)
        for name, want_status in (("Between", "lsp_unsupported"), ("AfterShadow", "disagreed")):
            q_shadow = {
                "File": "src/role/role.rs", "Line": 14, "Character": 8,
                "Method": "textDocument/typeDefinition", "Kind": "receiver",
                "Expected": {"Resolution": "external", "File": "", "Package": "core", "Owner": "", "Name": name, "Reason": ""},
            }
            self.assertEqual(
                compare.compare_query(q_shadow, loc_orig, self.root, shadow_reader)["status"],
                want_status,
                msg=f"shadowed macro {name}",
            )

    def test_lsp_unsupported_classification_and_strict_mismatches(self) -> None:
        # Builtin, unit, slice, and tuple types with empty [] classify as lsp_unsupported.
        for res_kind, name in (("local", "()"), ("external", "bool"), ("local", "[u8]"), ("local", "(Role, RoleID)")):
            q_builtin = {
                "File": "src/role/role.rs", "Line": 14, "Character": 8,
                "Method": "textDocument/definition", "Kind": "return_type",
                "Expected": {"Resolution": res_kind, "File": "", "Package": "", "Owner": "", "Name": name, "Reason": ""},
            }
            outcome = compare.compare_query(q_builtin, [], self.root, self.reader)
            self.assertEqual(outcome["status"], "lsp_unsupported")
            self.assertFalse(outcome["agreed"])

        # Expected builtin type that actually resolves to a wrong struct stays disagreed.
        q_wrong_loc = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "external", "File": "", "Package": "", "Owner": "", "Name": "bool", "Reason": ""},
        }
        loc_atomic = [{"uri": self.ext_atomic.as_uri(), "range": {"start": {"line": 0, "character": 11}}}]
        self.assertEqual(compare.compare_query(q_wrong_loc, loc_atomic, self.root, self.reader)["status"], "disagreed")

        # Stdlib macro_rules! method with matching name -> lsp_unsupported; wrong name -> disagreed.
        q_macro_ok = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "external", "File": "", "Package": "std::sync::atomic", "Owner": "AtomicU64", "Name": "new", "Reason": ""},
        }
        loc_macro = [{"uri": self.ext_atomic.as_uri(), "range": {"start": {"line": 6, "character": 25}}}]
        self.assertEqual(compare.compare_query(q_macro_ok, loc_macro, self.root, self.reader)["status"], "lsp_unsupported")

        q_macro_bad = {
            "File": "src/role/role.rs", "Line": 14, "Character": 8,
            "Method": "textDocument/definition", "Kind": "call",
            "Expected": {"Resolution": "external", "File": "", "Package": "std::sync::atomic", "Owner": "AtomicU64", "Name": "load", "Reason": ""},
        }
        self.assertEqual(compare.compare_query(q_macro_bad, loc_macro, self.root, self.reader)["status"], "disagreed")

        # Call-expression receiver `build()` returning [] -> lsp_unsupported; plain variable -> disagreed.
        q_call_recv = {
            "File": "src/role/role.rs", "Line": 15, "Character": 22,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "external", "File": "", "Package": "std", "Owner": "", "Name": "Result", "Reason": ""},
        }
        self.assertEqual(compare.compare_query(q_call_recv, [], self.root, self.reader)["status"], "lsp_unsupported")

        q_var_recv = {
            "File": "src/role/role.rs", "Line": 14, "Character": 12,
            "Method": "textDocument/typeDefinition", "Kind": "receiver",
            "Expected": {"Resolution": "declared", "File": "src/role/role.rs", "Package": "", "Owner": "", "Name": "Role", "Reason": ""},
        }
        self.assertEqual(compare.compare_query(q_var_recv, [], self.root, self.reader)["status"], "disagreed")


class NegativeAndEmptyExportTests(unittest.TestCase):
    def test_negative_controls_verify_baseline_and_reject_corruptions(self) -> None:
        queries, decls, root, query_fn, reader = build_synthetic_suite()
        result = compare.run_negative_controls(
            queries, root=root, query_fn=query_fn, read_file=reader, declarations=decls
        )
        self.assertEqual(result["rejected"], 4)
        self.assertEqual(result["baseline"]["counts"]["agreed"], 4)

        # If uncorrupted baseline disagrees (e.g. broken LSP), run_negative_controls must fail loudly.
        with self.assertRaises(RuntimeError):
            compare.run_negative_controls(
                queries, root=root, query_fn=lambda _: [], read_file=reader, declarations=decls
            )

    def test_zero_queries_and_all_undetermined_fail_loudly(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            p = Path(tmp) / "empty.queries.json"
            p.write_text(json.dumps({"Root": tmp, "Queries": []}), encoding="utf-8")
            with self.assertRaises(ValueError):
                compare._load_payload(p)

            undet_path = Path(tmp) / "undet.queries.json"
            undet_path.write_text(
                json.dumps({
                    "Root": tmp,
                    "Queries": [{
                        "File": "src/lib.rs", "Line": 0, "Character": 0,
                        "Method": "textDocument/definition", "Kind": "call",
                        "Expected": {"Resolution": "undetermined", "Reason": "opaque"},
                    }],
                }),
                encoding="utf-8",
            )
            fake_lsp = mock.MagicMock()
            with mock.patch.object(compare, "RustAnalyzerLSP", return_value=fake_lsp):
                with self.assertRaises(ValueError):
                    compare.main([tmp, "--queries", str(undet_path)])

            unsupp_path = Path(tmp) / "unsupported_only.queries.json"
            unsupp_path.write_text(
                json.dumps({
                    "Root": tmp,
                    "Queries": [{
                        "File": "src/lib.rs", "Line": 0, "Character": 0,
                        "Method": "textDocument/definition", "Kind": "return_type",
                        "Expected": {"Resolution": "external", "File": "", "Package": "", "Owner": "", "Name": "bool", "Reason": ""},
                    }],
                }),
                encoding="utf-8",
            )
            fake_lsp.query.return_value = []
            with mock.patch.object(compare, "RustAnalyzerLSP", return_value=fake_lsp):
                with self.assertRaises(ValueError):
                    compare.main([tmp, "--queries", str(unsupp_path)])


if __name__ == "__main__":
    unittest.main()
