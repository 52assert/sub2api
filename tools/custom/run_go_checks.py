#!/usr/bin/env python3
"""Run either full or change-scoped Go unit/integration checks for fork CI."""

from __future__ import annotations

import argparse
import os
import re
import subprocess
import sys
from pathlib import Path

MEGA_PACKAGES = {"./internal/service", "./internal/handler"}
MAX_FAST_BACKEND_FILES = 25
FULL_TRIGGERS = ("backend/go.mod", "backend/go.sum", "backend/Makefile")
FULL_TRIGGER_PREFIXES = ("backend/ent/",)

_BUILD_LINE_RE = re.compile(r"^//go:build\s+(.+)$")
_TEST_FUNC_RE = re.compile(r"^func (Test[A-Za-z0-9_]+)\(", re.MULTILINE)


def should_run_full(backend_files: list[str], force_full: bool) -> bool:
    """Return True when CI must fall back to the full backend suite."""
    if force_full:
        return True
    if len(backend_files) > MAX_FAST_BACKEND_FILES:
        return True
    for path in backend_files:
        if path in FULL_TRIGGERS or path.startswith(FULL_TRIGGER_PREFIXES):
            return True
    return False


def is_build_tag(path: Path, tag: str) -> bool:
    """Return True if the file's //go:build header positively references tag."""
    try:
        with path.open("r", encoding="utf-8", errors="ignore") as fh:
            for _ in range(10):
                line = fh.readline()
                if not line:
                    break
                match = _BUILD_LINE_RE.match(line.strip())
                if not match:
                    continue
                expr = match.group(1)
                if re.search(rf"(?<![!\w]){re.escape(tag)}(?!\w)", expr):
                    return True
    except OSError:
        return False
    return False


def is_unit_test_file(path: Path) -> bool:
    return (
        path.is_file()
        and path.name.endswith("_test.go")
        and not is_build_tag(path, "integration")
        and not is_build_tag(path, "e2e")
    )


def extract_test_funcs(paths: list[Path]) -> list[str]:
    """Extract unique top-level Test* function names in stable order."""
    seen: set[str] = set()
    names: list[str] = []
    for path in paths:
        if not path.is_file():
            continue
        text = path.read_text(encoding="utf-8", errors="ignore")
        for match in _TEST_FUNC_RE.finditer(text):
            name = match.group(1)
            if name not in seen:
                seen.add(name)
                names.append(name)
    return names


def changed_go_packages(backend_files: list[str], backend_dir: Path) -> list[str]:
    """Return sorted unique Go package selectors (e.g. ./internal/service) for changed files."""
    pkgs: set[str] = set()
    for file_path in backend_files:
        if not file_path.startswith("backend/"):
            continue
        rel = file_path[len("backend/") :]
        if rel.startswith("migrations/") and rel.endswith(".sql"):
            mig_dir = backend_dir / "migrations"
            if mig_dir.is_dir() and any(mig_dir.glob("*.go")):
                pkgs.add("./migrations")
            continue
        if not rel.endswith(".go"):
            continue
        rel_dir = Path(rel).parent
        disk_dir = backend_dir / rel_dir
        if disk_dir.is_dir() and any(disk_dir.glob("*.go")):
            pkgs.add("." if str(rel_dir) == "." else f"./{rel_dir.as_posix()}")
    return sorted(pkgs)


def _pkg_dir(backend_dir: Path, pkg: str) -> Path:
    return backend_dir if pkg == "." else backend_dir / pkg.removeprefix("./")


def _files_in_pkg(backend_files: list[str], pkg: str) -> list[str]:
    out: list[str] = []
    for file_path in backend_files:
        if not file_path.startswith("backend/"):
            continue
        rel = file_path[len("backend/") :]
        if not rel.endswith(".go"):
            continue
        rel_dir = Path(rel).parent
        cur_pkg = "." if str(rel_dir) == "." else f"./{rel_dir.as_posix()}"
        if cur_pkg == pkg:
            out.append(rel)
    return out


