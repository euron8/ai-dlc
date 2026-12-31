package checks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	closeCycleShaA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	closeCycleShaB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// closeCycleSec is a log section with n rows, each citing sha ("" is a pending row).
func closeCycleSec(sprint, label string, n int, sha string) string {
	if sha == "" {
		sha = "TBD"
	}
	return "## Sprint " + sprint + " -- " + label + "\n\n| # | cycle | commit |\n|---|---|---|\n" +
		strings.Repeat("| 1 | x | "+sha+" |\n", n) + "\n"
}

func closeCycleF(branch, sprint, log string, subjects ...string) closeCycleFacts {
	f := closeCycleFacts{Branch: branch, Trunk: "main", LogPath: "the-log", Log: record.CloseCycleLogParse(log),
		Sprint: closeCycleSprint{sprint, "the test"}}
	for _, s := range subjects {
		f.Range.SHAs = append(f.Range.SHAs, closeCycleShaA)
		f.Range.Commits = append(f.Range.Commits, closeCycleShaA+" "+s)
	}
	return f
}

// closeCycleThree is a full set of cycles for one artifact.
func closeCycleThree(prefix string) []string {
	return []string{prefix + ": create", prefix + ": party-mode", prefix + ": adversarial-review pass 1"}
}

func closeCycleRow(a closeCycleAnswer, name string) string {
	for _, ln := range a.Out {
		if strings.HasPrefix(ln, name+" ") && strings.Contains(ln, " | ") {
			return ln[strings.LastIndex(ln, "| ")+2:]
		}
	}
	return "(no row)"
}

func TestCloseCycleJudgeEachMissingCycle(t *testing.T) {
	const p = "Sprint 3 brief"
	for _, c := range []struct {
		name     string
		rows     int
		subjects []string
		match    string
	}{
		{"whole", 3, closeCycleThree(p), "PASS"},
		{"one row more", 4, closeCycleThree(p), "PASS"},
		{"one row fewer", 3, append(closeCycleThree(p), p+": fix"), "PASS"},
		{"two rows", 2, closeCycleThree(p), "FAIL (<3 log rows)"},
		{"no commit, pending rows", 3, []string{"other work"}, "FAIL (<3 commits)"},
		{"two commits", 3, closeCycleThree(p)[1:], "FAIL (<3 commits)"},
		{"two rows more", 5, closeCycleThree(p), "FAIL (mismatch >1)"},
		{"two commits more", 3, append(closeCycleThree(p), p+": a", p+": b"), "FAIL (mismatch >1)"},
		{"no party", 3, []string{p + ": create", p + ": 3pm sync", p + ": AR pass 1"}, "FAIL (missing cycle type: party-mode)"},
		{"no review", 3, []string{p + ": create", p + ": pm", p + ": AR-15"}, "FAIL (missing cycle type: adversarial-review)"},
		{"another sprint's commits", 3, closeCycleThree("Sprint 4 brief"), "FAIL (<3 commits)"},
		{"another artifact's commits", 3, closeCycleThree("Sprint 3 PRD"), "FAIL (<3 commits)"},
	} {
		a := closeCycleJudge(closeCycleF("x", "3", closeCycleSec("3", "Brief", c.rows, ""), c.subjects...), nil)
		if got := closeCycleRow(a, p); got != c.match {
			t.Errorf("%s: %q", c.name, got)
		}
		pass := c.match == "PASS"
		if pass != (a.Exit == 0) || pass != (len(a.Findings) == 0) || a.Cause != "" || pass != (len(a.Err) == 0) {
			t.Errorf("%s: %+v", c.name, a)
		}
		if !pass && (a.Findings[0].Line != 1 || a.Findings[0].Path != "the-log" || !strings.HasPrefix(a.Findings[0].Text, p+": ")) {
			t.Errorf("%s: %+v", c.name, a.Findings)
		}
	}
}

