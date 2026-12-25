from datetime import UTC, datetime, timedelta
from fractions import Fraction

import pytest
from hypothesis import given
from hypothesis import strategies as st

from wfanalysis.__main__ import main
from wfanalysis.load import LoadError, Record
from wfanalysis.observations import FLOOR, n_eff, observations

T0 = datetime(2026, 1, 1, tzinfo=UTC)


def series(values, step=6, offsets=None):
    """One corridor whose floor_loss_pct takes these values."""
    offsets = offsets or [i * step for i in range(len(values))]
    return [
        Record(i, T0 + timedelta(hours=h), "TEST-A", {"floor_loss_pct": v})
        for i, (v, h) in enumerate(zip(values, offsets, strict=True), 1)
    ]


def floor_loss(records):
    return observations(records)["floor_loss_pct"]


def test_rho_and_n_eff_against_a_hand_worked_series():
    # Mean 2.5, squared deviations 2.25 .25 .25 2.25, variance 1.25.
    # Neighbour products .75 -.25 .75, mean 5/12, so rho = 1/3 and n_eff = 2.
    got = floor_loss(series(["1", "2", "3", "4"]))
    assert (got["n"], got["pairs"], got["rho"], got["n_eff"]) == (4, 3, 0.3333, 2.0)
    assert got["reaches_floor"] is False
    assert "reason" not in got


@pytest.mark.parametrize(
    ("values", "reason"),
    [
        ([], "fewer than 3"),
        (["1.00", "2.00"], "fewer than 3"),
        (["0.00"] * 50, "every value is the same"),
    ],
)
def test_what_cannot_be_computed_is_null_with_a_reason(values, reason):
    got = floor_loss(series(values))
    assert got["n"] == len(values)
    assert got["rho"] is None and got["n_eff"] is None and got["reaches_floor"] is None
    assert reason in got["reason"]


def test_a_missing_value_is_counted_and_never_read_as_zero():
    got = floor_loss(series(["1", "", "2", None, "3"]))
    assert (got["n"], got["unusable"]) == (3, 2)


def test_readings_either_side_of_a_gap_are_not_neighbours():
    got = floor_loss(series(["1", "2", "3", "9"], offsets=[0, 6, 12, 500]))
    assert (got["n"], got["pairs"]) == (4, 2)


def test_only_gaps_leaves_nothing_to_correlate():
    got = floor_loss(series(["1", "2", "3", "4"], step=24))
    assert got["n_eff"] is None
    assert "neighbouring" in got["reason"]


def test_a_corrected_reading_is_left_out():
    records = series(["1", "2", "99", "3"])
    erratum = {"floor_loss_pct": "2.5", "correction": {"target_seq": 3, "reason": "invented"}}
    records.append(Record(5, T0 + timedelta(hours=24), "TEST-A", erratum))
    got = floor_loss(records)
    assert (got["n"], got["corrected"]) == (3, 1)


@pytest.mark.parametrize("value", ["1e3", "NaN", " 1", "1.", "1" * 40, "٣", 1.5, True, ["1"]])
def test_refuses_a_figure_that_is_not_a_plain_decimal(value):
    with pytest.raises(LoadError, match="seq 1"):
        observations(series([value, "1", "2"]))


def test_alternating_noise_earns_no_extra_observations():
    got = floor_loss(series(["1", "2"] * 100))
    assert got["rho"] < 0
    assert got["n_eff"] == got["n"] == 200


def test_rounding_never_carries_a_series_over_the_floor():
    # n_eff is 99.9999997 here.
    got = floor_loss(series([f"{i + (-1) ** i * 40.6425122:.7f}" for i in range(200)]))
    assert (got["n_eff"], got["reaches_floor"]) == (99.9, False)


def test_readings_a_float_cannot_tell_apart():
    got = floor_loss(series([f"1.000000000000000{k}" for k in range(4)] * 50))
    assert got["rho"] < 0
    assert got["n_eff"] == 200


def test_long_does_not_mean_enough():
    # 400 readings of a slow drift: far over the floor in n, far under in n_eff.
    got = floor_loss(series([str(i) for i in range(400)]))
    assert got["n"] > FLOOR > got["n_eff"]
    assert got["reaches_floor"] is False


@given(st.integers(1, 10_000), st.fractions(-1, Fraction(999, 1000)))
def test_n_eff_never_exceeds_n(n, rho):
    assert 0 < n_eff(n, rho) <= n


decimals = st.decimals(-1000, 1000, places=2).map(str)


@given(st.lists(decimals | st.just(""), max_size=40), st.lists(st.integers(1, 30), min_size=40))
def test_every_series_is_either_computed_or_explained(values, steps):
    offsets = [sum(steps[:i]) for i in range(len(values))]
    got = floor_loss(series(values, offsets=offsets) if values else [])
    assert got["n"] + got["unusable"] == len(values)
    if got["n_eff"] is None:
        assert got["reason"]
    else:
        assert 0 <= got["n_eff"] <= got["n"]


def test_command_refuses_a_bad_figure(chain, capsys):
    from conftest import make_record

    bad = make_record(1, "2026-01-01T00:00:00Z", floor_loss_pct="lots")
    assert main(["observations", str(chain([bad]))]) == 1
    assert "not a decimal" in capsys.readouterr().err
