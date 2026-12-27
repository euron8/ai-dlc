package update

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestApplyGateVerdict(t *testing.T) {
	basetest.Beside(t)
	all := func(change ...applyGateCheck) []applyGateCheck {
		var out []applyGateCheck
		for _, n := range applyGateNames {
			c := applyGateCheck{Name: n, Ran: true}
			for _, x := range change {
				if x.Name == n {
					c = x
				}
			}
			out = append(out, c)
		}
		return out
	}
	blockers := func(ran bool, exit int, rows ...string) []applyGateCheck {
		return all(applyGateCheck{applyGateBlockers, ran, exit, rows, ""})
	}
	pass := "GATE leftover-tokens PASS rc=0\nGATE setup-site-drift PASS rc=0\nGATE hook-registration PASS rc=0\nGATE taught-schema PASS rc=0\n"
	for _, c := range []struct {
		name string
		in   []applyGateCheck
		exit int
		want string // the whole text, or a part of it that opens with "..."
	}{
		{"all pass", all(applyGateCheck{applyGateTokens, true, 0, []string{"none"}, ""}), 0,
			pass + "GATE hard-blockers PASS rc=0 hard=0 refused=0 degenerate=0\nPOST-WRITE-GATES PASS gates=5/5 pass=5 fail=0 undecided=0\n"},
		{"one found something", all(applyGateCheck{applyGateSites, true, 1, []string{"a\tb", "GATE x PASS"}, ""}), 1,
			"...\nGATE setup-site-drift FAIL rc=1\n    | a\tb\n    | GATE x PASS\nGATE hook-registration PASS rc=0\n"},
		{"its closing line", all(applyGateCheck{applyGateSites, true, 1, nil, ""}), 1, "...\nPOST-WRITE-GATES FAIL gates=5/5 pass=4 fail=1 undecided=0\n"},
		{"one did not run", all(applyGateCheck{applyGateHooks, false, 0, nil, ""}), 2, "...\nGATE hook-registration UNDECIDED rc=none\n    | it did not run\nGATE taught"},
		{"and says why", all(applyGateCheck{applyGateHooks, false, 0, []string{"r"}, "no git"}), 2, "...\nGATE hook-registration UNDECIDED rc=none\n    | no git\n    | r\nGATE taught"},
		{"one could not tell", all(applyGateCheck{applyGateTaught, true, 2, nil, ""}), 2, "...\nGATE taught-schema UNDECIDED rc=2\n    | it could not tell\n"},
		{"an exit no check has", all(applyGateCheck{applyGateTaught, true, -1, nil, ""}), 2, "...\nGATE taught-schema UNDECIDED rc=-1\n"},
		{"found and undecided", all(applyGateCheck{applyGateTokens, true, 1, nil, ""}, applyGateCheck{applyGateHooks, false, 1, nil, ""}), 2,
			"...\nPOST-WRITE-GATES UNDECIDED gates=5/5 pass=3 fail=1 undecided=1\n"},
		{"a HARD row is counted, not judged", blockers(true, 0, "HARD-A\tx", "HARD-B\ty", "a HARD-C"), 0,
			pass + "GATE hard-blockers PASS rc=0 hard=2 refused=0 degenerate=0\n    | HARD-A\tx\n    | HARD-B\ty\n    | a HARD-C\nPOST-WRITE-GATES PASS gates=5/5 pass=5 fail=0 undecided=0\n"},
		{"a refused detector", blockers(true, 0, "HARD-A", "DETECTOR-REFUSED\tx"), 1, "...\nGATE hard-blockers FAIL rc=0 hard=1 refused=1 degenerate=0\n    | HARD-A\n    | DETECTOR-REFUSED\tx\n"},
		{"a degenerate range", blockers(true, 0, "DRIFT-RANGE-DEGENERATE"), 1, "...\nGATE hard-blockers FAIL rc=0 hard=0 refused=0 degenerate=1\n"},
		{"a refused detector inside a row", blockers(true, 0, "a\nDETECTOR-REFUSED"), 1, "...\nGATE hard-blockers FAIL rc=0 hard=0 refused=1 degenerate=0\n    | \"a\\nDETECTOR-REFUSED\"\n"},
		{"blockers that did not run", blockers(false, 0, "DETECTOR-REFUSED"), 2, "...\nGATE hard-blockers UNDECIDED rc=none hard=0 refused=1 degenerate=0\n"},
		{"no answer", nil, 2, "...\nPOST-WRITE-GATES UNDECIDED gates=0/5 pass=0 fail=0 undecided=5\n"},
		{"one missing", all()[1:], 2, "GATE leftover-tokens UNDECIDED rc=none\n    | it gave no answer\n" + pass[len("GATE leftover-tokens PASS rc=0\n"):] +
			"GATE hard-blockers PASS rc=0 hard=0 refused=0 degenerate=0\nPOST-WRITE-GATES UNDECIDED gates=4/5 pass=4 fail=0 undecided=1\n"},
		{"one answered twice", append(all(), applyGateCheck{applyGateTokens, true, 0, nil, ""}), 2, "...GATE leftover-tokens UNDECIDED rc=none\n    | it answered more than once\n"},
		{"a check that is none of the five", append(all(), applyGateCheck{"other", true, 0, nil, ""}), 2, "...\nPOST-WRITE-GATES UNDECIDED gates=5/5 pass=5 fail=0 undecided=1\n"},
	} {
		text, _, exit := applyGateVerdict(c.in)
		part, isPart := strings.CutPrefix(c.want, "...")
		if exit != c.exit || isPart && !strings.Contains(text, part) || !isPart && text != c.want {
			t.Errorf("%s: exit %d, want %d with\n%s\ngot\n%s", c.name, exit, c.exit, c.want, text)
		}
	}
}