func TestCloseCycleTypes(t *testing.T) {
	for _, c := range []struct {
		text          string
		party, review bool
	}{
		{"party mode", true, false}, {"PartyMode", true, false}, {"PARTY-MODE", true, false}, {"PM", true, false},
		{"(pm)", true, false}, {"party  mode", false, false}, {"party\u00a0mode", false, false},
		{"party_mode", false, false}, {"xpm", false, false}, {"pm2", false, false}, {"\u00e9pm", false, false},
		{"pm\u00e9", false, false}, {"\u00a0pm\u3000", true, false}, {"pm_", false, false},
		{"adversarial review", false, true}, {"AdversarialReview", false, true}, {"adversarial-reviews", false, false},
		{"adversar\u0131al-rev\u0131ew", false, true}, {"AR pass 1", false, true}, {"ar-pass12", false, true},
		{"AR\u00a0pass\u30001", false, true}, {"AR\tpass 1", false, true}, {"ARpass 1", false, false},
		{"AR pass", false, false}, {"AR pass 1a", false, false}, {"AR pass \u0661", false, false},
		{"AR pass 1\u0661", false, false}, {"AR15 pass 1", false, false}, {"\u00e9AR pass 1", false, false},
	} {
		if closeCycleParty.MatchString(c.text) != c.party || closeCycleReview.MatchString(c.text) != c.review {
			t.Errorf("%q: party %v review %v", c.text, !c.party, !c.review)
		}
	}
}

func TestCloseCycleSubjects(t *testing.T) {
	log := record.CloseCycleLogParse(closeCycleSec("3", "Brief: one", 1, "") + closeCycleSec("3", "Brief: two", 1, "") +
		closeCycleSec("3", "PRD Core", 1, "") + closeCycleSec("3", "Stories", 1, "") +
		closeCycleSec("3", "Test Strategy", 1, "") + closeCycleSec("3", "Architecture", 1, ""))
	const one, two, prd, stories, strategy, arch = "3:brief: one", "3:brief: two", "3:PRD Core", "3:stories", "3:test-strategy", "3:architecture"
	for _, c := range []struct {
		subject string
		keys    []string
	}{
		{"Sprint 3 discovery: x", []string{one}},
		{"Sprint 3 Discovery Scope 101 draft: x", []string{one}},
		{"Sprint 3 discovery\u00a0Scope: x", nil},
		{"Sprint 3 rediscovery: x", nil},
		{"Sprint 3 research-requirements draft: x", []string{prd}},
		{"Sprint 3 requirements: x", []string{one, prd}},
		{"Sprint 3 stories-test-strategy: x", []string{stories}},
		{"Sprint 3 test strategy: x", []string{strategy}},
		{"Sprint 3 test-strategy: x", []string{strategy}},
		{"Sprint 3 architecture\u3000draft: x", []string{arch}},
		{"Sprint 3 architecture drafts: x", nil},
		{"Sprint 3 Architecture: x", nil},
		{"Sprint 3 PRD Core: x", []string{prd}},
		{"Sprint 3 prd core: x", nil},
		{"Sprint 03 architecture: x", nil},
		{"Sprint 4 discovery: x", nil},
		{"Sprint 3 architecture:x", nil},
		{"Sprint 3 architecture: ", nil},
		{"sprint 3 architecture: x", nil},
		{"Sprint\u00a03 architecture: x", nil},
		{"fix: Sprint 3 architecture: x", nil},
	} {
		got := closeCycleSubjects(log, []string{closeCycleShaA + " " + c.subject})
		if len(got) != len(c.keys) {
			t.Errorf("%q: %v", c.subject, got)
			continue
		}
		for _, k := range c.keys {
			if !reflect.DeepEqual(got[k], []string{c.subject}) {
				t.Errorf("%q: %v", c.subject, got)
			}
		}
	}
}

