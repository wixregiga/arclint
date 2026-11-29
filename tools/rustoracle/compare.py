#!/usr/bin/env python3
"""Compare ArcLint Rust facts with rust-analyzer LSP definitions.

Uses only the Python standard library. Repositories are never edited.
Absent definitions, server errors, ambiguous matches, or mismatched
endpoints never count as agreement.
"""
from __future__ import annotations

import argparse
import collections
import copy
import json
import os
from pathlib import Path
import queue
import re
import shutil
import subprocess
import sys
import tempfile
import threading
import time
from typing import Any, Callable
from urllib.parse import unquote, urlparse

DEFAULT_GO_TAGS = (
    "rustoracle grammar_subset grammar_subset_typescript "
    "grammar_subset_tsx grammar_subset_python grammar_subset_rust"
)

RUST_STD_ROOTS = frozenset({"std", "core", "alloc", "proc_macro", "test"})
RUST_STD_PATH_MARKERS = (
    "/library/std/",
    "/library/core/",
    "/library/alloc/",
    "/library/proc_macro/",
    "/library/test/",
    "/rustlib/",
)
RUST_EXTERNAL_PATH_MARKERS = RUST_STD_PATH_MARKERS + (
    "/.rustup/toolchains/",
    "/.cargo/registry/",
    "/.cargo/git/",
)

IDENT_RE = re.compile(r"[A-Za-z_][A-Za-z0-9_]*")
ITEM_DECL_RE = re.compile(
    r"\b(?:struct|enum|trait|type|fn|mod)\s+([A-Za-z_][A-Za-z0-9_]*)"
    r"|\bconst\s+(?!fn\b|unsafe\b|extern\b)([A-Za-z_][A-Za-z0-9_]*)\s*:"
    r"|\bstatic\s+(?:mut\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*:"
)
ITEM_KINDS = ("struct", "enum", "trait", "type", "fn", "const", "static", "mod")
IMPL_FOR_RE = re.compile(
    r"\bimpl\b(?:<[^>{}]*>)?\s+(?:.*?\bfor\b\s+)?(\[[A-Za-z_][A-Za-z0-9_]*\]|[A-Za-z_][A-Za-z0-9_:]*)"
)
TRAIT_HDR_RE = re.compile(r"\btrait\s+([A-Za-z_][A-Za-z0-9_]*)")
MACRO_RULES_HDR_RE = re.compile(r"\bmacro_rules!\s+([A-Za-z_][A-Za-z0-9_]*)")
STD_DEREF_OWNERS = {
    "String": frozenset({"str"}),
    "Vec": frozenset({"[T]", "slice"}),
}
RUST_PRIMITIVE_TYPES = frozenset(
    {
        "()",
        "bool",
        "char",
        "str",
        "i8",
        "i16",
        "i32",
        "i64",
        "i128",
        "isize",
        "u8",
        "u16",
        "u32",
        "u64",
        "u128",
        "usize",
        "f32",
        "f64",
    }
)
RECEIVER_TYPE_DECL_KINDS = frozenset({"struct", "enum", "interface", "type"})


class RustAnalyzerError(RuntimeError):
    """Raised when rust-analyzer is unavailable, exits unexpectedly, or fails LSP."""


