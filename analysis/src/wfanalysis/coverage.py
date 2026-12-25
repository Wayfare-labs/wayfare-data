"""What an archive covers, and where it has nothing.

A gap says only that no record exists for that time. The records do not say
which sweeps were attempted, so nothing here is an uptime figure.
"""

from datetime import timedelta
from itertools import pairwise
from statistics import median

from wfanalysis.load import Record

# monitor.DefaultInterval in the core: how often a corridor is meant to be measured.
CADENCE = timedelta(hours=6)
GAP_OVER = 2 * CADENCE


def measurements(records: list[Record]) -> list[Record]:
    """Records that are measurements. An erratum is not a new observation."""
    return [r for r in records if r.corrects is None]


def gaps(records: list[Record]) -> list[dict]:
    """Every spacing between consecutive measurements longer than GAP_OVER."""
    return [
        {
            "after_seq": a.seq,
            "from": stamp(a),
            "to": stamp(b),
            "hours": hours(b.recorded_at - a.recorded_at),
        }
        for a, b in pairwise(measurements(records))
        if b.recorded_at - a.recorded_at > GAP_OVER
    ]


def coverage(records: list[Record]) -> dict:
    """The extent of one corridor. Anything that cannot be computed is null with a reason."""
    taken = measurements(records)
    spacing = [b.recorded_at - a.recorded_at for a, b in pairwise(taken)]
    backwards = [
        {"seq": b.seq, "recorded_at": stamp(b), "previous": stamp(a)}
        for a, b in pairwise(taken)
        if b.recorded_at < a.recorded_at
    ]
    out = {
        "records": len(records),
        "corrections": len(records) - len(taken),
        "first_seq": records[0].seq,
        "last_seq": records[-1].seq,
        "missing_seq": [
            {"from": a + 1, "to": b - 1}
            for a, b in pairwise([0, *(r.seq for r in records)])
            if b > a + 1
        ],
        "first_recorded_at": stamp(records[0]),
        "last_recorded_at": stamp(records[-1]),
        "out_of_order": backwards,
        "median_gap_hours": None,
        "max_gap_hours": None,
    }
    if not spacing:
        out["spacing_reason"] = "fewer than 2 measurements"
    elif backwards:
        # A negative spacing would drag the median down and hide the disorder.
        out["spacing_reason"] = "recorded_at goes backwards"
    else:
        out["median_gap_hours"] = hours(median(spacing))
        out["max_gap_hours"] = hours(max(spacing))
    out["gaps"] = gaps(records)
    return out


def stamp(record: Record) -> str:
    return record.recorded_at.strftime("%Y-%m-%dT%H:%M:%SZ")


def hours(spacing: timedelta) -> float:
    return round(spacing.total_seconds() / 3600, 2)