func TestCloseCycleCarveOuts(t *testing.T) {
	good := closeCycleSec("3", "PRD", 3, "")
	three := closeCycleThree("Sprint 3 PRD")
	there := map[string]bool{closeCycleShaB: true}
	for _, c := range []struct {
		name, branch, sec, row string
		exists                 map[string]bool
		match                  string
	}{
		{"test strategy", "x", closeCycleSec("3", "Test Strategy", 1, ""), "Sprint 3 test-strategy", nil, closeCycleExempt},
		{"near the test strategy", "x", closeCycleSec("3", "Tests", 1, ""), "Sprint 3 Tests", nil, "FAIL (<3 log rows)"},
		{"squashed", "ai-dlc/retro/sprint-3", closeCycleSec("3", "Stories", 1, ""), "Sprint 3 stories", nil, closeCycleSquashed},
		{"the retro itself", "ai-dlc/retro/sprint-3", closeCycleSec("3", "Retro", 1, ""), "Sprint 3 retro", nil, "FAIL (<3 log rows)"},
		{"another sprint's retro", "ai-dlc/retro/sprint-4", closeCycleSec("3", "Stories", 1, ""), "Sprint 3 stories", nil, "FAIL (<3 log rows)"},
		{"not a retro branch", "ai-dlc/feature/sprint-3", closeCycleSec("3", "Stories", 1, ""), "Sprint 3 stories", nil, "FAIL (<3 log rows)"},
		{"merged, this sprint", "x", closeCycleSec("3", "Stories", 3, closeCycleShaB), "Sprint 3 stories", there, closeCycleMerged},
		{"merged, an earlier sprint", "x", closeCycleSec("2", "Stories", 3, closeCycleShaB), "Sprint 2 stories", there, closeCycleMerged},
		{"merged, too few rows", "x", closeCycleSec("2", "Stories", 2, closeCycleShaB), "Sprint 2 stories", there, "FAIL (<3 log rows)"},
		{"history gone, an earlier sprint", "x", closeCycleSec("2", "Stories", 3, closeCycleShaB), "Sprint 2 stories", nil, closeCycleUnverifiable},
		{"history gone, this sprint", "x", closeCycleSec("3", "Stories", 3, closeCycleShaB), "Sprint 3 stories", nil, "FAIL (<3 commits)"},
		{"history gone, this sprint spelled 03", "x", closeCycleSec("03", "Stories", 3, closeCycleShaB), "Sprint 03 stories", nil, "FAIL (<3 commits)"},
		{"an earlier sprint, no commit cited", "x", closeCycleSec("2", "Stories", 3, ""), "Sprint 2 stories", nil, "FAIL (<3 commits)"},
		{"one cited commit gone", "x", closeCycleSec("3", "Stories", 3, closeCycleShaB) + "| 4 | x | " + closeCycleShaA + " |\n", "Sprint 3 stories", there, "FAIL (<3 commits)"},
	} {
		a := closeCycleJudge(closeCycleF(c.branch, "3", good+c.sec, three...), c.exists)
		if got := closeCycleRow(a, c.row); got != c.match {
			t.Errorf("%s: %q", c.name, got)
		}
		// On a sprint 3 retro branch the good section is squashed with the rest, so nothing is measured.
		squashedAll := c.match == closeCycleSquashed
		if fail := strings.HasPrefix(c.match, "FAIL"); fail != (len(a.Findings) == 1) || (fail || squashedAll) != (a.Exit == 1) || squashedAll != (a.Cause == closeCycleNoRow) {
			t.Errorf("%s: %+v", c.name, a)
		}
	}
	// A section with one commit on the branch is judged, whatever its rows cite.
	a := closeCycleJudge(closeCycleF("x", "3", closeCycleSec("3", "PRD", 3, closeCycleShaB), three[0]), there)
	if got := closeCycleRow(a, "Sprint 3 PRD"); got != "FAIL (<3 commits)" {
		t.Errorf("one commit on the branch: %q", got)
	}
}

func TestCloseCycleToLook(t *testing.T) {
	log := closeCycleSec("2", "Stories", 3, closeCycleShaB) + closeCycleSec("2", "Test Strategy", 3, closeCycleShaA) +
		closeCycleSec("2", "PRD", 2, closeCycleShaA) + closeCycleSec("3", "Brief", 3, closeCycleShaA)
	got := closeCycleToLook(closeCycleF("x", "3", log, "Sprint 3 brief: create"))
	if !reflect.DeepEqual(got, [][]string{{closeCycleShaB, closeCycleShaB, closeCycleShaB}}) {
		t.Fatalf("%v", got)
	}
}

func TestCloseCycleNothingMeasured(t *testing.T) {
	prior := closeCycleSec("2", "PRD", 3, "")
	three := closeCycleThree("Sprint 2 PRD")
	for _, c := range []struct {
		name  string
		a     closeCycleAnswer
		cause string
		says  string
	}{
		{"empty range", closeCycleEmptyRange("b", "main", "7", false), "no-commits", "holds 7 commit(s)"},
		{"no such branch", closeCycleEmptyRange("b", "main", "", false), "no-commits", "'b' names no commit"},
		{"no such trunk", closeCycleEmptyRange("b", "main", "7", true), "no-commits", "the trunk 'main' names no commit"},
		{"no section", closeCycleNoSections("the-log", 4), "no-sprint-section", "4 line(s) long"},
		{"the sprint has no section", closeCycleJudge(closeCycleF("x", "3", prior, three...), nil), "no-artifact-row", "NO section in the log at all"},
		{"every section carved out", closeCycleJudge(closeCycleF("x", "3", prior+closeCycleSec("3", "Test Strategy", 3, ""), three...), nil), "no-artifact-row", "test-strategy [Rule 8 carve-out]"},
	} {
		if c.a.Exit != 1 || c.a.Cause != c.cause || len(c.a.Findings) != 0 {
			t.Errorf("%s: %+v", c.name, c.a)
		}
		text := strings.Join(c.a.Out, "\n")
		if !strings.Contains(text, c.says) || !strings.HasSuffix(text, "RESULT: NOTHING MEASURED -- not a pass. See above.") || strings.Contains(text, "RESULT: PASS") {
			t.Errorf("%s: %s", c.name, text)
		}
	}
	a := closeCycleJudge(closeCycleF("x", "3", closeCycleSec("2", "PRD", 2, ""), three...), nil)
	if a.Exit != 1 || a.Cause != "" || len(a.Findings) != 1 || len(a.Err) != 1 || !strings.HasPrefix(a.Err[0], "RESULT: FAIL") {
		t.Errorf("a failure beside nothing measured: %+v", a)
	}
}