class RustAnalyzerLSP:
    """Minimal JSON-RPC stdio client for rust-analyzer."""

    def __init__(self, root: Path, binary: str = "rust-analyzer", timeout: float = 60.0) -> None:
        self.root = root.resolve()
        self.binary = binary
        self.timeout = timeout
        resolved = shutil.which(binary)
        if resolved is None and not Path(binary).is_file():
            raise RustAnalyzerError(
                f"rust-analyzer binary not found: {binary!r}; install rust-analyzer or pass --rust-analyzer"
            )
        exe = resolved or binary
        try:
            self.proc = subprocess.Popen(
                [exe],
                stdin=subprocess.PIPE,
                stdout=subprocess.PIPE,
                stderr=subprocess.PIPE,
                cwd=str(self.root),
            )
        except OSError as exc:
            raise RustAnalyzerError(f"failed to launch rust-analyzer ({exe}): {exc}") from exc

        self.responses: queue.Queue[Any] = queue.Queue()
        self.serial = 0
        self.opened: set[str] = set()
        self._write_lock = threading.Lock()
        self._state_cond = threading.Condition()
        self._active_progress: set[Any] = set()
        self._seen_progress = False
        self._seen_server_status = False
        self._server_quiescent = False
        self._stderr_tail: collections.deque[str] = collections.deque(maxlen=30)

        threading.Thread(target=self._drain_stderr, daemon=True).start()
        threading.Thread(target=self._read_loop, daemon=True).start()

        self.request(
            "initialize",
            {
                "processId": os.getpid(),
                "rootUri": self.root.as_uri(),
                "workspaceFolders": [{"uri": self.root.as_uri(), "name": self.root.name}],
                "capabilities": {
                    "window": {"workDoneProgress": True},
                    "textDocument": {
                        "definition": {"linkSupport": True},
                        "typeDefinition": {"linkSupport": True},
                    },
                    "experimental": {"serverStatusNotification": True},
                },
            },
        )
        self.send("initialized", {})

    def _drain_stderr(self) -> None:
        assert self.proc.stderr is not None
        for raw in iter(self.proc.stderr.readline, b""):
            text = raw.decode("utf-8", errors="replace").rstrip("\r\n")
            if text:
                self._stderr_tail.append(text)

    def _stderr_context(self) -> str:
        if not self._stderr_tail:
            return ""
        return "; stderr: " + " | ".join(list(self._stderr_tail)[-5:])

    def _read_loop(self) -> None:
        assert self.proc.stdout is not None
        try:
            while True:
                headers: dict[str, str] = {}
                while True:
                    line = self.proc.stdout.readline()
                    if not line:
                        rc = self.proc.poll()
                        raise RustAnalyzerError(
                            f"rust-analyzer closed stdout (exit={rc}){self._stderr_context()}"
                        )
                    if line in (b"\r\n", b"\n"):
                        break
                    if b":" in line:
                        key, value = line.decode("ascii", errors="replace").split(":", 1)
                        headers[key.strip().lower()] = value.strip()
                length = int(headers.get("content-length", "0"))
                if length <= 0:
                    continue
                payload = self._read_exact(self.proc.stdout, length)
                self._handle_message(json.loads(payload.decode("utf-8")))
        except Exception as exc:
            self.responses.put(exc)
            with self._state_cond:
                self._state_cond.notify_all()

    @staticmethod
    def _read_exact(stream: Any, n: int) -> bytes:
        chunks = bytearray()
        while len(chunks) < n:
            part = stream.read(n - len(chunks))
            if not part:
                raise EOFError("unexpected EOF reading LSP payload from rust-analyzer")
            chunks.extend(part)
        return bytes(chunks)

    def _handle_message(self, msg: dict[str, Any]) -> None:
        if "id" in msg and "method" in msg:
            method = msg["method"]
            params = msg.get("params") or {}
            if method == "workspace/configuration":
                result: Any = [{} for _ in params.get("items", [])]
            elif method == "workspace/workspaceFolders":
                result = [{"uri": self.root.as_uri(), "name": self.root.name}]
            else:
                if method == "window/workDoneProgress/create" and "token" in params:
                    with self._state_cond:
                        self._seen_progress = True
                        self._state_cond.notify_all()
                result = None
            self._write({"jsonrpc": "2.0", "id": msg["id"], "result": result})
            return

        if "id" in msg:
            self.responses.put(msg)
            return

        method = msg.get("method", "")
        params = msg.get("params") or {}
        if method == "$/progress":
            token = params.get("token")
            kind = (params.get("value") or {}).get("kind")
            with self._state_cond:
                self._seen_progress = True
                if kind == "begin":
                    self._active_progress.add(token)
                elif kind == "end":
                    self._active_progress.discard(token)
                self._state_cond.notify_all()
        elif method == "experimental/serverStatus":
            with self._state_cond:
                self._seen_server_status = True
                self._server_quiescent = bool(params.get("quiescent"))
                self._state_cond.notify_all()

    def _write(self, msg: dict[str, Any]) -> None:
        assert self.proc.stdin is not None
        data = json.dumps(msg).encode("utf-8")
        frame = f"Content-Length: {len(data)}\r\n\r\n".encode("ascii") + data
        with self._write_lock:
            self.proc.stdin.write(frame)
            self.proc.stdin.flush()

    def send(self, method: str, params: Any) -> None:
        self._write({"jsonrpc": "2.0", "method": method, "params": params})

    def request(self, method: str, params: Any) -> Any:
        self.serial += 1
        serial = self.serial
        self._write({"jsonrpc": "2.0", "id": serial, "method": method, "params": params})
        deadline = time.monotonic() + self.timeout
        while True:
            remaining = max(0.05, deadline - time.monotonic())
            try:
                response = self.responses.get(timeout=remaining)
            except queue.Empty as exc:
                raise RustAnalyzerError(
                    f"rust-analyzer timed out on {method}{self._stderr_context()}"
                ) from exc
            if isinstance(response, Exception):
                raise RustAnalyzerError(str(response)) from response
            if response.get("id") == serial:
                if "error" in response:
                    raise RustAnalyzerError(f"rust-analyzer {method} error: {response['error']}")
                return response.get("result")

    def open_file(self, path: Path) -> str:
        resolved = path.resolve()
        uri = resolved.as_uri()
        if uri not in self.opened:
            text = resolved.read_text(encoding="utf-8")
            self.send(
                "textDocument/didOpen",
                {"textDocument": {"uri": uri, "languageId": "rust", "version": 1, "text": text}},
            )
            self.opened.add(uri)
        return uri

    def wait_until_ready(self) -> None:
        deadline = time.monotonic() + self.timeout
        grace_until = time.monotonic() + 0.5
        with self._state_cond:
            while True:
                rc = self.proc.poll()
                if rc is not None:
                    raise RustAnalyzerError(
                        f"rust-analyzer exited during initialization (code={rc}){self._stderr_context()}"
                    )
                now = time.monotonic()
                if now >= deadline:
                    raise RustAnalyzerError(
                        f"rust-analyzer did not finish indexing within {self.timeout:.1f}s{self._stderr_context()}"
                    )
                if self._seen_server_status:
                    if self._server_quiescent and not self._active_progress:
                        return
                elif not self._active_progress and now >= grace_until:
                    return
                self._state_cond.wait(timeout=min(0.25, max(0.05, deadline - now)))

    def query(self, path: Path, method: str, line: int, character: int) -> list[dict[str, Any]]:
        uri = self.open_file(path)
        result = self.request(
            method,
            {"textDocument": {"uri": uri}, "position": {"line": line, "character": character}},
        )
        return normalize_lsp_locations(result)

    def close(self) -> None:
        try:
            if self.proc.poll() is None:
                for op in (("shutdown", None), ("exit", None)):
                    try:
                        (self.request if op[0] == "shutdown" else self.send)(op[0], op[1])
                    except Exception:
                        pass
                try:
                    self.proc.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    pass
        finally:
            if self.proc.poll() is None:
                self.proc.kill()
                self.proc.wait(timeout=5)


