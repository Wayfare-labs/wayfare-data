import contextlib
import json

import pytest
from conftest import REPO, SYNTHETIC, make_record
from hypothesis import given
from hypothesis import strategies as st

from wfanalysis.load import MAX_LINE, LoadError, _record, load

T0 = "2026-01-01T00:00:00Z"
T1 = "2026-01-01T06:00:00Z"


def test_reads_the_fixtures_the_go_tests_seal():
    got = load(SYNTHETIC)
    assert sorted(got) == ["TEST-DERIVATIVE", "TEST-NOMARKET", "TEST-PRICED"]
    assert [r.seq for r in got["TEST-PRICED"]] == list(range(1, 11))


def test_reads_a_record_with_every_field_filled():
    assert load(REPO / "testdata" / "core-shape")


def test_joins_the_chains_of_an_archive(tmp_path):
    for name, seq, at in (("chain-0001", 1, T0), ("chain-0002", 2, T1)):
        d = tmp_path / "TEST-A" / name
        d.mkdir(parents=True)
        (d / "TEST-A.ndjson").write_text(json.dumps(make_record(seq, at)))
    provenance = tmp_path / "PROVENANCE"
    provenance.mkdir()
    (provenance / "TEST-A.ndjson").write_text('{"kind":"record"}\n')
    assert [r.seq for r in load(tmp_path)["TEST-A"]] == [1, 2]


@pytest.mark.parametrize(
    ("line", "message"),
    [
        ("", "not a JSON record"),
        ("[]", "not a JSON object"),
        ("{", "not a JSON record"),
        ('{"version":6,"version":6}', "repeated"),
        ('{"version":6,"x":NaN}', "not a number"),
        (json.dumps(make_record(1, T0) | {"version": 9}), "unknown record version 9"),
        (json.dumps(make_record(1, T0) | {"version": True}), "unknown record version"),
        (json.dumps(make_record(0, T0)), "bad seq"),
        (json.dumps(make_record(1, "2026-02-30T00:00:00Z")), "bad recorded_at"),
        (json.dumps(make_record(1, "2026-01-01T00:00:00+01:00")), "bad recorded_at"),
        (json.dumps(make_record(1, T0, corridor="TEST-B")), "file is for 'TEST-A'"),
        (json.dumps(make_record(1, T0, correction={})), "target_seq"),
        ("[" * 100_000, "not a JSON record"),
    ],
)
def test_refuses_a_line_it_would_have_to_guess_about(chain, line, message):
    with pytest.raises(LoadError, match=message):
        load(chain([line]))


def test_the_error_names_the_line(chain):
    with pytest.raises(LoadError, match=r"TEST-A\.ndjson:2: "):
        load(chain([make_record(1, T0), "nonsense"]))


@pytest.mark.parametrize("second", [1, 2])
def test_refuses_a_repeated_or_backwards_seq(chain, second):
    with pytest.raises(LoadError, match="follows 2"):
        load(chain([make_record(2, T0), make_record(second, T1)]))


def test_refuses_an_oversized_line_without_reading_it_whole(chain):
    with pytest.raises(LoadError, match="longer than"):
        load(chain([" " * (MAX_LINE + 1)]))


def test_nothing_to_count_is_an_error(tmp_path):
    with pytest.raises(LoadError, match="no records"):
        load(tmp_path)
    with pytest.raises(LoadError, match="not a directory"):
        load(tmp_path / "missing")


def test_one_empty_chain_file_is_an_error_beside_a_good_one(chain):
    root = chain([make_record(1, T0)])
    (root / "TEST-B.ndjson").write_text("")
    with pytest.raises(LoadError, match="TEST-B.ndjson: no records"):
        load(root)


def test_refuses_a_chain_under_another_corridor(tmp_path):
    d = tmp_path / "TEST-B" / "chain-0001"
    d.mkdir(parents=True)
    (d / "TEST-A.ndjson").write_text(json.dumps(make_record(1, T0)))
    with pytest.raises(LoadError, match="another corridor"):
        load(tmp_path)


json_values = st.recursive(
    st.none() | st.booleans() | st.integers() | st.floats() | st.text(),
    lambda inner: st.lists(inner) | st.dictionaries(st.text(), inner),
)


@given(st.binary() | json_values.map(lambda v: json.dumps(v).encode()))
def test_malformed_lines_raise_only_load_errors(line):
    with pytest.raises(LoadError):
        _record(line, "TEST-A")


@given(st.sampled_from(sorted(make_record(1, T0))), json_values)
def test_a_field_of_the_wrong_type_raises_only_load_errors(field, value):
    with contextlib.suppress(LoadError):
        _record(json.dumps(make_record(1, T0) | {field: value}).encode(), "TEST-A")