func TestCloseCycleBranchSprint(t *testing.T) {
	for branch, want := range map[string]string{
		"ai-dlc/retro/sprint-12": "12", "x/sprint-7-y/retro/sprint-8": "8", "ai-dlc/feature/sprint-7": "7",
		"ai-dlc/feature/s302-create": "302", "s4": "4", "x_s4.y": "4", "sprint-\u0663": "\u0663",
		"feat/backports-2026": "", "x/s4a": "", "main": "", "x/S4": "", "sprint\u00a07": "", "\u00e9s4": "", "s\u0663": "\u0663",
	} {
		if s, ok := closeCycleBranchSprint(branch); s.N != want || ok != (want != "") {
			t.Errorf("%q: %+v %v", branch, s, ok)
		}
	}
	for branch, want := range map[string]struct {
		retro bool
		n     string
	}{
		"ai-dlc/retro/sprint-3": {true, "3"}, "x/retro": {true, ""}, "x/retro/sprint-": {true, ""},
		"retro/sprint-3": {false, ""}, "x/retros": {false, ""},
	} {
		if retro, n := closeCycleRetro(branch); retro != want.retro || n != want.n {
			t.Errorf("%q: %v %q", branch, retro, n)
		}
	}
}

func TestCloseCycleStatusSprint(t *testing.T) {
	file := func(has bool, n int, top string) record.SprintFile {
		f := record.SprintFile{HasSprint: has, Sprint: n, Top: map[string]string{}}
		if top != "" {
			f.Top["sprint"] = top
		}
		return f
	}
	for _, c := range []struct {
		name  string
		f     record.SprintFile
		there bool
		n     string
		bad   bool
	}{
		{"not there", file(true, 5, "5"), false, "", false},
		{"a number", file(true, 5, "5"), true, "5", false},
		{"a number and a note", file(true, 5, "05 # x"), true, "5", false},
		{"no line", file(false, 0, ""), true, "", false},
		{"a word", file(false, 0, "five"), true, "", true},
		{"a number and a word", file(false, 0, "5 five"), true, "", true},
		{"two lines that differ", file(true, 6, "5 five"), true, "", true},
		{"wide digits", file(false, 0, "\u0665"), true, "", true},
		{"not text", record.SprintFile{Raw: []byte("\xff"), HasSprint: true, Sprint: 5, Top: map[string]string{"sprint": "5"}}, true, "", true},
	} {
		s, found, bad := closeCycleStatusSprint(c.f, c.there, "p")
		if s.N != c.n || found != (c.n != "") || (bad != "") != c.bad {
			t.Errorf("%s: %+v %v %q", c.name, s, found, bad)
		}
	}
	if n, ok := closeCycleNewest(record.CloseCycleLogParse(closeCycleSec("9", "PRD", 1, "") + closeCycleSec("10", "PRD", 1, "") + closeCycleSec("2", "PRD", 1, ""))); !ok || n != "10" {
		t.Errorf("the newest section: %q", n)
	}
	for digits, want := range map[int]bool{closeCycleDigitsMax: true, closeCycleDigitsMax + 1: false} {
		if _, ok := closeCycleNewest(record.CloseCycleLogParse(closeCycleSec(strings.Repeat("9", digits), "PRD", 1, ""))); ok != want {
			t.Errorf("a number of %d digits: %v", digits, ok)
		}
	}
	if !closeCycleNoName("-x") || closeCycleNoName("x-y") || closeCycleNoName("main") {
		t.Error("a trunk's name that starts with a dash is told from one that does not")
	}
}