def normalize_lsp_locations(result: Any) -> list[dict[str, Any]]:
    if isinstance(result, dict):
        return [result]
    if isinstance(result, list):
        return [loc for loc in result if isinstance(loc, dict)]
    return []


def utf16_offset_to_byte(line_text: str, utf16_col: int) -> int:
    """Convert a 0-based UTF-16 LSP column offset into a UTF-8 byte offset."""
    if utf16_col <= 0:
        return 0
    units = 0
    byte_pos = 0
    for ch in line_text:
        ch_units = 2 if ord(ch) > 0xFFFF else 1
        if units + ch_units > utf16_col:
            break
        units += ch_units
        byte_pos += len(ch.encode("utf-8"))
        if units == utf16_col:
            break
    return byte_pos


def uri_to_path(uri: str) -> Path:
    parsed = urlparse(uri)
    if parsed.scheme != "file":
        raise ValueError(f"unsupported LSP URI scheme: {uri!r}")
    return Path(unquote(parsed.path)).resolve()


def location_target(loc: dict[str, Any]) -> tuple[str, int, int]:
    uri = loc.get("targetUri") or loc.get("uri")
    if not uri:
        raise ValueError(f"LSP location missing uri/targetUri: {loc!r}")
    rng = loc.get("targetSelectionRange") or loc.get("range") or loc.get("targetRange")
    if not isinstance(rng, dict) or "start" not in rng:
        raise ValueError(f"LSP location missing range.start: {loc!r}")
    start = rng["start"]
    return str(uri), int(start["line"]), int(start["character"])


def is_external_location(target_path: Path, root: Path) -> bool:
    if not target_path.is_relative_to(root):
        return True
    posix = target_path.as_posix()
    return any(marker in posix for marker in RUST_EXTERNAL_PATH_MARKERS)


def external_package_matches(expected_pkg: str, target_path: Path) -> bool:
    if not expected_pkg:
        return True
    root_pkg = expected_pkg.split("::", 1)[0].replace("-", "_").lower()
    posix = target_path.as_posix().lower()
    parts_norm = [part.replace("-", "_").lower() for part in target_path.parts]
    if root_pkg == "std":
        return any(marker in posix for marker in RUST_STD_PATH_MARKERS) or any(
            part in RUST_STD_ROOTS for part in parts_norm
        )
    if root_pkg in ("core", "alloc", "proc_macro"):
        return f"/library/{root_pkg}/" in posix or root_pkg in parts_norm
    for part in parts_norm:
        if part == root_pkg or (
            part.startswith(root_pkg + "_")
            and len(part) > len(root_pkg) + 1
            and part[len(root_pkg) + 1].isdigit()
        ):
            return True
    return target_path.stem.replace("-", "_").lower() == root_pkg


def build_decl_index(declarations: list[dict[str, Any]] | None) -> dict[str, list[dict[str, Any]]] | None:
    if declarations is None:
        return None
    by_file: dict[str, list[dict[str, Any]]] = collections.defaultdict(list)
    for d in declarations:
        rel = d.get("File", "")
        if rel:
            by_file[Path(rel).as_posix()].append(d)
    return dict(by_file)


def _extract_source_symbol(lines: list[str], line_idx: int, utf16_col: int) -> dict[str, str]:
    """Extract {name, owner, kind} at a 0-based position from external or fallback source."""
    if line_idx < 0 or line_idx >= len(lines):
        return {"name": "", "owner": "", "kind": ""}
    line = lines[line_idx]
    byte_col = utf16_offset_to_byte(line, utf16_col)
    char_col = len(line.encode("utf-8")[:byte_col].decode("utf-8"))

    token = ""
    for m in IDENT_RE.finditer(line):
        if m.start() <= char_col < m.end():
            token = m.group()
            break

    header = " ".join(lines[max(0, line_idx - 12):line_idx + 1])
    decl_match = ITEM_DECL_RE.search(line)
    if decl_match:
        idx = decl_match.lastindex or 1
        name = decl_match.group(idx)
        kind = _keyword_kind(line[decl_match.start():])
        if kind == "fn":
            owner = _scan_upward_owner(lines, line_idx, decl_match.start())
            if owner:
                return {"name": name, "owner": owner, "kind": "method"}
        return {"name": name, "owner": "", "kind": kind}

    if not token:
        return {"name": "", "owner": "", "kind": ""}
    owner = _scan_upward_owner(lines, line_idx, char_col, block_kinds=("enum", "struct"))
    if owner == "enum":
        return {"name": token, "owner": _header_name(header, r"\benum\s+([A-Za-z_]\w*)"), "kind": "variant"}
    return {"name": token, "owner": "", "kind": "local"}


def _keyword_kind(fragment: str) -> str:
    for kw in ITEM_KINDS:
        if re.match(rf"\b{kw}\b", fragment):
            return kw
    return ""


def _header_name(text: str, pattern: str) -> str:
    m = re.findall(pattern, text)
    return m[-1] if m else ""


def _strip_line_comments_and_strings(line: str) -> str:
    line = re.sub(r'"(?:\\.|[^"\\])*"', '""', line)
    if "//" in line:
        line = line.split("//", 1)[0]
    return line


def _iter_enclosing_headers(lines: list[str], line_idx: int, max_col: int):
    closed = 0
    for row in range(line_idx, -1, -1):
        raw = lines[row][:max_col] if row == line_idx else lines[row]
        text = _strip_line_comments_and_strings(raw)
        for ch in reversed(text):
            if ch == "}":
                closed += 1
            elif ch == "{":
                if closed > 0:
                    closed -= 1
                else:
                    yield " ".join(
                        _strip_line_comments_and_strings(line)
                        for line in lines[max(0, row - 6) : row + 1]
                    )


