package checks

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// adjudSeriesPass is one pass of a series: its hour, its series id and the ids that failed.
type adjudSeriesPass struct {
	hour   int
	series string
	fails  string
}

func adjudHour(h int) string { return fmt.Sprintf("planning-20300102T%02d0000Z", h) }

func (a adjudTree) passes(passes ...adjudSeriesPass) {
	a.t.Helper()
	os.RemoveAll(record.AdjudDir(a.w))
	os.MkdirAll(record.AdjudDir(a.w), 0o755)
	for _, p := range passes {
		a.verdict(adjudHour(p.hour), adjudVerdictText(adjudHour(p.hour), p.series, adjudFailed(strings.FieldsFunc(p.fails, adjudBlank)...)))
	}
}

func TestAdjudSeriesStall(t *testing.T) {
	a := newAdjudTree(t)
	dir := record.AdjudDir(a.w)
	s1, s2 := "planning-s4-A", "planning-s4-B"
	for _, k := range []struct {
		name   string
		passes []adjudSeriesPass
		says   string // "" passes
	}{
		{"two failures", []adjudSeriesPass{{1, s1, "5"}, {2, s1, "5"}}, ""},
		{"three", []adjudSeriesPass{{1, s1, "5"}, {2, s1, "5"}, {3, s1, "5"}}, "STALLED: check 5"},
		{"three checks in turn", []adjudSeriesPass{{1, s1, "5"}, {2, s1, "6"}, {3, s1, "7"}}, ""},
		{"a pass between", []adjudSeriesPass{{1, s1, "5"}, {2, s1, "5"}, {3, s1, "6"}, {4, s1, "5"}}, ""},
		{"three over two series", []adjudSeriesPass{{1, s1, "5"}, {2, s1, "5"}, {3, s2, "5"}}, "SPLIT SERIES: check 5"},
		{"over two, repaired between", []adjudSeriesPass{{1, s1, "5"}, {2, s1, "6"}, {3, s2, "5"}, {4, s2, "5"}}, ""},
		{"two series that overlap", []adjudSeriesPass{{1, s1, "5"}, {2, s2, "5"}, {3, s1, "5"}}, ""},
	} {
		a.passes(k.passes...)
		r := a.run("series", dir)
		if k.says == "" {
			if r.Exit != 0 || r.Status != "" || r.Values["outcome"] != "pass" {
				t.Errorf("%s: %+v", k.name, r)
			}
			continue
		}
		if r.Exit != 1 || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Text, k.says) || r.Values["outcome"] != "blocked" {
			t.Errorf("%s: %+v", k.name, r)
		}
	}
}