func TestCloseCycleReadRange(t *testing.T) {
	r, ok := closeCycleReadRange([]byte("aa1 Sprint 3 brief: x\u2028pm\nbb2 y\n"))
	if !ok || !reflect.DeepEqual(r.SHAs, []string{"aa1", "bb2"}) || !reflect.DeepEqual(r.Commits, []string{"aa1 Sprint 3 brief: x", "pm", "bb2 y"}) {
		t.Errorf("%+v %v", r, ok)
	}
	if _, ok := closeCycleReadRange([]byte("aa1 \xff\n")); ok {
		t.Error("bytes that are not text were read")
	}
	if r, ok := closeCycleReadRange(nil); !ok || len(r.Commits) != 0 {
		t.Errorf("no output: %+v %v", r, ok)
	}
}

// closeCycleT is a project on a real repository: one commit on main, then a branch.
type closeCycleT struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

// closeCycleWorldToChange is that project with nothing on the branch yet, for a test that then changes the repository with git itself.
func closeCycleWorldToChange(t *testing.T, why basetest.WhyChange, branch string, opts ...basetest.Option) closeCycleT {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return closeCycleLaid(t, w, c, branch)
}

// closeCycleBriefed is that project with the three review commits of sprint 3's brief on the branch.
func closeCycleBriefed(t *testing.T, branch string, opts ...basetest.Option) closeCycleT {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return closeCycleLaid(t, w, c, branch, closeCycleThree("Sprint 3 brief")...)
}

// closeCycleBriefedToChange is closeCycleBriefed for a test that then changes the repository with git itself.
func closeCycleBriefedToChange(t *testing.T, why basetest.WhyChange, branch string, opts ...basetest.Option) closeCycleT {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return closeCycleLaid(t, w, c, branch, closeCycleThree("Sprint 3 brief")...)
}

// closeCycleLaid puts the project into w, with a commit on the branch for each subject.
func closeCycleLaid(t *testing.T, w base.World, c *basetest.Control, branch string, subjects ...string) closeCycleT {
	t.Helper()
	closeSeeded(t, w, fmt.Sprintf("cycle %s %q", branch, subjects), nil, func(w base.World, _ []string) []string {
		x := closeCycleT{t: t, w: w}
		x.commit("start")
		x.git("checkout", "-q", "-b", branch)
		x.commit(subjects...)
		return nil
	})
	return closeCycleT{t, w, c}
}

