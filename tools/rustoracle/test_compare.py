#!/usr/bin/env python3
"""Offline unit tests for the Rust oracle comparator."""
from __future__ import annotations

import contextlib
import io
from pathlib import Path
import sys
import unittest
from unittest import mock

try:
    import compare
except ImportError:  # pragma: no cover - fallback when invoked directly under -I
    sys.path.insert(0, str(Path(__file__).resolve().parent))
    import compare


class UTF16OffsetTests(unittest.TestCase):
    def test_ascii_and_bounds(self) -> None:
        line = "pub fn execute(&self) {}"
        self.assertEqual(compare.utf16_offset_to_byte(line, -2), 0)
        self.assertEqual(compare.utf16_offset_to_byte(line, 0), 0)
        self.assertEqual(compare.utf16_offset_to_byte(line, 7), 7)
        self.assertEqual(compare.utf16_offset_to_byte(line, 100), len(line.encode("utf-8")))

    def test_multibyte_bmp_and_non_bmp_unicode(self) -> None:
        # "é" and "中" are 1 UTF-16 unit each (2 and 3 UTF-8 bytes);
        # "🦀" (U+1F980) is 2 UTF-16 units (4 UTF-8 bytes).
        line = "// café 中 🦀 pub struct Crab;"
        prefix_before_crab = "// café 中 "
        expected_before_crab = len(prefix_before_crab.encode("utf-8"))
        self.assertEqual(compare.utf16_offset_to_byte(line, len(prefix_before_crab)), expected_before_crab)

        # Mid-surrogate offset clamps to the code point boundary.
        self.assertEqual(compare.utf16_offset_to_byte(line, len(prefix_before_crab) + 1), expected_before_crab)

        after_crab_utf16 = len(prefix_before_crab) + 2 + 1  # crab (2) + space (1)
        expected_after_crab = len((prefix_before_crab + "🦀 ").encode("utf-8"))
        self.assertEqual(compare.utf16_offset_to_byte(line, after_crab_utf16), expected_after_crab)


class ExtractRustSymbolTests(unittest.TestCase):
    def test_struct_tuple_struct_enum_trait_type_fn(self) -> None:
        src = [
            "pub struct Tenant {",
            "    pub id: TenantID,",
            "}",
            "pub(crate) struct RoleID(TenantID, RoleName);",
            "pub enum RoleError {",
            "    InvalidInput(String),",
            "}",
            "pub trait RoleRepository: Send + Sync {",
            "    fn save(&self, role: Role);",
            "}",
            "pub type TenantMap = HashMap<TenantID, Tenant>;",
            "pub async fn provision(name: &str) -> impl Display {",
            "    let local_val = 42;",
            "}",
        ]
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 0, 11),
            {"name": "Tenant", "owner": "", "kind": "struct"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 0, 0),
            {"name": "Tenant", "owner": "", "kind": "struct"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 3, 18),
            {"name": "RoleID", "owner": "", "kind": "struct"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 4, 9),
            {"name": "RoleError", "owner": "", "kind": "enum"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 5, 4),
            {"name": "InvalidInput", "owner": "RoleError", "kind": "variant"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 7, 10),
            {"name": "RoleRepository", "owner": "", "kind": "trait"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 8, 7),
            {"name": "save", "owner": "RoleRepository", "kind": "method"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 10, 9),
            {"name": "TenantMap", "owner": "", "kind": "type"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 11, 13),
            {"name": "provision", "owner": "", "kind": "fn"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 12, 8),
            {"name": "local_val", "owner": "", "kind": "local"},
        )

    def test_impl_methods_generics_multiline_and_single_line(self) -> None:
        src = [
            "/* comment with impl Fake { */",
            "impl<'a, T: Clone>",
            "    fmt::Display",
            "    for crate::tenant::TenantError<'a, T>",
            "where",
            "    T: for<'b> From<&'b str>,",
            "{",
            "    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {",
            "        let s = \"impl NotOwner { fn nope() }\";",
            "        Ok(())",
            "    }",
            "}",
            "impl SingleLine { pub fn ping(&self) {} }",
            "mod inner { pub fn helper() {} }",
        ]
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 7, 7),
            {"name": "fmt", "owner": "TenantError", "kind": "method"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 12, 25),
            {"name": "ping", "owner": "SingleLine", "kind": "method"},
        )
        self.assertEqual(
            compare.extract_rust_symbol_at_line(src, 13, 19),
            {"name": "helper", "owner": "", "kind": "fn"},
        )