func TestAdjudSeriesPlacing(t *testing.T) {
	a := newAdjudTree(t)
	dir := record.AdjudDir(a.w)
	id := "planning-s4-A"
	edit := func(h int, old, new string) func() {
		return func() {
			text := adjudVerdictText(adjudHour(h), id, nil)
			if out := strings.Replace(text, old, new, 1); out != text {
				a.verdict(adjudHour(h), out)
				return
			}
			t.Fatalf("%q changes nothing", old)
		}
	}
	noID := `"gate_series_id":"` + id + `",`
	two := []adjudSeriesPass{{2, id, ""}, {4, id, ""}}
	for _, k := range []struct {
		name   string
		passes []adjudSeriesPass
		do     func()
		args   []string
		exit   int
		says   string
	}{
		{"nothing", nil, nil, nil, 0, "EXAMINED NOTHING"},
		{"no such directory", two, nil, []string{dir + "/none"}, 2, "cannot be read"},
		{"another sprint", two, nil, []string{"--sprint", "5", dir}, 0, "EXAMINED NOTHING"},
		{"this sprint", two, nil, []string{dir, "--sprint", "4"}, 0, "2 passes of sprint 4"},
		{"a file, and the directory", two, nil, []string{dir + "/" + adjudHour(2) + ".verdict.json", dir}, 0, "2 passes"},
		{"json that is no verdict", two, func() { a.putAbs(dir+"/x.json", "{}") }, nil, 2, "not a verdict"},
		{"json that is cut", two, func() { a.putAbs(dir+"/sub/x.json", "{") }, nil, 2, "cannot be counted"},
		{"a nonce twice", two, func() {
			a.putAbs(dir+"/copy.json", adjudVerdictText(adjudHour(2), id, nil))
		}, nil, 1, "two passes with the nonce"},
		{"two gate types", two, func() {
			n := "story-20300102T030000Z"
			a.verdict(n, strings.Replace(adjudVerdictText(n, id, nil), `"gate_type":"planning"`, `"gate_type":"story"`, 1))
		}, nil, 1, "spans the gate types"},
		{"a nonce out of form", two, edit(3, `"gate_nonce":"`+adjudHour(3), `"gate_nonce":"`+adjudHour(3)+"-x"), nil, 1, "in order"},
		{"a nonce of another gate type", two, edit(3, `"gate_nonce":"planning`, `"gate_nonce":"story`), nil, 1, "in order"},
		{"no nonce", two, edit(3, `"gate_nonce"`, `"nonce"`), nil, 1, "cannot be placed"},
		{"an id that is a number", two, edit(3, `"gate_series_id":"`+id+`"`, `"gate_series_id":4`), nil, 1, "must be text"},
		{"an id with no sprint", two, edit(3, id, "planning-A"), []string{"--sprint", "4", dir}, 1, "holds no -s<N>- field"},
		{"no id, older than the series", two, edit(1, noID, ""), nil, 0, "2 passes"},
		{"no id, since the series", two, edit(3, noID, ""), nil, 1, "lost its id"},
		{"no id, since another sprint's series", two, edit(3, noID, ""), []string{"--sprint", "5", dir}, 1, "lost its id"},
		{"no id and no nonce, older", two, edit(1, noID+`"gate_nonce":"`+adjudHour(1), `"gate_nonce":"x`), []string{"--sprint", "4", dir}, 1, "does not show it older"},
		{"no id and no nonce, in every sprint", two, edit(1, noID+`"gate_nonce":"`+adjudHour(1), `"gate_nonce":"x`), nil, 1, "in order"},
		{"a row that cannot be read", two, edit(3, `"check_id":"5"`, `"check_id":5`), nil, 1, "verdicts[1]"},
		{"a word that is none", two, edit(3, `"PASS"`, `"fail"`), nil, 1, "verdicts[0]"},
		{"no rows", two, edit(3, `"verdicts":[`, `"rows":[`), nil, 1, "not a list"},
	} {
		a.passes(k.passes...)
		if k.do != nil {
			k.do()
		}
		args := k.args
		if args == nil {
			args = []string{dir}
		}
		r := a.run("series", args...)
		a.want(r, k.exit, k.says)
		if t.Failed() {
			t.Fatalf("at: %s", k.name)
		}
		if (r.Status == "SKIP" && r.Reason == "empty") != (k.says == "EXAMINED NOTHING") {
			t.Errorf("%s: status %q", k.name, r.Status)
		}
	}
	old := strings.Replace(adjudVerdictText("x", id, nil), noID, "", 1)
	a.passes(two...)
	a.putAbs(dir+"/x.json", strings.Replace(old, "2030-01-02T03:03:00Z", "2029-01-02T03:03:00Z", 1))
	a.want(a.run("series", "--sprint", "4", dir), 0, "made before every series")
	for _, args := range [][]string{{"--sprint", "4"}, {dir, "--sprint"}, {"--sprint", "04", dir}, {"--sprint", "4", "--sprint", "4", dir}, {"--sprnt", dir}} {
		a.want(a.run("series", args...), 2, "usage")
	}
}

func TestAdjudSeriesWaived(t *testing.T) {
	a := newAdjudTree(t)
	a.put(suppressLedger, "")
	dir := record.AdjudDir(a.w)
	id := "planning-s4-A"
	a.passes(adjudSeriesPass{1, id, "5"}, adjudSeriesPass{2, id, "5"})
	a.verdict(adjudHour(3), adjudVerdictText(adjudHour(3), id, map[string]string{"5": adjudRowText("5", "FAIL_WAIVED", "S4 five")}))
	a.want(a.run("series", dir), 1, "STALLED")
	a.put(suppressEsc, adjudEntry("S4 five", "OVERRIDDEN", "5", `"`+adjudQuote+`" 2030-01-02T02:00:00Z`))
	a.want(a.run("series", dir), 0, "PASS") // and a waived check is no repair, so no record is owed
	a.put(suppressEsc, adjudEntry("S5 five", "OVERRIDDEN", "5", `"`+adjudQuote+`" 2030-01-02T02:00:00Z`))
	a.want(a.run("series", dir), 1, "STALLED")
}

