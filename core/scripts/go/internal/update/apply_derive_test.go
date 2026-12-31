package update

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// applyDeriveShort is each row as its kind's first letter, its code and its subject, a line for each. Every row and
// decision must be one that can be printed.
func applyDeriveShort(t *testing.T, rows []ApplyRow, decisions []ApplyDecision) string {
	t.Helper()
	var out []string
	for _, r := range rows {
		line, err := ApplyRowLine(r)
		if err != nil || r.Advisory {
			t.Errorf("row %+v: %v", r, err)
		}
		if strings.Contains(line, "."+"sh") || strings.Contains(line, "<dist>") {
			t.Errorf("a row names a script or a place to fill in: %s", line)
		}
		out = append(out, r.Kind[:1]+" "+r.Code+" "+r.Subject)
	}
	for _, d := range decisions {
		if _, err := ApplyDecisionLine(d); err != nil {
			t.Error(err)
		}
		out = append(out, "= "+d.Path+" "+d.Digest)
	}
	return strings.Join(out, "\n")
}

func TestApplyDeriveJudge(t *testing.T) {
	basetest.Beside(t)
	const (
		out      = record.OutputName + "/"
		logged   = "N reconcile-log-name " + out + "ai-dlc-update/L.md"
		differs  = "D artifact-derivations-differential " + out
		moved    = "W artifact-derivations " + out
		fine     = "VERDICT\tnone-broken\tx\n"
		summary  = "INFO\tsummary\t3 derivations\n" + fine
		failed   = "INFO\tsummary\t3 derivations\nVERDICT\tnewly-failing\tx\n"
		summed   = "N derivation-summary " + out
		broken   = "NEWLY-FAILING\ta.md:3\tbase=ok consumer=STALE  $ x\n"
		unfilled = "UNASSESSABLE\tr.md:9\t" + applyDeriveUnfilled + "\n"
	)
	none := ClassifyJoined{Listed: 2, Read: 2}
	hits := ClassifyJoined{Moved: []string{"scripts/m"}, Files: []string{"a.md", "/p/b.md"}, Listed: 2, Read: 2, Hits: 4}
	unscoped := ClassifyJoined{Moved: hits.Moved, Listed: 2, Read: 2, Hits: 4, Unscoped: "no sprint"}
	for _, c := range []struct {
		name   string
		joined ClassifyJoined
		exit   int
		out    string
		want   string
		detail string // in the last row
	}{
		{"measured, nothing named", none, 0, summary, summed, "3 derivations"},
		{"measured, some named", hits, 0, summary, summed + "\nN artifact-derivations-measured " + out, "4 recorded derivation(s) in 2 file(s)"},
		{"the tree did not move", hits, 0, "INFO\tunmoved\tsame\n" + fine, "N derivation-info-unmoved " + out + "\nN artifact-derivations-measured " + out, ""},
		{"no file holds a derivation", none, 0, "INFO\tjoin\tnone\n" + fine, "N derivation-info-join " + out, "none"},
		{"no file holds one, and the search found some", hits, 0, "INFO\tjoin\tnone\n" + fine, "N derivation-info-join " + out + "\n" + differs + "\n" + moved, ""},
		{"exit 0 and silence", none, 0, "", differs, "ended with 0 and did not say what it measured: noise on stderr"},
		{"exit 0 and another INFO", none, 0, "INFO\tout-of-scope\t1\n", "N derivation-info-out-of-scope " + out + "\n" + differs, ""},
		{"a verdict inside a line", none, 0, "x VERDICT\tnone-broken\tb\n", differs, ""},
		{"exit 0 with a broken one", none, 0, broken + summary, summed + "\n" + differs, "named a derivation that is"},
		{"exit 0 with a refusal", none, 0, "REFUSED\tx\ty\n" + summary, summed + "\n" + differs, "refused: x: y"},
		{"broken", none, 1, broken + "NEWLY-FAILING\t\td\n" + failed, summed + "\nW artifact-derivations-owed " + out, "a.md:3, (a row without a name). Each held"},
		{"broken and named: one row", hits, 1, broken + failed, summed + "\n" + moved, "THIS RUN FOUND the derivation(s) this pull broke: a.md:3."},
		{"exit 1 and nothing named", none, 1, failed, summed + "\n" + differs, "do not bear that out: noise on stderr"},
		{"exit 1 and the other verdict", none, 1, broken + summary, summed + "\n" + differs, "do not bear that out"},
		{"exit 0 and the other verdict", none, 0, failed, summed + "\n" + differs, "did not say what it measured"},
		{"two verdicts", none, 0, summary + fine, summed + "\n" + differs, ""},
		{"a row after the verdict", none, 0, fine + "INFO\tx\ty\n", "N derivation-info-x " + out + "\n" + differs, ""},
		{"exit 1 and a refusal", none, 1, broken + "REFUSED\tx\ty\n", differs, "refused: x: y"},
		{"refused", none, 2, "REFUSED\tvalidator\ta\tb\n", differs, "refused: validator: a b. "},
		{"refused, some named", hits, 2, "REFUSED\tjoin\tj\n", differs + "\n" + moved, "judge it by hand."},
		{"refused for its base tree", none, 2, "REFUSED\tbase-root\tr\n", differs, "--log-name L.md --base-root '<dir>'`, where"},
		{"refused for the scope", none, 2, "REFUSED\tscope\ts\n", differs, "scope: s"},
		{"the scope is unknown: one row", unscoped, 2, "REFUSED\tscope\ts\n", "", ""},
		{"the scope is unknown, refused for more", unscoped, 2, "REFUSED\tjoin\ts\n", differs, ""},
		{"a scope refusal with another exit", unscoped, 3, "REFUSED\tscope\ts\n", differs, ""},
		{"exit 2 without a word", none, 2, "", differs, "ended with 2 and gave no reason: noise on stderr"},
		{"an exit that is none", none, 7, broken + summary, summed + "\n" + differs, "ended with 7"},
		{"not UTF-8", none, 0, summary + "NOTE\t\xff\tx\n", differs, "not UTF-8"},
		{"a NUL", none, 0, summary + "\x00", differs, "not UTF-8"},
		{"a row cut short", none, 0, summary + "NOTE\tx\n", differs, "cut short"},
		{"notes, tabs, an empty key, shifts", none, 0, "NOTE\t\ta\tb\nNOTE\tx y\tz\r\nNOTE\tk:1\tline-shift: 1\nNOTE\tk:2\tline-shift: 2\nLINE-SHIFTED\tk:1\tx\n" + summary,
			"N derivation-note \nN derivation-note x y\n" + summed + "\nN derivation-line-shift " + out, "2 derivation(s): only"},
		{"a name with a control character", none, 0, "NOTE\ta\x1bb\tx\n" + summary, "N derivation-note \"a\\x1bb\"\n" + summed, ""},
		{"a refused one that names a changed path", hits, 0, "UNASSESSABLE\ta.md:1\tbase=GRAMMAR\t$ cat scripts/m | x\nUNASSESSABLE\tb.md:2\tbase=GRAMMAR  $ cat scripts/m\n" + summary,
			"N derivation-unassessable a.md:1\nN derivation-unassessable b.md:2\n" + summed + "\n" + moved, "refused: a.md:1, b.md:2. Judge"},
		{"refused ones of no concern", hits, 0, "UNASSESSABLE\ta.md:1\tx  $ cat other\nUNASSESSABLE\tc.md:1\tx  $ cat scripts/m\n" + summary,
			"N derivation-unassessable a.md:1\nN derivation-unassessable c.md:1\n" + summed + "\nN artifact-derivations-measured " + out, ""},
		{"an unfilled example, ignored", none, 0, unfilled + summary, "N derivation-placeholder-ignored r.md:9\n" + summed + "\n= r.md:9 D1", ""},
		{"an unfilled example, not ignored", none, 0, strings.Replace(unfilled, "r.md", "s.md", 1) + summary, "N derivation-unassessable s.md:9\n" + summed, ""},
		{"nearly an unfilled example", none, 0, strings.Replace(unfilled, "command>", "command> ", 1) + summary, "N derivation-unassessable r.md:9\n" + summed, ""},
	} {
		ask := applyDeriveAsk{Dist: "/d x", Root: "/p", Base: "B", Theirs: "T", Log: "L.md"}
		rows, decisions := applyDeriveJudge(ask, c.joined, applyDeriveSaid{Exit: c.exit, Stdout: []byte(c.out), Stderr: []byte("\nnoise on stderr\n")}, map[string]string{"r.md": "D1"})
		want := logged
		if c.joined.Unscoped != "" {
			want = "D artifact-derivations-unscoped " + out + "\n" + want
		}
		if c.want != "" {
			want += "\n" + c.want
		}
		if got := applyDeriveShort(t, rows, decisions); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", c.name, got, want)
			continue
		}
		last := rows[len(rows)-1].Detail
		if !strings.Contains(last, c.detail) {
			t.Errorf("%s: %q does not hold %q", c.name, last, c.detail)
		}
		if strings.HasSuffix(c.want, differs) && !strings.Contains(last, NextProgram+" differential derivation --dist '/d x' --base B --theirs T --record-owed --log-name L.md") {
			t.Errorf("%s: no whole command in %q", c.name, last)
		}
	}
}

