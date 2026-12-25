"""python -m wfanalysis coverage|gaps|observations DIR"""

import argparse
import json
import sys
from pathlib import Path

from wfanalysis.coverage import CADENCE, GAP_OVER, coverage, gaps, hours
from wfanalysis.load import LoadError, load
from wfanalysis.observations import observations

REPORTS = {"coverage": coverage, "gaps": gaps, "observations": observations}


def main(argv: list[str] | None = None) -> int:
    """Print one report as JSON. Exits 0, 1 if the input was refused, 2 on bad usage."""
    parser = argparse.ArgumentParser(prog="wfanalysis", description="Report on an archive.")
    parser.add_argument("report", choices=sorted(REPORTS))
    parser.add_argument("dir", type=Path, help="an archive, or a directory of chain files")
    args = parser.parse_args(argv)
    try:
        corridors = load(args.dir)
        results = {name: REPORTS[args.report](corridors[name]) for name in sorted(corridors)}
    except LoadError as e:
        print(f"wfanalysis: {e}", file=sys.stderr)
        return 1
    report = {
        "schema": 1,
        "report": args.report,
        "cadence_hours": hours(CADENCE),
        "gap_over_hours": hours(GAP_OVER),
        "corridors": results,
    }
    print(json.dumps(report, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())