func (x closeCycleT) git(args ...string) string {
	x.t.Helper()
	o := closeGit(x.w, x.w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	if o.Err != nil || o.Exit != 0 {
		x.t.Fatalf("git %v: %v %s", args, o.Err, o.Stderr)
	}
	return strings.TrimRight(string(o.Stdout), "\n")
}

func (x closeCycleT) commit(subjects ...string) string {
	x.t.Helper()
	for _, s := range subjects {
		x.git("commit", "-q", "--allow-empty", "-m", s)
	}
	return closeHead(x.t, x.w.Root)
}

func (x closeCycleT) put(p, text string) {
	x.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func (x closeCycleT) log(text string) { x.t.Helper(); x.put(record.CloseCycleLogPath(x.w), text) }

// schema puts this tree's own sprint schema where the World's layout reads it.
func (x closeCycleT) schema() {
	x.t.Helper()
	const dist = "core/schemas/" + "sprint-status.json"
	cwd, err := os.Getwd()
	if err != nil {
		x.t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	from, _ := base.InLayout(base.LayoutOf(root, has), dist)
	b, err := os.ReadFile(filepath.Join(root, from))
	if err != nil {
		x.t.Fatal(err)
	}
	to, _ := base.InLayout(x.w.Layout, dist)
	x.put(filepath.Join(x.w.Root, to), string(b))
}

// want runs the verb as the program does and checks its exit, its cause and one text it prints.
func (x closeCycleT) want(exit int, cause, says string, args ...string) base.Result {
	x.t.Helper()
	r := closeCallOwn(x.w, CloseCycleCommits, args...)
	outcome := ""
	if cause != "" {
		outcome = "nothing-measured"
	}
	all := string(r.Printed) + string(r.PrintedErr)
	if r.Exit != exit || r.Values["cause"] != cause || r.Values["outcome"] != outcome || r.Status != "" || !strings.Contains(all, says) {
		x.t.Fatalf("%v: exit %d values %v status %q\n%s", args, r.Exit, r.Values, r.Status, all)
	}
	return r
}

func TestCloseCycleCommitsPassAndMissing(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.In("sub/deep")}, {basetest.Installed(), basetest.In("sub")}} {
		x := closeCycleBriefed(t, "ai-dlc/feature/sprint-3", opts...)
		sha := closeHead(t, x.w.Root)
		x.log(closeCycleSec("3", "Brief (v1)", 3, sha[:8]))
		x.want(0, "", "RESULT: PASS")
		if r := x.want(0, "", "3/3 | PASS", "ai-dlc/feature/sprint-3"); len(r.Findings) != 0 {
			t.Errorf("%+v", r.Findings)
		}
		x.log(closeCycleSec("3", "Brief (v1)", 3, sha[:8]) + closeCycleSec("3", "PRD", 3, ""))
		if r := x.want(1, "", "RESULT: FAIL"); len(r.Findings) != 1 || !strings.HasPrefix(r.Findings[0].Text, "Sprint 3 PRD: <3 commits") {
			t.Errorf("%+v", r.Findings)
		}
	}
}

func TestCloseCycleCommitsNothingMeasured(t *testing.T) {
	basetest.Beside(t)
	x := closeCycleWorldToChange(t, basetest.BetweenRuns, "ai-dlc/feature/sprint-3")
	x.log(closeCycleSec("3", "Brief", 3, ""))
	x.want(1, "no-commits", "holds no commits")
	x.want(1, "no-commits", "'nowhere' names no commit", "nowhere")
	x.c.SetEnv("AI_DLC_TRUNK", "elsewhere")
	x.want(1, "no-commits", "the trunk 'elsewhere' names no commit")
	x.c.SetEnv("AI_DLC_TRUNK", "")
	x.commit(closeCycleThree("Sprint 2 brief")...)
	x.log("")
	x.want(1, "no-sprint-section", "0 line(s) long")
	x.log("# A log\n\n| 1 | x | TBD |\n")
	x.want(1, "no-sprint-section", "3 line(s) long")
	x.log(closeCycleSec("2", "Brief", 3, ""))
	x.want(1, "no-artifact-row", "NO section in the log at all")
}

func TestCloseCycleCommitsAnotherTrunk(t *testing.T) {
	basetest.Beside(t)
	x := closeCycleWorldToChange(t, basetest.OnlyThisTest, "develop")
	x.commit(closeCycleThree("Sprint 3 brief")...)
	x.git("checkout", "-q", "-b", "x/sprint-3")
	x.log(closeCycleSec("3", "Brief", 3, ""))
	x.want(0, "", "RESULT: PASS")
	x.c.SetEnv("AI_DLC_TRUNK", "develop")
	x.want(1, "no-commits", "develop..x/sprint-3 holds no commits")
}

func TestCloseCycleCommitsCarveOuts(t *testing.T) {
	basetest.Beside(t)
	x := closeCycleBriefedToChange(t, basetest.BetweenRuns, "ai-dlc/feature/sprint-3")
	merged := x.git("rev-parse", "main")
	brief := closeCycleSec("3", "Brief", 3, "")
	x.log(brief + closeCycleSec("2", "PRD", 3, merged) + closeCycleSec("1", "PRD", 3, closeCycleShaB) + closeCycleSec("3", "Test Strategy", 1, ""))
	r := x.want(0, "", closeCycleMerged)
	for _, s := range []string{closeCycleUnverifiable, closeCycleExempt, "NOTE: 1 prior-sprint section(s) UNVERIFIABLE"} {
		if !strings.Contains(string(r.Printed), s) {
			t.Errorf("no %q in\n%s", s, r.Printed)
		}
	}
	x.log(brief + closeCycleSec("3", "PRD", 3, closeCycleShaB))
	x.want(1, "", "FAIL (<3 commits)")
	x.git("checkout", "-q", "-b", "ai-dlc/retro/sprint-3")
	x.log(brief + closeCycleSec("3", "PRD", 1, ""))
	x.want(1, "no-artifact-row", closeCycleSquashed)
	x.commit(closeCycleThree("Sprint 3 retro")...)
	x.log(closeCycleSec("3", "PRD", 1, "") + closeCycleSec("3", "Retro", 3, ""))
	x.want(0, "", closeCycleSquashed)
}

func TestCloseCycleCommitsSprintSource(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed(), basetest.In("sub")}} {
		x := closeCycleBriefed(t, "work", opts...)
		x.log(closeCycleSec("3", "Brief", 3, ""))
		x.want(2, "", "cannot tell which sprint is under validation")
		x.schema()
		x.want(0, "", "RESULT: PASS")
		impl := record.SprintViewPath(x.w.Root, record.SprintImplementation)
		x.put(record.SprintViewPath(x.w.Root, record.SprintPlanning), "sprint: 4\nstatus: in_progress\n")
		x.want(1, "no-artifact-row", "planning-artifacts/")
		x.put(impl, "sprint: 3\nstatus: in_progress\n")
		x.want(0, "", "RESULT: PASS")
		x.put(impl, "status: in_progress\n")
		x.want(1, "no-artifact-row", "concerning Sprint 4")
		x.put(impl, "sprint: 3 three\nstatus: in_progress\n")
		x.want(2, "", "does not state one sprint number")
	}
}

