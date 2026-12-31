package state

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestSessionPairs(t *testing.T) {
	pairs := []sessionPair{{"a b", "c/d e"}, {"x", "y/z"}}
	text := sessionPairsText("abc", pairs)
	same := func(got []sessionPair, want ...sessionPair) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}
	for name, c := range map[string]struct {
		log, sha string
		want     []sessionPair
	}{
		"whole":               {"== leg\n" + text + "== more\n", "abc", pairs},
		"another sha":         {text, "abd", nil},
		"a longer sha":        {text, "ab", nil},
		"cut off":             {text[:len(text)-3-len(sessionPairsClose)], "abc", nil},
		"a wrong count":       {strings.Replace(text, sessionPairsClose+"2", sessionPairsClose+"3", 1), "abc", nil},
		"a line gone":         {strings.Replace(text, "      -> y/z\n", "", 1), "abc", nil},
		"climbs out":          {strings.Replace(text, "-> y/z", "-> y/../../z", 1), "abc", nil},
		"from the top":        {strings.Replace(text, "    x\n", "    /x\n", 1), "abc", nil},
		"the shell's own log": {"== migrate (dry run)\n    x\n      -> y/z\n", "abc", nil},
		"empty":               {"", "abc", nil},
	} {
		if got := sessionPairsRead(c.log, c.sha); !same(got, c.want...) {
			t.Errorf("%s: %v", name, got)
		}
	}

	good := map[string]string{sessionOutcome: "planned", "planned": "2", "sources": "a\nb", "destinations": "c\nd"}
	with := func(k, v string) map[string]string {
		m := map[string]string{}
		for a, b := range good {
			m[a] = b
		}
		m[k] = v
		return m
	}
	for name, c := range map[string]struct {
		exit     int
		status   string
		values   map[string]string
		blocking string
		want     bool
	}{
		"equal":                     {0, "", good, "2", true},
		"more block":                {0, "", good, "3", false},
		"more block, three named":   {0, "", map[string]string{sessionOutcome: "planned", "planned": "2", "sources": "a\nb\ne", "destinations": "c\nd\nf"}, "3", false},
		"no count":                  {0, "", good, "", false},
		"a count with a letter":     {0, "", good, "2x", false},
		"nothing planned":           {0, "", with("planned", "0"), "0", false},
		"a skip":                    {0, "SKIP", good, "2", false},
		"refused":                   {1, "", good, "2", false},
		"another outcome":           {0, "", with(sessionOutcome, "applied"), "2", false},
		"a source with a line feed": {0, "", with("sources", "a\nb\nb2"), "2", false},
		"a destination gone":        {0, "", with("destinations", "c"), "2", false},
		"a source outside":          {0, "", with("sources", "a\n../b"), "2", false},
	} {
		if got, ok := sessionPlannedPairs(c.exit, c.status, c.values, c.blocking); ok != c.want || ok && !same(got, sessionPair{"a", "c"}, sessionPair{"b", "d"}) {
			t.Errorf("%s: %v %v", name, got, ok)
		}
	}
}

func TestSessionMarkerJudge(t *testing.T) {
	for name, c := range map[string]struct {
		marker, head string
		parents      []string
		subject      string
		want         sessionMarkerMode
	}{
		"HEAD":              {"a", "a", nil, "", sessionMarkerSame},
		"its one parent":    {"a", "b", []string{"a"}, SessionHandoffSubject, sessionMarkerCommit},
		"another subject":   {"a", "b", []string{"a"}, SessionHandoffSubject + " x", sessionMarkerStale},
		"a merge":           {"a", "b", []string{"a", "c"}, SessionHandoffSubject, sessionMarkerStale},
		"another commit":    {"a", "b", []string{"c"}, SessionHandoffSubject, sessionMarkerStale},
		"no sha":            {"", "b", nil, SessionHandoffSubject, sessionMarkerStale},
		"the first commit":  {"a", "b", nil, SessionHandoffSubject, sessionMarkerStale},
		"no commit is read": {"", "", nil, "", sessionMarkerStale},
	} {
		if got := sessionMarkerJudge(c.marker, c.head, c.parents, c.subject); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestSessionStatusPaths(t *testing.T) {
	got, ok := sessionStatusPaths([]byte("?? app/a b\x00 M app/x\nhead\x00D  top\x00"), "app/")
	if !ok || strings.Join(got, "|") != "a b|x\nhead|:/top" {
		t.Errorf("%q %v", got, ok)
	}
	if _, ok := sessionStatusPaths([]byte("xx"), ""); ok {
		t.Error("an entry of another shape was read")
	}
	pairs := []sessionPair{{"a", "b/c"}}
	others := sessionOthers([]string{"a", "b/c", "b/d", record.OutputName, record.OutputName + "/x", record.OutputName + "x"}, pairs)
	if strings.Join(others, "|") != "b/d|"+record.OutputName+"x" {
		t.Errorf("others %q", others)
	}
	if up := sessionParents([]sessionPair{{"a", "p/q/r"}, {"b", "p/s"}, {"c", "d"}}); strings.Join(up, "|") != "p/q|p" {
		t.Errorf("parents %q", up)
	}
}

// The remedy's world: an installed project with the real artifact grammar and two files whose paths carry a
// sprint outside its directory. The path rule is a stand-in that counts them.
const (
	sessionTestOld1 = "_bmad" + "-output/implementation-artifacts/sprint-7-one report.md"
	sessionTestOld2 = "_bmad" + "-output/implementation-artifacts/sprint-7-two.md"
)

var (
	sessionTestMisplaced = basetest.Prepare(sessionTestMisplace, basetest.Installed())

	// sessionTestRefusable names a remote too, so that a push of it can be refused.
	sessionTestRefusable = basetest.Prepare(func(m *basetest.Making) error {
		return errors.Join(sessionTestMisplace(m), sessionTestRemote(m))
	}, basetest.Installed())

	// sessionTestTwoTrees has a linked worktree at the same commit, and sessionTestThreeTrees two.
	sessionTestTwoTrees   = basetest.Prepare(sessionTestLinked("second"), basetest.Installed())
	sessionTestThreeTrees = basetest.Prepare(sessionTestLinked("second", "third"), basetest.Installed())

	// sessionTestStoppedRemedy is what a remedy leaves that was stopped after its moves, over a handoff commit of its own: the
	// commit below was refused.
	sessionTestStoppedRemedy = basetest.Prepare(func(m *basetest.Making) error {
		w := m.World
		return errors.Join(sessionTestMisplace(m), record.PrepushAppend(w, w.Root, record.PrepushKindRefused, ""),
			sessionTestFiles(w, map[string]string{record.OutputName + "/log.md": "x\n"}), sessionTestStopIn(w, true))
	}, basetest.Installed())
)

func sessionTestMisplace(m *basetest.Making) error {
	files := syncPathsTestFiles(m.World.Layout, "")
	files[sessionTestOld1], files[sessionTestOld2] = "one\n", "two\n"
	return errors.Join(sessionTestFirst(m), sessionTestCommit(m.World, "misplaced", files))
}

func sessionTestLinked(names ...string) func(m *basetest.Making) error {
	return func(m *basetest.Making) error {
		err := errors.Join(sessionTestMisplace(m), sessionTestRemote(m))
		for _, name := range names {
			err = errors.Join(err, sessionTestGits(m.World, []string{"worktree", "add", "-q", "--detach", m.Place(name)}))
		}
		return err
	}
}

func sessionTestRemedyWorld(t *testing.T) (base.World, *basetest.Control, *int) {
	t.Helper()
	return sessionTestRemedyCopy(t, sessionTestMisplaced)
}

func sessionTestRemedyCopy(t *testing.T, made *basetest.Prepared) (base.World, *basetest.Control, *int) {
	t.Helper()
	basetest.Alone(t)
	w, c := sessionTestCopy(t, made)
	return w, c, sessionTestPathRule(t)
}

// sessionTestTrees is a World over the main tree of a copy, and one over each linked worktree.
func sessionTestTrees(t *testing.T, made *basetest.Prepared, names ...string) (w base.World, c *basetest.Control, linked []base.World) {
	t.Helper()
	return sessionTestOver(t, names, func() (base.World, *basetest.Control, basetest.Places) { return made.Copy(t) })
}

// sessionTestTreesToChange is the same for a test that changes them with git between runs.
func sessionTestTreesToChange(t *testing.T, made *basetest.Prepared, names ...string) (w base.World, c *basetest.Control, linked []base.World) {
	t.Helper()
	return sessionTestOver(t, names, func() (base.World, *basetest.Control, basetest.Places) {
		return made.CopyToChange(t, basetest.BetweenRuns)
	})
}

func sessionTestOver(t *testing.T, names []string, copied func() (base.World, *basetest.Control, basetest.Places)) (w base.World, c *basetest.Control, linked []base.World) {
	t.Helper()
	basetest.Alone(t)
	sessionTestHome(t)
	w, c, places := copied()
	w = sessionTestNamed(w)
	for _, name := range names {
		v := w
		v.Root, v.Cwd = places[name], places[name]
		linked = append(linked, v)
	}
	sessionTestPathRule(t)
	return w, c, linked
}

// sessionTestRemedyWorldToChange is the same for a test that changes the repository with git, and says why.
func sessionTestRemedyWorldToChange(t *testing.T, made *basetest.Prepared, why basetest.WhyChange) (base.World, *basetest.Control, *int) {
	t.Helper()
	basetest.Alone(t)
	sessionTestHome(t)
	w, c, _ := made.CopyToChange(t, why)
	return sessionTestNamed(w), c, sessionTestPathRule(t)
}

// sessionTestPathRule puts the stand-in in the rule's place. What it gives is a number the stand-in adds to its count.
func sessionTestPathRule(t *testing.T) *int {
	t.Helper()
	extra := 0
	kept := sessionArtifactPaths
	sessionArtifactPaths = func(w base.World) base.Result {
		n := extra
		for _, f := range []string{sessionTestOld1, sessionTestOld2} {
			if _, err := w.FS.Lstat(w.Root + "/" + f); err == nil {
				n++
			}
		}
		if n == 0 {
			return base.Result{}
		}
		return base.Result{Exit: 1, Values: map[string]string{"blocking": strconv.Itoa(n)}}
	}
	t.Cleanup(func() { sessionArtifactPaths = kept })
	return &extra
}

func sessionTestRecord(t *testing.T, w base.World, kinds ...record.PrepushKind) {
	t.Helper()
	for _, k := range kinds {
		if err := record.PrepushAppend(w, w.Root, k, ""); err != nil {
			t.Fatal(err)
		}
	}
}

func sessionTestMarker(w base.World) string { return w.Root + "/.git/" + sessionRemedyMarkerName }

// sessionTestGitState is HEAD, the index and what differs from them, in one question: a path that is not listed is as HEAD
// has it in both.
func sessionTestGitState(t *testing.T, w base.World) string {
	t.Helper()
	return sessionTestGit(t, w, "status", "--porcelain=v2", "--branch", "--no-renames", "--ignored")
}

func sessionTestTree(t *testing.T, w base.World) string {
	t.Helper()
	return sessionTestGitState(t, w) + "\n" + syncTestTree(t, w, ".")
}

func TestSessionBlockedStates(t *testing.T) {
	const b, r, g = record.PrepushKindBlocked, record.PrepushKindRefused, record.PrepushKindGreen
	for name, c := range map[string]struct {
		kinds   []record.PrepushKind
		exit    int
		outcome string
	}{
		"blocked":            {[]record.PrepushKind{b}, 0, sessionPausedOutcome},
		"refused twice":      {[]record.PrepushKind{r, r}, 0, sessionPausedOutcome},
		"refused once":       {[]record.PrepushKind{r}, 1, sessionPushAgain},
		"green":              {[]record.PrepushKind{b, g}, 1, sessionNotRefused},
		"no line":            {nil, 1, sessionNotRefused},
		"blocked after a go": {[]record.PrepushKind{g, b}, 0, sessionPausedOutcome},
	} {
		w, out := sessionTestWorld(t)
		if err := record.HandoffEnter(w); err != nil {
			t.Fatal(err)
		}
		sessionTestRecord(t, w, c.kinds...)
		before := sessionTestTree(t, w)
		sessionTestWant(t, name, SessionHandoffBlocked(w, nil), c.exit, c.outcome)
		paused, _ := record.HandoffPaused(w)
		if paused != (c.exit == 0) {
			t.Errorf("%s: paused %v", name, paused)
		}
		if in, _ := record.HandoffEntered(w); !in {
			t.Errorf("%s: the entry marker is gone", name)
		}
		if c.exit == 0 {
			sessionTestHas(t, name, out.Stdout(), "REPORT to the operator in ONE line")
			if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
				t.Fatal(err)
			}
		}
		sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
	}
	w, _ := sessionTestWorld(t)
	if err := os.Mkdir(w.Root+"/.git/ai-dlc-prepush-refusals", 0o755); err != nil {
		t.Fatal(err)
	}
	sessionTestWant(t, "a record that cannot be read", SessionHandoffBlocked(w, nil), 2, sessionUntouched)
	if paused, _ := record.HandoffPaused(w); paused {
		t.Error("it paused on a record it could not read")
	}
	if r := SessionHandoffBlocked(w, []string{"x"}); r.Exit != 2 || len(r.Values) != 0 {
		t.Errorf("an argument: %+v", r)
	}
}

func TestSessionRemedyApplied(t *testing.T) {
	for _, dirtyRoot := range []bool{false, true} {
		w, c, _ := sessionTestRemedyWorld(t)
		sessionTestRecord(t, w, record.PrepushKindBlocked)
		if dirtyRoot {
			syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
		}
		sessionTestWant(t, "remedied", SessionHandoffBlocked(w, nil), 1, sessionRemedied)
		if syncTestExists(w, sessionTestOld1) || syncTestExists(w, sessionTestOld2) {
			t.Error("a file was not moved")
		}
		if got := sessionTestGit(t, w, "diff", "--cached", "--name-status", "-M"); strings.Count(got, "R100") != 2 {
			t.Errorf("staged:\n%s", got)
		}
		if paused, _ := record.HandoffPaused(w); paused {
			t.Error("a remedy that went through set the pause flag")
		}
		if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
			t.Error("the marker stands")
		}
		sessionTestHas(t, "stderr", c.Stderr(), sessionProgram+SessionHandoffCommitVerb)
		sessionTestWant(t, "the commit after it", SessionHandoffCommit(w, nil), 0, sessionCommitted)
	}
}