def _scan_upward_owner(
    lines: list[str],
    line_idx: int,
    max_col: int,
    block_kinds: tuple[str, ...] = ("impl", "trait"),
) -> str:
    for hdr in _iter_enclosing_headers(lines, line_idx, max_col):
        if "enum" in block_kinds and re.search(r"\benum\s+[A-Za-z_]\w*", hdr):
            return "enum"
        if "impl" in block_kinds:
            m = list(IMPL_FOR_RE.finditer(hdr))
            if m:
                owner = m[-1].group(1)
                return owner if owner.startswith("[") else owner.rsplit("::", 1)[-1]
        if "trait" in block_kinds:
            m = list(TRAIT_HDR_RE.finditer(hdr))
            if m:
                return m[-1].group(1)
        return ""
    return ""


def _is_in_macro_rules(lines: list[str], line_idx: int, max_col: int) -> bool:
    return any(
        MACRO_RULES_HDR_RE.search(hdr)
        for hdr in _iter_enclosing_headers(lines, line_idx, max_col)
    )


def _is_builtin_or_structural_type(expected: dict[str, Any]) -> bool:
    if expected.get("Owner"):
        return False
    name = expected.get("Name", "")
    if name in RUST_PRIMITIVE_TYPES:
        return True
    return (name.startswith("[") and name.endswith("]")) or (
        name.startswith("(") and name.endswith(")")
    )


def _is_call_callee_site(lines: list[str], line_idx: int, utf16_col: int) -> bool:
    if not (0 <= line_idx < len(lines)):
        return False
    line = lines[line_idx]
    byte_off = utf16_offset_to_byte(line, utf16_col)
    tail = line.encode("utf-8")[byte_off:].decode("utf-8", errors="ignore")
    m = IDENT_RE.match(tail)
    if not m:
        return False
    after = tail[m.end() :].lstrip()
    return after.startswith("(") or after.startswith("::<")


def _is_std_target(expected_pkg: str, target_path: Path) -> bool:
    if expected_pkg:
        pkg_root = expected_pkg.split("::", 1)[0].replace("-", "_").lower()
        return pkg_root in RUST_STD_ROOTS and external_package_matches(expected_pkg, target_path)
    posix = target_path.as_posix().lower()
    return any(marker in posix for marker in RUST_STD_PATH_MARKERS)


def _balanced_delim_end(text: str, open_idx: int) -> int:
    pairs = {"{": "}", "(": ")", "[": "]"}
    open_ch = text[open_idx]
    close_ch = pairs.get(open_ch)
    if not close_ch:
        return -1
    depth = 0
    for idx in range(open_idx, len(text)):
        ch = text[idx]
        if ch == open_ch:
            depth += 1
        elif ch == close_ch:
            depth -= 1
            if depth == 0:
                return idx
    return -1


def _balanced_delim_slice(text: str, open_idx: int) -> str:
    end_idx = _balanced_delim_end(text, open_idx)
    if end_idx < 0:
        return ""
    return text[open_idx + 1 : end_idx]


def _split_top_level_commas(text: str) -> list[str]:
    if not text.strip():
        return []
    parts: list[str] = []
    depth = 0
    start = 0
    for idx, ch in enumerate(text):
        if ch in "([{":
            depth += 1
        elif ch in ")]}":
            depth = max(0, depth - 1)
        elif ch == "," and depth == 0:
            parts.append(text[start:idx].strip())
            start = idx + 1
    parts.append(text[start:].strip())
    if len(parts) > 1 and parts[-1] == "":
        parts.pop()
    return parts


def _parse_macro_arms(def_body: str) -> list[tuple[str, str]]:
    arms: list[tuple[str, str]] = []
    pos = 0
    n = len(def_body)
    while pos < n:
        while pos < n and def_body[pos] in " \t\r\n;":
            pos += 1
        if pos >= n or def_body[pos] not in "([{":
            break
        pat_end = _balanced_delim_end(def_body, pos)
        if pat_end < 0:
            break
        pat_inner = def_body[pos + 1 : pat_end]
        pos = pat_end + 1
        while pos < n and def_body[pos] in " \t\r\n":
            pos += 1
        if def_body[pos : pos + 2] != "=>":
            break
        pos += 2
        while pos < n and def_body[pos] in " \t\r\n":
            pos += 1
        if pos >= n or def_body[pos] not in "([{":
            break
        tpl_end = _balanced_delim_end(def_body, pos)
        if tpl_end < 0:
            break
        tpl_inner = def_body[pos + 1 : tpl_end]
        arms.append((pat_inner, tpl_inner))
        pos = tpl_end + 1
    return arms


def _match_macro_slot(pat_slot: str, arg_slot: str, bindings: dict[str, str]) -> bool:
    if "$(" in pat_slot:
        return False
    tokens = [
        (m.group(1), m.group(2)) if m.group(1) else ("", m.group(3))
        for m in re.finditer(r"\$([A-Za-z_][A-Za-z0-9_]*):([A-Za-z_]+)|(\S+)", pat_slot)
    ]
    if not tokens:
        return not arg_slot.strip()
    if len(tokens) == 1:
        var_name, tok = tokens[0]
        val = arg_slot.strip()
        if not val:
            return False
        if not var_name:
            return val == tok
        if tok == "ident" and not IDENT_RE.fullmatch(val):
            return False
        bindings[var_name] = val
        return True
    arg_toks = re.findall(r"\S+", arg_slot)
    if len(arg_toks) != len(tokens):
        return False
    for (var_name, tok), arg_tok in zip(tokens, arg_toks):
        if not var_name:
            if arg_tok != tok:
                return False
            continue
        if tok == "ident" and not IDENT_RE.fullmatch(arg_tok):
            return False
        bindings[var_name] = arg_tok
    return True


