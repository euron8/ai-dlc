package state

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// sessionTestTreeMarker is the marker of v, a linked work tree of w's repository.
func sessionTestTreeMarker(t *testing.T, w, v base.World) string {
	return w.Root + "/.git/" + sessionRemedyMarkerTree + filepath.Base(sessionTestGit(t, v, "rev-parse", "--absolute-git-dir"))
}

// Check 1 over the real budget rule.
func TestSessionBudgetRule(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		rule := sessionArtifactBudget
		w, c := sessionTestPreflight(t, opts...)
		sessionArtifactBudget = rule
		ok := sessionTestSnapshot(sessionTestStepLine+"- branch: work/seven\n"+sessionTestGateLine, "")
		long := strings.Repeat("- a line of the snapshot that is too much\n", 800)
		crash := ok + "\n## In-Flight Teammates\n\n| agent | role | dispatched-at | deliverable | status |\n|---|---|---|---|---|\n| a7ffc8dcd555207b8 | dev | 2030-01-01T00:00:00Z | x.md | in-flight |\n"
		late := strings.Replace(crash, "a7ffc8dcd555207b8 | dev | 2030-01-01T00", "a7ffc8dcd555207b9 | dev | 2029-12-31T20", 1)
		syncTestPut(t, w, record.OutputName+"/"+record.SnapshotName, ok)
		if err := os.WriteFile(record.SpawnLedgerPath(w), record.SpawnEncode(record.SpawnRow{TS: "2030-01-01T00:00:00Z", Role: "dev", Name: "a7ffc8dcd555207b9", ToolUseID: "toolu_a"}), 0o644); err != nil {
			t.Fatal(err)
		}
		ahead := strings.Replace(ok, "## Recent Activity\n", "## Recent Activity\n- 2093-01-01T00:00:00Z x\n", 1)
		if ahead == ok {
			t.Fatal("no section to put the stamp in")
		}
		for name, x := range map[string]struct {
			text, env string
			exit      int
			want      []string
		}{
			"within":                   {ok, "", 0, []string{"PREFLIGHT OK"}},
			"after a crash":            {crash, "", 0, []string{"PREFLIGHT INFO check 1 snapshot-budget: SKIP", "PREFLIGHT OK"}},
			"over":                     {ok + long, "", 1, []string{"check 1 snapshot-budget", "OVER", "-> MOVE superseded content verbatim", "still alive."}},
			"over, after a crash":      {crash + long, "", 1, []string{"OVER", "-> MOVE superseded"}},
			"misfiled, and superseded": {strings.Replace(ok, "## Open Items\n", "## Open Items\n- 2029-12-31T00:00:00Z did\n- SUPERSEDED z\n", 1), "", 1, []string{": supersession marker [", "Remedy: move each marked line's", "delete it here."}},
			"over, and misfiled":       {strings.Replace(ok, "## Open Items\n", "## Open Items\n- 2029-12-31T00:00:00Z did\n", 1) + long, "", 1, []string{"-> MOVE superseded content verbatim", "still alive."}},
			"five rows":                {strings.Replace(ok, "## Open Items\n", "## Open Items\n"+strings.Repeat("- SUPERSEDED z\n", 5), 1), "", 1, []string{": supersession marker [", "Remed"}},
			"back-dated, and misfiled": {strings.Replace(late, "## Open Items\n", "## Open Items\n- 2029-12-31T00:00:00Z did\n", 1), "", 1, []string{"BACKDATED"}},
			"a stamp ahead":            {ahead, "", 1, []string{"rewrite each FUTURE stamp", "2093-01-01T00:00:00Z is "}},
			"over, and a stamp":        {ahead + long, "", 1, []string{"artifact(s) over", "2093-01-01T00:00:00Z is "}},
			"a setting is wrong":       {ok, "many", 2, []string{"check 1 could not run"}},
			"a NUL":                    {ok + "\x00\n", "", 2, []string{"check 1 could not run"}},
			"superseded":               {strings.Replace(ok, "## Open Items\n", "## Open Items\n- SUPERSEDED z\n", 1), "", 1, []string{"in place", ": supersession marker [", "Remed"}},
			"a seventh and more":       {ok + "\n## Odd Section\n\n- x\n", "", 1, []string{"unknown section: ## Odd Section", "Remedy: move"}},
		} {
			syncTestPut(t, w, record.OutputName+"/"+record.SnapshotName, x.text)
			c.SetEnv("AI_DLC_BYTES_PER_TOKEN", x.env)
			out, err := len(c.Stdout()), len(c.Stderr())
			r := SessionPreflight(w, []string{"--today", "2030-01-02"})
			said := c.Stdout()[out:] + c.Stderr()[err:]
			if r.Exit != x.exit || (r.Values[sessionCheck] == "1") != (x.exit == 1) {
				t.Errorf("%s: %+v %s", name, r, said)
			}
			if x.exit == 1 && (strings.Contains(said, "project root") || strings.Contains(said, "consolidat") || strings.Contains(said, "Do not delete it") || strings.Contains(said, "misfiled")) {
				t.Errorf("%s: %s", name, said)
			}
			if name == "over, and a stamp" && strings.Contains(said, "-> MOVE superseded") {
				t.Errorf("%s: the second remedy too: %s", name, said)
			}
			for _, s := range x.want {
				if !strings.Contains(said, s) {
					t.Errorf("%s: no %q in %s", name, s, said)
				}
			}
		}
	}
}

