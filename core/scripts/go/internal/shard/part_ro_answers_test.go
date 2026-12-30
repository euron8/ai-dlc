package shard

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// partRoConvs are the conventions files the recorded answers were taken with.
var partRoConvs = map[string]PartRoConventions{
	"absent": {},
	"empty":  {Readable: true},
	"plain": {Readable: true, Text: []byte("The canonical backend run is `pytest rebalancer/tests` or `<venv>/bin/python -m pytest -m unit`.\n" +
		"Front end, canonical: `vite-check all` then `web/bin/graph.cli test -r`; never `bash all`.\n" +
		"`git checkout -- <file>` and `npm test -- --watch` declare nothing.\n")},
	"wrapper": {Readable: true, Text: []byte("Canonical: `python3 scripts/pytest-footprint-watchdog.py --cwd <repo-root> --python <venv>/bin/python " +
		"--artifact test-results/<name>.txt -- <pytest args>`\n" +
		"or `./tools/run-all --fast --name=<a name> -- <pytest args> <more>`, over `pytest server/tests ./api/ -m \"slow or not db\"`\n" +
		"and `cd backend && pytest -m 1 'lib/x'`.\n")},
}

// partRoAsk answers one recorded question as the old library's exit number and its one line of output.
func partRoAsk(fn, arg, input string) (exit int, out string) {
	conv := partRoConvs[arg]
	yes := func(ok bool) int {
		if ok {
			return 0
		}
		return 1
	}
	switch fn {
	case "run-filter":
		ok, reason := PartRunFilter(input, conv)
		return yes(ok), reason
	case "run-span":
		return 0, PartRunSpan(input)
	case "run-shape":
		return yes(PartRunShape(input, conv)), ""
	case "no-test-run":
		return yes(PartNoTestRun(input, conv)), ""
	case "none-reason":
		return map[PartRoNone]int{PartRoNoneGiven: 0, PartRoNoneBare: 1, PartRoNoneNot: 2}[PartNoneReason(input)], ""
	case "label":
		value, found := PartLabel([]byte(input), arg)
		return yes(found), value
	}
	return -1, "no such function"
}

// partRoFill puts back the two texts a file of this tree may not hold whole.
func partRoFill(s string) string {
	return strings.NewReplacer("{SH}", "."+"sh", "{CONVENTIONS}", "docs/coding-"+"conventions."+"md").Replace(s)
}

// partRoRuled are the recorded cases whose answer was changed by a ruling, with what the shell answered (exit and
// output). record-only-diff line 626 lets every cluster of short flags through; one holding `-k` is refused here. A
// label whose value is a fence that nothing closes is not found.
var partRoRuled = map[[3]string][2]string{
	{"run-filter", "absent", "`pytest -qkfoo`"}:                     {"0", ""},
	{"label", "Canonical run:", "Canonical run:\n```\npytest -q\n"}: {"0", "pytest -q"},
}

// TestPartRoAnswers compares every answer with the one record-only-diff gave, recorded once by hand: function,
// conventions file or label, input, exit, output. The cases of partRoRuled hold the ruled answer instead.
func TestPartRoAnswers(t *testing.T) {
	data, err := os.ReadFile("testdata/part_ro/answers.tsv")
	if err != nil {
		t.Fatal(err)
	}
	seen, ruled := map[string]int{}, 0
	for i, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 5 {
			t.Fatalf("line %d has %d fields", i+1, len(f))
		}
		for k := range f {
			if f[k], err = strconv.Unquote(f[k]); err != nil {
				t.Fatalf("line %d field %d: %v", i+1, k+1, err)
			}
			f[k] = partRoFill(f[k])
		}
		exit, out := partRoAsk(f[0], f[1], f[2])
		if strconv.Itoa(exit) != f[3] || out != f[4] {
			t.Errorf("line %d: %s (%s) %q\n got %d %q\nwant %s %q", i+1, f[0], f[1], f[2], exit, out, f[3], f[4])
		}
		seen[f[0]+f[3]]++
		if shell, ok := partRoRuled[[3]string{f[0], f[1], f[2]}]; ok {
			ruled++
			if shell == [2]string{f[3], f[4]} {
				t.Errorf("line %d: listed as ruled, and holds the shell's own answer", i+1)
			}
		}
	}
	if ruled != len(partRoRuled) {
		t.Errorf("%d of %d ruled cases are recorded", ruled, len(partRoRuled))
	}
	for _, both := range []string{"run-filter0", "run-filter1", "run-shape0", "run-shape1", "no-test-run0", "no-test-run1",
		"none-reason0", "none-reason1", "none-reason2", "label0", "label1", "run-span0"} {
		if seen[both] < 3 {
			t.Errorf("%s: %d recorded answers", both, seen[both])
		}
	}
}
