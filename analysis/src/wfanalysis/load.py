"""Read chain files into records.

This does not check hashes: run `wfdata verify` or `wfdata verify-archive`
first. It refuses anything it would have to guess about, because a skipped line
would silently change every count computed from it.
"""

import json
import re
from dataclasses import dataclass
from datetime import UTC, datetime
from pathlib import Path

MAX_LINE = 1 << 20
VERSIONS = range(1, 7)
_CHAIN_DIR = re.compile(r"chain-\d{4}")
_STAMP = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ")


class LoadError(Exception):
    """The input is not something this package can count."""


@dataclass(frozen=True)
class Record:
    seq: int
    recorded_at: datetime
    corridor: str
    data: dict

    @property
    def corrects(self) -> int | None:
        """The seq this record is an erratum for, or None for a measurement."""
        correction = self.data.get("correction")
        return None if correction is None else correction["target_seq"]


def load(root: Path) -> dict[str, list[Record]]:
    """Every corridor under root, in sequence order.

    root is either an archive (`<CORRIDOR>/chain-NNNN/<CORRIDOR>.ndjson`) or a
    flat directory of `<CORRIDOR>.ndjson` files, which is what the core writes.
    """
    if not root.is_dir():
        raise LoadError(f"{root}: not a directory")
    flat = sorted(root.glob("*.ndjson"))
    nested = sorted(
        p for p in root.glob("*/chain-*/*.ndjson") if _CHAIN_DIR.fullmatch(p.parent.name)
    )
    if flat and nested:
        raise LoadError(f"{root}: holds both an archive and loose chain files")
    out: dict[str, list[Record]] = {}
    for path in flat or nested:
        if nested and path.parent.parent.name != path.stem:
            raise LoadError(f"{path}: chain file is under another corridor's directory")
        records = out.setdefault(path.stem, [])
        before = len(records)
        for record in _read(path):
            if records and record.seq <= records[-1].seq:
                raise LoadError(f"{path}: seq {record.seq} follows {records[-1].seq}")
            records.append(record)
        if len(records) == before:
            raise LoadError(f"{path}: no records")
    if not out:
        raise LoadError(f"{root}: no records found")
    return out


def _read(path: Path):
    try:
        with path.open("rb") as f:
            number = 0
            while line := f.readline(MAX_LINE + 1):
                number += 1
                if len(line) > MAX_LINE:
                    raise LoadError(f"{path}:{number}: line is longer than {MAX_LINE} bytes")
                try:
                    yield _record(line, path.stem)
                except LoadError as e:
                    raise LoadError(f"{path}:{number}: {e}") from None
    except OSError as e:
        raise LoadError(f"{path}: {e.strerror}") from None


def _record(line: bytes, corridor: str) -> Record:
    try:
        data = json.loads(line.decode("utf-8"), object_pairs_hook=_unique, parse_constant=_refuse)
    except (ValueError, RecursionError) as e:
        raise LoadError(f"not a JSON record: {e}") from None
    if not isinstance(data, dict):
        raise LoadError("not a JSON object")
    if not _is_int(data.get("version")) or data["version"] not in VERSIONS:
        raise LoadError(f"unknown record version {data.get('version')!r}")
    if not _is_int(data.get("seq")) or data["seq"] < 1:
        raise LoadError(f"bad seq {data.get('seq')!r}")
    if data.get("corridor") != corridor:
        raise LoadError(f"record is for {data.get('corridor')!r}, file is for {corridor!r}")
    correction = data.get("correction")
    if correction is not None and not (
        isinstance(correction, dict) and _is_int(correction.get("target_seq"))
    ):
        raise LoadError("correction has no target_seq")
    return Record(data["seq"], _stamp(data.get("recorded_at")), corridor, data)


def _stamp(value) -> datetime:
    # The core truncates to whole seconds in UTC.
    if not isinstance(value, str) or not _STAMP.fullmatch(value):
        raise LoadError(f"bad recorded_at {value!r}")
    try:
        return datetime.strptime(value, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=UTC)
    except ValueError:
        raise LoadError(f"bad recorded_at {value!r}") from None


def _is_int(value) -> bool:
    return isinstance(value, int) and not isinstance(value, bool)


def _unique(pairs):
    out = dict(pairs)
    if len(out) != len(pairs):
        raise ValueError("a key is repeated")
    return out


def _refuse(name):
    raise ValueError(f"{name} is not a number")