// Rows the budget rule passed without judging them are named, and the other checks still run.
func TestSessionPreflightUnjudged(t *testing.T) {
	w, c := sessionTestPreflight(t)
	syncTestPut(t, w, record.OutputName+"/"+record.SnapshotName, sessionTestSnapshot(sessionTestStepLine+"- branch: work/seven\n"+sessionTestGateLine, ""))
	for name, x := range map[string]struct {
		count, said string
		exit        int
		want        string
	}{
		"none":     {"0", "SKIP  s: y\n", 0, ""},
		"no count": {"", "SKIP  s: y\n", 0, ""},
		"two":      {"2", "ok x\nSKIP  s line 1: a\nUNJUDGED  s line 2: b\n", 0, "PREFLIGHT INFO check 1 snapshot-budget: SKIP  s line 1: a\nPREFLIGHT INFO check 1 snapshot-budget: UNJUDGED  s line 2: b\n"},
		"unsaid":   {"3", "ok x\n", 0, "PREFLIGHT INFO check 1 snapshot-budget: 3 in-flight row(s) were not judged\n"},
		"refused":  {"1", "UNJUDGED  s line 2: b\n", 2, ""},
	} {
		sessionArtifactBudget = func(w base.World, _ string) base.Result {
			w.Stderr.Write([]byte(x.said))
			return base.Result{Exit: x.exit, Values: map[string]string{"unjudged": x.count}}
		}
		at := len(c.Stdout())
		r := SessionPreflight(w, []string{"--today", "2030-01-02"})
		if x.exit == 0 {
			x.want += "PREFLIGHT OK checks 1,3,4,5,6,7 passed\n"
		}
		if got := c.Stdout()[at:]; r.Exit != x.exit || got != x.want {
			t.Errorf("%s: %+v %q", name, r, got)
		}
	}
	sessionTestHas(t, "stderr", c.Stderr(), "check 1 could not run: UNJUDGED  s line 2: b")
	sessionArtifactBudget = func(base.World, string) base.Result { return base.Result{Status: "SKIP", Reason: "empty"} }
	if r := SessionPreflight(w, []string{"--today", "2030-01-02"}); r.Exit != 2 {
		t.Errorf("nothing measured: %+v", r)
	}
}

// The remedy over the real path rule: what it counts is moved, and a file it counts and no move is planned for
// leaves everything as it was.
func TestSessionPathRule(t *testing.T) {
	rule := sessionArtifactPaths
	w, c, _ := sessionTestRemedyWorld(t)
	sessionArtifactPaths = rule
	for _, taken := range []bool{true, false} {
		if r := sessionArtifactPaths(w); r.Exit != 1 || r.Values["blocking"] != "2" {
			t.Fatalf("the rule: %+v %s", r, c.Stderr())
		}
		if taken {
			plan := SyncArtifactPaths(w, nil)
			syncTestPut(t, w, strings.Split(plan.Values["destinations"], "\n")[0], "another\n")
			sessionTestGit(t, w, "add", "-A", "-f")
			sessionTestGit(t, w, "commit", "-q", "-m", "taken")
		}
		sessionTestRecord(t, w, record.PrepushKindBlocked)
		before := sessionTestTree(t, w)
		r := SessionHandoffBlocked(w, nil)
		if !taken {
			sessionTestWant(t, "remedied", r, 1, sessionRemedied)
			if after := sessionArtifactPaths(w); after.Exit != 0 || after.Status != "" {
				t.Errorf("after the remedy the rule says %+v", after)
			}
			sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, sessionCommitted)
			continue
		}
		sessionTestWant(t, "not eligible", r, 0, sessionPausedOutcome)
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
		sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
		sessionTestGit(t, w, "reset", "-q", "--hard", "HEAD~1")
	}
}