// What stopped the search is said whatever the comparison answers, and derivations that name no changed path owe no row.
func TestApplyDeriveSearchThatStopped(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name   string
		joined ClassifyJoined
		want   string
	}{
		{"a file not read", ClassifyJoined{Moved: []string{"m"}, Listed: 3, Read: 2, Hits: 1}, "artifact-derivations-unreadable"},
		{"why it was not", ClassifyJoined{Unreadable: "a.md: denied"}, "artifact-derivations-unreadable"},
		{"both: the scope goes first", ClassifyJoined{Unreadable: "x", Unscoped: "y"}, "artifact-derivations-unscoped"},
		{"nothing changed", ClassifyJoined{Listed: 3, Read: 2, Hits: 1}, "reconcile-log-name"},
		{"no derivation names a changed path", ClassifyJoined{Moved: []string{"m"}, Listed: 2, Read: 2}, "reconcile-log-name"},
	} {
		rows, _ := applyDeriveJudge(applyDeriveAsk{Log: "L.md"}, c.joined, applyDeriveSaid{Exit: 2}, nil)
		if applyDeriveShort(t, rows, nil); rows[0].Code != c.want || slices.ContainsFunc(rows, func(r ApplyRow) bool { return r.Kind == ApplyWorklist }) {
			t.Errorf("%s: %+v", c.name, rows)
		}
	}
}

