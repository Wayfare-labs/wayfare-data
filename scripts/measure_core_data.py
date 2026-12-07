#!/usr/bin/env python3
"""Sizes, growth and first-rotation estimate for a copy of the core's data/.

    python3 -I scripts/measure_core_data.py PATH/TO/data

Reads only. Dates are taken from the data, so a given input always prints the
same output. These are statistics about files, not about money.
"""

import datetime as dt
import json
import pathlib
import sys

WINDOW = 366  # runstore.MaxWindow: the record that makes 367 triggers rotation
SCHEDULED_PER_DAY = 4  # monitor.DefaultInterval is six hours
LOOKBACK = dt.timedelta(days=14)


def when(stamp):
    return dt.datetime.fromisoformat(stamp.replace("Z", "+00:00"))


def main(data):
    chains, sizes = {}, {}
    for path in sorted(data.glob("*.ndjson")):
        lines = path.read_bytes().splitlines()
        chains[path.stem] = [when(json.loads(l)["recorded_at"]) for l in lines]
        sizes[path.stem] = [len(l) + 1 for l in lines]
    if not chains:
        sys.exit(f"no chain files in {data}")

    newest = max(t[-1] for t in chains.values())
    since = newest - LOOKBACK
    print(f"newest record: {newest.isoformat()}")

    print("\ncorridor records newest rate/day estimate earliest")
    rates, active = [], 0
    for name, times in chains.items():
        row = f"{name} {len(times)} {times[-1].date()}"
        if newest - times[-1] > dt.timedelta(days=1):
            print(row, "no-estimate (no record in the last day of the data)")
            continue
        recent = [t for t in times if t > since]
        if len(recent) < 2:
            print(row, "no-estimate (fewer than 2 records in 14 days)")
            continue
        rate = (len(recent) - 1) / ((recent[-1] - recent[0]).total_seconds() / 86400)
        left = WINDOW + 1 - len(times)
        estimate = times[-1] + dt.timedelta(days=left / rate)
        earliest = times[-1] + dt.timedelta(days=left / SCHEDULED_PER_DAY)
        print(row, f"{rate:.2f} {estimate.date()} {earliest.date()}")
        rates.append(rate)
        active += 1

    record_count = sum(len(t) for t in chains.values())
    record_bytes = sum(map(sum, sizes.values()))
    snapshots = [d for d in (data / "snapshots").glob("*") if d.is_dir()]
    files = [f for d in snapshots for f in d.rglob("*") if f.is_file()]
    snapshot_bytes = sum(f.stat().st_size for f in files)
    print(f"\nrecords: {record_count}, {record_bytes} bytes")
    print(f"snapshots: {len(snapshots)} directories, {len(files)} files, {snapshot_bytes} bytes")

    if not (active and snapshots):
        print("projection: unknown (no active corridor or no snapshots)")
        return
    recent_sizes = [
        s for name, times in chains.items() for t, s in zip(times, sizes[name]) if t > since
    ]
    per_record = sum(recent_sizes) / len(recent_sizes)
    per_snapshot = snapshot_bytes / len(snapshots)
    print(f"mean record, last 14 days: {per_record:.0f} bytes")
    print(f"mean snapshot, all: {per_snapshot:.0f} bytes")
    for label, rate in (("observed rate", sum(rates) / active), ("schedule", SCHEDULED_PER_DAY)):
        per_year = active * rate * 365
        print(
            f"projection at {label}, {active} corridors: "
            f"records {per_year * per_record / 1e6:.0f} MB/year, "
            f"snapshots {per_year * per_snapshot / 1e6:.0f} MB/year"
        )


if __name__ == "__main__":
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    main(pathlib.Path(sys.argv[1]))
