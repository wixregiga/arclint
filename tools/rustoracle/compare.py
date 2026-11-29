#!/usr/bin/env python3
"""Compare ArcLint Rust facts with rust-analyzer LSP definitions.

Uses only the Python standard library. Repositories are never edited.
Absent definitions, server errors, or mismatched endpoints never count as
agreement.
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
DECL_PATTERNS = (
    ("struct", re.compile(r"\bstruct\s+([A-Za-z_][A-Za-z0-9_]*)")),
    ("enum", re.compile(r"\benum\s+([A-Za-z_][A-Za-z0-9_]*)")),
    ("trait", re.compile(r"\btrait\s+([A-Za-z_][A-Za-z0-9_]*)")),
    ("type", re.compile(r"\btype\s+([A-Za-z_][A-Za-z0-9_]*)")),
    ("fn", re.compile(r"\bfn\s+([A-Za-z_][A-Za-z0-9_]*)")),
    ("const", re.compile(r"\bconst\s+(?!fn\b|unsafe\b|extern\b)([A-Za-z_][A-Za-z0-9_]*)\s*:")),
    ("static", re.compile(r"\bstatic\s+(?:mut\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*:")),
    ("mod", re.compile(r"\bmod\s+([A-Za-z_][A-Za-z0-9_]*)")),
    ("macro", re.compile(r"\bmacro_rules!\s*([A-Za-z_][A-Za-z0-9_]*)")),
)
BLOCK_HEADER_RE = re.compile(r"\b(impl|trait|enum|struct|mod|fn)\b")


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
                msg = json.loads(payload.decode("utf-8"))
                self._handle_message(msg)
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
                items = params.get("items", [])
                result: Any = [{} for _ in items]
            elif method == "workspace/workspaceFolders":
                result = [{"uri": self.root.as_uri(), "name": self.root.name}]
            elif method in (
                "window/workDoneProgress/create",
                "client/registerCapability",
                "client/unregisterCapability",
            ):
                if method == "window/workDoneProgress/create" and "token" in params:
                    with self._state_cond:
                        self._seen_progress = True
                        self._state_cond.notify_all()
                result = None
            else:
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
                elif self._seen_progress and not self._active_progress and now >= grace_until:
                    return
                elif not self._seen_progress and now >= grace_until:
                    return
                wait_for = min(0.25, max(0.05, deadline - now))
                self._state_cond.wait(timeout=wait_for)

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
                try:
                    self.request("shutdown", None)
                except Exception:
                    pass
                try:
                    self.send("exit", None)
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
    if result is None:
        return []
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


def _strip_comments_and_strings(lines: list[str]) -> list[str]:
    """Return lines with comments and string/char literals replaced by spaces."""
    out: list[str] = []
    block_depth = 0
    in_string = False
    escape = False
    for line in lines:
        chars = list(line)
        i = 0
        n = len(chars)
        while i < n:
            ch = chars[i]
            nxt = chars[i + 1] if i + 1 < n else ""
            if block_depth > 0:
                if ch == "/" and nxt == "*":
                    block_depth += 1
                    chars[i] = " "
                    chars[i + 1] = " "
                    i += 2
                    continue
                if ch == "*" and nxt == "/":
                    block_depth -= 1
                    chars[i] = " "
                    chars[i + 1] = " "
                    i += 2
                    continue
                chars[i] = " "
                i += 1
                continue
            if in_string:
                chars[i] = " "
                if escape:
                    escape = False
                elif ch == "\\":
                    escape = True
                elif ch == '"':
                    in_string = False
                i += 1
                continue
            if ch == "/" and nxt == "/":
                for j in range(i, n):
                    chars[j] = " "
                break
            if ch == "/" and nxt == "*":
                block_depth += 1
                chars[i] = " "
                chars[i + 1] = " "
                i += 2
                continue
            if ch == '"':
                in_string = True
                chars[i] = " "
                i += 1
                continue
            i += 1
        out.append("".join(chars))
    return out


def _strip_leading_angles(text: str) -> str:
    text = text.lstrip()
    if not text.startswith("<"):
        return text
    depth = 0
    for idx, ch in enumerate(text):
        if ch == "<":
            depth += 1
        elif ch == ">":
            depth -= 1
            if depth == 0:
                return text[idx + 1:].lstrip()
    return text


def _strip_where_clause(text: str) -> str:
    depth_angle = 0
    depth_paren = 0
    depth_bracket = 0
    for m in re.finditer(r"[<>()\[\]]|\bwhere\b", text):
        tok = m.group()
        if tok == "<":
            depth_angle += 1
        elif tok == ">":
            depth_angle = max(0, depth_angle - 1)
        elif tok == "(":
            depth_paren += 1
        elif tok == ")":
            depth_paren = max(0, depth_paren - 1)
        elif tok == "[":
            depth_bracket += 1
        elif tok == "]":
            depth_bracket = max(0, depth_bracket - 1)
        elif tok == "where" and depth_angle == 0 and depth_paren == 0 and depth_bracket == 0:
            return text[:m.start()].strip()
    return text.strip()


def _extract_base_type_ident(type_expr: str) -> str:
    cleaned = _strip_where_clause(type_expr)
    # Strip trailing generic arguments at top level.
    if "<" in cleaned:
        buf = []
        depth = 0
        for ch in cleaned:
            if ch == "<":
                depth += 1
            elif ch == ">":
                depth = max(0, depth - 1)
            elif depth == 0:
                buf.append(ch)
        cleaned = "".join(buf)
    cleaned = cleaned.strip()
    if "::" in cleaned:
        cleaned = cleaned.rsplit("::", 1)[-1].strip()
    m = IDENT_RE.search(cleaned)
    return m.group() if m else ""


def _parse_block_owner(header: str) -> tuple[str, str]:
    """Return (block_kind, owner_name) for an enclosing Rust block header."""
    cleaned = re.sub(r"#\[[^\]]*\]", " ", header)
    m_kw = BLOCK_HEADER_RE.search(cleaned)
    if not m_kw:
        return "", ""
    kw = m_kw.group(1)
    tail = cleaned[m_kw.end():].strip()
    if kw == "impl":
        body = _strip_where_clause(_strip_leading_angles(tail))
        # Find top-level `for` separating trait from implementing type.
        depth_angle = 0
        depth_paren = 0
        for m in re.finditer(r"[<>()]|\bfor\b", body):
            tok = m.group()
            if tok == "<":
                depth_angle += 1
            elif tok == ">":
                depth_angle = max(0, depth_angle - 1)
            elif tok == "(":
                depth_paren += 1
            elif tok == ")":
                depth_paren = max(0, depth_paren - 1)
            elif tok == "for" and depth_angle == 0 and depth_paren == 0:
                return "impl", _extract_base_type_ident(body[m.end():])
        return "impl", _extract_base_type_ident(body)
    if kw in ("trait", "enum", "struct"):
        m = IDENT_RE.search(tail)
        return kw, (m.group() if m else "")
    return kw, ""


def _find_enclosing_block(clean_lines: list[str], line_idx: int, char_col: int) -> tuple[str, str]:
    """Scan backwards from (line_idx, char_col) to locate the enclosing block owner."""
    depth = 0
    open_pos: tuple[int, int] | None = None
    for row in range(line_idx, -1, -1):
        segment = clean_lines[row][:char_col] if row == line_idx else clean_lines[row]
        for col in range(len(segment) - 1, -1, -1):
            ch = segment[col]
            if ch == "}":
                depth += 1
            elif ch == "{":
                if depth == 0:
                    open_pos = (row, col)
                    break
                depth -= 1
        if open_pos is not None:
            break
    if open_pos is None:
        return "", ""

    open_row, open_col = open_pos
    parts: list[str] = []
    start_row = max(0, open_row - 12)
    for row in range(open_row, start_row - 1, -1):
        text = clean_lines[row][:open_col] if row == open_row else clean_lines[row]
        stop_idx = -1
        for sep in (";", "}", "{"):
            idx = text.rfind(sep)
            if idx > stop_idx:
                stop_idx = idx
        if stop_idx >= 0:
            parts.append(text[stop_idx + 1:])
            break
        parts.append(text)
    header = " ".join(reversed(parts)).strip()
    return _parse_block_owner(header)


def extract_rust_symbol_at_line(
    lines: list[str] | str,
    line_idx: int,
    utf16_col: int = 0,
) -> dict[str, str]:
    """Extract declared or local Rust symbol {name, owner, kind} at a 0-based position."""
    if isinstance(lines, str):
        lines = lines.splitlines()
    if line_idx < 0 or line_idx >= len(lines):
        return {"name": "", "owner": "", "kind": ""}

    line = lines[line_idx]
    byte_col = utf16_offset_to_byte(line, utf16_col)
    char_col = len(line.encode("utf-8")[:byte_col].decode("utf-8"))
    clean_lines = _strip_comments_and_strings(lines)
    clean_line = clean_lines[line_idx]

    token = ""
    for m in IDENT_RE.finditer(line):
        if m.start() <= char_col < m.end():
            token = m.group()
            break

    decls: list[tuple[int, int, str, str]] = []
    for kind, pattern in DECL_PATTERNS:
        for m in pattern.finditer(clean_line):
            decls.append((m.start(), m.end(1), kind, m.group(1)))
    decls.sort(key=lambda item: (item[0], item[1]))

    # Prefer a declaration whose keyword/name spans char_col (handling both
    # selection ranges on the identifier and ranges starting on `pub`/`fn`).
    chosen: tuple[int, int, str, str] | None = None
    for decl_start, name_end, kind, name in decls:
        if char_col < name_end:
            # Ensure we do not cross a `{` or `;` boundary from earlier items on the line.
            between = clean_line[min(char_col, decl_start):decl_start]
            if "{" not in between and ";" not in between:
                chosen = (decl_start, name_end, kind, name)
                break

    if chosen is not None:
        decl_start, _, kind, name = chosen
        block_kind, block_owner = _find_enclosing_block(clean_lines, line_idx, decl_start)
        if kind == "fn" and block_kind in ("impl", "trait") and block_owner:
            return {"name": name, "owner": block_owner, "kind": "method"}
        return {"name": name, "owner": "", "kind": kind}

    if not token:
        return {"name": "", "owner": "", "kind": ""}

    block_kind, block_owner = _find_enclosing_block(clean_lines, line_idx, char_col)
    if block_kind == "enum" and block_owner:
        return {"name": token, "owner": block_owner, "kind": "variant"}
    if block_kind == "struct" and block_owner:
        return {"name": token, "owner": block_owner, "kind": "field"}
    return {"name": token, "owner": "", "kind": "local"}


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
        if any(marker in posix for marker in RUST_STD_PATH_MARKERS):
            return True
        return any(part in RUST_STD_ROOTS for part in parts_norm)
    if root_pkg in ("core", "alloc", "proc_macro"):
        return f"/library/{root_pkg}/" in posix or root_pkg in parts_norm
    for part in parts_norm:
        if part == root_pkg:
            return True
        # Match Cargo registry directories such as `serde_json_1.0.0` (normalized `-` -> `_`).
        if part.startswith(root_pkg + "_") and len(part) > len(root_pkg) + 1 and part[len(root_pkg) + 1].isdigit():
            return True
    return target_path.stem.replace("-", "_").lower() == root_pkg


def _default_read_file(path: Path) -> str:
    return path.read_text(encoding="utf-8")


def _declared_matches(
    query: dict[str, Any],
    expected: dict[str, Any],
    target_path: Path,
    root: Path,
    symbol: dict[str, str],
) -> bool:
    rel_file = expected.get("File", "")
    if not rel_file:
        return False
    expected_path = (root / rel_file).resolve()
    if is_external_location(target_path, root) or target_path != expected_path:
        return False
    expected_name = expected.get("Name", "")
    expected_owner = expected.get("Owner", "")
    if not expected_name:
        return False
    if expected_owner:
        return symbol["name"] == expected_name and symbol["owner"] == expected_owner
    if symbol["name"] == expected_name and symbol["owner"] == "":
        return True
    if symbol["kind"] == "variant" and symbol["owner"] == expected_name:
        return True
    if query.get("Kind") == "receiver" and symbol["owner"] == expected_name:
        return True
    return False


def _external_matches(
    expected: dict[str, Any],
    target_path: Path,
    root: Path,
    symbol: dict[str, str],
) -> bool:
    if not is_external_location(target_path, root):
        return False
    expected_pkg = expected.get("Package", "")
    expected_owner = expected.get("Owner", "")
    expected_name = expected.get("Name", "")
    if not expected_name:
        return False
    if expected_pkg and not external_package_matches(expected_pkg, target_path):
        return False
    name_ok = symbol["name"] == expected_name or (
        expected_owner == "" and symbol["kind"] == "variant" and symbol["owner"] == expected_name
    )
    if not name_ok:
        return False
    if not expected_owner:
        return True
    if symbol["owner"] == expected_owner:
        return True
    pkg_root = expected_pkg.split("::", 1)[0].replace("-", "_").lower()
    return pkg_root in RUST_STD_ROOTS and external_package_matches(expected_pkg, target_path)


def _local_matches(
    expected: dict[str, Any],
    target_path: Path,
    root: Path,
    symbol: dict[str, str],
) -> bool:
    if is_external_location(target_path, root):
        return False
    if not symbol["name"]:
        return False
    expected_name = expected.get("Name", "")
    if expected_name and IDENT_RE.fullmatch(expected_name):
        return symbol["name"] == expected_name
    return True


def compare_query(
    query: dict[str, Any],
    locations: list[dict[str, Any]] | dict[str, Any] | None,
    root: Path,
    read_file: Callable[[Path], str] | None = None,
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
        return {
            "status": "disagreed",
            "resolution": resolution,
            "agreed": False,
            "reason": "no LSP definition returned",
            "actual": [],
        }

    actual: list[dict[str, Any]] = []
    agreed = False
    for loc in loc_list:
        try:
            uri, line_idx, char_col = location_target(loc)
            target_path = uri_to_path(uri)
            text = reader(target_path)
            lines = text.splitlines()
            symbol = extract_rust_symbol_at_line(lines, line_idx, char_col)
            actual.append(
                {
                    "file": str(target_path),
                    "line": line_idx,
                    "character": char_col,
                    "symbol": symbol,
                }
            )
            if resolution == "declared":
                agreed |= _declared_matches(query, expected, target_path, root_resolved, symbol)
            elif resolution == "external":
                agreed |= _external_matches(expected, target_path, root_resolved, symbol)
            elif resolution == "local":
                agreed |= _local_matches(expected, target_path, root_resolved, symbol)
        except (OSError, ValueError, KeyError, UnicodeDecodeError) as exc:
            actual.append({"error": str(exc)})

    return {
        "status": "agreed" if agreed else "disagreed",
        "resolution": resolution,
        "agreed": agreed,
        "reason": "" if agreed else f"{resolution} endpoint mismatch",
        "actual": actual,
    }


def evaluate_queries(
    queries: list[dict[str, Any]],
    root: Path,
    query_fn: Callable[[dict[str, Any]], list[dict[str, Any]] | dict[str, Any] | None],
    read_file: Callable[[Path], str] | None = None,
) -> dict[str, Any]:
    """Compare a sequence of exported queries using query_fn and summarize results."""
    root_resolved = root.resolve()
    counts: collections.Counter[str] = collections.Counter()
    reasons: collections.Counter[str] = collections.Counter()
    disagreements: list[dict[str, Any]] = []

    for query in queries:
        counts["total"] += 1
        expected = query.get("Expected") or {}
        if expected.get("Resolution") == "undetermined":
            outcome = compare_query(query, [], root_resolved, read_file=read_file)
            counts["undetermined"] += 1
            reasons[outcome["reason"]] += 1
            continue

        counts["checked"] += 1
        resolution = expected.get("Resolution", "")
        if resolution in ("declared", "external", "local"):
            counts[resolution] += 1
        locations = query_fn(query)
        outcome = compare_query(query, locations, root_resolved, read_file=read_file)
        if outcome["agreed"]:
            counts["agreed"] += 1
            if resolution in ("declared", "external", "local"):
                counts[f"{resolution}_agreed"] += 1
            kind = query.get("Kind", "")
            if kind:
                counts[f"{kind}_agreed"] += 1
        else:
            counts["disagreed"] += 1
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
        "disagreements": disagreements,
    }


def _build_synthetic_negative_suite() -> tuple[
    list[dict[str, Any]],
    Path,
    Callable[[dict[str, Any]], list[dict[str, Any]]],
    Callable[[Path], str],
]:
    root = Path("/tmp/arclint_rust_negative_fixture").resolve()
    declared_file = (root / "src/domain/order.rs").resolve()
    external_file = Path("/tmp/rustlib/src/rust/library/alloc/src/vec/mod.rs").resolve()
    files = {
        declared_file: (
            "pub struct OrderID(u64);\n"
            "pub struct Order {\n"
            "    pub id: OrderID,\n"
            "}\n"
            "impl Order {\n"
            "    pub fn freeze(&self) {}\n"
            "    pub fn run(&self) {\n"
            "        self.freeze();\n"
            "        let mut items: Vec<u64> = Vec::new();\n"
            "        items.push(1);\n"
            "    }\n"
            "}\n"
        ),
        external_file: (
            "pub struct Vec<T> {\n"
            "    _p: T,\n"
            "}\n"
            "impl<T> Vec<T> {\n"
            "    pub fn push(&mut self, value: T) {}\n"
            "}\n"
        ),
    }

    queries = [
        {
            "File": "src/domain/order.rs",
            "Line": 7,
            "Character": 13,
            "Method": "textDocument/definition",
            "Kind": "call",
            "Expected": {
                "Resolution": "declared",
                "File": "src/domain/order.rs",
                "Package": "",
                "Owner": "Order",
                "Name": "freeze",
                "Reason": "",
            },
        },
        {
            "File": "src/domain/order.rs",
            "Line": 9,
            "Character": 14,
            "Method": "textDocument/definition",
            "Kind": "call",
            "Expected": {
                "Resolution": "external",
                "File": "",
                "Package": "std",
                "Owner": "Vec",
                "Name": "push",
                "Reason": "",
            },
        },
        {
            "File": "src/domain/order.rs",
            "Line": 7,
            "Character": 8,
            "Method": "textDocument/typeDefinition",
            "Kind": "receiver",
            "Expected": {
                "Resolution": "declared",
                "File": "src/domain/order.rs",
                "Package": "",
                "Owner": "",
                "Name": "Order",
                "Reason": "",
            },
        },
        {
            "File": "src/domain/order.rs",
            "Line": 2,
            "Character": 12,
            "Method": "textDocument/definition",
            "Kind": "holds",
            "Expected": {
                "Resolution": "declared",
                "File": "src/domain/order.rs",
                "Package": "",
                "Owner": "",
                "Name": "OrderID",
                "Reason": "",
            },
        },
    ]

    def mock_query(q: dict[str, Any]) -> list[dict[str, Any]]:
        key = (q["Kind"], q["Line"], q["Character"])
        if key == ("call", 7, 13):
            return [{"targetUri": declared_file.as_uri(), "targetSelectionRange": {"start": {"line": 5, "character": 11}}}]
        if key == ("call", 9, 14):
            return [{"targetUri": external_file.as_uri(), "targetSelectionRange": {"start": {"line": 4, "character": 11}}}]
        if key == ("receiver", 7, 8):
            return [{"targetUri": declared_file.as_uri(), "targetSelectionRange": {"start": {"line": 1, "character": 11}}}]
        if key == ("holds", 2, 12):
            return [{"targetUri": declared_file.as_uri(), "targetSelectionRange": {"start": {"line": 0, "character": 11}}}]
        return []

    def mock_reader(path: Path) -> str:
        resolved = path.resolve()
        if resolved not in files:
            raise FileNotFoundError(str(resolved))
        return files[resolved]

    return queries, root, mock_query, mock_reader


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
    queries: list[dict[str, Any]] | None = None,
    root: Path | None = None,
    query_fn: Callable[[dict[str, Any]], list[dict[str, Any]] | dict[str, Any] | None] | None = None,
    read_file: Callable[[Path], str] | None = None,
) -> dict[str, Any]:
    """Corrupt one query of each kind and verify evaluate_queries rejects all 4."""
    synthetic = queries is None
    if synthetic:
        queries, root, query_fn, read_file = _build_synthetic_negative_suite()
    elif root is None or query_fn is None:
        raise ValueError("run_negative_controls requires root and query_fn with exported queries")

    selected = _select_negative_samples(queries)
    if synthetic:
        baseline = evaluate_queries(list(selected.values()), root, query_fn, read_file=read_file)
        if baseline["counts"].get("agreed", 0) != 4 or baseline["counts"].get("disagreed", 0) != 0:
            raise RuntimeError(f"synthetic negative baseline unexpectedly failed: {baseline}")

    categories = ("declared_target", "external_target", "declared_receiver", "field_holds")
    corrupted = [_corrupt_query(cat, selected[cat]) for cat in categories]
    report = evaluate_queries(corrupted, root, query_fn, read_file=read_file)
    if report["counts"].get("disagreed", 0) != 4 or report["counts"].get("agreed", 0) != 0:
        raise RuntimeError(
            f"negative controls failed to reject all 4 corruptions: counts={report['counts']}"
        )
    return {
        "mode": "negative",
        "synthetic": synthetic,
        "rejected": 4,
        "categories": list(categories),
        "report": report,
    }


def export_rust_queries(root: Path, export_path: Path, go_tags: str = DEFAULT_GO_TAGS) -> list[dict[str, Any]]:
    """Run TestExportRustOracle and return the exported query list."""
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
    payload = json.loads(export_path.read_text(encoding="utf-8"))
    return list(payload.get("Queries") or [])


def _write_output(path: Path, content: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(content, encoding="utf-8")


def _load_or_export_queries(args: argparse.Namespace, root: Path) -> list[dict[str, Any]]:
    if args.queries is not None:
        payload = json.loads(args.queries.read_text(encoding="utf-8"))
        return list(payload.get("Queries") or [])
    if args.output is not None:
        export_path = args.output.with_suffix(".queries.json").resolve()
        export_path.parent.mkdir(parents=True, exist_ok=True)
        return export_rust_queries(root, export_path, go_tags=args.go_tags)
    with tempfile.TemporaryDirectory() as tmpdir:
        export_path = Path(tmpdir) / "rust-oracle.queries.json"
        return export_rust_queries(root, export_path, go_tags=args.go_tags)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("root", nargs="?", type=Path, help="Rust repository root")
    parser.add_argument("--output", type=Path, help="Output JSON report path (writes <output>.queries.json)")
    parser.add_argument("--queries", type=Path, help="Pre-exported .queries.json path")
    parser.add_argument("--rust-analyzer", default="rust-analyzer", help="rust-analyzer binary path")
    parser.add_argument("--timeout", type=float, default=60.0, help="LSP request/indexing timeout in seconds")
    parser.add_argument("--go-tags", default=DEFAULT_GO_TAGS, help="Go build tags for TestExportRustOracle")
    parser.add_argument("--negative", action="store_true", help="Verify negative controls reject 4 corrupted queries")
    args = parser.parse_args(argv)

    if args.negative and args.root is None and args.queries is None:
        result = run_negative_controls()
        rendered = json.dumps(result, indent=2) + "\n"
        if args.output is not None:
            _write_output(args.output, rendered)
        print(json.dumps({"mode": "negative", "synthetic": True, "rejected": result["rejected"]}))
        return 0

    if args.root is None:
        parser.error("root is required unless running --negative with synthetic sample queries")

    root = args.root.resolve()
    queries = _load_or_export_queries(args, root)
    lsp = RustAnalyzerLSP(root, binary=args.rust_analyzer, timeout=args.timeout)
    try:
        for q in queries:
            if (q.get("Expected") or {}).get("Resolution") != "undetermined":
                lsp.open_file(root / q["File"])
        lsp.wait_until_ready()

        def query_lsp(q: dict[str, Any]) -> list[dict[str, Any]]:
            return lsp.query(root / q["File"], q["Method"], q["Line"], q["Character"])

        if args.negative:
            result = run_negative_controls(queries=queries, root=root, query_fn=query_lsp)
            rendered = json.dumps(result, indent=2) + "\n"
            if args.output is not None:
                _write_output(args.output, rendered)
            print(json.dumps({"mode": "negative", "synthetic": False, "rejected": result["rejected"]}))
            return 0

        report = evaluate_queries(queries, root, query_lsp)
    finally:
        lsp.close()

    rendered = json.dumps(report, indent=2) + "\n"
    if args.output is not None:
        _write_output(args.output, rendered)
    else:
        sys.stdout.write(rendered)
    print(json.dumps({"root": str(root), **report["counts"]}), file=sys.stderr if args.output is None else sys.stdout)
    return 1 if report["disagreements"] else 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (RustAnalyzerError, subprocess.CalledProcessError, ValueError, OSError) as exc:
        print(f"rustoracle compare error: {exc}", file=sys.stderr)
        sys.exit(2)