func TestApplyDeriveLog(t *testing.T) {
	basetest.Beside(t)
	row := func(kind, pull, log string) record.OwedRow { return record.OwedRow{Kind: kind, Range: pull, Log: log} }
	const good = "reconcile-log-20300102T030405Z.md"
	for _, c := range []struct {
		row  record.OwedRow
		want string
	}{
		{row(record.OwedKindOwed, "B..T", good), good},
		{row(record.OwedKindShifted, "B..T", "reconcile-log-20300102T0304Z.md"), "reconcile-log-20300102T0304Z.md"},
		{row(record.OwedKindRepointed, "B..T", good), ""},
		{row(record.OwedKindOwed, "B..T2", good), ""},
		{row(record.OwedKindOwed, "B..T", "reconcile-log-unnamed"), ""},
		{row(record.OwedKindOwed, "B..T", "x/"+good), ""},
		{row(record.OwedKindOwed, "B..T", good+"\n"), ""},
	} {
		if got := applyDeriveLog([]record.OwedRow{c.row}, "B..T"); got != c.want {
			t.Errorf("%+v: %q, want %q", c.row, got, c.want)
		}
	}
}

// The incoming release's program is started, in the project; which examples git ignores is asked of the project.
func TestApplyDeriveRun(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.WorldToChange(t, basetest.BetweenRuns, basetest.Installed())
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	// The run asks the release only for its directory and hands the two ids on, so no release is made.
	r := ClassifyRefs{Dist: DistOpen(w, t.TempDir()), Proj: p, Base: strings.Repeat("a", 40), Theirs: strings.Repeat("b", 40)}
	c.SetNow(time.Date(2030, 1, 2, 3, 4, 5, 0, time.FixedZone("x", 3600)))
	at := t.TempDir()
	put(t, at, "launch", `#!/bin/bash
printf '%s\n' "$PWD" "$@" > "${0%/*}/asked"
cat "${0%/*}/says"
`)
	must(t, os.Chmod(at+"/launch", 0o755))
	in := Incoming{Launch: at + "/launch"}
	run := func(w base.World, in Incoming) string {
		t.Helper()
		rows, decisions, err := applyDeriveRun(w, r, in, ClassifyJoined{}, false)
		must(t, err)
		return applyDeriveShort(t, rows, decisions)
	}
	if got := run(w, in); got != "" {
		t.Errorf("a project without a state directory: %s", got)
	}
	if _, err := os.Stat(at + "/asked"); err == nil {
		t.Error("the program was started for a project without a state directory")
	}

	says := strings.Join(ClassifyDiffReport{Outcome: ClassifyDiffNone, Notes: []ClassifyDiffNote{{"summary", "", "y"}}}.printed(), "\n") + "\n"
	for _, f := range []string{"ignored.md", "tracked.md", "seen.md", "../out.md", ":(top)ignored.md"} {
		says = "UNASSESSABLE\t" + f + ":2\t" + applyDeriveUnfilled + "\n" + says
	}
	put(t, at, "says", says)
	put(t, w.Root, ".gitignore", "ignored.md\ntracked.md\n")
	for _, f := range []string{"ignored.md", "tracked.md", "seen.md", ":(top)ignored.md"} {
		put(t, w.Root, f, "x\n")
	}
	git(t, w, w.Root, "add", "-f", "tracked.md")
	put(t, at, "mine", "seen.md\n") // a person's own ignore file
	conf, err := os.ReadFile(w.Root + "/.git/config")
	must(t, err)
	put(t, w.Root, ".git/config", string(conf)+"[core]\n\texcludesFile = "+at+"/mine\n")
	must(t, os.MkdirAll(w.Root+"/"+record.OutputName, 0o755))
	want := func(log string) string {
		return "N reconcile-log-name " + applyDeriveDir + log + "\nN derivation-unassessable :(top)ignored.md:2\nN derivation-unassessable ../out.md:2\nN derivation-unassessable seen.md:2\n" +
			"N derivation-unassessable tracked.md:2\nN derivation-placeholder-ignored ignored.md:2\nN derivation-summary " + applyDeriveSubject +
			"\n= ignored.md:2 587be6b4c3f93f93c489c0111bba5596147a26cb"
	}
	if got := run(w, in); got != want("reconcile-log-20300102T020405Z.md") {
		t.Errorf("a first run:\n%s", got)
	}
	asked, err := os.ReadFile(at + "/asked")
	must(t, err)
	dist, err := base.PhysicalPath(w.FS, w.Cwd, r.Dist.Dir())
	must(t, err)
	if got := strings.Join([]string{r.Proj.Root(), "ai-dlc-update", "differential", "derivation", "--dist", dist, "--base", r.Base, "--theirs", r.Theirs,
		"--record-owed", "--log-name", "reconcile-log-20300102T020405Z.md", ""}, "\n"); string(asked) != got {
		t.Errorf("the program was asked\n%s\nwant\n%s", asked, got)
	}

	put(t, w.Root, applyDeriveRecord(), "damaged\nOWED\ta.md:1\tc\t\t\t"+r.Base+".."+r.Theirs+"\treconcile-log-20290102T0304Z.md\n")
	if got := run(w, in); got != want("reconcile-log-20290102T0304Z.md") {
		t.Errorf("a second run:\n%s", got)
	}
	must(t, os.Remove(w.Root+"/"+applyDeriveRecord()))
	rows, _, err := applyDeriveRun(w, r, Incoming{Launch: at + "/none"}, ClassifyJoined{}, false)
	if err != nil || len(rows) != 2 || rows[1].Code != applyDeriveDiffers || !strings.Contains(rows[1].Detail, "did not run to its end") {
		t.Errorf("a program that is not there: %v %v", rows, err)
	}
	must(t, os.Mkdir(w.Root+"/"+applyDeriveRecord(), 0o755))
	if rows, _, err := applyDeriveRun(w, r, in, ClassifyJoined{}, false); err == nil || rows != nil {
		t.Errorf("a record that cannot be read: %v %v", rows, err)
	}
	must(t, os.RemoveAll(w.Root+"/"+record.OutputName))
	put(t, w.Root, record.OutputName, "a file")
	if got := run(w, in); got != "" {
		t.Errorf("a file in the state directory's place: %s", got)
	}
}

