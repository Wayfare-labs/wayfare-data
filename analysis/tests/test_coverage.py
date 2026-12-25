import json
from datetime import UTC, datetime, timedelta

from conftest import SYNTHETIC, make_record
from hypothesis import given
from hypothesis import strategies as st

from wfanalysis.__main__ import main
from wfanalysis.coverage import coverage, gaps
from wfanalysis.load import Record

T0 = datetime(2026, 1, 1, tzinfo=UTC)


def at(*offsets, corrections=()):
    """Records at these hour offsets, with seq 1, 2, 3 and so on."""
    out = []
    for seq, offset in enumerate(offsets, 1):
        data = {"correction": {"target_seq": 1}} if seq in corrections else {}
        out.append(Record(seq, T0 + timedelta(hours=offset), "TEST-A", data))
    return out


def test_a_steady_chain_has_no_gaps():
    got = coverage(at(0, 6, 12, 18))
    assert got["gaps"] == []
    assert (got["median_gap_hours"], got["max_gap_hours"]) == (6.0, 6.0)
    assert "spacing_reason" not in got


def test_twice_the_cadence_is_not_a_gap_and_a_second_more_is():
    assert gaps(at(0, 12)) == []
    assert gaps(at(0, 12 + 1 / 3600)) == [
        {
            "after_seq": 1,
            "from": "2026-01-01T00:00:00Z",
            "to": "2026-01-01T12:00:01Z",
            "hours": 12.0,
        }
    ]


def test_one_record_has_no_spacing_rather_than_zero():
    got = coverage(at(0))
    assert got["median_gap_hours"] is None
    assert got["max_gap_hours"] is None
    assert got["spacing_reason"] == "fewer than 2 measurements"


def test_a_clock_that_goes_backwards_is_reported_and_not_repaired():
    got = coverage(at(0, 12, 6))
    assert got["out_of_order"] == [
        {
            "seq": 3,
            "recorded_at": "2026-01-01T06:00:00Z",
            "previous": "2026-01-01T12:00:00Z",
        }
    ]
    assert got["median_gap_hours"] is None
    assert got["spacing_reason"] == "recorded_at goes backwards"


def test_missing_sequence_numbers_are_listed():
    records = at(0, 6)
    records.append(Record(7, T0 + timedelta(hours=12), "TEST-A", {}))
    assert coverage(records)["missing_seq"] == [{"from": 3, "to": 6}]


def test_a_chain_that_starts_late_is_missing_its_start():
    assert coverage([Record(5, T0, "TEST-A", {})])["missing_seq"] == [{"from": 1, "to": 4}]


def test_an_erratum_does_not_fill_a_gap():
    records = at(0, 10, 20, corrections={2})
    got = coverage(records)
    assert (got["records"], got["corrections"]) == (3, 1)
    assert [g["after_seq"] for g in got["gaps"]] == [1]


@given(st.lists(st.integers(0, 40 * 3600), max_size=30))
def test_gap_count_matches_counting_by_hand(steps):
    offsets = [0]
    for step in steps:
        offsets.append(offsets[-1] + step)
    records = at(*(o / 3600 for o in offsets))
    assert len(gaps(records)) == sum(step > 12 * 3600 for step in steps)


def test_command_prints_the_fixtures(capsys):
    assert main(["coverage", str(SYNTHETIC)]) == 0
    got = json.loads(capsys.readouterr().out)
    assert got["cadence_hours"] == 6.0
    assert got["corridors"]["TEST-PRICED"]["records"] == 10
    assert list(got["corridors"]) == sorted(got["corridors"])


def test_command_fails_on_input_it_refuses(chain, capsys):
    assert main(["gaps", str(chain(["nonsense"]))]) == 1
    captured = capsys.readouterr()
    assert captured.out == ""
    assert "TEST-A.ndjson:1" in captured.err


def test_make_record_is_accepted(chain):
    assert main(["gaps", str(chain([make_record(1, "2026-01-01T00:00:00Z")]))]) == 0