// closeCycleLinked is a sprint branch with a commit past main, and the next sprint's branch, with its three commits, in a linked worktree.
var closeCycleLinked = basetest.Prepare(func(k *basetest.Making) error {
	m := making{w: k.World}
	m.commit()
	m.git(m.w.Root, "checkout", "-q", "-b", "ai-dlc/feature/sprint-3")
	m.commit()
	m.git(m.w.Root, "worktree", "add", "-q", "-b", "ai-dlc/feature/sprint-4", k.Place(linkedName), "main")
	for _, subject := range closeCycleThree("Sprint 4 brief") {
		m.git(k.Place(linkedName), "commit", "-q", "--allow-empty", "-m", subject)
	}
	return m.err
})

func TestCloseCycleCommitsLinkedWorktree(t *testing.T) {
	basetest.Beside(t)
	w, c, places := closeCycleLinked.Copy(t)
	x := closeCycleT{t, w, c}
	merged := testTip(t, w.Root, "main")
	y := closeCycleT{t, closeWorldAt(x.w, places[linkedName]), x.c}
	y.log(closeCycleSec("4", "Brief", 3, "") + closeCycleSec("3", "PRD", 3, merged))
	y.want(0, "", closeCycleMerged)
	y.want(1, "", "FAIL (<3 commits)", "ai-dlc/feature/sprint-3")
	x.want(1, "", "validation log file missing")
}