def _match_macro_arm(pat_inner: str, inv_body: str) -> dict[str, str] | None:
    pat_slots = _split_top_level_commas(pat_inner)
    arg_slots = _split_top_level_commas(inv_body)
    if len(pat_slots) != len(arg_slots):
        return None
    bindings: dict[str, str] = {}
    for pat_slot, arg_slot in zip(pat_slots, arg_slots):
        if not _match_macro_slot(pat_slot, arg_slot, bindings):
            return None
    return bindings


def _matches_std_macro_alias(lines: list[str], expected_name: str, struct_name: str) -> bool:
    stripped = "\n".join(_strip_line_comments_and_strings(line) for line in lines)
    tpl_re = re.compile(
        rf"\btype\s+\$([A-Za-z_][A-Za-z0-9_]*)\b[^;\n]*=\s*{re.escape(struct_name)}\b"
    )
    def_re = re.compile(r"\bmacro_rules!\s+([A-Za-z_][A-Za-z0-9_]*)\s*([\{\(\[])")
    def_spans: list[tuple[int, int]] = []
    macro_defs: dict[str, list[tuple[int, list[tuple[str, str]]]]] = {}
    has_candidate = False
    for m in def_re.finditer(stripped):
        end_idx = _balanced_delim_end(stripped, m.start(2))
        if end_idx < 0:
            continue
        def_end = end_idx + 1
        def_spans.append((m.start(), def_end))
        arms = _parse_macro_arms(stripped[m.start(2) + 1 : end_idx])
        macro_defs.setdefault(m.group(1), []).append((def_end, arms))
        if any(tpl_re.search(tpl) for _, tpl in arms):
            has_candidate = True
    if not has_candidate:
        return False

    for macro_name, defs in macro_defs.items():
        if not any(tpl_re.search(tpl) for _, arms in defs for _, tpl in arms):
            continue
        inv_re = re.compile(rf"\b{re.escape(macro_name)}!\s*([\{{\(\[])")
        for m in inv_re.finditer(stripped):
            if any(start <= m.start() < end for start, end in def_spans):
                continue
            active_arms: list[tuple[str, str]] | None = None
            for def_end, arms in defs:
                if def_end <= m.start():
                    active_arms = arms
                else:
                    break
            if not active_arms:
                continue
            body = _balanced_delim_slice(stripped, m.start(1))
            for pat_inner, tpl_inner in active_arms:
                bindings = _match_macro_arm(pat_inner, body)
                if bindings is None:
                    continue
                for tpl_m in tpl_re.finditer(tpl_inner):
                    if bindings.get(tpl_m.group(1)) == expected_name:
                        return True
                break
    return False


def _default_read_file(path: Path) -> str:
    return path.read_text(encoding="utf-8")


def _declared_matches(
    query: dict[str, Any],
    expected: dict[str, Any],
    target_path: Path,
    root: Path,
    decl_index: dict[str, list[dict[str, Any]]] | None,
    lines: list[str],
    line_idx: int,
    char_col: int,
) -> tuple[bool, str]:
    rel_file = expected.get("File", "")
    if not rel_file:
        return False, "missing expected File"
    expected_path = (root / rel_file).resolve()
    if is_external_location(target_path, root) or target_path != expected_path:
        return False, "declared file mismatch"
    expected_name = expected.get("Name", "")
    expected_owner = expected.get("Owner", "")
    if not expected_name:
        return False, "missing expected Name"

    if decl_index is not None:
        file_decls = decl_index.get(Path(rel_file).as_posix(), [])
        candidates = _matching_decls(file_decls, expected_owner, expected_name, query.get("Kind", ""))
        if not candidates:
            return False, "no exported declaration matches expectation"
        matched = _match_decl_line(candidates, line_idx, query.get("Kind", ""))
        if not matched:
            return False, "LSP target line did not match any candidate declaration"
        if len(candidates) > 1 and expected_owner == "":
            # Multiple same-named declarations in one file cannot be disambiguated by
            # conformance.Reference alone; report separately instead of assuming agreement.
            return False, "ambiguous module declaration in file"
        return True, ""

    symbol = _extract_source_symbol(lines, line_idx, char_col)
    if expected_owner:
        ok = symbol["name"] == expected_name and symbol["owner"] == expected_owner
    else:
        ok = (
            (symbol["name"] == expected_name and symbol["owner"] == "")
            or (symbol["kind"] == "variant" and symbol["owner"] == expected_name)
            or (query.get("Kind") == "receiver" and symbol["owner"] == expected_name)
        )
    return ok, ("" if ok else "declared symbol mismatch")


def _matching_decls(
    file_decls: list[dict[str, Any]],
    expected_owner: str,
    expected_name: str,
    query_kind: str,
) -> list[dict[str, Any]]:
    if expected_owner:
        return [d for d in file_decls if d.get("Name") == expected_name and d.get("Owner") == expected_owner]
    out: list[dict[str, Any]] = []
    for d in file_decls:
        if d.get("Name") == expected_name and d.get("Owner") == "":
            out.append(d)
        elif d.get("Kind") == "enum" and d.get("Name") == expected_name:
            out.append(d)
        elif query_kind == "receiver" and d.get("Kind") in RECEIVER_TYPE_DECL_KINDS and d.get("Name") == expected_name:
            out.append(d)
    return out


