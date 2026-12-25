"""How many observations each series holds, and how many they are worth.

n_eff is a statistic, not money: it is the only place here that uses floats.
Nothing in this module says whether a series is moving.
"""

import math
import re
from itertools import pairwise

from wfanalysis.coverage import GAP_OVER, measurements
from wfanalysis.load import LoadError, Record

SERIES = {
    "floor_loss_pct": lambda d: d.get("floor_loss_pct"),
    "worst_loss_pct": lambda d: d.get("worst_loss_pct"),
    "reference.divergence_pct": lambda d: (d.get("reference") or {}).get("divergence_pct"),
}

# The core's docs/spike-trend-minimum-observations.md: about 80% power for a
# drift of one noise standard deviation, for independent observations.
FLOOR = 100

_DECIMAL = re.compile(r"-?\d{1,30}(\.\d{1,30})?", re.ASCII)


def observations(records: list[Record]) -> dict:
    """n, lag-1 correlation and n_eff for each recorded series of one corridor."""
    taken = measurements(records)
    superseded = {r.corrects for r in records if r.corrects is not None}
    return {name: _series(taken, superseded, get) for name, get in SERIES.items()}


def _series(taken: list[Record], superseded: set[int], get) -> dict:
    points: list[tuple[Record, float]] = []
    unusable = corrected = 0
    for record in taken:
        if record.seq in superseded:
            # A later erratum says this figure is wrong. Which figure replaces
            # it is for the core to define, so it is left out, not swapped in.
            corrected += 1
            continue
        value = get(record.data)
        if value is None or value == "":
            unusable += 1
            continue
        if not isinstance(value, str) or not _DECIMAL.fullmatch(value):
            raise LoadError(f"{record.corridor} seq {record.seq}: {value!r} is not a decimal")
        points.append((record, float(value)))

    rho, pairs, reason = lag1(points)
    out = {
        "n": len(points),
        "unusable": unusable,
        "corrected": corrected,
        "pairs": pairs,
        "rho": None,
        "n_eff": None,
        "reaches_floor": None,
    }
    if rho is None:
        out["reason"] = reason
        return out
    effective = round(n_eff(len(points), rho), 6)  # drop float noise before rounding down
    out["rho"] = round(rho, 4)
    # Rounded down, so that rounding never carries a series over the floor.
    out["n_eff"] = math.floor(effective * 10) / 10
    out["reaches_floor"] = effective >= FLOOR
    return out


def lag1(points: list[tuple[Record, float]]) -> tuple[float | None, int, str]:
    """Correlation of each value with the next, over neighbours in time only.

    Two readings either side of a gap are not one step apart, so that pair is
    left out. The rest are averaged over the pairs used rather than over n;
    dividing by n would shrink rho for every gap and so overstate n_eff.
    """
    values = [v for _, v in points]
    products = []
    if len(values) < 3:
        return None, 0, "fewer than 3 usable observations"
    if len(set(values)) == 1:
        return None, 0, "every value is the same, so correlation is undefined"
    mean = math.fsum(values) / len(values)
    variance = math.fsum((v - mean) ** 2 for v in values) / len(values)
    for (a, x), (b, y) in pairwise(points):
        apart = b.recorded_at - a.recorded_at
        if apart.total_seconds() > 0 and apart <= GAP_OVER:
            products.append((x - mean) * (y - mean))
    if len(products) < 2:
        return None, len(products), "fewer than 2 pairs of neighbouring observations"
    if variance == 0 or not math.isfinite(variance):
        return None, len(products), "the spread is too small or too large to compute"
    rho = math.fsum(products) / len(products) / variance
    if rho >= 1:
        return None, len(products), "correlation reaches 1, so n_eff is undefined"
    return max(rho, -1.0), len(products), ""


def n_eff(n: int, rho: float) -> float:
    """n(1 - rho) / (1 + rho), never more than n.

    A negative rho would give more than n. It is not credited: on a short
    series it is as likely to be noise, and overstating is the worse mistake.
    """
    return n * (1 - rho) / (1 + rho) if rho > 0 else float(n)