class CompareAndEvaluateTests(unittest.TestCase):
    def setUp(self) -> None:
        self.root = Path("/tmp/arclint_rust_unit_repo").resolve()
        self.role_file = (self.root / "src/role/role.rs").resolve()
        self.other_file = (self.root / "src/role/role_id.rs").resolve()
        self.ext_std_vec = Path("/tmp/rustlib/src/rust/library/alloc/src/vec/mod.rs").resolve()
        self.ext_std_str = Path("/tmp/rustlib/src/rust/library/core/src/str/mod.rs").resolve()
        self.ext_serde = Path("/tmp/.cargo/registry/src/index/serde-1.0.210/src/de/mod.rs").resolve()
        self.files = {
            self.role_file: (
                "pub struct Role {\n"
                "    pub id: RoleID,\n"
                "}\n"
                "pub enum RoleError {\n"
                "    DuplicateMember(String),\n"
                "}\n"
                "impl Role {\n"
                "    pub fn assign_user(&mut self) {\n"
                "        let local_name = \"ok\";\n"
                "    }\n"
                "}\n"
            ),
            self.other_file: "pub struct RoleID(u64);\n",
            self.ext_std_vec: (
                "pub struct Vec<T> { _p: T }\n"
                "impl<T> Vec<T> {\n"
                "    pub fn push(&mut self, v: T) {}\n"
                "}\n"
            ),
            self.ext_std_str: (
                "impl str {\n"
                "    pub fn trim(&self) -> &str { self }\n"
                "}\n"
            ),
            self.ext_serde: (
                "pub trait Deserialize {\n"
                "    fn deserialize();\n"
                "}\n"
            ),
        }

    def read_file(self, path: Path) -> str:
        resolved = path.resolve()
        if resolved not in self.files:
            raise FileNotFoundError(str(resolved))
        return self.files[resolved]

    def _query(
        self,
        kind: str,
        resolution: str,
        *,
        file: str = "",
        package: str = "",
        owner: str = "",
        name: str = "",
        reason: str = "",
    ) -> dict:
        return {
            "File": "src/role/role.rs",
            "Line": 7,
            "Character": 10,
            "Method": "textDocument/typeDefinition" if kind == "receiver" else "textDocument/definition",
            "Kind": kind,
            "Expected": {
                "Resolution": resolution,
                "File": file,
                "Package": package,
                "Owner": owner,
                "Name": name,
                "Reason": reason,
            },
        }

    def test_declared_matches_and_mismatches(self) -> None:
        # LocationLink on method
        q_method = self._query("call", "declared", file="src/role/role.rs", owner="Role", name="assign_user")
        loc_method = [{"targetUri": self.role_file.as_uri(), "targetSelectionRange": {"start": {"line": 7, "character": 11}}}]
        self.assertTrue(compare.compare_query(q_method, loc_method, self.root, self.read_file)["agreed"])

        # Location (non-link) on tuple struct
        q_holds = self._query("holds", "declared", file="src/role/role_id.rs", name="RoleID")
        loc_holds = {"uri": self.other_file.as_uri(), "range": {"start": {"line": 0, "character": 11}}}
        self.assertTrue(compare.compare_query(q_holds, loc_holds, self.root, self.read_file)["agreed"])

        # Enum variant constructor maps to enclosing enum
        q_variant = self._query("call", "declared", file="src/role/role.rs", name="RoleError")
        loc_variant = [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 4, "character": 4}}}]
        self.assertTrue(compare.compare_query(q_variant, loc_variant, self.root, self.read_file)["agreed"])

        # Wrong file, wrong owner, wrong name, missing locations, outside root
        q_wrong_file = self._query("holds", "declared", file="src/role/role.rs", name="RoleID")
        self.assertFalse(compare.compare_query(q_wrong_file, loc_holds, self.root, self.read_file)["agreed"])

        q_wrong_owner = self._query("call", "declared", file="src/role/role.rs", owner="Other", name="assign_user")
        self.assertFalse(compare.compare_query(q_wrong_owner, loc_method, self.root, self.read_file)["agreed"])

        q_wrong_name = self._query("call", "declared", file="src/role/role.rs", owner="Role", name="other_fn")
        self.assertFalse(compare.compare_query(q_wrong_name, loc_method, self.root, self.read_file)["agreed"])

        self.assertFalse(compare.compare_query(q_method, [], self.root, self.read_file)["agreed"])

        loc_outside = [{"uri": self.ext_std_vec.as_uri(), "range": {"start": {"line": 0, "character": 11}}}]
        q_ext_target = self._query("holds", "declared", file="src/role/role.rs", name="Vec")
        self.assertFalse(compare.compare_query(q_ext_target, loc_outside, self.root, self.read_file)["agreed"])

    def test_external_matches_and_mismatches(self) -> None:
        q_vec_push = self._query("call", "external", package="std", owner="Vec", name="push")
        loc_vec_push = [{"uri": self.ext_std_vec.as_uri(), "range": {"start": {"line": 2, "character": 11}}}]
        self.assertTrue(compare.compare_query(q_vec_push, loc_vec_push, self.root, self.read_file)["agreed"])

        # Stdlib deref: String::trim resolves to impl str { fn trim }
        q_str_trim = self._query("call", "external", package="std", owner="String", name="trim")
        loc_str_trim = [{"uri": self.ext_std_str.as_uri(), "range": {"start": {"line": 1, "character": 11}}}]
        self.assertTrue(compare.compare_query(q_str_trim, loc_str_trim, self.root, self.read_file)["agreed"])

        # Cargo registry crate
        q_serde = self._query("call", "external", package="serde", owner="Deserialize", name="deserialize")
        loc_serde = [{"uri": self.ext_serde.as_uri(), "range": {"start": {"line": 1, "character": 7}}}]
        self.assertTrue(compare.compare_query(q_serde, loc_serde, self.root, self.read_file)["agreed"])

        # Mismatches: wrong package, wrong name, wrong crate owner, inside root, empty
        q_bad_pkg = self._query("call", "external", package="tokio", owner="Deserialize", name="deserialize")
        self.assertFalse(compare.compare_query(q_bad_pkg, loc_serde, self.root, self.read_file)["agreed"])

        q_bad_owner = self._query("call", "external", package="serde", owner="Serialize", name="deserialize")
        self.assertFalse(compare.compare_query(q_bad_owner, loc_serde, self.root, self.read_file)["agreed"])

        q_bad_name = self._query("call", "external", package="std", owner="Vec", name="pop")
        self.assertFalse(compare.compare_query(q_bad_name, loc_vec_push, self.root, self.read_file)["agreed"])

        loc_inside = [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 0, "character": 11}}}]
        q_inside = self._query("holds", "external", package="std", name="Role")
        self.assertFalse(compare.compare_query(q_inside, loc_inside, self.root, self.read_file)["agreed"])
        self.assertFalse(compare.compare_query(q_vec_push, [], self.root, self.read_file)["agreed"])

    def test_local_and_undetermined(self) -> None:
        q_local_slice = self._query("receiver", "local", name="[u8]")
        loc_local = [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 8, "character": 12}}}]
        res_local = compare.compare_query(q_local_slice, loc_local, self.root, self.read_file)
        self.assertTrue(res_local["agreed"])

        q_local_ident = self._query("receiver", "local", name="local_name")
        self.assertTrue(compare.compare_query(q_local_ident, loc_local, self.root, self.read_file)["agreed"])

        q_local_wrong_ident = self._query("receiver", "local", name="other_name")
        self.assertFalse(compare.compare_query(q_local_wrong_ident, loc_local, self.root, self.read_file)["agreed"])
        self.assertFalse(compare.compare_query(q_local_slice, [], self.root, self.read_file)["agreed"])

        # Undetermined never counts as agreed even when locations are supplied
        q_undet = self._query("call", "undetermined", reason="untracked closure")
        res_undet = compare.compare_query(q_undet, loc_local, self.root, self.read_file)
        self.assertEqual(res_undet["status"], "undetermined")
        self.assertFalse(res_undet["agreed"])
        self.assertEqual(res_undet["reason"], "untracked closure")

    def test_evaluate_queries_summary(self) -> None:
        queries = [
            self._query("call", "declared", file="src/role/role.rs", owner="Role", name="assign_user"),
            self._query("call", "external", package="std", owner="Vec", name="push"),
            self._query("receiver", "local", name="[u8]"),
            self._query("call", "undetermined", reason="dynamic call"),
            self._query("holds", "declared", file="src/role/role.rs", name="Missing"),
        ]
        called_indices: list[int] = []

        def fake_lsp(q: dict) -> list[dict]:
            idx = queries.index(q)
            called_indices.append(idx)
            if idx == 0:
                return [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 7, "character": 11}}}]
            if idx == 1:
                return [{"uri": self.ext_std_vec.as_uri(), "range": {"start": {"line": 2, "character": 11}}}]
            if idx == 2:
                return [{"uri": self.role_file.as_uri(), "range": {"start": {"line": 8, "character": 12}}}]
            return []

        report = compare.evaluate_queries(queries, self.root, fake_lsp, read_file=self.read_file)
        # Undetermined query (index 3) must not invoke LSP.
        self.assertEqual(called_indices, [0, 1, 2, 4])
        self.assertEqual(report["counts"]["total"], 5)
        self.assertEqual(report["counts"]["checked"], 4)
        self.assertEqual(report["counts"]["agreed"], 3)
        self.assertEqual(report["counts"]["disagreed"], 1)
        self.assertEqual(report["counts"]["local"], 1)
        self.assertEqual(report["counts"]["local_agreed"], 1)
        self.assertEqual(report["counts"]["undetermined"], 1)
        self.assertEqual(report["undetermined_reasons"], {"dynamic call": 1})
        self.assertEqual(len(report["disagreements"]), 1)
        self.assertEqual(report["disagreements"][0]["query"]["Expected"]["Name"], "Missing")