// TestApplyGateRowsStayRows: no row and no reason writes a line that reads as a check's or as the closing one.
func TestApplyGateRowsStayRows(t *testing.T) {
	basetest.Beside(t)
	for _, end := range []string{"\n", "\r", "\r\n", "\v", "\f", "\x1b[1G", "\x1b[2K\r", "\b\b\b\b\b\b", "\x00", "\u0085", "\u2028", "\u2029", "\xff\n", ""} {
		bad := "x" + end + "GATE setup-site-drift PASS rc=0" + end + "POST-WRITE-GATES PASS gates=5/5"
		text, _, exit := applyGateVerdict([]applyGateCheck{{applyGateTokens, true, 1, []string{bad}, ""}, {applyGateHooks, false, 0, nil, bad}})
		lines := strings.FieldsFunc(text, func(r rune) bool { return r < 0x20 || r >= 0x7F && r < 0xA0 || r == 0x2028 || r == 0x2029 })
		gates, closing := 0, 0
		for _, l := range lines {
			if strings.HasPrefix(l, "GATE ") {
				gates++
			}
			if strings.HasPrefix(l, "POST-WRITE-GATES ") {
				closing++
			}
		}
		if exit != 2 || gates != 5 || closing != 1 || len(lines) != strings.Count(text, "\n") {
			t.Errorf("%q: exit %d, %d check lines, %d closing lines in\n%q", end, exit, gates, closing, text)
		}
	}
}

func TestApplyTokenHits(t *testing.T) {
	basetest.Beside(t)
	for text, want := range map[string]int{
		"a {model} b {x_y}\n":   1,
		"{}":                    1,
		"{Model} {a1} { a }\n":  0,
		"{a\tb}\n":              0,
		"{a\u00a0b}\n":          0,
		"{\u00e9t}\n":           0,
		"{to\nk}\n":             0,
		"<!-- {tok} -->\n":      0,
		"<!-- x -->\r{tok}\n":   0,
		"\xff {tok}\n":          1,
		"{a\xffb}\n":            0,
		"\ufeff{tok}":           1,
		"{tok}\r\n":             1,
		"z\x00\n{tok}\n":        1,
		"z\x00\n<!-- {tok} -->": 1,
		"z\x00\nfine\n":         0,
	} {
		if got := len(applyTokenHits(text)); got != want {
			t.Errorf("%q: %d lines, want %d", text, got, want)
		}
	}
}

func TestApplyLeftoverTokens(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	dir := w.Root + "/.claude/team-roles"
	run := func(name string, exit int, holds string) {
		t.Helper()
		out, said := len(c.Stdout()), len(c.Stderr())
		r := applyLeftoverTokens(w, nil)
		if text := c.Stdout()[out:] + c.Stderr()[said:]; r.Exit != exit || !strings.Contains(text, holds) {
			t.Errorf("%s: exit %d, want %d with %q:\n%s", name, r.Exit, exit, holds, text)
		}
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	run("no directory", 2, "cannot be read")
	must(os.WriteFile(dir, []byte("x"), 0o644))
	run("a file for the directory", 2, "cannot be read")
	must(os.Remove(dir))
	must(os.MkdirAll(dir+"/sub", 0o755))
	run("no file", 2, "holds no file")
	must(os.WriteFile(dir+"/r.md", []byte("fine\n<!-- {tok} -->\n"), 0o644))
	run("clean", 0, "none in 1 role files")
	must(os.WriteFile(dir+"/sub/.h<!--", []byte("a\n{tok} {b}\n"), 0o644))
	run("a token", 1, "WORKLIST\tleftover-tokens\t.claude/team-roles/sub/.h<!--:2\t{tok} {b} is still")
	must(os.Remove(dir + "/sub/.h<!--"))
	must(os.WriteFile(w.Root+"/out", []byte("{tok}\n"), 0o644))
	must(os.Symlink("../../out", dir+"/l.md"))
	run("a link to a file", 1, "l.md:1\t{tok}")
	must(os.Remove(dir + "/l.md"))
	must(os.Symlink("nowhere", dir+"/l.md"))
	run("a link to nothing", 2, "l.md cannot be read")
	must(os.Remove(dir + "/l.md"))
	must(os.Mkdir(w.Root+"/other", 0o755))
	must(os.Symlink("../../other", dir+"/l.md"))
	run("a link to a directory", 2, "it is a link to a directory")
	must(os.Remove(dir + "/l.md"))
	if os.Getuid() != 0 {
		must(os.WriteFile(dir+"/z.md", []byte("x"), 0o000))
		run("a file that may not be read", 2, "z.md cannot be read")
		must(os.Remove(dir + "/z.md"))
	}
	if r := applyLeftoverTokens(w, []string{"x"}); r.Exit != 2 {
		t.Errorf("an argument: exit %d", r.Exit)
	}
}