def _match_decl_line(candidates: list[dict[str, Any]], line_idx: int, query_kind: str) -> bool:
    for d in candidates:
        start = int(d.get("Line", -1))
        end = int(d.get("EndLine", start))
        if start == line_idx:
            return True
        if d.get("Kind") == "enum" and start <= line_idx <= end:
            return True
        if query_kind == "receiver" and d.get("Kind") in RECEIVER_TYPE_DECL_KINDS and start <= line_idx <= end:
            return True
    return False


def _external_matches(
    expected: dict[str, Any],
    target_path: Path,
    root: Path,
    lines: list[str],
    line_idx: int,
    char_col: int,
) -> tuple[bool, dict[str, str]]:
    symbol = _extract_source_symbol(lines, line_idx, char_col)
    if not is_external_location(target_path, root):
        return False, symbol
    expected_pkg = expected.get("Package", "")
    expected_owner = expected.get("Owner", "")
    expected_name = expected.get("Name", "")
    if not expected_name or not external_package_matches(expected_pkg, target_path):
        return False, symbol
    name_ok = symbol["name"] == expected_name or (
        expected_owner == "" and symbol["kind"] == "variant" and symbol["owner"] == expected_name
    )
    if (
        not name_ok
        and expected_owner == ""
        and symbol["kind"] == "struct"
        and _is_std_target(expected_pkg, target_path)
    ):
        stripped = "\n".join(_strip_line_comments_and_strings(line) for line in lines)
        direct_alias = re.search(
            rf"\btype\s+{re.escape(expected_name)}\b[^;\n]*=\s*{re.escape(symbol['name'])}\b",
            stripped,
        )
        if direct_alias:
            name_ok = True
    if not name_ok:
        return False, symbol
    if not expected_owner:
        return True, symbol
    if symbol["owner"] == expected_owner:
        return True, symbol
    pkg_root = expected_pkg.split("::", 1)[0].replace("-", "_").lower()
    if pkg_root in RUST_STD_ROOTS and symbol["owner"] in STD_DEREF_OWNERS.get(expected_owner, ()):
        return True, symbol
    return False, symbol


def _local_matches(
    expected: dict[str, Any],
    target_path: Path,
    root: Path,
    decl_index: dict[str, list[dict[str, Any]]] | None,
    lines: list[str],
    line_idx: int,
    char_col: int,
) -> tuple[bool, dict[str, str]]:
    symbol = _extract_source_symbol(lines, line_idx, char_col)
    if is_external_location(target_path, root) or not symbol["name"]:
        return False, symbol
    if symbol["kind"] != "local":
        return False, symbol
    if decl_index is not None:
        rel = target_path.relative_to(root).as_posix()
        for d in decl_index.get(rel, []):
            if int(d.get("Line", -1)) == line_idx and d.get("Name") == symbol["name"]:
                return False, symbol
    expected_name = expected.get("Name", "")
    if expected_name and IDENT_RE.fullmatch(expected_name):
        return symbol["name"] == expected_name, symbol
    return True, symbol


def compare_query(
    query: dict[str, Any],
    locations: list[dict[str, Any]] | dict[str, Any] | None,
    root: Path,
    read_file: Callable[[Path], str] | None = None,
    decl_index: dict[str, list[dict[str, Any]]] | None = None,
) -> dict[str, Any]:
    """Evaluate one exported query against LSP locations returned by rust-analyzer."""
    root_resolved = root.resolve()
    reader = read_file or _default_read_file
    expected = query.get("Expected") or {}
    resolution = expected.get("Resolution", "")
    if resolution == "undetermined":
        return {
            "status": "undetermined",
            "resolution": "undetermined",
            "agreed": False,
            "reason": expected.get("Reason", ""),
            "actual": [],
        }
    if resolution not in ("declared", "external", "local"):
        return {
            "status": "disagreed",
            "resolution": resolution,
            "agreed": False,
            "reason": f"unknown resolution {resolution!r}",
            "actual": [],
        }

    loc_list = normalize_lsp_locations(locations)
    if not loc_list:
        if _is_builtin_or_structural_type(expected):
            return {
                "status": "lsp_unsupported",
                "resolution": resolution,
                "agreed": False,
                "reason": "builtin or structural type has no LSP definition",
                "actual": [],
            }
        if (
            query.get("Kind") == "receiver"
            and query.get("Method") == "textDocument/typeDefinition"
            and query.get("File")
        ):
            try:
                q_lines = reader(root_resolved / query["File"]).splitlines()
                if _is_call_callee_site(q_lines, int(query["Line"]), int(query["Character"])):
                    return {
                        "status": "lsp_unsupported",
                        "resolution": resolution,
                        "agreed": False,
                        "reason": "call-expression receiver has no LSP typeDefinition",
                        "actual": [],
                    }
            except (OSError, ValueError, KeyError, UnicodeDecodeError):
                pass
        return {
            "status": "disagreed",
            "resolution": resolution,
            "agreed": False,
            "reason": "no LSP definition returned",
            "actual": [],
        }

    actual: list[dict[str, Any]] = []
    agreed = False
    macro_generated_std = False
    mismatch_reason = ""
    for loc in loc_list:
        try:
            uri, line_idx, char_col = location_target(loc)
            target_path = uri_to_path(uri)
            lines = reader(target_path).splitlines()
            if resolution == "declared":
                ok, reason = _declared_matches(
                    query, expected, target_path, root_resolved, decl_index, lines, line_idx, char_col
                )
                symbol = _extract_source_symbol(lines, line_idx, char_col)
                if reason:
                    mismatch_reason = reason
            elif resolution == "external":
                ok, symbol = _external_matches(expected, target_path, root_resolved, lines, line_idx, char_col)
                if (
                    not ok
                    and is_external_location(target_path, root_resolved)
                    and _is_std_target(expected.get("Package", ""), target_path)
                ):
                    expected_name = expected.get("Name", "")
                    is_macro_fn = (
                        symbol.get("name") == expected_name
                        and _is_in_macro_rules(
                            lines,
                            line_idx,
                            utf16_offset_to_byte(lines[line_idx], char_col)
                            if 0 <= line_idx < len(lines)
                            else char_col,
                        )
                    )
                    is_macro_alias = (
                        not expected.get("Owner")
                        and symbol.get("kind") == "struct"
                        and _matches_std_macro_alias(lines, expected_name, symbol.get("name", ""))
                    )
                    if is_macro_fn or is_macro_alias:
                        macro_generated_std = True
            else:
                ok, symbol = _local_matches(
                    expected, target_path, root_resolved, decl_index, lines, line_idx, char_col
                )
            actual.append(
                {"file": str(target_path), "line": line_idx, "character": char_col, "symbol": symbol}
            )
            agreed |= ok
        except (OSError, ValueError, KeyError, UnicodeDecodeError) as exc:
            actual.append({"error": str(exc)})

    if agreed:
        status = "agreed"
    elif macro_generated_std:
        status = "lsp_unsupported"
        mismatch_reason = "stdlib macro-generated definition"
    elif mismatch_reason == "ambiguous module declaration in file":
        status = "ambiguous"
    else:
        status = "disagreed"
    return {
        "status": status,
        "resolution": resolution,
        "agreed": agreed,
        "reason": "" if agreed else (mismatch_reason or f"{resolution} endpoint mismatch"),
        "actual": actual,
    }