func TestAdjudSeriesRepairs(t *testing.T) {
	a := newAdjudTree(t)
	dir := record.AdjudDir(a.w)
	id := "planning-s4-A"
	a.passes(adjudSeriesPass{1, id, "5 6"}, adjudSeriesPass{2, id, "5"})
	planning := record.OutputDir(a.w) + "/planning-artifacts/"
	want := planning + "s4/gate-planning-repair-p1.md"
	a.want(a.run("series", dir), 1, "MISSING REPAIR RECORD")
	a.putAbs(want, "disposition: x\nedit: y\nderivation: z\n")
	a.want(a.run("series", dir), 0, "PASS")
	for _, k := range []struct {
		name, text string
		exit       int
	}{
		{"dashes and marks", "- **disposition:** x\n  `edit`: y\n_derivation:_ z\n", 0},
		{"no line end, a line that is not UTF-8 and one with a NUL beside the three", "\xff\n\x00\ndisposition: x\nedit: y\nderivation: z", 0},
		{"three marks on a side", "***disposition:*** x\nedit: y\nderivation: z\n", 1},
		{"a word before the label", "the disposition: x\nedit: y\nderivation: z\n", 1},
		{"a capital letter", "Disposition: x\nedit: y\nderivation: z\n", 1},
		{"a blank before the colon", "disposition: x\nedit : y\nderivation: z\n", 1},
		{"a no-break space before the label", "disposition: x\n\u00a0edit: y\nderivation: z\n", 1},
		{"a heading", "disposition: x\nedit: y\n### Derivation 1\n", 1},
		{"a byte that is not UTF-8 right after the colon", "disposition: x\nedit:\xff y\nderivation: z\n", 1},
		{"a letter outside ASCII right after the colon", "disposition: x\nedit:\u00e9 y\nderivation: z\n", 0},
		{"a label inside another line", "disposition: x edit: y derivation: z\n", 1},
	} {
		a.putAbs(want, k.text)
		says := map[int]string{0: "PASS", 1: "UNSTRUCTURED REPAIR RECORD"}[k.exit]
		a.want(a.run("series", dir), k.exit, says)
		if t.Failed() {
			t.Fatalf("at: %s", k.name)
		}
	}
	for _, left := range []string{"edit: y\nderivation: z\n", "disposition: x\nderivation: z\n", "disposition: x\nedit: y\n"} {
		a.putAbs(want, left)
		a.want(a.run("series", dir), 1, "UNSTRUCTURED REPAIR RECORD")
	}
	// A record that lacks a field does not hide a whole one.
	other := planning + "s4/gate-planning-resolution-p1.md"
	a.putAbs(other, "disposition: x\nedit: y\nderivation: z\n")
	a.want(a.run("series", dir), 0, "PASS")
	a.drop(other)
	if err := os.Chmod(want, 0); err != nil {
		t.Fatal(err)
	}
	a.want(a.run("series", dir), 2, "permission denied")
	if err := os.Chmod(want, 0o644); err != nil {
		t.Fatal(err)
	}
	a.putAbs(want, "")
	a.want(a.run("series", dir), 1, "MISSING REPAIR RECORD")
	a.putAbs(want, "disposition: x\nedit: y\nderivation: z\n")
	// The directory the records are looked for in is told by the path the verdicts were named by.
	link := a.w.Root + "/elsewhere"
	if err := errors.Join(os.MkdirAll(link, 0o755), os.Symlink(dir, link+"/gate-adjudication"), os.Symlink(a.w.Root, a.w.Root+"/alias")); err != nil {
		t.Fatal(err)
	}
	rel := strings.TrimPrefix(dir, a.w.Root+"/")
	for _, k := range []struct {
		cwd, path string
		exit      int
	}{
		{a.w.Root, rel, 0}, {a.w.Root, "./" + rel + "//", 0}, {a.w.Root, "alias/" + rel, 0}, {a.w.Root, a.w.Root + "/alias/" + rel, 0},
		{a.w.Root, rel + "/" + adjudHour(1) + record.AdjudVerdictSuffix + " " + rel + "/" + adjudHour(2) + record.AdjudVerdictSuffix, 0},
		{record.OutputDir(a.w), "gate-adjudication", 0}, {record.OutputDir(a.w), "../" + rel, 0},
		{a.w.Root, link + "/gate-adjudication", 2}, {a.w.Root, "elsewhere/gate-adjudication", 2},
		{dir, ".", 2}, {dir, "./", 2}, {dir + "/..", "gate-adjudication/../gate-adjudication", 0},
	} {
		b := a
		b.w.Cwd, b.w.FS = k.cwd, base.OSFS(k.cwd)
		says := map[int]string{0: "PASS", 2: "cannot be told from the path"}[k.exit]
		b.want(b.run("series", strings.Split(k.path, " ")...), k.exit, says)
		if t.Failed() {
			t.Fatalf("from %s: %s", k.cwd, k.path)
		}
	}
	a.drop(want)
	whole := "disposition: x\nedit: y\nderivation: z\n"
	for name, exit := range map[string]int{"s4/gate-planning-resolution-p1.md": 0, "s4/gate-story-repair-p1.md": 0, "s4/plan-repair-p1.md": 1,
		"s4/gate-planning-repair-p2.md": 1, "s4/gate-planning-repair-p11.md": 1, "gate-planning-repair-p1.md": 1, ".s4/gate-planning-repair-p1.md": 1} {
		a.putAbs(planning+name, whole)
		if r := a.run("series", dir); r.Exit != exit {
			t.Errorf("%s: %+v", name, r)
		}
		a.drop(planning + name)
	}
	a.passes(adjudSeriesPass{1, id, "5"}, adjudSeriesPass{2, id, "6"})
	a.want(a.run("series", dir), 0, "PASS") // as many failed
	// A pass that could not be placed may stand between the two.
	a.passes(adjudSeriesPass{1, id, "5 6"}, adjudSeriesPass{3, id, "5"})
	a.verdict(adjudHour(2), adjudVerdictText("planning-x", id, nil))
	if r := a.run("series", dir); r.Exit != 1 || len(r.Findings) != 1 || strings.Contains(r.Findings[0].Text, "REPAIR") {
		t.Errorf("a series that lost a pass: %+v", r)
	}
}