// What makes the remedy not apply: everything stays as it was but the pause flag.
func TestSessionRemedyNotEligible(t *testing.T) {
	const b, r = record.PrepushKindBlocked, record.PrepushKindRefused
	for name, c := range map[string]struct {
		kinds   []record.PrepushKind
		set     func(w *base.World, extra *int)
		untried bool
	}{
		"refused twice":        {[]record.PrepushKind{r, r}, func(w *base.World, _ *int) {}, true},
		"the distribution":     {[]record.PrepushKind{b}, func(w *base.World, _ *int) { w.Layout = base.Distribution }, true},
		"work outside":         {[]record.PrepushKind{b}, func(w *base.World, _ *int) { syncTestPut(t, *w, "work.txt", "mine\n") }, true},
		"an untracked file":    {[]record.PrepushKind{b}, func(w *base.World, _ *int) { syncTestPut(t, *w, "mine.txt", "mine\n") }, true},
		"more block than move": {[]record.PrepushKind{b}, func(w *base.World, n *int) { *n = 1 }, false},
		"the same, root dirty": {[]record.PrepushKind{b}, func(w *base.World, n *int) {
			*n = 1
			syncTestPut(t, *w, record.OutputName+"/log.md", "x\n")
		}, false},
		"a refusing commit hook": {[]record.PrepushKind{b}, func(w *base.World, _ *int) {
			syncTestPut(t, *w, record.OutputName+"/log.md", "x\n")
			sessionTestHooks(t, *w, "pre-commit", "exit 1\n")
		}, false},
		"the rule passes": {[]record.PrepushKind{b}, func(*base.World, *int) {
			sessionArtifactPaths = func(base.World) base.Result { return base.Result{} }
		}, false},
		"the rule cannot judge": {[]record.PrepushKind{b}, func(*base.World, *int) {
			sessionArtifactPaths = func(w base.World) base.Result { return base.Refuse(w, "cannot") }
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			w, out, extra := sessionTestRemedyWorld(t)
			sessionTestRecord(t, w, c.kinds...)
			c.set(&w, extra)
			before := sessionTestTree(t, w)
			r := SessionHandoffBlocked(w, nil)
			sessionTestWant(t, name, r, 0, sessionPausedOutcome)
			// Where it cannot apply it is not begun: no commit is made to be taken back.
			if c.untried && strings.Contains(out.Stderr(), "remedy") {
				t.Errorf("it was begun: %s", out.Stderr())
			}
			if r.Values["remedy"] != "none" {
				t.Errorf("remedy %q", r.Values["remedy"])
			}
			if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
				t.Fatal(err)
			}
			sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
			if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
				t.Error("the marker stands")
			}
		})
	}
}