// A second work tree has its own marker: what it does leaves the first one's stopped remedy, and the refusal
// under it, as they are. A marker beside the push record is taken by the tree that stands on its commit.
func TestSessionRemedyOtherTree(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestGit(t, w, "remote", "add", "o", "/nowhere")
	first := sessionTestGit(t, w, "rev-parse", "HEAD")
	v := w
	v.Root = t.TempDir() + "/second"
	v.Cwd = v.Root
	sessionTestGit(t, w, "worktree", "add", "-q", "--detach", v.Root)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	sessionTestStop(t, w, true)
	sessionTestWaiver(t, "before", w)

	sessionTestGit(t, v, "commit", "-q", "--allow-empty", "-m", "other")
	syncTestPut(t, v, record.OutputName+"/log.md", "y\n")
	sessionTestRecord(t, v, record.PrepushKindBlocked)
	sessionTestWant(t, "the second", SessionHandoffBlocked(v, nil), 1, sessionRemedied)
	if data, err := os.ReadFile(sessionTestMarker(w)); err != nil || string(data) != first+"\n" {
		t.Errorf("the first tree's marker: %q %v", data, err)
	}
	sessionTestWaiver(t, "after", w)

	u := w
	u.Root = t.TempDir() + "/third"
	u.Cwd = u.Root
	sessionTestGit(t, w, "worktree", "add", "-q", "--detach", u.Root, "HEAD")
	hook := record.PrepushStateFor(u, u.Root, "")
	r, err := sessionRemedyFor(u, hook)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := w.FS.SameFile(r.marker, sessionTestMarker(w)); err != nil || !same {
		t.Errorf("a tree on the remedy's commit reads %s (%v)", r.marker, err)
	}
}

// A pushed commit that holds the moves itself is somebody's finished work: the marker alone goes, whatever else is
// changed in the state directory.
func TestSessionRemedyLandedDone(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	sessionTestStop(t, w, false)
	sessionTestGit(t, w, "add", "-A", "-f", "--", record.OutputName)
	sessionTestGit(t, w, "commit", "-q", "-m", SessionHandoffSubject)
	sessionTestGit(t, w, "update-ref", "refs/remotes/o/work", "HEAD")
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	before := sessionTestTree(t, w)
	sessionTestWant(t, "done", SessionHandoffBlocked(w, nil), 1, sessionNotRefused)
	if _, err := os.Lstat(sessionTestMarker(w)); !os.IsNotExist(err) {
		t.Errorf("the marker: %v", err)
	}
	sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
}