def evaluate_queries(
    queries: list[dict[str, Any]],
    root: Path,
    query_fn: Callable[[dict[str, Any]], list[dict[str, Any]] | dict[str, Any] | None],
    read_file: Callable[[Path], str] | None = None,
    declarations: list[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    """Compare a sequence of exported queries using query_fn and summarize results."""
    root_resolved = root.resolve()
    decl_index = build_decl_index(declarations)
    counts: collections.Counter[str] = collections.Counter()
    reasons: collections.Counter[str] = collections.Counter()
    disagreements: list[dict[str, Any]] = []
    lsp_unsupported: list[dict[str, Any]] = []

    for query in queries:
        counts["total"] += 1
        expected = query.get("Expected") or {}
        if expected.get("Resolution") == "undetermined":
            outcome = compare_query(query, [], root_resolved, read_file=read_file, decl_index=decl_index)
            counts["undetermined"] += 1
            reasons[outcome["reason"]] += 1
            continue

        counts["checked"] += 1
        resolution = expected.get("Resolution", "")
        if resolution in ("declared", "external", "local"):
            counts[resolution] += 1
        locations = query_fn(query)
        outcome = compare_query(query, locations, root_resolved, read_file=read_file, decl_index=decl_index)
        if outcome["agreed"]:
            counts["agreed"] += 1
            if resolution in ("declared", "external", "local"):
                counts[f"{resolution}_agreed"] += 1
            kind = query.get("Kind", "")
            if kind:
                counts[f"{kind}_agreed"] += 1
        elif outcome["status"] == "lsp_unsupported":
            counts["lsp_unsupported"] += 1
            lsp_unsupported.append(
                {
                    "query": query,
                    "resolution": outcome["resolution"],
                    "reason": outcome["reason"],
                    "actual": outcome["actual"],
                }
            )
        else:
            counts["disagreed"] += 1
            if outcome["status"] == "ambiguous":
                counts["ambiguous"] += 1
            disagreements.append(
                {
                    "query": query,
                    "resolution": outcome["resolution"],
                    "reason": outcome["reason"],
                    "actual": outcome["actual"],
                }
            )

    return {
        "root": str(root_resolved),
        "counts": dict(counts),
        "undetermined_reasons": dict(reasons),
        "lsp_unsupported": lsp_unsupported,
        "disagreements": disagreements,
    }


def _select_negative_samples(queries: list[dict[str, Any]]) -> dict[str, dict[str, Any]]:
    selected: dict[str, dict[str, Any]] = {}
    for q in queries:
        kind = q.get("Kind", "")
        res = (q.get("Expected") or {}).get("Resolution", "")
        if kind == "call" and res == "declared" and "declared_target" not in selected:
            selected["declared_target"] = q
        elif kind == "call" and res == "external" and "external_target" not in selected:
            selected["external_target"] = q
        elif kind == "receiver" and res == "declared" and "declared_receiver" not in selected:
            selected["declared_receiver"] = q
        elif kind == "holds" and res in ("declared", "external") and "field_holds" not in selected:
            selected["field_holds"] = q
    required = ("declared_target", "external_target", "declared_receiver", "field_holds")
    missing = [name for name in required if name not in selected]
    if missing:
        raise ValueError(f"negative control requires queries for {missing}")
    return selected


def _corrupt_query(category: str, query: dict[str, Any]) -> dict[str, Any]:
    corrupted = copy.deepcopy(query)
    expected = corrupted["Expected"]
    if category == "declared_target":
        expected["Name"] = "__corrupted_declared_target__"
    elif category == "external_target":
        expected["Name"] = "__corrupted_external_target__"
        expected["Package"] = "__corrupted_external_pkg__"
    elif category == "declared_receiver":
        expected["Name"] = "__corrupted_declared_receiver__"
    elif category == "field_holds":
        expected["Name"] = "__corrupted_field_holds__"
        if expected.get("Resolution") == "declared":
            expected["File"] = "__corrupted_holds_file__.rs"
    return corrupted


def run_negative_controls(
    queries: list[dict[str, Any]],
    root: Path,
    query_fn: Callable[[dict[str, Any]], list[dict[str, Any]] | dict[str, Any] | None],
    read_file: Callable[[Path], str] | None = None,
    declarations: list[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    """Verify positive agreement on 4 sample queries, then corrupt them and verify rejection."""
    selected = _select_negative_samples(queries)
    baseline = evaluate_queries(
        list(selected.values()), root, query_fn, read_file=read_file, declarations=declarations
    )
    if baseline["counts"].get("agreed", 0) != 4 or baseline["counts"].get("disagreed", 0) != 0:
        raise RuntimeError(f"negative control baseline did not agree on all 4 samples: {baseline}")

    categories = ("declared_target", "external_target", "declared_receiver", "field_holds")
    corrupted = [_corrupt_query(cat, selected[cat]) for cat in categories]
    report = evaluate_queries(
        corrupted, root, query_fn, read_file=read_file, declarations=declarations
    )
    if report["counts"].get("disagreed", 0) != 4 or report["counts"].get("agreed", 0) != 0:
        raise RuntimeError(
            f"negative controls failed to reject all 4 corruptions: counts={report['counts']}"
        )
    return {
        "mode": "negative",
        "rejected": 4,
        "categories": list(categories),
        "baseline": baseline,
        "report": report,
    }


def _load_payload(export_path: Path) -> tuple[list[dict[str, Any]], list[dict[str, Any]] | None]:
    payload = json.loads(export_path.read_text(encoding="utf-8"))
    queries = payload.get("Queries")
    if not isinstance(queries, list) or not queries:
        raise ValueError(f"{export_path} contains no exported Queries")
    decls = payload.get("Declarations")
    return list(queries), (list(decls) if isinstance(decls, list) else None)


def export_rust_data(
    root: Path, export_path: Path, go_tags: str = DEFAULT_GO_TAGS
) -> tuple[list[dict[str, Any]], list[dict[str, Any]] | None]:
    """Run TestExportRustOracle and return exported (Queries, Declarations)."""
    env = dict(
        os.environ,
        ARCLINT_RUST_ORACLE_ROOT=str(root),
        ARCLINT_RUST_ORACLE_OUTPUT=str(export_path),
    )
    subprocess.run(
        [
            "go",
            "test",
            "-tags",
            go_tags,
            "-count=1",
            "-run",
            "^TestExportRustOracle$",
            "./internal/infrastructure/language/rust",
        ],
        env=env,
        check=True,
    )
    return _load_payload(export_path)


def _write_output(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def _load_or_export_data(
    args: argparse.Namespace, root: Path
) -> tuple[list[dict[str, Any]], list[dict[str, Any]] | None]:
    if args.queries is not None:
        return _load_payload(args.queries)
    if args.output is not None:
        export_path = args.output.with_suffix(".queries.json").resolve()
        export_path.parent.mkdir(parents=True, exist_ok=True)
        return export_rust_data(root, export_path, go_tags=args.go_tags)
    with tempfile.TemporaryDirectory() as tmpdir:
        export_path = Path(tmpdir) / "rust-oracle.queries.json"
        return export_rust_data(root, export_path, go_tags=args.go_tags)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", type=Path, help="Rust repository root")
    parser.add_argument("--output", type=Path, help="Output JSON report path (writes <output>.queries.json)")
    parser.add_argument("--queries", type=Path, help="Pre-exported .queries.json path")
    parser.add_argument("--rust-analyzer", default="rust-analyzer", help="rust-analyzer binary path")
    parser.add_argument("--timeout", type=float, default=60.0, help="LSP request/indexing timeout in seconds")
    parser.add_argument("--go-tags", default=DEFAULT_GO_TAGS, help="Go build tags for TestExportRustOracle")
    parser.add_argument("--negative", action="store_true", help="Verify negative controls against rust-analyzer")
    args = parser.parse_args(argv)

    root = args.root.resolve()
    queries, declarations = _load_or_export_data(args, root)
    lsp = RustAnalyzerLSP(root, binary=args.rust_analyzer, timeout=args.timeout)
    try:
        for q in queries:
            if (q.get("Expected") or {}).get("Resolution") != "undetermined":
                lsp.open_file(root / q["File"])
        lsp.wait_until_ready()

        def query_lsp(q: dict[str, Any]) -> list[dict[str, Any]]:
            return lsp.query(root / q["File"], q["Method"], q["Line"], q["Character"])

        if args.negative:
            result = run_negative_controls(
                queries, root=root, query_fn=query_lsp, declarations=declarations
            )
            rendered = json.dumps(result, indent=2) + "\n"
            if args.output is not None:
                _write_output(args.output, rendered)
            print(json.dumps({"mode": "negative", "rejected": result["rejected"]}))
            return 0

        report = evaluate_queries(queries, root, query_lsp, declarations=declarations)
    finally:
        lsp.close()

    if report["counts"].get("checked", 0) == 0 or (
        report["counts"].get("checked", 0) - report["counts"].get("lsp_unsupported", 0) == 0
    ):
        raise ValueError("no LSP-supported resolved queries were checked (0 comparisons)")

    rendered = json.dumps(report, indent=2) + "\n"
    if args.output is not None:
        _write_output(args.output, rendered)
    else:
        sys.stdout.write(rendered)
    print(
        json.dumps({"root": str(root), **report["counts"]}),
        file=sys.stderr if args.output is None else sys.stdout,
    )
    return 1 if report["disagreements"] else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (RustAnalyzerError, subprocess.CalledProcessError, ValueError, OSError) as exc:
        print(f"rustoracle compare error: {exc}", file=sys.stderr)
        sys.exit(2)