// Each repair owes its own record, and what cannot be looked at is never a missing record.
func TestAdjudSeriesRepairsOwed(t *testing.T) {
	a := newAdjudTree(t)
	dir := record.AdjudDir(a.w)
	id := "planning-s4-A"
	a.passes(adjudSeriesPass{1, id, "5 6 7"}, adjudSeriesPass{2, id, "5 6"}, adjudSeriesPass{3, id, "7"})
	planning := record.OutputDir(a.w) + "/planning-artifacts"
	s4 := planning + "/s4"
	whole := "disposition: x\nedit: y\nderivation: z\n"
	a.putAbs(s4+"/gate-planning-repair-p1.md", whole)
	r := a.run("series", dir)
	a.want(r, 1, "MISSING REPAIR RECORD")
	if len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Text, "gate-planning-repair-p2.md") {
		t.Errorf("the second record is missing: %+v", r.Findings)
	}
	a.putAbs(s4+"/gate-planning-repair-p2.md", "disposition: x\nedit: y\n")
	a.want(a.run("series", dir), 1, "UNSTRUCTURED REPAIR RECORD")
	a.putAbs(s4+"/gate-planning-repair-p2.md", whole)
	a.want(a.run("series", dir), 0, "PASS")
	a.drop(s4 + "/gate-planning-repair-p1.md")
	a.putAbs(s4+"/gate-planning-resolution-p1.md", whole)
	none := a.w.Root + "/none"
	if err := errors.Join(os.Symlink(none, s4+"/gate-planning-repair-p1.md"), os.Symlink(none, planning+"/s5")); err != nil {
		t.Fatal(err)
	}
	a.want(a.run("series", dir), 0, "PASS") // a link to nothing is no record and no sprint

	// The names of a directory that may be listed but not entered are there, and nothing behind them can be looked at.
	for _, shut := range []string{s4, planning} {
		if err := os.Chmod(shut, 0o444); err != nil {
			t.Fatal(err)
		}
		r := a.run("series", dir)
		if err := os.Chmod(shut, 0o755); err != nil {
			t.Fatal(err)
		}
		a.want(r, 2, "permission denied")
	}

	// The part of the path that leads to the tree is a pattern to the program this replaces.
	for _, k := range []struct {
		name string
		exit int
	}{{"p1", 0}, {"p[1]", 2}, {"p*q", 2}, {"p?q", 2}, {"p]1", 0}} {
		if err := os.Symlink(a.w.Root, a.w.Root+"/"+k.name); err != nil {
			t.Fatal(err)
		}
		says := map[int]string{0: "PASS", 2: "in the part that leads to its tree"}[k.exit]
		a.want(a.run("series", k.name+strings.TrimPrefix(dir, a.w.Root)), k.exit, says)
	}
}