func TestCloseCycleCommitsInputs(t *testing.T) {
	basetest.Beside(t)
	x := closeCycleWorldToChange(t, basetest.BetweenRuns, "ai-dlc/feature/sprint-3")
	if r := x.want(1, "", "validation log file missing"); len(r.Findings) != 1 {
		t.Errorf("%+v", r.Findings)
	}
	x.want(2, "", "", "a", "b")
	x.want(2, "", "", "--audit"+"-trunk")
	x.log("## Sprint 3 -- Brief \xff\n")
	x.want(2, "", "cannot read the validation cycle log")
	x.log(closeCycleSec("3", "Brief", 3, ""))
	x.commit(closeCycleThree("Sprint 3 brief")...)
	x.want(0, "", "RESULT: PASS", "")
	// A file of the branch's name, the trunk's or the range's changes nothing.
	for _, name := range []string{"ai-dlc/feature/sprint-3", "main", "main..ai-dlc/feature/sprint-3"} {
		x.put(filepath.Join(x.w.Root, name), "")
		x.want(0, "", "RESULT: PASS")
	}
	x.c.SetEnv("AI_DLC_TRUNK", "-x")
	x.want(1, "no-commits", "the trunk '-x' names no commit")
	x.c.SetEnv("AI_DLC_TRUNK", "main")
	if err := os.RemoveAll(filepath.Join(x.w.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	x.want(2, "", "git finds no repository")
}

// A git that fails for a reason that is not a missing name could not run: never "no commits".
func TestCloseCycleCommitsGitFails(t *testing.T) {
	basetest.Beside(t)
	x := closeCycleBriefed(t, "ai-dlc/feature/sprint-3")
	x.log(closeCycleSec("3", "Brief", 3, "") + closeCycleSec("2", "PRD", 3, closeCycleShaB))
	x.want(0, "", "RESULT: PASS")
	run := x.w.Run
	for _, c := range []struct {
		word string
		out  base.Out
		says string
	}{
		{"log", base.Out{Exit: 128, Stderr: []byte("bad object\n")}, "bad object"},
		{"log", base.Out{Err: base.ErrTimeout}, "list the commits"},
		{"log", base.Out{Stdout: []byte(closeCycleShaA + " \xff\n")}, "not UTF-8 text"},
		{"--abbrev-ref", base.Out{Exit: 128}, "name the branch checked out"},
		{"cat-file", base.Out{Err: base.ErrTimeout}, "look for the commits"},
		{"cat-file", base.Out{Exit: 128, Stderr: []byte("bad object\n")}, "bad object"},
		{"cat-file", base.Out{}, "look for the commits"},
	} {
		x.w.Run = func(cmd base.Cmd) base.Out {
			if cmd.Argv[1] == c.word || len(cmd.Argv) > 2 && cmd.Argv[2] == c.word {
				return c.out
			}
			return run(cmd)
		}
		x.want(2, "", c.says)
	}
}

// Where the range gives no answer the two names are looked up: git says that a name leads to no commit, or it fails.
func TestCloseCycleCommitsNames(t *testing.T) {
	basetest.Beside(t)
	x := closeCycleBriefedToChange(t, basetest.OnlyThisTest, "ai-dlc/feature/sprint-3")
	x.log(closeCycleSec("3", "Brief", 3, ""))
	x.git("branch", "other")
	// An id that names a tree is no commit that the log can cite.
	id := func(rev string) string {
		return strings.TrimSpace(string(x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"git", "rev-parse", rev}}).Stdout))
	}
	ids := []string{id("HEAD"), id("HEAD^{tree}"), closeCycleShaA}
	got, o, ok := closeCycleThere(x.w, ids)
	if !ok || !got[ids[0]] || got[ids[1]] || got[ids[2]] {
		t.Errorf("commit, tree, nothing: %v %v %+v, want true, false, false", got, ok, o)
	}
	run := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out { o := run(c); o.Exit = 128; return o }
	if _, _, ok := closeCycleThere(x.w, ids); ok {
		t.Error("a git that failed after its last line is an answer")
	}
	x.w.Run = func(base.Cmd) base.Out { return base.Out{} }
	if got, _, ok := closeCycleThere(x.w, ids[:1]); ok && got[ids[0]] {
		t.Error("an empty line is a commit")
	}
	x.w.Run = run
	// A short id in a directory of objects that git may not open is not known to be none.
	shut := x.w.Root + "/.git/objects/" + ids[0][:2]
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	if got, o, ok := closeCycleThere(x.w, []string{ids[0][:8]}); ok {
		t.Errorf("objects that cannot be read: %v %+v", got, o)
	}
	x.want(2, "", "could not count the commits", ids[0][:8])
	if err := os.Chmod(shut, 0o755); err != nil {
		t.Fatal(err)
	}
	x.w.Run = func(c base.Cmd) base.Out {
		o := run(c)
		o.Stderr = []byte("error: unable to open object pack directory: /x: Permission denied\n")
		return o
	}
	if got, o, ok := closeCycleThere(x.w, []string{closeCycleShaA}); ok {
		t.Errorf("nothing found, and objects that cannot be read: %v %+v", got, o)
	}
	if got, o, ok := closeCycleThere(x.w, ids[:1]); !ok || !got[ids[0]] {
		t.Errorf("a commit that is found beside a store that cannot be read: %v %+v", got, o)
	}
	x.w.Run = run
	// A damaged object is not missing.
	bad := x.w.Root + "/.git/objects/" + closeCycleShaA[:2] + "/" + closeCycleShaA[2:]
	if err := errors.Join(os.MkdirAll(filepath.Dir(bad), 0o755), os.WriteFile(bad, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	if got, o, ok := closeCycleThere(x.w, []string{closeCycleShaA}); ok {
		t.Errorf("a damaged object: %v %+v", got, o)
	}
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	x.want(1, "no-commits", "'nosuch' names no commit", "nosuch")
	open := x.w
	x.w = errorsGit(errorsGit(open, "log --format"), "rev-list")
	// Both counts fail, and the two reasons stand on one line.
	if r := x.want(2, "", "could not count the commits"); strings.Count(string(r.PrintedErr), "\n") != 1 {
		t.Errorf("two failed counts: %q", r.PrintedErr)
	}
	x.w = errorsGit(x.w, "rev-parse --verify")
	x.want(2, "", "could not count the commits", "nosuch")
	if n, err := closeCycleCount(x.w, "nosuch"); err == nil {
		t.Errorf("a name that git fails to look up has the count %q", n)
	}
	x.w = open
	file := filepath.Join(x.w.Root, ".git/refs/heads/other")
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	x.want(2, "", "could not read other", "other")
}