// A leg that fails after the moves: the tree is put back, the pipeline root's commit is taken back, and a
// file another session wrote meanwhile stays.
func TestSessionRemedyRestored(t *testing.T) {
	for _, dirtyRoot := range []bool{false, true} {
		w, _, _ := sessionTestRemedyWorld(t)
		sessionTestRecord(t, w, record.PrepushKindBlocked)
		if dirtyRoot {
			syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
		}
		before := sessionTestTree(t, w)
		count := sessionArtifactPaths
		sessionArtifactPaths = func(w base.World) base.Result {
			r := count(w)
			if r.Exit == 0 {
				r = base.Result{Exit: 1, Values: map[string]string{"blocking": "1"}}
			}
			return r
		}
		r := SessionHandoffBlocked(w, nil)
		sessionTestWant(t, "restored", r, 0, sessionPausedOutcome)
		if r.Values["remedy"] != "failed-restored" {
			t.Errorf("remedy %q", r.Values["remedy"])
		}
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
		sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
		if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
			t.Error("the marker stands")
		}
	}

	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	calls := 0
	count := sessionArtifactPaths
	sessionArtifactPaths = func(w base.World) base.Result {
		if calls++; calls == 1 {
			return count(w)
		}
		syncTestPut(t, w, "teammate.txt", "theirs\n")
		return base.Result{Exit: 1}
	}
	r := SessionHandoffBlocked(w, nil)
	sessionTestWant(t, "a file written meanwhile", r, 2, sessionPausedNotRestored)
	if got := syncTestMust(t, w, "teammate.txt"); got != "theirs\n" {
		t.Error("the restore destroyed another session's file")
	}
	if !syncTestExists(w, sessionTestOld1) {
		t.Error("the listed moves were not put back")
	}
	if _, err := os.Lstat(sessionTestMarker(w)); err != nil {
		t.Error("the marker is gone while the tree is not at HEAD")
	}
	if paused, _ := record.HandoffPaused(w); !paused {
		t.Error("not paused")
	}
}

// sessionTestStop leaves the tree as a run stopped after its moves leaves it.
func sessionTestStop(t *testing.T, w base.World, commit bool) (before string) {
	t.Helper()
	before = sessionTestTree(t, w)
	if err := sessionTestStopIn(w, commit); err != nil {
		t.Fatal(err)
	}
	return before
}

func sessionTestStopIn(w base.World, commit bool) error {
	out := base.Git(w, w.Root, "rev-parse", "HEAD")
	head := strings.TrimSpace(string(out.Stdout))
	if out.Err != nil || out.Exit != 0 {
		return fmt.Errorf("no HEAD: %v exit %d", out.Err, out.Exit)
	}
	if commit {
		if err := sessionTestGits(w, []string{"add", "-A", "--", record.OutputName}, []string{"commit", "-q", "-m", SessionHandoffSubject}); err != nil {
			return err
		}
	}
	plan := SyncArtifactPaths(w, nil)
	pairs, ok := sessionPlannedPairs(plan.Exit, plan.Status, plan.Values, "2")
	if !ok {
		return fmt.Errorf("no plan: %+v", plan)
	}
	for at, text := range map[string]string{sessionRemedyMarkerName: head + "\n", sessionRemedyLogName: sessionPairsText(head, pairs)} {
		if err := os.WriteFile(filepath.Join(w.Root, ".git", at), []byte(text), 0o644); err != nil {
			return err
		}
	}
	if r := SyncArtifactPaths(w, []string{"--apply"}); r.Exit != 0 {
		return fmt.Errorf("apply: %+v", r)
	}
	return nil
}

func TestSessionRemedyRecovery(t *testing.T) {
	w, c, _ := sessionTestRemedyWorldToChange(t, sessionTestMisplaced, basetest.BetweenRuns)
	sessionTestRecord(t, w, record.PrepushKindRefused) // so that nothing follows the recovery
	for _, name := range []string{"every move made", "one move made", "a commit below the moves"} {
		commit, errs := name == "a commit below the moves", len(c.Stderr())
		if commit {
			syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
		}
		before := sessionTestStop(t, w, commit)
		if name == "one move made" { // as an apply leaves it that could not move every file
			data, err := os.ReadFile(w.Root + "/.git/" + sessionRemedyLogName)
			pairs := sessionPairsRead(string(data), sessionTestGit(t, w, "rev-parse", "HEAD"))
			if err != nil || len(pairs) != 2 {
				t.Fatalf("%v %v", pairs, err)
			}
			sessionTestGit(t, w, "mv", pairs[1].Dest, pairs[1].Src)
			if syncTestExists(w, pairs[0].Src) || !syncTestExists(w, pairs[1].Src) {
				t.Fatal("not one moved and one in its place")
			}
		}
		sessionTestWant(t, name, SessionHandoffBlocked(w, nil), 1, sessionPushAgain)
		sessionTestSame(t, name, before, sessionTestTree(t, w))
		if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
			t.Errorf("%s: the marker stands", name)
		}
		sessionTestHas(t, name, c.Stderr()[errs:], "beyond the remedy marker's recovery")
	}
}

