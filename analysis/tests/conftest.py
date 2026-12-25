import json
from pathlib import Path

import pytest

REPO = Path(__file__).resolve().parents[2]
SYNTHETIC = REPO / "testdata" / "core-window-synthetic"


def make_record(seq, at, corridor="TEST-A", **fields):
    """An invented record with only the fields this package reads."""
    return {
        "version": 6,
        "seq": seq,
        "recorded_at": at,
        "corridor": corridor,
        "reference": {},
        "floor_loss_pct": "",
        "worst_loss_pct": "",
        **fields,
    }


@pytest.fixture
def chain(tmp_path):
    """Write records as one chain file and return the directory."""

    def write(records, corridor="TEST-A"):
        lines = [r if isinstance(r, str) else json.dumps(r) for r in records]
        (tmp_path / f"{corridor}.ndjson").write_text("\n".join(lines) + "\n")
        return tmp_path

    return write
