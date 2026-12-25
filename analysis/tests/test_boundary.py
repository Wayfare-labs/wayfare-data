"""ADR 0006: Go hashes and writes the archive; Python only reads it."""

import ast
from pathlib import Path

SOURCE = Path(__file__).resolve().parents[1] / "src"
STDLIB_ALLOWED = {
    "argparse", "dataclasses", "datetime", "decimal", "fractions", "json", "math", "pathlib", "re",
    "itertools", "statistics", "sys", "wfanalysis",
}  # fmt: skip
WRITERS = {
    "write_text", "write_bytes", "unlink", "rename", "mkdir", "rmdir", "touch",
    "symlink_to", "hardlink_to", "chmod",
}  # fmt: skip


def trees():
    files = sorted(SOURCE.rglob("*.py"))
    assert files
    return [(f, ast.parse(f.read_text())) for f in files]


def test_imports_only_what_it_needs():
    for path, tree in trees():
        for node in ast.walk(tree):
            names = []
            if isinstance(node, ast.Import):
                names = [a.name for a in node.names]
            elif isinstance(node, ast.ImportFrom):
                names = [node.module or ""]
            for name in names:
                assert name.split(".")[0] in STDLIB_ALLOWED, f"{path} imports {name}"


def test_never_writes_a_file():
    for path, tree in trees():
        for node in ast.walk(tree):
            if not isinstance(node, ast.Call):
                continue
            name = getattr(node.func, "attr", getattr(node.func, "id", ""))
            assert name not in WRITERS, f"{path}:{node.lineno} calls {name}"
            if name == "replace":
                # Path.replace moves a file. The date method takes only keywords.
                assert not node.args, f"{path}:{node.lineno} may move a file"
            if name == "open":
                mode = [a.value for a in node.args if isinstance(a, ast.Constant)]
                assert mode == ["rb"], f"{path}:{node.lineno} opens a file for more than reading"