class NegativeControlsTests(unittest.TestCase):
    def test_synthetic_negative_controls_reject_all_four(self) -> None:
        result = compare.run_negative_controls()
        self.assertEqual(result["rejected"], 4)
        self.assertEqual(
            result["categories"],
            ["declared_target", "external_target", "declared_receiver", "field_holds"],
        )
        self.assertEqual(result["report"]["counts"]["disagreed"], 4)
        self.assertEqual(result["report"]["counts"].get("agreed", 0), 0)

    def test_cli_negative_flag(self) -> None:
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
            rc = compare.main(["--negative"])
        self.assertEqual(rc, 0)
        self.assertIn('"rejected": 4', buf.getvalue())

    def test_missing_category_fails_loudly(self) -> None:
        queries, root, query_fn, read_file = compare._build_synthetic_negative_suite()
        incomplete = [q for q in queries if q["Kind"] != "holds"]
        with self.assertRaises(ValueError):
            compare.run_negative_controls(incomplete, root, query_fn, read_file=read_file)

    def test_unrejected_corruption_fails_loudly(self) -> None:
        queries, root, query_fn, read_file = compare._build_synthetic_negative_suite()
        fake_report = {
            "root": str(root),
            "counts": {"total": 4, "checked": 4, "agreed": 1, "disagreed": 3},
            "undetermined_reasons": {},
            "disagreements": [],
        }
        with mock.patch.object(compare, "evaluate_queries", return_value=fake_report):
            with self.assertRaises(RuntimeError):
                compare.run_negative_controls(queries, root, query_fn, read_file=read_file)

    def test_missing_rust_analyzer_binary_fails_loudly(self) -> None:
        with self.assertRaises(compare.RustAnalyzerError):
            compare.RustAnalyzerLSP(Path("/tmp"), binary="__nonexistent_rust_analyzer_binary__")


if __name__ == "__main__":
    unittest.main()
