package shard

import (
	"strings"
	"testing"
)

// TestPartRunFilterPairs holds each refused form beside the nearest accepted one.
func TestPartRunFilterPairs(t *testing.T) {
	const wrapper = "python3 scripts/pytest-footprint-watchdog.py --cwd . "
	for _, c := range []struct{ conv, refused, why, accepted string }{
		{"absent", "pytest -k foo", "selects tests by name (-k)", "pytest -v"},
		{"absent", "pytest --deselect=a", "deselects tests", "pytest --durations=3"},
		{"absent", "pytest --ignore t", "ignores part", "pytest --rootdir t"},
		{"absent", "pytest --lf", "last failures", "pytest --ff"},
		{"absent", "pytest -x --ff", "previous failures", "pytest -x"},
		{"absent", "pytest t/x.py::test_a", "names a file or test node", "pytest -c t/x.ini"},
		{"absent", "npx vitest run a.test.ts", "names a file", "npx vitest run a"},
		{"absent", "npm test -- src", "a path after --", "npm test -- -v"},
		{"absent", "pytest tests", "no conventions file declares it", "pytest ."},
		{"plain", "pytest -m slow", "by marker (-m slow)", "pytest -m unit"},
		{"plain", "pytest rebalancer/tests/unit", "to the path rebalancer/tests/unit", "pytest rebalancer/tests"},
		{"absent", "pytest -q && pytest -k foo", "by name", "pytest -q && pytest -v"},
		{"absent", "pytest -q && (pytest --lf)", "last failures", "pytest -q && (pytest -v)"},
		{"absent", `bash -c "ssh h 'pytest --lf'"`, "last failures", `bash -c "ssh h 'pytest -v'"`},
		{"absent", `PYTEST_ADDOPTS="--lf" pytest`, "last failures", `PYTEST_ADDOPTS="-v" pytest`},
		{"absent", "export PYTEST_ADDOPTS=--lf ; pytest", "last failures", "export PYTEST_ADDOPTS=-v ; pytest"},
		{"absent", `pytest -o "addopts=--lf"`, "last failures", `pytest -o "addopts=-q; --lf"`},
		{"absent", "pytest -o testpaths=a", "collection setting testpaths", "pytest -o cache_dir=a"},
		{"absent", "pytest > out.txt --lf", "last failures", "pytest > out.txt | tee --lf"},
		{"plain", "cd server && pytest", "to the path server", "cd rebalancer && pytest"},
		{"wrapper", wrapper + "-- --lf", "last failures", wrapper + "-- -v"},
		{"wrapper", wrapper + "--admit-only -- -v", "does not carry (--admit-only)", wrapper + "--artifact x -- -v"},
		{"wrapper", wrapper, "with no bare --", wrapper + "--"},
		{"plain", wrapper + "-- -v", "do not declare", "python3 scripts/other-watchdog.py --cwd . -- -v"},
	} {
		if ok, why := PartRunFilter("`"+c.refused+"`", partRoConvs[c.conv]); ok || !strings.Contains(why, c.why) {
			t.Errorf("%s: canonical %v, %q; want a refusal with %q", c.refused, ok, why, c.why)
		}
		if ok, why := PartRunFilter("`"+c.accepted+"`", partRoConvs[c.conv]); !ok || why != "" {
			t.Errorf("%s: refused: %s", c.accepted, why)
		}
	}
}

// TestPartRunNameCluster: a `-k` inside a cluster of short flags is refused as a plain one is, unless the
// conventions carry that cluster themselves.
func TestPartRunNameCluster(t *testing.T) {
	declares := func(span string) PartRoConventions {
		return PartRoConventions{Readable: true, Text: []byte("Canonical: `" + span + "`\n")}
	}
	const wrapper = "python3 scripts/pytest-footprint-watchdog.py --cwd . -- "
	for _, c := range []struct {
		run     string
		conv    PartRoConventions
		refused bool
	}{
		{"pytest -qkfoo", partRoConvs["absent"], true},
		{"pytest -xk foo", partRoConvs["absent"], true},
		{"pytest -vvsk foo", partRoConvs["empty"], true},
		{"pytest '-qkfoo'", partRoConvs["absent"], true},
		{"pytest -q && pytest -qkfoo", partRoConvs["absent"], true},
		{`bash -c "pytest -qkfoo"`, partRoConvs["absent"], true},
		{"PYTEST_ADDOPTS=-qkfoo pytest", partRoConvs["absent"], true},
		{`pytest -o "addopts=-qkfoo"`, partRoConvs["absent"], true},
		{"npm test -- -qkfoo", partRoConvs["absent"], false}, // no pytest command: the shell's answer
		{wrapper + "-qkfoo", partRoConvs["wrapper"], true},
		{wrapper + "-qx", partRoConvs["wrapper"], false},
		{"pytest -qx", partRoConvs["absent"], false},
		{"pytest -vv", partRoConvs["absent"], false},
		{"pytest --keep-duplicates", partRoConvs["absent"], false},
		{"pytest -rk", partRoConvs["absent"], false},    // the value of -r
		{"pytest -pkeep", partRoConvs["absent"], false}, // the value of -p
		{"pytest -qrk", partRoConvs["absent"], false},
		{"go test -skip=TestSlow ./...", partRoConvs["absent"], false},
		{"pytest -qkfoo", declares("pytest -qkfoo"), false},
		{"pytest -xk foo", declares("pytest -xk foo"), false},
		{"pytest -qkbar", declares("pytest -qkfoo"), true},
		{"pytest -q && pytest -qkfoo", declares("pytest -q && pytest -qkfoo"), false},
		{`bash -c "pytest -qkfoo"`, declares(`bash -c "pytest -qkfoo"`), false},
		{"make -sk test", declares("make -sk test"), false},
	} {
		ok, why := PartRunFilter("`"+c.run+"`", c.conv)
		if c.refused && (ok || why != "selects tests by name (-k)") || !c.refused && (!ok || why != "") {
			t.Errorf("%s: canonical %v, %q; want refused %v", c.run, ok, why, c.refused)
		}
	}
}

// TestPartRunConventions: no file, an empty file and a file holding a NUL are three things.
func TestPartRunConventions(t *testing.T) {
	broken := PartRoConventions{Readable: true, Text: append([]byte("`pytest -m unit`\n"), 0)}
	for _, c := range []struct {
		name string
		conv PartRoConventions
		want bool
	}{{"absent", PartRoConventions{}, true}, {"empty", partRoConvs["empty"], false}, {"declares it", partRoConvs["plain"], true}, {"holds a NUL", broken, false}} {
		if ok, _ := PartRunFilter("`pytest -m unit`", c.conv); ok != c.want {
			t.Errorf("%s: canonical %v", c.name, ok)
		}
	}
}

// TestPartRoZero: nothing accepts on an answer nobody filled in.
func TestPartRoZero(t *testing.T) {
	var record PartRo
	var none PartRoNone
	if record.Answer == PartRoYes || record.Answer == PartRoNo || none != PartRoNoneBare {
		t.Errorf("zero answers %v and %v", record.Answer, none)
	}
}