def build_commands(
    mode: str,
    backend_files: list[str],
    backend_dir: Path,
    force_full: bool,
) -> list[list[str]]:
    """Build the ordered list of Go commands to execute inside backend_dir."""
    if should_run_full(backend_files, force_full):
        if mode == "unit":
            return [
                ["go", "test", "-tags=unit", "./..."],
                ["go", "build", "-o", "/dev/null", "./cmd/server"],
            ]
        return [["go", "test", "-tags=integration", "./..."]]

    pkgs = changed_go_packages(backend_files, backend_dir)
    cmds: list[list[str]] = []

    if mode == "unit":
        cmds.append(["go", "vet", "./..."])
        cmds.append(["go", "build", "-o", "/dev/null", "./cmd/server"])
        for pkg in pkgs:
            if pkg not in MEGA_PACKAGES:
                cmds.append(["go", "test", "-tags=unit", pkg])
                continue
            cmds.append(["go", "test", "-tags=unit", "-run", "^$", pkg])
            candidates: list[Path] = []
            seen_paths: set[Path] = set()
            for rel in _files_in_pkg(backend_files, pkg):
                full_path = backend_dir / rel
                if rel.endswith("_test.go"):
                    if is_unit_test_file(full_path) and full_path not in seen_paths:
                        seen_paths.add(full_path)
                        candidates.append(full_path)
                else:
                    sibling = full_path.with_name(f"{full_path.stem}_test.go")
                    if is_unit_test_file(sibling) and sibling not in seen_paths:
                        seen_paths.add(sibling)
                        candidates.append(sibling)
            funcs = extract_test_funcs(candidates)
            if funcs:
                pattern = f"^({'|'.join(funcs)})$"
                cmds.append(["go", "test", "-tags=unit", "-count=1", "-run", pattern, pkg])
            else:
                cmds.append(["go", "test", "-tags=unit", pkg])
        return cmds

    # mode == "integration"
    for pkg in pkgs:
        pkg_dir = _pkg_dir(backend_dir, pkg)
        has_int_tests = any(
            is_build_tag(p, "integration") for p in pkg_dir.glob("*_test.go")
        )
        if not has_int_tests:
            continue
        if pkg not in MEGA_PACKAGES:
            cmds.append(["go", "test", "-tags=integration", pkg])
            continue
        cmds.append(["go", "test", "-tags=integration", "-run", "^$", pkg])
        candidates = []
        seen_paths = set()
        for rel in _files_in_pkg(backend_files, pkg):
            full_path = backend_dir / rel
            if rel.endswith("_test.go"):
                if full_path.is_file() and is_build_tag(full_path, "integration") and full_path not in seen_paths:
                    seen_paths.add(full_path)
                    candidates.append(full_path)
            else:
                for name in (f"{full_path.stem}_integration_test.go", f"{full_path.stem}_test.go"):
                    sibling = full_path.with_name(name)
                    if sibling.is_file() and is_build_tag(sibling, "integration") and sibling not in seen_paths:
                        seen_paths.add(sibling)
                        candidates.append(sibling)
        funcs = extract_test_funcs(candidates)
        if funcs:
            pattern = f"^({'|'.join(funcs)})$"
            cmds.append(["go", "test", "-tags=integration", "-count=1", "-run", pattern, pkg])
    return cmds


def _git_changed_files(repo_root: Path, base: str, head: str) -> list[str] | None:
    for args in (
        ["git", "diff", "--name-only", f"{base}...{head}"],
        ["git", "diff", "--name-only", base, head],
    ):
        proc = subprocess.run(
            args,
            cwd=repo_root,
            capture_output=True,
            text=True,
            check=False,
        )
        if proc.returncode == 0:
            return [line.strip() for line in proc.stdout.splitlines() if line.strip()]
    return None


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--mode", choices=("unit", "integration"), required=True)
    parser.add_argument("--base", default="")
    parser.add_argument("--head", default="")
    parser.add_argument("--full", action="store_true")
    args = parser.parse_args(argv)

    repo_root = Path.cwd()
    backend_dir = repo_root / "backend"
    force_full = args.full
    backend_files: list[str] = []

    if not force_full:
        if not args.base or not args.head:
            force_full = True
        else:
            changed = _git_changed_files(repo_root, args.base, args.head)
            if changed is None:
                force_full = True
            else:
                backend_files = [f for f in changed if f.startswith("backend/")]

    cmds = build_commands(args.mode, backend_files, backend_dir, force_full)
    if not cmds:
        print(f"No {args.mode} commands needed for changed backend files.", flush=True)
        return 0

    for cmd in cmds:
        print(f"+ {' '.join(cmd)}", flush=True)
        proc = subprocess.run(cmd, cwd=backend_dir, check=False)
        if proc.returncode != 0:
            return proc.returncode
    return 0


if __name__ == "__main__":
    sys.exit(main())