// The judge on what the comparison really prints, for each way it ends.
func TestApplyDeriveReal(t *testing.T) {
	basetest.Beside(t)
	p := newClassifyPulled(t, nil)
	const subject = applyDeriveSubject
	said := func(name string, exit int, want ...string) {
		t.Helper()
		joined, err := ClassifyJoin(p.w, p.r)
		must(t, err)
		rep, err := ClassifyDifferential(p.w, p.r, ClassifyDiffOptions{Record: true, LogName: "L.md"})
		if (err != nil) != (exit == 2) {
			t.Errorf("%s: %v", name, err)
		}
		ask := applyDeriveAsk{Dist: "/d", Root: p.r.Proj.Root(), Base: p.r.Base, Theirs: p.r.Theirs, Log: "L.md"}
		rows, _ := applyDeriveJudge(ask, joined, applyDeriveSaid{Exit: exit, Stdout: []byte(strings.Join(rep.printed(), "\n") + "\n")}, nil)
		got := applyRowCodes(slices.DeleteFunc(rows, func(r ApplyRow) bool {
			return r.Kind == ApplyNote && r.Code != "derivation-line-shift" && r.Code != "artifact-derivations-measured"
		}))
		if rep.Outcome != map[int]string{0: ClassifyDiffNone, 1: ClassifyDiffBroken, 2: ClassifyDiffRefused}[exit] || !slices.Equal(got, want) {
			t.Errorf("%s: %s, rows %q, want %q\n%s\n%+v", name, rep.Outcome, got, want, strings.Join(rep.printed(), "\n"), rows)
		}
		for _, r := range rows {
			if exit == 1 && r.Code == applyDeriveMoved && !strings.Contains(r.Detail, "broke: "+subject+"a.md:2, "+subject+"b.md:6.") {
				t.Errorf("%s: it names others: %s", name, r.Detail)
			}
		}
	}
	said("broken, and one moved", 1, applyDeriveMoved, "derivation-line-shift")
	must(t, os.Remove(p.w.Root+"/"+applyDeriveRecord()))
	put(t, p.w.Root, subject+"a.md", classifyFence("grep -c beta "+classifyRulePath, "1\n"))
	must(t, os.Remove(p.w.Root+"/"+subject+"b.md"))
	said("nothing broken", 0, "artifact-derivations-measured")
	put(t, p.w.Root, subject+"a.md", classifyFence("sed -n 1p .claude/rules/y.md", "same\n"))
	said("no derivation names a changed path", 0)
	must(t, os.Remove(p.w.Root+"/"+subject+"a.md"))
	said("no derivation at all", 0)
	put(t, p.w.Root, subject+"a.md", classifyFence("grep -c beta "+classifyRulePath, "1\n"))
	must(t, os.Chmod(p.w.Root+"/"+subject+"a.md", 0))
	said("a record that cannot be read", 2, applyDeriveDiffers, "artifact-derivations-unreadable")
}