// A linked work tree whose remedy was cut off after its commit keeps the refusal, gone or not, for another tree that stands on
// its commit, until that one takes the commit back.
func TestSessionRemedyTreeGone(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestGit(t, w, "remote", "add", "o", "/nowhere")
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	for _, gone := range []bool{true, false} {
		v := w
		v.Root = t.TempDir() + "/second"
		v.Cwd = v.Root
		sessionTestGit(t, w, "worktree", "add", "-q", "--detach", v.Root)
		syncTestPut(t, v, record.OutputName+"/log.md", "x\n")
		sessionTestGit(t, v, "add", "-A", "-f", "--", record.OutputName)
		sessionTestGit(t, v, "commit", "-q", "-m", SessionHandoffSubject)
		marker := sessionTestTreeMarker(t, w, v)
		log := strings.Replace(marker, sessionRemedyMarkerTree, sessionRemedyLogTree, 1)
		for at, s := range map[string]string{marker: x + "\n", log: sessionLogOpen + x + "\n"} {
			if err := os.WriteFile(at, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		up := sessionTestGit(t, v, "rev-parse", "HEAD")
		if gone {
			sessionTestGit(t, w, "worktree", "remove", v.Root)
		}
		sessionTestGit(t, w, "checkout", "-q", "-f", "--detach", up)
		sessionTestWaiver(t, "first", w)
		sessionArtifactPaths = func(base.World) base.Result { return base.Result{} }
		sessionTestWant(t, "blocked", SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
		if got := sessionTestGit(t, w, "rev-parse", "HEAD"); got != x {
			t.Errorf("gone %v: HEAD is %s", gone, got)
		}
		if _, err := os.Lstat(marker); !os.IsNotExist(err) {
			t.Errorf("gone %v: the marker: %v", gone, err)
		}
		sessionTestWaiver(t, "after", w)
	}
}

// A run at the refused commit takes another tree's marker away, and the handoff there goes on without a second round.
func TestSessionRemedyLiveMarker(t *testing.T) {
	w, c, _ := sessionTestRemedyWorld(t)
	sessionTestGit(t, w, "remote", "add", "o", "/nowhere")
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	v := w
	v.Root = t.TempDir() + "/second"
	v.Cwd = v.Root
	sessionTestGit(t, w, "worktree", "add", "-q", "--detach", v.Root)
	syncTestPut(t, v, record.OutputName+"/log.md", "x\n")
	sessionTestGit(t, v, "add", "-A", "-f", "--", record.OutputName)
	sessionTestGit(t, v, "commit", "-q", "-m", SessionHandoffSubject)
	up := sessionTestGit(t, v, "rev-parse", "HEAD")
	linked := sessionTestTreeMarker(t, w, v)
	rule := sessionArtifactPaths
	sessionArtifactPaths = func(base.World) base.Result { return base.Result{} }
	for _, one := range []struct {
		label, marker string
		stands, runs  base.World
	}{
		{"a live linked tree", linked, v, w},
		{"the live main tree", sessionTestMarker(w), w, v},
		{"a tree that is gone", w.Root + "/.git/" + sessionRemedyMarkerTree + "other", v, w},
	} {
		sessionTestGit(t, one.stands, "checkout", "-q", "--detach", up)
		sessionTestGit(t, one.runs, "checkout", "-q", "--detach", x)
		if err := os.WriteFile(one.marker, []byte(x+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		sessionTestWaiver(t, one.label+", before", one.stands)
		sessionTestWant(t, one.label, SessionHandoffBlocked(one.runs, nil), 0, sessionPausedOutcome)
		if said := c.Stderr() + c.Stdout(); !strings.Contains(said, one.marker) || !strings.Contains(said, "a new commit on top of HEAD ends it") {
			t.Errorf("%s: the marker is not named: %s", one.label, said)
		}
		if _, err := os.Lstat(one.marker); !os.IsNotExist(err) {
			t.Errorf("%s: the marker: %v", one.label, err)
		}
		if err := os.Remove(record.HandoffPauseFlagPath(one.runs)); err != nil {
			t.Fatal(err)
		}
	}

	// Without that run an ordinary handoff commit, of the state directory alone, is taken back once. The one after it
	// stays, and the push can be waived once the hook has let it through.
	log := strings.Replace(linked, sessionRemedyMarkerTree, sessionRemedyLogTree, 1)
	for _, blocked := range []bool{true, false} { // the moves want a tree with nothing of an earlier finish in it
		for at, s := range map[string]string{linked: x + "\n", log: sessionLogOpen + x + "\n"} {
			if err := os.WriteFile(at, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		sessionTestGit(t, w, "checkout", "-q", "--detach", x)
		if blocked {
			sessionArtifactPaths = rule
			sessionTestWant(t, "the moves", SessionHandoffBlocked(w, nil), 1, sessionRemedied)
			sessionTestWant(t, "the commit of the moves", SessionHandoffCommit(w, nil), 0, "committed")
		} else {
			sessionArtifactPaths = func(base.World) base.Result { return base.Result{} }
			syncTestPut(t, w, record.OutputName+"/log.md", "w\n")
			sessionTestGit(t, w, "add", "-f", "--", record.OutputName)
			sessionTestWant(t, "the commit", SessionHandoffCommit(w, nil), 0, "committed")
			held := sessionTestGit(t, w, "rev-parse", "HEAD^{tree}")
			sessionTestWaiver(t, "the first", w)
			sessionTestWant(t, "taken back", SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
			if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
				t.Fatal(err)
			}
			if got := sessionTestGit(t, w, "rev-parse", "HEAD"); got != x {
				t.Errorf("HEAD is %s", got)
			}
			sessionTestGit(t, w, "add", "-f", "--", record.OutputName)
			sessionTestWant(t, "the commit after it", SessionHandoffCommit(w, nil), 0, "committed")
			if got := sessionTestGit(t, w, "rev-parse", "HEAD^{tree}"); got != held {
				t.Errorf("the second commit holds %s, the first %s", got, held)
			}
			sessionTestWaiver(t, "the second", w)
			sessionTestRecord(t, w, record.PrepushKindGreen)
		}
		if _, err := os.Lstat(linked); !os.IsNotExist(err) {
			t.Errorf("blocked %v: the marker: %v", blocked, err)
		}
		if r := SessionHandoffFinish(w, []string{"--unpublished", "offline"}); r.Exit != 0 {
			t.Errorf("blocked %v: %+v %s", blocked, r, c.Stderr())
		}
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
	}
}

// Two work trees at the refused commit: the second takes the first one's marker over once, and what it then writes
// has the second tree's own name.
func TestSessionRemedyOneCommit(t *testing.T) {
	rule := sessionArtifactPaths
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	v := w
	v.Root = t.TempDir() + "/second"
	v.Cwd = v.Root
	sessionTestGit(t, w, "worktree", "add", "-q", "--detach", v.Root)
	shared := sessionTestMarker(w)
	if err := os.WriteFile(shared, []byte(x+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	own := sessionTestTreeMarker(t, w, v)
	asked := 0
	sessionArtifactPaths = func(u base.World) base.Result {
		asked++
		if _, err := os.Lstat(shared); !os.IsNotExist(err) {
			t.Errorf("look %d: the shared marker: %v", asked, err)
		}
		if data, err := os.ReadFile(own); asked == 2 && (err != nil || string(data) != x+"\n") {
			t.Errorf("the second tree's own marker: %q %v", data, err)
		}
		return rule(u)
	}
	sessionTestWant(t, "the second", SessionHandoffBlocked(v, nil), 1, sessionRemedied)
	if asked != 2 {
		t.Errorf("the rule was asked %d times", asked)
	}
}

// Both trees were stopped: the second tree's own marker is read first.
func TestSessionRemedyBothStopped(t *testing.T) {
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	v := w
	v.Root = t.TempDir() + "/second"
	v.Cwd = v.Root
	sessionTestGit(t, w, "worktree", "add", "-q", "--detach", v.Root)
	own := sessionTestTreeMarker(t, w, v)
	for _, at := range []string{sessionTestMarker(w), own} {
		if err := os.WriteFile(at, []byte(x+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r, err := sessionRemedyFor(v, record.PrepushStateFor(v, v.Root, ""))
	if err != nil {
		t.Fatal(err)
	}
	if same, err := w.FS.SameFile(r.marker, own); err != nil || !same {
		t.Errorf("the marker is %s (%v)", r.marker, err)
	}
}

// The remedy's own commit that a remote has stays. The files alone are put back where the log lists them, and the
// refusal of the commit below stands before the recovery and after it.
func TestSessionRemedyLanded(t *testing.T) {
	w, c, _ := sessionTestRemedyWorldToChange(t, basetest.BetweenRuns)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	sessionTestGit(t, w, "remote", "add", "o", "/nowhere")
	x := sessionTestGit(t, w, "rev-parse", "HEAD")
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	stopped := sessionTestStopped(t, w)
	sessionTestGit(t, w, "update-ref", "refs/remotes/backup/work", "HEAD")
	sessionArtifactPaths = func(base.World) base.Result { return base.Result{} }
	own, ownLog := sessionTestMarker(w), w.Root+"/.git/"+sessionRemedyLogName
	other, otherLog := w.Root+"/.git/"+sessionRemedyMarkerTree+"other", w.Root+"/.git/"+sessionRemedyLogTree+"other"
	for name, log := range map[string]bool{"its log": true, "no log": false, "another tree's": true} {
		marker := own
		out, errs := len(c.Stdout()), len(c.Stderr())
		for _, p := range []string{other, otherLog} {
			if err := os.RemoveAll(p); err != nil {
				t.Fatal(err)
			}
		}
		head := stopped()
		if !log {
			if err := os.Remove(ownLog); err != nil {
				t.Fatal(err)
			}
		}
		if name == "another tree's" {
			marker = other
			for from, to := range map[string]string{own: other, ownLog: otherLog} {
				if err := os.Rename(from, to); err != nil {
					t.Fatal(err)
				}
			}
		}
		sessionTestBelow(t, name, w, x, true)
		for range 2 {
			sessionTestWant(t, name, SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
			if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
				t.Fatal(err)
			}
			sessionTestBelow(t, name+", after", w, x, true)
		}
		sessionTestWaiver(t, name+", after", w)
		if sessionTestGit(t, w, "rev-parse", "HEAD") != head {
			t.Errorf("%s: a commit the remote has was taken back", name)
		}
		if _, err := os.Lstat(marker); err != nil {
			t.Errorf("%s: the marker: %v", name, err)
		}
		if said := c.Stderr()[errs:] + c.Stdout()[out:]; strings.Contains(said, "in this work tree alone") != (name == "another tree's") {
			t.Errorf("%s: whose files were put back: %s", name, said)
		}
		if left := sessionTestGit(t, w, "status", "--porcelain"); (left == "") != log {
			t.Errorf("%s: in the tree: %q", name, left)
		}
	}
}

// The real rule and the real mover: a rule that does not pass after the moves, by a finding or by a SKIP, has
// every file put back.
func TestSessionPathRulePutBack(t *testing.T) {
	rule := sessionArtifactPaths
	w, _, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	for _, skip := range []bool{false, true} {
		before, moved := sessionTestTree(t, w), false
		sessionArtifactPaths = func(v base.World) base.Result {
			if sessionTestGit(t, w, "status", "--porcelain") == "" {
				return rule(v)
			}
			moved = true
			if data, err := os.ReadFile(sessionTestMarker(w)); err != nil || string(data) != sessionTestGit(t, w, "rev-parse", "HEAD")+"\n" {
				t.Errorf("the marker: %q %v", data, err)
			}
			if skip {
				return base.Result{Status: "SKIP"}
			}
			sessionTestGit(t, w, "stash", "-q") // the misplaced files are back while the rule looks
			defer sessionTestGit(t, w, "stash", "pop", "-q", "--index")
			return rule(v)
		}
		sessionTestWant(t, "put back", SessionHandoffBlocked(w, nil), 0, sessionPausedOutcome)
		if err := os.Remove(record.HandoffPauseFlagPath(w)); err != nil {
			t.Fatal(err)
		}
		if !moved {
			t.Error("the rule was not asked after the moves")
		}
		sessionTestSame(t, "the tree", before, sessionTestTree(t, w))
	}
}

// No line these verbs print is begun by a file's name.
func TestSessionShownNames(t *testing.T) {
	const forged = "FORGED line"
	odd := "a\n" + forged
	w, c, _ := sessionTestRemedyWorld(t)
	sessionTestRecord(t, w, record.PrepushKindBlocked)
	syncTestPut(t, w, record.OutputName+"/log.md", "x\n")
	sessionTestStop(t, w, true)
	syncTestPut(t, w, odd, "mine\n")
	SessionHandoffBlocked(w, nil)
	SessionHandoffFinish(w, nil)
	SessionResumeRangesRun(w, []string{odd + ".md#x", odd + ".md"})
	SessionResumeRangesRun(w, []string{"b.md#x", odd})
	SessionPreflight(w, []string{"--root", odd})
	SessionPreflight(w, []string{"--root", odd + "/gone"})
	SessionAdmit(w, []string{"--capture", odd + "/", "--", "true"})
	SessionAdmit(w, []string{"--capture", "gone/" + odd, "--", "true"})
	(&sessionRemedy{w: w}).keep("it cannot be read (%v)", errors.New(odd))
	at := w
	at.Root = t.TempDir() + "/" + odd
	if err := os.Mkdir(at.Root, 0o755); err != nil {
		t.Fatal(err)
	}
	sessionTestWant(t, "clear-pause", SessionClearPause(at, nil), 0, "")
	SessionAdmit(w, []string{odd, "--", "true"})
	all := c.Stdout() + c.Stderr() + sessionEscalation("7", "t", odd, "true", w.Now())
	if n := strings.Count(all, `a\n`+forged); n < 11 {
		t.Errorf("the name is said %d times:\n%s", n, all)
	}
	for _, l := range strings.Split(all, "\n") {
		if strings.HasPrefix(l, forged) {
			t.Errorf("a line of the name's own: %q", l)
		}
	}
}