// What a recovery must leave alone: each case changes nothing.
func TestSessionRemedyRecoveryKept(t *testing.T) {
	for name, row := range map[string]struct {
		commits bool // the row changes the repository with git
		set     func(w base.World)
	}{
		"work beside the moves": {false, func(w base.World) { syncTestPut(t, w, "work.txt", "mine\n") }},
		"another commit on top": {true, func(w base.World) {
			sessionTestGit(t, w, "commit", "-q", "-m", "mine")
			sessionTestRecord(t, w, record.PrepushKindRefused)
		}},
		"a marker that cannot be read": {false, func(w base.World) {
			if err := os.Remove(sessionTestMarker(w)); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(sessionTestMarker(w), 0o755); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		var w base.World
		if row.commits {
			w, _, _ = sessionTestRemedyWorldToChange(t, sessionTestMisplaced, basetest.OnlyThisTest)
		} else {
			w, _, _ = sessionTestRemedyWorld(t)
		}
		sessionTestRecord(t, w, record.PrepushKindRefused)
		sessionTestStop(t, w, false)
		row.set(w)
		before := sessionTestTree(t, w)
		sessionTestWant(t, name, SessionHandoffBlocked(w, nil), 1, sessionPushAgain)
		sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
		if _, err := os.Lstat(sessionTestMarker(w)); err != nil {
			t.Errorf("%s: the marker is gone", name)
		}
	}
}

// A log that lists a source HEAD does not hold cannot be put back, and the file at its destination stays.
func TestSessionRemedySourceNotHeld(t *testing.T) {
	w, c, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindRefused)
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	for at, text := range map[string]string{sessionRemedyMarkerName: head + "\n", sessionRemedyLogName: sessionPairsText(head, []sessionPair{{"never/held.md", "late/file.md"}})} {
		if err := os.WriteFile(filepath.Join(w.Root, ".git", at), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	syncTestPut(t, w, "late/file.md", "mine\n")
	before := sessionTestTree(t, w)
	SessionHandoffBlocked(w, nil)
	if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
	if !strings.Contains(c.Stdout(), "HEAD does not hold never/held.md") {
		t.Errorf("it said %q", c.Stdout())
	}
	if _, err := os.Lstat(sessionTestMarker(w)); err != nil {
		t.Error("the marker is gone")
	}
}

// A marker left over a remedy that went through and was committed is no recovery: the commit stays.
func TestSessionRemedyMarkerLeft(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestStop(t, w, false)
	sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
	sessionTestRecord(t, w, record.PrepushKindRefused)
	before := sessionTestTree(t, w)
	sessionTestWant(t, "a marker left over", SessionHandoffBlocked(w, nil), 1, sessionPushAgain)
	sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
	if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
		t.Error("the marker stands")
	}
}

// sessionTestLeft writes a marker and a log as a stopped remedy leaves them.
func sessionTestLeft(t *testing.T, w base.World, marker, log string) {
	t.Helper()
	for at, text := range map[string]string{sessionRemedyMarkerName: marker + "\n", sessionRemedyLogName: log} {
		if err := os.WriteFile(filepath.Join(w.Root, ".git", at), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Moves no log of this package lists, a log that cannot be read, work written at an end of a move, and a
// link above a destination: the marker stays, nothing is changed, and the reason is said. Since nothing is changed, the
// rows share two repositories; before each row all that any row changes is put as it was, so they pass in any order.
func TestSessionRemedyNothingPutBack(t *testing.T) {
	const old3, new3 = record.OutputName + "/alone/a.md", record.OutputName + "/new.md"
	must := func(errs ...error) {
		t.Helper()
		for _, err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	type row struct {
		set  func()
		says string
	}
	run := func(w base.World, out *basetest.Control, stopped func(), rows map[string]row) {
		t.Helper()
		start := syncTestTree(t, w, ".")
		for name, c := range rows {
			stopped()
			sessionTestSame(t, "before "+name, start, syncTestTree(t, w, "."))
			c.set()
			before, from := sessionTestTree(t, w), len(out.Stdout())
			sessionTestWant(t, name, SessionHandoffBlocked(w, nil), 1, sessionPushAgain)
			sessionTestSame(t, name, before, sessionTestTree(t, w))
			sessionTestHas(t, name, out.Stdout()[from:], c.says, "stays and nothing was restored")
			if _, err := os.Lstat(sessionTestMarker(w)); err != nil {
				t.Errorf("%s: the marker is gone", name)
			}
		}
	}

	w, out, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindRefused)
	sessionTestStop(t, w, false)
	if err := os.MkdirAll(filepath.Dir(w.Root+"/"+sessionTestOld1), 0o755); err != nil {
		t.Fatal(err)
	}
	log := w.Root + "/.git/" + sessionRemedyLogName
	listed, err := os.ReadFile(log)
	pairs := sessionPairsRead(string(listed), sessionTestGit(t, w, "rev-parse", "HEAD"))
	if err != nil || len(pairs) != 2 {
		t.Fatalf("%v %v", pairs, err)
	}
	dest := w.Root + "/" + pairs[0].Dest
	dir, away, held := filepath.Dir(dest), filepath.Join(t.TempDir(), "away"), syncTestMust(t, w, pairs[0].Dest)
	run(w, out, func() {
		must(os.RemoveAll(log), os.WriteFile(log, listed, 0o644), os.RemoveAll(w.Root+"/"+sessionTestOld1))
		if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
			must(err, os.Remove(dir), os.Rename(away, dir))
		}
		syncTestPut(t, w, pairs[0].Dest, held)
	}, map[string]row{
		"a log in another form": {func() { must(os.WriteFile(log, []byte("Planned moves, in full:\n"), 0o644)) },
			"does not say which files were moved"},
		"no log":                     {func() { must(os.Remove(log)) }, "does not say which files were moved"},
		"a log that is a directory":  {func() { must(os.Remove(log), os.Mkdir(log, 0o755)) }, "cannot be read"},
		"an edit at a destination":   {func() { syncTestPut(t, w, pairs[0].Dest, "edited since\n") }, "work was written at "},
		"a new file at a source":     {func() { syncTestPut(t, w, sessionTestOld1, "edited since\n") }, "work was written at "},
		"a directory at a source":    {func() { syncTestPut(t, w, sessionTestOld1+"/x", "edited since\n") }, "work was written at "},
		"a link above a destination": {func() { must(os.Rename(dir, away), os.Symlink(away, dir)) }, "is no directory now"},
	})

	// One move whose source was alone in its directory.
	w, out, _ = sessionTestRemedyWorldToChange(t, sessionTestMisplaced, basetest.OnlyThisTest)
	syncTestPut(t, w, old3, "three\n")
	sessionTestGit(t, w, "add", "-A", "-f")
	sessionTestGit(t, w, "commit", "-q", "-m", "x")
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	sessionTestGit(t, w, "mv", old3, new3)
	above, elsewhere := filepath.Dir(w.Root+"/"+old3), t.TempDir()
	must(os.MkdirAll(above, 0o755))
	sessionTestLeft(t, w, head, sessionPairsText(head, []sessionPair{{old3, new3}}))
	sessionTestRecord(t, w, record.PrepushKindRefused)
	run(w, out, func() { must(os.Remove(above), os.Mkdir(above, 0o755)) }, map[string]row{
		"a file above a source": {func() { must(os.Remove(above), os.WriteFile(above, []byte("mine\n"), 0o644)) }, "is no directory now"},
		"a link above a source": {func() { must(os.Remove(above), os.Symlink(elsewhere, above)) }, "is no directory now"},
	})
}

// Stopped before any move was planned, over a dirty state directory: nothing is owed and the marker goes.
func TestSessionRemedyStoppedFirst(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindRefused)
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	sessionTestLeft(t, w, head, sessionLogOpen+head+"\n== check\n")
	before := sessionTestTree(t, w)
	sessionTestWant(t, "stopped first", SessionHandoffBlocked(w, nil), 1, sessionPushAgain)
	sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
	if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
		t.Error("the marker stands")
	}
}

// A handoff commit of real work on top of the marker's commit is not the remedy's, and stays.
func TestSessionRemedyWorkOnTop(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	sessionTestLeft(t, w, head, sessionLogOpen+head+"\n")
	syncTestPut(t, w, "feature.txt", "x\n")
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
	sessionTestRecord(t, w, record.PrepushKindRefused)
	before := sessionTestTree(t, w)
	sessionTestWant(t, "work on top", SessionHandoffBlocked(w, nil), 1, sessionPushAgain)
	sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
}

func TestSessionStateOnly(t *testing.T) {
	for list, want := range map[string]bool{
		"":                                  false,
		"p/" + record.OutputName + "/a\x00": true,
		"p/" + record.OutputName + "/a\x00p/x\x00": false,
		record.OutputName + "/a\x00":               false,
		"p/" + record.OutputName + "x/a\x00":       false,
	} {
		if got := sessionStateOnly([]byte(list), "p/"); got != want {
			t.Errorf("%q: %v", list, got)
		}
	}
}

// A recovery git stops halfway does not answer that nothing was touched.
func TestSessionRemedyRecoveryHalfway(t *testing.T) {
	for _, verb := range []string{"checkout", "--mixed"} {
		made := sessionTestMisplaced
		if verb == "--mixed" {
			made = sessionTestStoppedRemedy
		}
		w, _, _ := sessionTestRemedyCopy(t, made)
		if verb != "--mixed" {
			sessionTestRecord(t, w, record.PrepushKindRefused)
			sessionTestStop(t, w, false)
		}
		run := w.Run
		w.Run = func(c base.Cmd) base.Out {
			for _, a := range c.Argv {
				if a == verb {
					return base.Out{Exit: 1, Stderr: []byte("stopped\n")}
				}
			}
			return run(c)
		}
		sessionTestWant(t, verb, SessionHandoffBlocked(w, nil), 2, sessionRecoveryFailed)
		if _, err := os.Lstat(sessionTestMarker(w)); err != nil {
			t.Errorf("%s: the marker is gone", verb)
		}
	}
}

// sessionTestLines makes the push hook's record anew: the lines of the refused commit x, then those of head.
func sessionTestLines(t *testing.T, w base.World, x string, below []record.PrepushKind, head string, kinds []record.PrepushKind) {
	t.Helper()
	if err := os.Remove(w.Root + "/.git/ai-dlc-prepush-refusals"); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for i, k := range append(append([]record.PrepushKind{}, below...), kinds...) {
		at := x
		if i >= len(below) {
			at = head
		}
		if err := record.PrepushAppend(w, w.Root, k, at); err != nil {
			t.Fatal(err)
		}
	}
}

// sessionTestBelow asks what the finish and the blocked verb ask of a commit that its own lines do not refuse: whether
// the refusal of x, the commit below it, is HEAD's too. It gives the reason said.
func sessionTestBelow(t *testing.T, label string, w base.World, x string, refused bool) string {
	t.Helper()
	below, why, err := sessionRefusedBelow(w, record.PrepushStateFor(w, w.Root, ""))
	switch {
	case err != nil:
		t.Errorf("%s: %v", label, err)
	case refused && (below.Head != x || !below.Refused() || !strings.Contains(why, x)):
		t.Errorf("%s: the refusal of %s does not stand: %+v %q", label, x, below, why)
	case !refused && why != "":
		t.Errorf("%s: a refusal stands: %+v %q", label, below, why)
	}
	return why
}

// sessionTestStopped leaves the tree as a run stopped after its moves, over its own commit of the state directory. The
// function it gives puts that state back, whatever a recovery made of it, and names that commit.
func sessionTestStopped(t *testing.T, w base.World) func() string {
	t.Helper()
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	sessionTestStop(t, w, true)
	log, err := os.ReadFile(w.Root + "/.git/" + sessionRemedyLogName)
	if err != nil {
		t.Fatal(err)
	}
	head, index := sessionTestGit(t, w, "rev-parse", "HEAD"), sessionTestGit(t, w, "write-tree")
	return func() string {
		t.Helper()
		sessionTestGit(t, w, "reset", "-q", "--soft", head)
		sessionTestGit(t, w, "read-tree", "-u", "--reset", index)
		if err := os.RemoveAll(w.Root + "/.git/" + sessionRemedyLogName); err != nil {
			t.Fatal(err)
		}
		sessionTestLeft(t, w, x, string(log))
		return head
	}
}

// sessionTestWaiver asks for the waiver of a push that a hook refused.
func sessionTestWaiver(t *testing.T, label string, w base.World) {
	t.Helper()
	sessionTestWant(t, label+": the waiver", SessionHandoffFinish(w, []string{"--unpublished", "offline"}), 1, sessionHookRefused)
}

// A recovery that puts nothing back still takes HEAD off the remedy's own commit, touching no file and
// nothing staged; the refusal is seen again, so the handoff pauses and the push cannot be waived.
func TestSessionRemedyKeptGoesBack(t *testing.T) {
	w, out, _ := sessionTestRemedyWorldToChange(t, sessionTestRefusable, basetest.BetweenRuns)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	stopped := sessionTestStopped(t, w)
	log := w.Root + "/.git/" + sessionRemedyLogName
	for name, set := range map[string]func(){
		"an edit at an end": func() { syncTestPut(t, w, sessionTestOld1, "edited since\n") },
		"work beside the moves": func() {
			syncTestPut(t, w, "work.txt", "staged\n")
			sessionTestGit(t, w, "add", "work.txt")
			syncTestPut(t, w, "work.txt", "later\n")
		},
		"a log in another form": func() {
			if err := os.WriteFile(log, []byte("other\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"a log that is a directory": func() {
			if err := os.Remove(log); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(log, 0o755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		if err := os.RemoveAll(w.Root + "/" + sessionTestOld1); err != nil { // the row before may have left it, and git does not know it
			t.Fatal(err)
		}
		stopped()
		set()
		index, files, from := sessionTestGit(t, w, "ls-files", "-s"), syncTestTree(t, w, "."), len(out.Stdout())
		sessionTestBelow(t, name+", before", w, x, true)
		sessionTestWant(t, name, SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
		if sessionTestGit(t, w, "rev-parse", "HEAD") != x {
			t.Errorf("%s: HEAD is not back", name)
		}
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
		sessionTestSame(t, name+": the index", index, sessionTestGit(t, w, "ls-files", "-s"))
		sessionTestSame(t, name+": the files", files, syncTestTree(t, w, "."))
		sessionTestHas(t, name, out.Stdout()[from:], "HEAD is back at "+x)
		if _, err := os.Lstat(sessionTestMarker(w)); err != nil {
			t.Errorf("%s: the marker is gone", name)
		}
		if name == "a log in another form" { // HEAD is the refused commit in every row
			sessionTestWaiver(t, name, w)
		}
	}
}

// The waiver goes by the answer for the commit below a handoff commit, with a marker and with none. A marker that
// cannot be read is no answer.
func TestSessionWaiverOverAMarker(t *testing.T) {
	for name, c := range map[string]struct {
		kind   record.PrepushKind
		marker bool
		exit   int
	}{
		"refused below":            {record.PrepushKindBlocked, true, 1},
		"let through below":        {record.PrepushKindGreen, true, 0},
		"refused below, no marker": {record.PrepushKindBlocked, false, 1},
		"let through, no marker":   {record.PrepushKindGreen, false, 0},
		"work on top":              {record.PrepushKindBlocked, true, 1},
	} {
		w, _ := sessionTestCopy(t, sessionTestOneRemote)
		sessionTestRecord(t, w, c.kind)
		head := sessionTestGit(t, w, "rev-parse", "HEAD")
		syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
		if name == "work on top" { // not the remedy's commit, and no repair of the refused one
			syncTestPut(t, w, "feature.txt", "x\n")
		}
		sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
		if c.marker {
			sessionTestLeft(t, w, head, sessionLogOpen+head+"\n")
		}
		if r := SessionHandoffFinish(w, []string{"--unpublished", "offline"}); r.Exit != c.exit {
			t.Errorf("%s: %+v", name, r)
		}
	}
	w, _ := sessionTestCopy(t, sessionTestOneRemote)
	if err := os.Mkdir(sessionTestMarker(w), 0o755); err != nil {
		t.Fatal(err)
	}
	if r := SessionHandoffFinish(w, []string{"--unpublished", "offline"}); r.Exit != 2 {
		t.Errorf("a marker that cannot be read: %+v", r)
	}

	// The hook's own record gives no answer: the finish takes the waiver, and so offers it.
	w, c := sessionTestCopy(t, sessionTestOneRemote)
	if err := os.Mkdir(w.Root+"/.git/ai-dlc-prepush-refusals", 0o755); err != nil {
		t.Fatal(err)
	}
	if hook := record.PrepushStateFor(w, w.Root, ""); !hook.Unreadable() {
		t.Fatalf("the record is read: %+v", hook)
	}
	sessionTestWant(t, "no record: no reason", SessionHandoffFinish(w, nil), 1, sessionUnpushed)
	sessionTestHas(t, "no record: no reason", c.Stderr(), "--unpublished <no-remote|offline|protected>")
	sessionTestWant(t, "no record: the waiver", SessionHandoffFinish(w, []string{"--unpublished", "offline"}), 0, sessionFinished)
}

// A file that reads as HEAD's text under the attributes of either end of its move was not edited.
func TestSessionRemedyAttributes(t *testing.T) {
	w, _, _ := sessionTestRemedyWorldToChange(t, sessionTestRefusable, basetest.OnlyThisTest)
	syncTestPut(t, w, filepath.Dir(sessionTestOld2)+"/.gitattributes", "/sprint-7-two.md text eol=crlf\n")
	syncTestPut(t, w, sessionTestOld2, "two\r\n")
	sessionTestGit(t, w, "add", "-A", "-f")
	sessionTestGit(t, w, "commit", "-q", "-m", "crlf")
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	before := sessionTestTree(t, w)
	count := sessionArtifactPaths
	sessionArtifactPaths = func(w base.World) base.Result {
		r := count(w)
		if r.Exit == 0 {
			r = base.Result{Exit: 1}
		}
		return r
	}
	r := SessionHandoffBlocked(w, nil)
	if sessionTestWant(t, "attributes", r, 0, sessionPausedOutcome); r.Values["remedy"] != "failed-restored" {
		t.Errorf("%+v", r)
	}
	if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
		t.Fatal(err)
	}
	sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
	sessionTestWaiver(t, "attributes", w)
}

// A caller's own commit of the state directory that lacks a listed source is not the remedy's: it stays, its
// own line in the hook's record decides, and with no line the push can be waived. One that the log cannot tell
// from the remedy's is taken back whatever the hook said of it, and made again it stands. Every row begins with
// HEAD and the index back at the same commit, whose files no row changes; the record, the marker and the log are files,
// and what a pause or a finish of the row before left is taken away.
func TestSessionRemedyCallersCommit(t *testing.T) {
	const b, g = record.PrepushKindBlocked, record.PrepushKindGreen
	w, _, _ := sessionTestRemedyWorldToChange(t, sessionTestRefusable, basetest.BetweenRuns)
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	sessionTestStop(t, w, false)
	moves, err := os.ReadFile(w.Root + "/.git/" + sessionRemedyLogName)
	if err != nil {
		t.Fatal(err)
	}
	syncTestPut(t, w, sessionTestOld1, "new text\n")
	sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	logs := map[string]string{"": string(moves), "other": "other\n", "none": sessionLogOpen + x + "\n"}
	begin := func(log string, kinds []record.PrepushKind) {
		t.Helper()
		if err := errors.Join(record.HandoffPauseClear(w), record.HandoffDriverSignalClear(w, record.HandoffDriverHandoff)); err != nil {
			t.Fatal(err)
		}
		sessionTestGit(t, w, "reset", "-q", "--mixed", head)
		sessionTestLeft(t, w, x, logs[log])
		sessionTestLines(t, w, x, []record.PrepushKind{b}, head, kinds)
	}
	sessionArtifactPaths = func(base.World) base.Result { return base.Result{} } // no new remedy
	for name, c := range map[string]struct {
		kind  []record.PrepushKind
		log   string // "" is the one that lists the moves
		waive bool
		back  bool // HEAD is taken back
		gone  bool // the marker is removed
		again bool // the way on is walked too, once for each of the two ends of the marker
	}{
		"let through":              {[]record.PrepushKind{g}, "", true, false, true, false},
		"no line":                  {nil, "", false, false, true, false},
		"blocked":                  {[]record.PrepushKind{b}, "", false, false, true, false},
		"let through, another log": {[]record.PrepushKind{g}, "other", false, true, false, false},
		"blocked, another log":     {[]record.PrepushKind{b}, "other", false, true, false, true},
		"no line, another log":     {nil, "other", false, true, false, false},
		"let through, no moves":    {[]record.PrepushKind{g}, "none", false, true, true, false},
		"no line, no moves":        {nil, "none", false, true, true, true},
	} {
		begin(c.log, c.kind)
		SessionHandoffBlocked(w, nil)
		at := sessionTestGit(t, w, "rev-parse", "HEAD")
		if want := map[bool]string{true: x, false: head}[c.back]; at != want {
			t.Errorf("%s: HEAD is %s, want %s", name, at, want)
		}
		if _, err := os.Lstat(sessionTestMarker(w)); os.IsNotExist(err) != c.gone {
			t.Errorf("%s: the marker: %v", name, err)
		}
		if !c.back || c.again { // taken back, HEAD is the refused commit in every row
			if r := SessionHandoffFinish(w, []string{"--unpublished", "offline"}); (r.Exit == 0) != c.waive {
				t.Errorf("%s: the waiver: %+v", name, r)
			}
		}
		if c.again { // the way on
			if !c.gone {
				if err := os.Remove(sessionTestMarker(w)); err != nil {
					t.Fatal(err)
				}
			}
			sessionTestWant(t, name+": the commit again", SessionHandoffCommit(w, nil), 0, sessionCommitted)
			sessionTestRecord(t, w, g)
			sessionTestWant(t, name+": the waiver in the end", SessionHandoffFinish(w, []string{"--unpublished", "offline"}), 0, sessionFinished)
		}
	}
	// Asked before the recovery, too.
	begin("", nil)
	sessionTestBelow(t, "one of the two moves alone", w, x, true)
	begin("other", nil)
	sessionTestBelow(t, "no line, another log", w, x, true)
	begin("other", []record.PrepushKind{g})
	sessionTestBelow(t, "let through, another log", w, x, true)
}

// The remedy's own commit is taken back whatever line the hook wrote for it, and until then the refusal below
// it holds the push: a push of it that was killed, or let through with the moves in the tree, settles nothing. The
// recovery runs once for each answer the record gives; every way to that answer is asked before it.
func TestSessionRemedyOwnCommitLines(t *testing.T) {
	const b, g, once = record.PrepushKindBlocked, record.PrepushKindGreen, record.PrepushKindRefused
	w, _, _ := sessionTestRemedyWorldToChange(t, sessionTestRefusable, basetest.BetweenRuns)
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	stopped := sessionTestStopped(t, w)
	sessionArtifactPaths = func(base.World) base.Result { return base.Result{} } // no new remedy
	for name, c := range map[string]struct {
		kinds []record.PrepushKind
		run   bool
	}{
		"none": {nil, true}, "killed once": {[]record.PrepushKind{once}, true}, "let through": {[]record.PrepushKind{g}, true},
		"let through, then killed": {[]record.PrepushKind{g, once}, false}, "blocked, then killed": {[]record.PrepushKind{b, once}, false},
		"blocked": {[]record.PrepushKind{b}, true}, "killed twice": {[]record.PrepushKind{once, once}, true},
	} {
		head := stopped()
		sessionTestLines(t, w, x, []record.PrepushKind{b}, head, c.kinds)
		sessionTestBelow(t, name, w, x, true)
		if !c.run {
			continue
		}
		sessionTestWant(t, name, SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
		if got := sessionTestGit(t, w, "rev-parse", "HEAD"); got != x {
			t.Errorf("%s: HEAD is not back", name)
		}
		if !syncTestExists(w, sessionTestOld1) || !syncTestExists(w, sessionTestOld2) {
			t.Errorf("%s: a file is not back", name)
		}
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
	}
	// The finish itself, over a commit that the hook let through while the marker of the refused one stands.
	sessionTestLines(t, w, x, []record.PrepushKind{b}, stopped(), []record.PrepushKind{g})
	sessionTestWaiver(t, "before", w)
	sessionTestWant(t, "the recovery", SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
	sessionTestWaiver(t, "after", w)
}

// Nothing was moved and the commit stands on top: git that cannot take it back, and a record that cannot be
// read once it is, are recoveries that failed.
func TestSessionRemedyBackFails(t *testing.T) {
	for _, git := range []bool{true, false} {
		w, _, _ := sessionTestRemedyWorld(t)
		sessionTestRecord(t, w, record.PrepushKindBlocked)
		head := sessionTestGit(t, w, "rev-parse", "HEAD")
		syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
		sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
		sessionTestLeft(t, w, head, sessionLogOpen+head+"\n")
		run := w.Run
		w.Run = func(c base.Cmd) base.Out {
			mixed := strings.Contains(strings.Join(c.Argv, " "), "--mixed")
			if mixed && git {
				return base.Out{Exit: 1, Stderr: []byte("stopped\n")}
			}
			out := run(c)
			if at := w.Root + "/.git/ai-dlc-prepush-refusals"; mixed {
				if os.Remove(at) != nil || os.Mkdir(at, 0o755) != nil {
					t.Error("the record is as it was")
				}
			}
			return out
		}
		sessionTestWant(t, "going back", SessionHandoffBlocked(w, nil), 2, sessionRecoveryFailed)
	}
}

// During a run: work that appears before the apply stops it with nothing moved; a file written at a
// destination meanwhile is not removed; and a rule that cannot judge after the moves is no pass.
func TestSessionRemedyMeanwhile(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	fs := w.FS
	w.FS = sessionTestMarked{fs, sessionTestMarker(w), func() { syncTestPut(t, w, "teammate.txt", "theirs\n") }}
	r := SessionHandoffBlocked(w, nil)
	w.FS = fs
	if sessionTestWant(t, "work before the apply", r, 0, sessionPausedOutcome); r.Values["remedy"] != "none" || !syncTestExists(w, sessionTestOld1) || !syncTestExists(w, "teammate.txt") {
		t.Errorf("%+v", r)
	}

	w, _, _ = sessionTestRemedyCopy(t, sessionTestRefusable)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	plan := SyncArtifactPaths(w, nil)
	pairs, ok := sessionPlannedPairs(plan.Exit, plan.Status, plan.Values, "2")
	if !ok {
		t.Fatalf("no plan: %+v", plan)
	}
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	fs, run := w.FS, w.Run
	marked, w0 := false, w
	w.FS = sessionTestMarked{fs, sessionTestMarker(w), func() { marked = true }}
	w.Run = func(c base.Cmd) base.Out {
		out := run(c)
		if marked && len(c.Argv) > 1 && c.Argv[1] == "status" && sessionTestGit(t, w0, "rev-parse", "HEAD") != head { // the last look before the apply
			marked = false
			syncTestPut(t, w, pairs[1].Dest, "theirs\n")
		}
		return out
	}
	r = SessionHandoffBlocked(w, nil)
	w.FS, w.Run = fs, run
	sessionTestWant(t, "a file at a destination", r, 2, sessionPausedNotRestored)
	if syncTestMust(t, w, pairs[1].Dest) != "theirs\n" {
		t.Error("another session's file was destroyed")
	}
	if sessionTestGit(t, w, "rev-parse", "HEAD") != head {
		t.Error("HEAD is not back at the refused commit")
	}
	sessionTestWaiver(t, "a file at a destination", w)

	w, _, _ = sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	count := sessionArtifactPaths
	sessionArtifactPaths = func(w base.World) base.Result {
		r := count(w)
		if r.Exit == 0 {
			r = base.Result{Exit: 2}
		}
		return r
	}
	r = SessionHandoffBlocked(w, nil)
	if sessionTestWant(t, "no judgement after the moves", r, 0, sessionPausedOutcome); r.Values["remedy"] != "failed-restored" || !syncTestExists(w, sessionTestOld1) {
		t.Errorf("%+v", r)
	}
}

// sessionTestMarked calls then once the marker has been written.
type sessionTestMarked struct {
	base.FS
	marker string
	then   func()
}

func (f sessionTestMarked) WriteFile(p string, data []byte, mode uint32) error {
	err := f.FS.WriteFile(p, data, mode)
	if p == f.marker {
		f.then()
	}
	return err
}

// The log of an earlier remedy beside a new marker lists nothing for it.
func TestSessionRemedyOldLog(t *testing.T) {
	w, _, _ := sessionTestRemedyWorldToChange(t, sessionTestMisplaced, basetest.OnlyThisTest)
	sessionTestRecord(t, w, record.PrepushKindRefused)
	syncTestPut(t, w, "notes.md", "mine\n")
	sessionTestGit(t, w, "add", "-A")
	sessionTestGit(t, w, "commit", "-q", "-m", "x")
	sessionTestRecord(t, w, record.PrepushKindRefused)
	head := sessionTestGit(t, w, "rev-parse", "HEAD")
	old := sessionPairsText(strings.Repeat("0", len(head)), []sessionPair{{"work.txt", "late/file.md"}})
	for at, text := range map[string]string{sessionRemedyMarkerName: head + "\n", sessionRemedyLogName: old} {
		if err := os.WriteFile(filepath.Join(w.Root, ".git", at), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	syncTestPut(t, w, "late/file.md", "mine too\n")
	sessionTestWant(t, "an old log", SessionHandoffBlocked(w, nil), 1, sessionPushAgain)
	if syncTestMust(t, w, "late/file.md") != "mine too\n" {
		t.Error("a file an old log lists was removed")
	}
}

// A signal once the moves are staged, and one between two moves: the verb goes no further, and the next run
// puts everything back.
func TestSessionRemedySignal(t *testing.T) {
	for _, staged := range []bool{true, false} {
		w, _, _ := sessionTestRemedyWorld(t)
		sessionTestRecord(t, w, record.PrepushKindBlocked)
		before := sessionTestTree(t, w)
		e := base.NewExits()
		sw := w
		sw.Run = base.OSRunExits(w.Cwd, basetest.CleanEnv, e)
		ended := make(chan int)
		end := func() { ended <- base.EndOnSignal(sw, "t", 15) }
		calls := 0
		count := sessionArtifactPaths
		if staged {
			sessionArtifactPaths = func(w base.World) base.Result {
				if calls++; calls == 2 {
					end()
				}
				return count(w)
			}
		} else {
			sw.FS = syncPathsHook{FS: w.FS, read: func(p string) {
				// The first planned file has been moved; the second is about to be.
				if strings.HasSuffix(p, sessionTestOld2) && !syncTestExists(w, sessionTestOld1) {
					if calls++; calls == 1 {
						end()
					}
				}
			}}
		}
		sw = sw.WithExits(e)
		go SessionHandoffBlocked(sw, nil)
		if exit := <-ended; exit != 143 {
			t.Fatalf("exit %d", exit)
		}
		sessionArtifactPaths = count
		if _, err := os.Lstat(sessionTestMarker(w)); err != nil {
			t.Fatal("no marker stands after the signal")
		}
		if syncTestExists(w, sessionTestOld1) == staged {
			t.Errorf("staged %v: the first file is not where the signal should have left it", staged)
		}
		// Refused once now, so that the next run recovers and does no more.
		sessionTestRecord(t, w, record.PrepushKindGreen, record.PrepushKindRefused)
		sessionTestWant(t, "the next run", SessionHandoffBlocked(w, nil), 1, sessionPushAgain)
		sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
	}
}

// The refusal of the commit below a handoff commit holds with no marker: finish refuses the waiver, blocked pauses and
// leaves HEAD where it is. A line that lets HEAD through ends it, and so does HEAD holding every move that the remedy
// logged for the refused commit; no logged move is no repair. The rows ask the function both verbs ask, over one
// repository: what differs between them is the commit on top, the record and the log.
func TestSessionRefusedBelowNoMarker(t *testing.T) {
	const b, r, g = record.PrepushKindBlocked, record.PrepushKindRefused, record.PrepushKindGreen
	w, out, _ := sessionTestRemedyWorldToChange(t, sessionTestRefusable, basetest.BetweenRuns)
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	own := w.Root + "/.git/" + sessionRemedyLogName
	other := w.Root + "/.git/" + sessionRemedyLogTree + "other"
	unread := w.Root + "/.git/" + sessionRemedyLogTree + "a"
	// logs leaves the one log at a path, or none.
	logs := func(at, text string) {
		t.Helper()
		for _, p := range []string{own, other, unread} {
			if err := os.RemoveAll(p); err != nil {
				t.Fatal(err)
			}
		}
		if at != "" {
			if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	lines := func(below, head []record.PrepushKind) {
		t.Helper()
		sessionTestLines(t, w, x, below, sessionTestGit(t, w, "rev-parse", "HEAD"), head)
	}
	commit := func(args ...string) {
		t.Helper()
		sessionTestGit(t, w, "add", "-A")
		sessionTestGit(t, w, append([]string{"commit", "-q"}, args...)...)
	}
	stands := func(name string) {
		t.Helper()
		if why := sessionTestBelow(t, name, w, x, true); !strings.Contains(why, "it does not hold the moves") {
			t.Errorf("%s: %s", name, why)
		}
	}
	ended := func(name string) {
		t.Helper()
		sessionTestBelow(t, name, w, x, false)
	}
	// remedied goes back to the refused commit, runs the remedy over what set leaves there, and gives its log.
	remedied := func(set func()) string {
		t.Helper()
		sessionTestGit(t, w, "reset", "-q", "--hard", x)
		logs("", "")
		set()
		sessionTestWant(t, "the remedy", SessionHandoffBlocked(w, nil), 1, sessionRemedied)
		if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
			t.Fatalf("a marker stands: %v", err)
		}
		text, err := os.ReadFile(own)
		if err != nil || len(sessionPairsRead(string(text), x)) == 0 {
			t.Fatalf("the remedy's log: %q %v", text, err)
		}
		return string(text)
	}
	blocked := []record.PrepushKind{b}

	// Work on top of the refused commit.
	syncTestPut(t, w, "feature.txt", "x\n")
	commit("-m", SessionHandoffSubject)
	work := sessionTestGit(t, w, "rev-parse", "HEAD")
	for name, c := range map[string]struct {
		below, head []record.PrepushKind
		stands      bool
	}{
		"refused twice below":            {[]record.PrepushKind{r, r}, nil, true},
		"refused once below":             {[]record.PrepushKind{r}, nil, false},
		"HEAD let through":               {blocked, []record.PrepushKind{g}, false},
		"HEAD let through, then refused": {blocked, []record.PrepushKind{g, r}, true},
	} {
		lines(c.below, c.head)
		if c.stands {
			stands(name)
		} else {
			ended(name)
		}
	}
	lines(blocked, nil)
	logs(own, sessionLogOpen+x+"\n")
	stands("a remedy that planned nothing")
	logs(own, sessionPairsText(x, nil))
	stands("a list of no moves")
	logs("", "")
	// Both verbs whole, for each answer the hook itself can have for HEAD here.
	for name, c := range map[string]struct{ below, head []record.PrepushKind }{
		"work, the remedy never ran":             {blocked, nil},
		"HEAD refused once, refused twice below": {[]record.PrepushKind{r, r}, []record.PrepushKind{r}},
	} {
		lines(c.below, c.head)
		from, fromErr := len(out.Stdout()), len(out.Stderr())
		sessionTestWaiver(t, name, w)
		sessionTestHas(t, name, out.Stdout()[from:]+out.Stderr()[fromErr:], "HEAD is a handoff commit on top of "+x+", which the pre-push hook refused, and it does not hold the moves")
		sessionTestWant(t, name+": blocked", SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
		if got := sessionTestGit(t, w, "rev-parse", "HEAD"); got != work {
			t.Errorf("%s: HEAD went to %s", name, got)
		}
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
	}
	lines(blocked, nil) // the rows above run in any order, and each leaves its own record

	commit("--amend", "-m", "a fix")
	ended("another subject")
	sessionTestGit(t, w, "reset", "-q", "--hard", x)
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	commit("-m", SessionHandoffSubject)
	stands("state alone")

	// The commit of a remedy's moves, and what is made of it.
	text := remedied(func() {})
	pairs := sessionPairsRead(text, x)
	if len(pairs) != 2 || pairs[1].Src != sessionTestOld2 {
		t.Fatalf("the moves: %v", pairs)
	}
	sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
	moves := sessionTestGit(t, w, "rev-parse", "HEAD")
	ended("every move")
	logs(own, strings.ReplaceAll(text, x, strings.Repeat("a", 40)))
	stands("every move, logged for another commit")
	logs(own, strings.ReplaceAll(text, sessionPairSrc+sessionTestOld2+"\n", sessionPairSrc+sessionTestOld2+"\x00\n"))
	stands("a source with a NUL")
	logs(own, strings.ReplaceAll(text, "\n"+sessionPairsClose, "\x00\n"+sessionPairsClose))
	stands("a destination with a NUL")
	logs(other, text)
	ended("every move, logged by another work tree")
	if err := os.Mkdir(unread, 0o755); err != nil {
		t.Fatal(err)
	}
	ended("every move, beside a log that cannot be read")

	logs(own, text)
	syncTestPut(t, w, "feature.txt", "x\n")
	commit("--amend", "--no-edit")
	ended("every move and work")
	syncTestPut(t, w, sessionTestOld2, "two\n")
	commit("--amend", "--no-edit")
	stands("a source is back")
	logs(other, text)
	stands("half of them, logged by another work tree")
	logs(own, text)
	for _, p := range []string{sessionTestOld2, pairs[1].Dest} {
		if err := os.Remove(w.Root + "/" + p); err != nil {
			t.Fatal(err)
		}
	}
	commit("--amend", "--no-edit")
	stands("a destination is gone")

	// A remedy over its own commit of the state directory.
	remedied(func() { syncTestPut(t, w, record.OutputName+"/log.md", "x\n") })
	commit("-m", SessionHandoffSubject)
	ended("every move, over the state's own commit")
	remedied(func() {
		if err := os.Remove(w.Root + "/" + sessionTestOld2); err != nil {
			t.Fatal(err)
		}
	})
	sessionTestGit(t, w, "reset", "-q", "--soft", x)
	syncTestPut(t, w, sessionTestOld2, "two\n")
	commit("-m", SessionHandoffSubject)
	stands("every move of a list planned over a commit that dropped a file")

	sessionTestGit(t, w, "reset", "-q", "--hard", moves)
	logs(own, text)
	sessionTestWant(t, "every move", SessionHandoffFinish(w, []string{"--unpublished", "offline"}), 0, sessionFinished)

	// The log is asked only where the commit below was refused.
	sessionTestGit(t, w, "reset", "-q", "--hard", work)
	logs("", "")
	if err := os.Mkdir(own, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kind record.PrepushKind
		exit int
	}{{b, 2}, {g, 0}} {
		lines([]record.PrepushKind{c.kind}, nil)
		from, fromErr := len(out.Stdout()), len(out.Stderr())
		// The blocked verb offers the waiver only where the finish takes it.
		sessionTestWant(t, "a log that cannot be read: blocked", SessionHandoffBlocked(w, nil), 1, sessionNotRefused)
		said := out.Stdout()[from:] + out.Stderr()[fromErr:]
		sessionTestHas(t, "a log that cannot be read: blocked", said, "Push again: "+sessionPushCommand)
		if offers := strings.Contains(said, "--unpublished"); offers != (c.exit == 0) || strings.Contains(said, "cannot be waived") == offers {
			t.Errorf("a log that cannot be read, %s below, the blocked verb says:\n%s", c.kind, said)
		}
		// Nor does the finish itself, asked with no reason, offer a waiver that it refuses.
		fromErr = len(out.Stderr())
		sessionTestWant(t, "a log that cannot be read: finish", SessionHandoffFinish(w, nil), 1, sessionUnpushed)
		said = out.Stderr()[fromErr:]
		sessionTestHas(t, "a log that cannot be read: finish", said, sessionPushCommand, SessionHandoffBlockedVerb)
		if strings.Contains(said, "--unpublished") != (c.exit == 0) {
			t.Errorf("a log that cannot be read, %s below, the finish says:\n%s", c.kind, said)
		}
		if r := SessionHandoffFinish(w, []string{"--unpublished", "offline"}); r.Exit != c.exit {
			t.Errorf("a log that cannot be read, %s below: %+v", c.kind, r)
		}
	}
}

// The rule is asked again after the state directory's own commit. What it then says is told as it is: that it cannot
// judge, with its reason, or that it no longer refuses.
func TestSessionRemedySecondAnswer(t *testing.T) {
	const passes, cannot = "after the commit the rule no longer refuses", "after the commit the rule could not judge: "
	for name, c := range map[string]struct {
		second    func(w base.World) base.Result
		want, not string
	}{
		"cannot judge": {func(w base.World) base.Result { return base.Refuse(w, "the grammar is gone") }, cannot + "the grammar is gone", passes},
		"passes":       {func(base.World) base.Result { return base.Result{} }, passes, cannot},
	} {
		w, out, _ := sessionTestRemedyWorld(t)
		sessionTestRecord(t, w, record.PrepushKindBlocked)
		syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
		before, first, asked := sessionTestTree(t, w), sessionArtifactPaths, 0
		sessionArtifactPaths = func(w base.World) base.Result {
			if asked++; asked == 1 {
				return first(w)
			}
			return c.second(w)
		}
		sessionTestWant(t, name, SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
		sessionArtifactPaths = first
		sessionTestHas(t, name, out.Stderr(), c.want)
		if asked != 2 || strings.Contains(out.Stderr(), c.not) {
			t.Errorf("%s: asked %d times: %s", name, asked, out.Stderr())
		}
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
		sessionTestSame(t, name+": the tree", before, sessionTestTree(t, w))
	}
}

// A hook of the project may move its repository at any of the remedy's own writes. What was found before is found again:
// the project's place, and the marker and the log beside the push record.
func TestSessionRemedyPlaceAfterAWrite(t *testing.T) {
	hook := func(w base.World, name, text string) {
		t.Helper()
		if err := os.WriteFile(w.Root+"/.git/hooks/"+name, []byte("#!/bin/sh\nset -e\nunset $(git rev-parse --local-env-vars)\n"+text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// The git directory goes elsewhere when the remedy commits.
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	moved := t.TempDir() + "/moved"
	if err := os.MkdirAll(w.Root+"/.git/hooks", 0o755); err != nil {
		t.Fatal(err)
	}
	hook(w, "post-commit", "cd '"+w.Root+"'\nmv .git '"+moved+"'\necho 'gitdir: "+moved+"' > .git\n")
	sessionTestWant(t, "the git directory moved", SessionHandoffBlocked(w, nil), 1, sessionRemedied)
	if _, err := os.Lstat(moved + "/" + sessionRemedyLogName); err != nil {
		t.Errorf("the log is not beside the record: %v", err)
	}
	if _, err := os.Lstat(moved + "/" + sessionRemedyMarkerName); !os.IsNotExist(err) {
		t.Errorf("the marker stands: %v", err)
	}

	// The project becomes a repository of its own below the one it was in. Git makes that one here, not a prepared copy:
	// a hook that makes it during the remedy's own commit is what the test is about.
	w, _ = sessionTestWorld(t)
	if err := os.MkdirAll(w.Root+"/.git/hooks", 0o755); err != nil {
		t.Fatal(err)
	}
	app := w
	app.Root, app.Cwd = w.Root+"/app", w.Root+"/app"
	syncTestPut(t, w, "app/"+record.OutputName+"/log.md", "x\n")
	hook(w, "post-commit", "cd '"+app.Root+"'\ngit init -q\ngit add -A\ngit commit -q -m own\necho y > new\n")
	r, err := sessionRemedyFor(app, record.PrepushStateFor(app, app.Root, ""))
	if err != nil || r.prefix != "app/" {
		t.Fatalf("%v, prefix %q", err, r.prefix)
	}
	if err := r.commitRoot(); err != nil {
		t.Fatal(err)
	}
	if left, err := r.status(); err != nil || len(left) != 1 || left[0] != "new" {
		t.Errorf("what is not committed: %q %v", left, err)
	}
	if want := app.Root + "/.git/" + sessionRemedyMarkerName; r.prefix != "" || r.marker != want {
		t.Errorf("prefix %q, marker %s, want %s", r.prefix, r.marker, want)
	}
}

// The commits below HEAD are looked up in the record the hook's answer was read from: git is not asked where it lies again.
func TestSessionRefusedBelowReadsTheRecordItWasGiven(t *testing.T) {
	w, _ := sessionTestWorldToChange(t, sessionTestOne, basetest.OnlyThisTest)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	refused := sessionTestGit(t, w, "rev-parse", "HEAD")
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	sessionTestGit(t, w, "add", "-A")
	sessionTestGit(t, w, "commit", "-q", "-m", SessionHandoffSubject)
	hook := record.PrepushStateFor(w, w.Root, "")
	asked, run := 0, w.Run
	w.Run = func(c base.Cmd) base.Out {
		for _, a := range c.Argv {
			if a == "--git-common-dir" {
				asked++
			}
		}
		return run(c)
	}
	below, why, err := sessionRefusedBelow(w, hook)
	if err != nil || why == "" || below.Head != refused || !below.Refused() || below.Record != hook.Record || asked != 0 {
		t.Errorf("%+v %q %v, git was asked %d times", below, why, err, asked)
	}
}

// The repository is found again after each kind of write of the remedy: here its git directory goes elsewhere right after
// the first command of that kind, as a hook of the project could move it.
func TestSessionRemedyPlaceAfterEachWrite(t *testing.T) {
	for _, c := range []struct {
		name, after string
		stopped     string // whose marker stands over moves already made: "" for none
		dirty       bool   // the state directory has changes: they are committed first, or were by the run that stopped
		fails       bool   // the rule still refuses after the moves
		kind        record.PrepushKind
		exit        int
		outcome     string
		done        bool // the files are moved at the end
	}{
		{"the moves", "update-index", "", false, false, record.PrepushKindBlocked, 1, sessionRemedied, true},
		{"a recovery's reset", "reset", "its own", false, false, record.PrepushKindRefused, 1, sessionPushAgain, false},
		{"a recovery's reset, by another tree's marker", "reset", "another tree's", false, false, record.PrepushKindBlocked, 1, sessionRemedied, true},
		{"a recovery's return to the commit below", "--mixed", "its own", true, false, record.PrepushKindRefused, 1, sessionPushAgain, false},
		{"the return after moves that were put back", "--mixed", "", true, true, record.PrepushKindBlocked, 0, sessionPausedOutcome, false},
	} {
		made, below := sessionTestMisplaced, c.stopped != "" && c.dirty
		if below {
			made = sessionTestStoppedRemedy
		}
		w, ctl, _ := sessionTestRemedyCopy(t, made)
		if count := sessionArtifactPaths; c.fails {
			sessionArtifactPaths = func(w base.World) base.Result {
				if r := count(w); r.Exit != 0 {
					return r
				}
				return base.Result{Exit: 1, Values: map[string]string{"blocking": "1"}}
			}
		}
		if !below {
			sessionTestRecord(t, w, c.kind)
		}
		if c.dirty && !below {
			syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
		}
		if c.stopped != "" && !below {
			sessionTestStop(t, w, false)
		}
		if c.stopped == "another tree's" {
			marker, log := sessionRemedyNames("other")
			for from, to := range map[string]string{sessionRemedyMarkerName: marker, sessionRemedyLogName: log} {
				if err := os.Rename(w.Root+"/.git/"+from, w.Root+"/.git/"+to); err != nil {
					t.Fatal(err)
				}
			}
		}
		moved, gone, run := t.TempDir()+"/moved", false, w.Run
		w.Run = func(cmd base.Cmd) base.Out {
			out := run(cmd)
			for _, a := range cmd.Argv {
				if a != c.after || gone {
					continue
				}
				gone = true
				if err := os.Rename(w.Root+"/.git", moved); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(w.Root+"/.git", []byte("gitdir: "+moved+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			return out
		}
		sessionTestWant(t, c.name, SessionHandoffBlocked(w, nil), c.exit, c.outcome)
		if !gone {
			t.Errorf("%s: the repository was never moved", c.name)
		}
		if syncTestExists(w, sessionTestOld1) == c.done || syncTestExists(w, sessionTestOld2) == c.done {
			t.Errorf("%s: the files are not where they belong", c.name)
		}
		if said := ctl.Stdout() + ctl.Stderr(); strings.Contains(said, "is unknown") || strings.Contains(said, "could not") {
			t.Errorf("%s: %s", c.name, said)
		}
		names, err := w.FS.ReadDir(moved)
		if left := sessionRemedyMarkers(names); err != nil || len(left) != 0 {
			t.Errorf("%s: the markers of the trees %q stand (%v)", c.name, left, err)
		}
	}
}

// The remedy's own commit fails and git answers nothing after it: the marker goes all the same. One left behind would name
// the commit below the next handoff's own.
func TestSessionRemedyMarkerGoesWithoutGit(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	sessionTestHooks(t, w, "pre-commit", "echo '[' >> .git/config\nexit 1\n")
	sessionTestWant(t, "the commit failed", SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
	if out := base.Git(w, w.Root, "rev-parse", "HEAD"); out.Exit == 0 {
		t.Fatal("git still answers")
	}
	if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
		t.Errorf("the marker stands: %v", err)
	}
}
