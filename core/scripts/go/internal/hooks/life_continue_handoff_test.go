package hooks

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

const lifeResume = "Handed over.\n\n----\n/ai-dlc resume\n----"

func (r *lifeRig) git(args ...string) string {
	r.t.Helper()
	out := base.Git(r.w, r.w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "maintenance.auto=false"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		r.t.Fatalf("git %v: %v exit %d: %s", args, out.Err, out.Exit, out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

func (r *lifeRig) gone(paths ...string) {
	r.t.Helper()
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !base.NothingThere(err) {
			r.t.Fatal(err)
		}
	}
}

// signal touches the driver's signal this many seconds after the snapshot.
func (r *lifeRig) signal(after int) {
	r.t.Helper()
	if err := record.HandoffDriverSignal(r.w, record.HandoffDriverHandoff); err != nil {
		r.t.Fatal(err)
	}
	sig, err := record.HandoffDriverPath(r.w, record.HandoffDriverHandoff)
	if err != nil {
		r.t.Fatal(err)
	}
	at := time.Unix(lifeT0, 0)
	for p, when := range map[string]time.Time{record.SnapshotPath(r.w): at, sig: at.Add(time.Duration(after) * time.Second)} {
		if err := os.Chtimes(p, when, when); err != nil {
			r.t.Fatal(err)
		}
	}
}

// still keeps the answers of git's reads, lifeKept and a bare `remote`, for rows that write no file git is asked about. Any other git command
// clears all that is kept; a command that is not git runs each time, and a git that fails is asked again.
func (r *lifeRig) still() *lifeRig {
	run, said := r.w.Run, map[string]base.Out{}
	r.w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) == 0 || c.Argv[0] != "git" {
			return run(c)
		}
		if sub := gitSub(c.Argv); !slices.Contains(lifeKept, sub[0]) && !slices.Equal(sub, []string{"remote"}) {
			clear(said)
			return run(c)
		}
		key := fmt.Sprintf("%q %q %q %q %q", c.Dir, c.Argv, c.Env, c.Unset, c.Stdin)
		out, ok := said[key]
		if !ok {
			if out = run(c); out.Err == nil && out.Exit == 0 {
				said[key] = out
			}
		}
		return out
	}
	return r
}

var lifeKept = []string{"rev-parse", "rev-list", "status"}

// gitSub is a git command line from its subcommand on, past git's own options: one empty word when it has none.
func gitSub(argv []string) []string {
	for i := 1; i < len(argv); i++ {
		switch a := argv[i]; {
		case a == "-C" || a == "-c" || a == "--git-dir" || a == "--work-tree" || a == "--namespace" || a == "--config-env":
			i++
		case !strings.HasPrefix(a, "-"):
			return argv[i:]
		}
	}
	return []string{""}
}

func TestLifeStillClears(t *testing.T) {
	r := newLifeHandoffToChange(t, basetest.BetweenRuns).still()
	head := func() string { return r.git("rev-parse", "HEAD") }
	was := head()
	r.git("commit", "-q", "--allow-empty", "-m", "moved")
	now := strings.TrimSpace(string(base.Git(r.w, r.w.Root, "--no-optional-locks", "rev-parse", "HEAD").Stdout))
	if got := head(); got != now || got == was {
		t.Errorf("HEAD after a commit: %q, want %q, not %q", got, now, was)
	}
}

// row0 is a handoff with every step done, in the same world.
func (r *lifeRig) row0() {
	r.t.Helper()
	r.again()
	r.asked()
}

// lifeMade is the .git directory of a repository a handoff test starts from, by name: file to bytes. It is made once, in a rig of its
// own, and every test gets a copy. It names a remote that is gone: nothing here talks to one.
var lifeMade = map[string]map[string][]byte{}

// lifeMaking is a rig that a repository of lifeMade is made in. What it commits is its own files, so it holds those of a test's rig.
func lifeMaking(t *testing.T, opts ...basetest.Option) *lifeRig {
	t.Helper()
	return newLifeRigToChange(t, basetest.OtherChange("made once for the process and copied without starting git, where a copy of a preparation refreshes the index"), opts...)
}

// repo is the pushed repository, which each layout has its own of. The options are the rig's.
func (r *lifeRig) repo(opts ...basetest.Option) {
	r.t.Helper()
	work := func(r *lifeRig) { r.put(r.w.Root+"/work.txt", "one\n") }
	work(r)
	r.made(map[bool]string{true: "installed", false: "distribution"}[len(opts) > 0], func() *lifeRig {
		m := lifeMaking(r.t, opts...)
		work(m)
		m.git("symbolic-ref", "HEAD", "refs/heads/main")
		m.git("add", "-A")
		m.git("commit", "-q", "-m", "first")
		m.git("remote", "add", "origin", filepath.Join(r.t.TempDir(), "remote.git"))
		m.git("update-ref", "refs/remotes/origin/main", "HEAD")
		m.git("branch", "-q", "--set-upstream-to=origin/main")
		return m
	})
}

// ahead commits new.txt on top of what is pushed, in a rig of the distribution that has changed nothing yet.
func (r *lifeRig) ahead() {
	r.t.Helper()
	work := func(r *lifeRig) { r.put(r.w.Root+"/new.txt", "x\n") }
	work(r)
	r.made("ahead", func() *lifeRig {
		m := lifeMaking(r.t)
		m.repo()
		m.asked()
		work(m)
		m.git("add", "-A")
		m.git("commit", "-q", "-m", "second")
		return m
	})
}

// made lays the repository of this name down in place of the rig's. The first time, build makes it in the rig it returns.
func (r *lifeRig) made(name string, build func() *lifeRig) {
	r.t.Helper()
	if lifeMade[name] == nil {
		lifeMade[name] = build().kept()
	}
	dir := filepath.Join(r.w.Root, ".git")
	if err := os.RemoveAll(dir); err != nil {
		r.t.Fatal(err)
	}
	for p, data := range lifeMade[name] {
		r.put(filepath.Join(dir, p), string(data))
	}
}

// kept is every file of the rig's .git directory but the hooks, by its path there.
func (r *lifeRig) kept() map[string][]byte {
	r.t.Helper()
	dir, made := filepath.Join(r.w.Root, ".git"), map[string][]byte{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "hooks" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(p)
		made[strings.TrimPrefix(p, dir+"/")] = data
		return err
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return made
}

// asked is what the session of a handoff holds beside its repository.
func (r *lifeRig) asked() {
	r.t.Helper()
	r.signal(0)
	r.pause("")
	r.lead(lifeUser(-9, "handoff"), lifeSay(-1, lifeResume))
}

// newLifeHandoff is a session whose operator asked for a handoff, with every step of it done.
func newLifeHandoff(t *testing.T, opts ...basetest.Option) *lifeRig {
	t.Helper()
	return newLifeRig(t, opts...).handoff(opts...)
}

// newLifeHandoffToChange is newLifeHandoff, in the distribution's layout, for a test that then changes the repository with git itself.
func newLifeHandoffToChange(t *testing.T, why basetest.WhyChange) *lifeRig {
	t.Helper()
	return newLifeRigToChange(t, why).handoff()
}

// handoff brings a new rig to a handoff with every step done. The options are the rig's.
func (r *lifeRig) handoff(opts ...basetest.Option) *lifeRig {
	r.t.Helper()
	lifeSeriesIs(r.t, lifeSeries{})
	r.repo(opts...)
	r.asked()
	return r
}

func (r *lifeRig) row(event string) string {
	r.t.Helper()
	at := strings.LastIndex(r.log(), " -- "+event+"\n")
	if at < 0 {
		r.t.Errorf("no row %s in\n%s", event, r.log())
		return ""
	}
	text, _, _ := strings.Cut(r.log()[at:], "\n\n")
	return text
}

func TestLifeGuardDone(t *testing.T) {
	lifeLayoutsHandoff(t, func(t *testing.T, r *lifeRig) {
		armed, count := r.state(lifeArmedName), r.state(lifeGuardCountName)
		r.put(armed, "s-1\n")
		r.put(count, "1\n2\n\n\n")
		r.want("finished", r.stop(), false, "ALLOWED_BY_PAUSE", "")
		if done, ok := record.HandoffStampRead(r.w); !ok || done.Session != "s-1" || done.CompletedAt != record.StatefileStampTime(r.w.Now()) {
			t.Errorf("the stamp: %+v %v", done, ok)
		}
		if r.read(armed) != "" || r.read(count) != "" {
			t.Error("the guard's records were kept")
		}
		// The request is answered: a tree with work in it is no longer the handoff's.
		r.put(r.w.Root+"/work.txt", "two\n")
		r.want("after it", r.stop(), false, "ALLOWED_BY_PAUSE", "")
		// New words ask again, and another session's completion answers nothing.
		r.lead(lifeUser(-9, "handoff"), lifeSay(-1, "x"))
		if err := record.HandoffStampWrite(r.w, record.StatefileStampTime(r.w.Now()), "s-2"); err != nil {
			t.Fatal(err)
		}
		r.want("another session's", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "step 2's commit has NOT landed")
	})
}

func lifeLayoutsHandoff(t *testing.T, f func(t *testing.T, r *lifeRig)) {
	t.Run("distribution", func(t *testing.T) { f(t, newLifeHandoff(t)) })
	t.Run("installed", func(t *testing.T) { f(t, newLifeHandoff(t, basetest.Installed())) })
}

// Each step owed alone holds the stop with its own words; the earliest is told, and the row names every one.
func TestLifeGuardHolds(t *testing.T) {
	table := func(row string) string {
		return "\n## In-Flight Teammates\n| agent | role | deliverable | dispatched-at | status |\n|---|---|---|---|---|\n" + row
	}
	snapshot := func(r *lifeRig, more string) {
		r.put(record.SnapshotPath(r.w), "# S\n\n## Pipeline Position\n- current_step_file: retro.md\n"+more)
		r.signal(0)
	}
	bound := func(r *lifeRig, id string) {
		if err := record.SpawnAppend(r.w, record.SpawnRow{V: 1, ToolUseID: id, Role: "dev", Name: "ann"}); err != nil {
			r.t.Fatal(err)
		}
		r.put(record.TranscriptSubagentMetaPath(r.p.TranscriptPath, "a1"), `{"toolUseId":"`+id+`"}`)
	}
	work := func(r *lifeRig) { r.put(r.w.Root+"/new.txt", "x\n") }
	ahead := (*lifeRig).ahead
	silent := func(r *lifeRig) { r.lead(lifeUser(-9, "handoff"), lifeSay(-1, "/ai-dlc resume")) }
	marker := func(r *lifeRig) { r.put(record.HandoffEntryMarkerPath(r.w), "") }
	same := newLifeHandoff(t).still()
	for _, c := range []struct {
		name string
		set  []func(r *lifeRig)
		said string
		row  string
	}{
		{"a teammate", []func(*lifeRig){func(r *lifeRig) { snapshot(r, table("| ann | dev | x | t | in-flight |\n")) }}, "stop every in-flight teammate", "step 1: a teammate's row"},
		{"an empty table", []func(*lifeRig){func(r *lifeRig) {
			r.lead(lifeUser(-9, "handoff"), lifeUse(-8, "u1", "Agent", nil), lifeSay(-1, lifeResume))
			bound(r, "u1")
		}}, "u1 -- ann | dev", "[1 dispatched with no stop record]"},
		{"work not committed", []func(*lifeRig){work}, "?? new.txt", "[1 uncommitted path(s) outside _bmad-output]"},
		{"not pushed", []func(*lifeRig){ahead}, "step 3's push has NOT landed", "step 3: the push"},
		{"never pushed", []func(*lifeRig){func(r *lifeRig) { r.git("checkout", "-q", "-b", "other") }}, "step 3's push has NOT landed", "step 3: the push"},
		{"no resume block", []func(*lifeRig){silent}, "WITHOUT a copy-pasteable resume prompt", "step 4: no delimited"},
		{"blank words after the block", []func(*lifeRig){func(r *lifeRig) { r.lead(lifeUser(-9, "handoff"), lifeSay(-2, lifeResume), lifeSay(-1, "\n\n")) }}, "WITHOUT a copy-pasteable resume prompt", "step 4: no delimited"},
		{"a teammate's words after the block", []func(*lifeRig){func(r *lifeRig) {
			said := lifeSay(-1, "done")
			said["isSidechain"] = true
			r.lead(lifeUser(-9, "handoff"), lifeSay(-2, lifeResume), said)
		}}, "WITHOUT a copy-pasteable resume prompt", "step 4: no delimited"},
		{"the block is a teammate's", []func(*lifeRig){func(r *lifeRig) {
			said := lifeSay(-1, lifeResume)
			said["isSidechain"] = true
			r.lead(lifeUser(-9, "handoff"), lifeSay(-2, "done"), said)
		}}, "WITHOUT a copy-pasteable resume prompt", "step 4: no delimited"},
		{"no signal", []func(*lifeRig){func(r *lifeRig) { r.signal(-1) }}, "driver signal was NOT touched", "step 4: the driver"},
		{"the marker", []func(*lifeRig){marker}, "entry marker is still present", "step 5: the entry marker was not cleared [pending handoff seen on disk via " + record.HandoffKeyEntryMarker},
		{"the earliest first", []func(*lifeRig){ahead, func(r *lifeRig) { r.put(r.w.Root+"/more.txt", "x\n") }, silent, marker}, "step 2's commit has NOT landed", "step 2: the commit has not landed; step 3: the push has not landed; step 4: no delimited resume block; step 5"},
	} {
		r := same
		switch {
		case c.name == "never pushed": // a branch of its own
			r = newLifeHandoffToChange(t, basetest.OnlyThisTest)
		case slices.Contains([]string{"work not committed", "not pushed", "the earliest first"}, c.name): // git answers otherwise
			r = newLifeHandoff(t)
		default:
			r.row0()
		}
		for _, set := range c.set {
			set(r)
		}
		a := r.stop()
		r.want(c.name, a, true, "HANDOFF_GUARD_BLOCK (1/3)", c.said)
		if c.name == "not pushed" { // the push that a hook refused, also below this commit, and the one way to go on without it
			for _, said := range []string{"or that this one goes by a refused commit directly below it", "where the verb prints the --unpublished command"} {
				if !strings.Contains(a.Deny, said) {
					t.Errorf("%s: %q is not said:\n%s", c.name, said, a.Deny)
				}
			}
		}
		if row := r.row("HANDOFF_GUARD_BLOCK (1/3)"); !strings.Contains(row, c.row) {
			t.Errorf("%s: the row:\n%s", c.name, row)
		}
		if !strings.HasPrefix(a.Deny, "HANDOFF GUARD: ") || strings.Contains(a.Deny, shcmdExt) {
			t.Errorf("%s: the reason:\n%s", c.name, a.Deny)
		}
		if r.read(r.state(lifeArmedName)) != "s-1\n" || r.read(record.HandoffStampPath(r.w)) != "" {
			t.Errorf("%s: armed %q, stamp %q", c.name, r.read(r.state(lifeArmedName)), r.read(record.HandoffStampPath(r.w)))
		}
	}

	// The guard holds any session that was asked, with no snapshot too, and lets go past its bound.
	r := newLifeHandoff(t)
	r.gone(record.SnapshotPath(r.w))
	silent(r)
	r.put(r.p.TranscriptPath, strings.Replace(r.read(r.p.TranscriptPath), lifeLeadOpens, lifeOtherOpens, 1))
	for _, event := range []string{"HANDOFF_GUARD_BLOCK (1/3)", "HANDOFF_GUARD_BLOCK (2/3)", "HANDOFF_GUARD_BLOCK (3/3)", "BACKOFF"} {
		r.want(event, r.stop(), event != "BACKOFF", event, "")
	}
	if r.read(r.state(lifeArmedName)) != "" || r.read(r.state(lifeGuardCountName)) != "" || r.read(record.HandoffStampPath(r.w)) != "" {
		t.Error("the release kept a record or wrote the stamp")
	}
}

// Which dispatches the empty table is held for, and what is said when nothing is known to be out.
func TestLifeGuardTable(t *testing.T) {
	r := newLifeHandoff(t).still()
	for _, c := range []struct {
		name string
		set  func(r *lifeRig)
		held bool
		said string
	}{
		{"no ledger at all", func(*lifeRig) {}, true, "u1 -- <no ledger row> | <no role>"},
		{"a row of another", func(r *lifeRig) { lifeSpawned(r, "u9") }, false, ""},
		{"its own row", func(r *lifeRig) { lifeSpawned(r, "u1") }, true, "u1 -- ann | dev"},
		{"a stop record", func(r *lifeRig) {
			lifeSpawned(r, "u1")
			if err := record.SpawnStoppedAppend(r.w, record.SpawnStoppedRow{V: 1, AgentID: "a1", ToolUseID: "u1"}); err != nil {
				t.Fatal(err)
			}
		}, false, ""},
		{"its end told, no stop record", func(r *lifeRig) {
			lifeSpawned(r, "u1")
			r.lead(lifeUser(-9, "handoff"), lifeUse(-8, "u1", "Agent", nil), lifeUser(-7, lifeRealNotice(r, "a1", "u1")), lifeSay(-1, lifeResume))
		}, true, "u1 -- ann | dev"},
		{"a row in the table", func(r *lifeRig) {
			lifeSpawned(r, "u1")
			r.put(record.SnapshotPath(r.w), "# S\n\n## In-Flight Teammates\n| agent | role | deliverable | dispatched-at | status |\n|---|---|---|---|---|\n| ann | dev | x | t | completed |\n")
			r.signal(0)
		}, false, ""},
		{"its row, no record of agents at all", func(r *lifeRig) {
			lifeSpawned(r, "u1")
			if err := os.RemoveAll(record.TranscriptSubagentDir(r.p.TranscriptPath)); err != nil {
				t.Fatal(err)
			}
		}, true, "u1 -- ann | dev"},
		{"a damaged meta file", func(r *lifeRig) {
			lifeSpawned(r, "u1")
			r.put(record.TranscriptSubagentMetaPath(r.p.TranscriptPath, "a1"), "{")
		}, false, "whether a teammate is live is not known: a damaged line"},
		{"a damaged meta file and no ledger", func(r *lifeRig) {
			r.put(record.TranscriptSubagentMetaPath(r.p.TranscriptPath, "a1"), "{")
		}, false, "whether a teammate is live is not known: not there: "},
	} {
		r.row0()
		r.lead(lifeUser(-9, "handoff"), lifeUse(-8, "u1", "Agent", nil), lifeSay(-1, lifeResume))
		r.put(record.TranscriptSubagentMetaPath(r.p.TranscriptPath, "a1"), `{"toolUseId":"u1"}`)
		c.set(r)
		r.want(c.name, r.stop(), c.held, map[bool]string{true: "HANDOFF_GUARD_BLOCK (1/3)", false: "ALLOWED_BY_PAUSE"}[c.held], c.said)
	}
}

func lifeSpawned(r *lifeRig, id string) {
	r.t.Helper()
	if err := record.SpawnAppend(r.w, record.SpawnRow{V: 1, ToolUseID: id, Role: "dev", Name: "ann"}); err != nil {
		r.t.Fatal(err)
	}
}

// lifeRealNotice is a notice under the tag that the shipped declaration names.
func lifeRealNotice(r *lifeRig, task, use string) string {
	r.t.Helper()
	o, err := record.StatefileOriginRead(r.w)
	if err != nil {
		r.t.Fatal(err)
	}
	tag, ok := o.NotificationTag()
	if !ok {
		r.t.Fatal("no notification tag")
	}
	return tag + "><task-id>" + task + "</task-id><tool-use-id>" + use + "</tool-use-id><status>completed</status></" + strings.TrimPrefix(tag, "<") + ">"
}

// The commands the guard starts get the time that is left before the hook's margin, and no more.
func TestLifeGuardTime(t *testing.T) {
	r := newLifeHandoff(t)
	r.p.Deadline = r.w.Now().Add(lifeStopRoom)
	r.want("no time", r.stop(), false, "ALLOWED_BY_PAUSE", "what is not committed: git did not say")
	r.p.Deadline = r.w.Now().Add(lifeStopRoom + time.Minute)
	r.want("time", r.stop(), false, "ALLOWED_BY_PAUSE", "")
}

func TestLifePushNewest(t *testing.T) {
	push := func(sec int, use, task string) []lifeM {
		return []lifeM{lifeUse(sec, use, "Bash", lifeM{"command": "git push"}), lifeRes(sec, use, lifeM{"backgroundTaskId": task})}
	}
	side := push(-5, "p2", "b2")
	for _, m := range side {
		m["isSidechain"] = true
	}
	other := []lifeM{lifeUse(-5, "p2", "Bash", lifeM{"command": "echo 'git push'"}), lifeRes(-5, "p2", lifeM{"backgroundTaskId": "b2"})}
	tool := []lifeM{lifeUse(-5, "p2", "Monitor", lifeM{"command": "git push"}), lifeRes(-5, "p2", lifeM{"backgroundTaskId": "b2"})}
	for _, c := range []struct {
		name string
		more []lifeM
		want lifeJob
	}{
		{"one", nil, lifeJob{ID: "b1", Age: 9}},
		{"a newer one", push(-5, "p2", "b2"), lifeJob{ID: "b2", Age: 5}},
		{"a teammate's", side, lifeJob{ID: "b1", Age: 9}},
		{"another command", other, lifeJob{ID: "b1", Age: 9}},
		{"another tool", tool, lifeJob{ID: "b1", Age: 9}},
		{"ended", []lifeM{lifeQueue(-4, "enqueue", lifeNotice("b1", "p1"))}, lifeJob{}},
		{"another ended", []lifeM{lifeQueue(-4, "enqueue", lifeNotice("b9", "p9"))}, lifeJob{ID: "b1", Age: 9}},
		{"ahead of the clock", push(5, "p2", "b2"), lifeJob{}},
	} {
		if got := lifePushNewest(lifeParsed(t, append(push(-9, "p1", "b1"), c.more...)...), lifeT0); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// What wakes the lead goes first: the guard holds nothing, clears nothing, and says so in a row.
func TestLifeGuardDefers(t *testing.T) {
	r := newLifeHandoff(t)
	r.put(r.state(lifeGuardCountName), "1\n2\n\n\n")
	r.put(record.LeasePath(r.w), lifeSec(r.w.Now().Unix()+30)+" 7")
	r.lead(lifeUser(-9, "handoff"), lifeSay(-1, "x"))
	r.want("a wait is live", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	r.row("HANDOFF_GUARD_DEFERRED_BY_LIVE_BEAT")
	if r.read(r.state(lifeGuardCountName)) != "1\n2\n\n\n" || r.read(r.state(lifeArmedName)) != "s-1\n" {
		t.Error("the count moved, or the guard is not armed for the next stop")
	}
	r.gone(record.LeasePath(r.w))

	r = newLifeHandoff(t)
	r.ahead()
	push := func(sec int) {
		r.lead(lifeUser(sec-1, "handoff"), lifeUse(sec, "p1", "Bash", lifeM{"command": "git push -u origin HEAD"}), lifeRes(sec, "p1", lifeM{"backgroundTaskId": "b1"}), lifeSay(-1, "x"))
	}
	push(-lifePushFar)
	r.want("a push runs", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	if row := r.row("HANDOFF_GUARD_DEFERRED_BY_PUSH"); !strings.Contains(row, "task b1 has no exit record; backgrounded 3004s ago (ceiling 3004s)") {
		t.Errorf("the row:\n%s", row)
	}
	push(-lifePushFar - 1)
	r.want("it ran too long", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "The backgrounded push (task b1) has overrun its ceiling: it was backgrounded 3005s ago")
	push(-60)
	r.put(r.w.Root+"/more.txt", "x\n")
	r.want("a push runs, work not committed", r.stop(), true, "HANDOFF_GUARD_BLOCK (2/3)", "step 2's commit has NOT landed")
}

// A refused push ends the handoff here: the rest is the next session's, and nothing says it is complete.
func TestLifeGuardPushRefused(t *testing.T) {
	r := newLifeHandoff(t)
	r.ahead()
	r.lead(lifeUser(-9, "handoff"), lifeSay(-1, "x"))
	path, err := record.PrepushRecordPath(r.w, r.w.Root)
	if err != nil {
		t.Fatal(err)
	}
	line := "1 BLOCKED " + r.git("rev-parse", "HEAD")
	r.put(path, line+"\n")
	r.put(r.state(lifeGuardCountName), "1\n2\n\n\n")
	r.want("refused", r.stop(), false, "HANDOFF_GUARD_ALLOWED_BLOCKED", "")
	if row := r.row("HANDOFF_GUARD_ALLOWED_BLOCKED"); !strings.Contains(row, line) || !strings.Contains(row, "- HEAD: "+r.git("rev-parse", "HEAD")) {
		t.Errorf("the row:\n%s", row)
	}
	if r.read(record.HandoffStampPath(r.w)) != "" || r.read(r.state(lifeArmedName)) != "s-1\n" || r.read(r.state(lifeGuardCountName)) != "" {
		t.Error("a stamp, no armed record, or the count kept")
	}
	// The guard's answer is the stop's: nothing after it is asked.
	asked, old := 0, lifeSeriesRead
	lifeSeriesRead = func(base.World, operConvergeAsk) lifeSeries { asked++; return lifeSeries{} }
	r.stop()
	if lifeSeriesRead = old; asked != 0 {
		t.Error("the series was judged behind the guard's answer")
	}
	words := r.read(r.p.TranscriptPath)
	r.gone(r.p.TranscriptPath)
	a := r.stop()
	r.want("refused, no transcript", a, false, "HANDOFF_GUARD_ALLOWED_BLOCKED", "")
	if strings.Contains(a.Message, "teammate") {
		t.Errorf("no transcript to name a dispatch, and it is told of teammates: %q", a.Message)
	}
	r.put(r.p.TranscriptPath, words)
	r.put(r.w.Root+"/more.txt", "x\n")
	r.want("refused, work not committed", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "step 2's commit has NOT landed")
}

// The push hook refused the commit under HEAD, and the handoff commit on top of it stays because a remote has it: the
// verb that reads the refusal pauses and says stop, and the stop that follows is let go. It is held before the verb has
// run, whoever raised a pause, when what it printed is not in the lead's own calls, and once nothing refuses.
func TestLifeGuardRefusedBelow(t *testing.T) {
	r := newLifeHandoffToChange(t, basetest.OnlyThisTest)
	r.ahead()
	below := r.git("rev-parse", "HEAD")
	path, err := record.PrepushRecordPath(r.w, r.w.Root)
	if err != nil {
		t.Fatal(err)
	}
	line := "1 BLOCKED " + below
	r.put(path, line+"\n")
	r.put(r.state("extra.md"), "x\n")
	r.git("add", "-f", r.state("extra.md"))
	r.git("commit", "-q", "-m", state.SessionHandoffSubject)
	marker := filepath.Join(filepath.Dir(path), "ai-dlc-handoff-remedy")
	r.put(marker, below+"\n")
	r.git("update-ref", "refs/remotes/backup/work", "HEAD")
	flag := record.HandoffPauseFlagPath(r.w)
	if err := os.Remove(flag); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	r.lead(lifeUser(-9, "handoff"), lifeSay(-1, "x"))
	r.want("the verb has not run", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "")
	r.put(flag, "")
	r.want("a pause raised by hand", r.stop(), true, "HANDOFF_GUARD_BLOCK (2/3)", "")
	r.gone(flag)
	r.gone(r.state(lifeGuardCountName))
	var out bytes.Buffer
	w := r.w
	w.Stdout = &out
	if res := state.SessionHandoffBlocked(w, nil); res.Exit != 0 {
		t.Fatalf("the verb: %+v", res)
	}
	verb := shcmdEntry + " " + state.SessionHandoffBlockedVerb
	called := func(command string, failed, mate bool) {
		use, res := lifeUse(-5, "v1", "Bash", lifeM{"command": command}), lifeRes(-4, "v1", nil)
		b := res["message"].(lifeM)["content"].([]any)[0].(lifeM)
		b["content"], b["is_error"] = out.String(), failed
		use["isSidechain"], res["isSidechain"] = mate, mate
		r.lead(lifeUser(-9, "handoff"), use, res, lifeSay(-1, "x"))
	}
	for _, c := range []struct {
		name, command string
		failed, mate  bool
	}{
		{"the verb failed", verb, true, false},
		{"another command printed it", "cat x.log", false, false},
		{"the verb is not the call's last command", verb + " x; cd y", false, false},
		{"another command beside it", "cat x.log || " + verb, false, false},
		{"one that names a push", "cat x.log \"$(git push)\" || " + verb, false, false},
		{"a teammate ran it", verb, false, true},
	} {
		called(c.command, c.failed, c.mate)
		r.want(c.name, r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "")
		r.gone(r.state(lifeGuardCountName))
	}
	called("cd x && "+verb, false, false)
	r.put(path, line+"\n2 GREEN "+r.git("rev-parse", "HEAD")+"\n")
	r.want("the verb said stop", r.stop(), false, "HANDOFF_GUARD_ALLOWED_BLOCKED", "")
	if row := r.row("HANDOFF_GUARD_ALLOWED_BLOCKED"); !strings.Contains(row, line) || !strings.Contains(row, "- HEAD: "+below) {
		t.Errorf("the row:\n%s", row)
	}
	for _, c := range []struct{ name, pushed string }{
		{"a push went through the hook since", lifeSec(lifeT0-3) + " GREEN "},
		{"a push was refused once since", lifeSec(lifeT0-3) + " REFUSED "},
		{"a push at a time nobody can read", "x GREEN "},
	} {
		r.put(path, line+"\n"+c.pushed+r.git("rev-parse", "HEAD")+"\n")
		r.want(c.name, r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "")
		r.gone(r.state(lifeGuardCountName))
	}
	r.put(path, line+"\n")
	r.gone(flag)
	r.want("the pause is down again", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "")
	r.put(flag, "")
	r.gone(r.state(lifeGuardCountName))
	r.put(path, line+"\n2 GREEN "+below+"\n")
	r.want("the refusal is lifted", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "")
	r.put(path, line+"\n")
	r.gone(marker)
	r.want("no marker", r.stop(), true, "HANDOFF_GUARD_BLOCK (2/3)", "")
	head := record.PrepushStateFor(r.w, r.w.Root, "")
	if a, err := state.LifeRefusedBelow(r.w, head, out.String()); err != nil || a != head {
		t.Errorf("no marker: %+v (%v), want the answer for HEAD", a, err)
	}
}

// With no marker, the handoff commit holds work and no repair of the refused commit below it: the verb pauses, and the stop
// that follows is let go. Once a push of HEAD went through the hook, it is held.
func TestLifeGuardRefusedBelowNoMarker(t *testing.T) {
	r := newLifeHandoffToChange(t, basetest.OnlyThisTest)
	r.ahead()
	path, err := record.PrepushRecordPath(r.w, r.w.Root)
	if err != nil {
		t.Fatal(err)
	}
	line := "1 BLOCKED " + r.git("rev-parse", "HEAD")
	r.put(path, line+"\n")
	r.put(r.w.Root+"/more.txt", "x\n")
	r.git("add", "-A")
	r.git("commit", "-q", "-m", state.SessionHandoffSubject)
	var out bytes.Buffer
	w := r.w
	w.Stdout = &out
	if res := state.SessionHandoffBlocked(w, nil); res.Exit != 0 {
		t.Fatalf("the verb: %+v", res)
	}
	use, res := lifeUse(-5, "v1", "Bash", lifeM{"command": shcmdEntry + " " + state.SessionHandoffBlockedVerb}), lifeRes(-4, "v1", nil)
	res["message"].(lifeM)["content"].([]any)[0].(lifeM)["content"] = out.String()
	r.lead(lifeUser(-9, "handoff"), use, res, lifeSay(-1, "x"))
	r.want("the verb said stop", r.stop(), false, "HANDOFF_GUARD_ALLOWED_BLOCKED", "")
	if row := r.row("HANDOFF_GUARD_ALLOWED_BLOCKED"); !strings.Contains(row, line) {
		t.Errorf("the row:\n%s", row)
	}
	r.put(path, line+"\n2 GREEN "+r.git("rev-parse", "HEAD")+"\n")
	r.want("HEAD went through the hook", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "")
	head := record.PrepushStateFor(r.w, r.w.Root, "")
	if a, err := state.LifeRefusedBelow(r.w, head, out.String()); err != nil || a != head {
		t.Errorf("HEAD went through the hook: %+v (%v), want the answer for HEAD", a, err)
	}
}

// What could not be read is never a finished step, and never a held one. A transcript that is there is TestLifeGuardShut's.
func TestLifeGuardUnread(t *testing.T) {
	const unknown = "whether it is finished is not known"
	check := func(name string, r *lifeRig, said string) {
		t.Helper()
		a := r.stop()
		r.want(name, a, false, "ALLOWED_BY_PAUSE", unknown)
		if !strings.Contains(a.Message, said) {
			t.Errorf("%s: %q", name, a.Message)
		}
		if r.read(record.HandoffStampPath(r.w)) != "" || r.read(r.state(lifeArmedName)) != "s-1\n" {
			t.Errorf("%s: stamped, or no longer armed", name)
		}
	}
	r := newLifeHandoff(t)
	r.put(r.state(lifeArmedName), "s-1\n")
	r.gone(r.p.TranscriptPath)
	check("no transcript", r, "no transcript")

	r = newLifeHandoff(t)
	run := r.w.Run
	r.w.Run = func(c base.Cmd) base.Out {
		if strings.Contains(strings.Join(c.Argv, " "), " status ") {
			return base.Out{Exit: -1, Err: base.ErrTimeout}
		}
		return run(c)
	}
	check("git status", r, "what is not committed")
	r.w.Run = func(c base.Cmd) base.Out {
		if strings.HasSuffix(strings.Join(c.Argv, " "), " remote") {
			return base.Out{Exit: 128}
		}
		return run(c)
	}
	check("git remote", r, "whether the push landed")
	r.w.Run = run

	whole := r.w.FS
	sig, _ := record.HandoffDriverPath(r.w, record.HandoffDriverHandoff)
	r.w.FS = lifeFaultFS{FS: whole, at: sig, stat: true}
	check("the driver's signal", r, "the driver's signal")
	r.w.FS = lifeFaultFS{FS: whole, at: record.SnapshotPath(r.w), get: true}
	check("the snapshot", r, "the teammates table")

	// The declaration says which words ask. Without it nothing is a request, and the operator is told.
	r.w.FS = whole
	routing, err := record.HandoffRoutingPath(r.w)
	if err != nil {
		t.Fatal(err)
	}
	r.put(routing, "{")
	r.want("the declaration", r.stop(), false, "ALLOWED_BY_PAUSE", "whether a handoff was asked for is not known")
}

// What asks for a handoff when the operator's newest words do not.
func TestLifeGuardArmed(t *testing.T) {
	r := newLifeHandoff(t).still()
	armed := r.state(lifeArmedName)
	r.lead(lifeUser(-9, "handoff"), lifeUser(-5, "never mind, go on"), lifeSay(-1, "x"))
	r.want("other words since", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	r.lead(lifeQueuedWords(-9, "human", "handoff"), lifeSay(-1, "x"))
	r.want("typed while the lead worked", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "resume prompt")
	r.lead(lifeSay(-1, "x"))
	r.want("armed earlier", r.stop(), true, "HANDOFF_GUARD_BLOCK (2/3)", "")
	if row := r.row("HANDOFF_GUARD_BLOCK (2/3)"); !strings.Contains(row, "[armed by an earlier Stop of this session, no key holds now]") {
		t.Errorf("the row:\n%s", row)
	}
	r.gone(record.HandoffPauseFlagPath(r.w))
	r.want("the pause was lifted", r.stop(), true, "BLOCKED (rapid-fire 1/3)", "")
	if r.read(armed) != "" {
		t.Error("a handoff given up is still armed")
	}
	r.pause("")
	r.put(armed, "s-2\n")
	r.want("another session's record", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	if r.read(armed) != "" {
		t.Error("another session's record was kept")
	}
	// With no transcript the driver's signal says it, when it is no older than the snapshot.
	r.gone(r.p.TranscriptPath)
	for after, want := range map[int]bool{0: true, 5: true, -1: false} {
		r.gone(armed)
		r.signal(after)
		if a := r.stop(); strings.Contains(a.Message, "a handoff is asked for") != want || a.Deny != "" {
			t.Errorf("signal %d s after the snapshot: %+v", after, a)
		}
	}
	r.gone(armed, record.HandoffPauseFlagPath(r.w))
	r.signal(0)
	if a := r.stop(); strings.Contains(a.Message, "a handoff is asked for") || a.Deny == "" {
		t.Errorf("a signal with no pause: %+v", a)
	}
	r = newLifeHandoff(t)
	r.w.FS = lifeFaultFS{FS: r.w.FS, at: record.HandoffStampPath(r.w), stat: true}
	r.want("the stamp cannot be looked at", r.stop(), false, "ALLOWED_BY_PAUSE", "whether a handoff is pending could not be read whole")
}

// With no record of the hold a forced turn is let go, and the message says what is owed.
func TestLifeGuardKeepsNoRecord(t *testing.T) {
	r := newLifeHandoff(t).still()
	r.lead(lifeUser(-9, "handoff"), lifeSay(-1, "x"))
	whole := r.w.FS
	r.w.FS = lifeFaultFS{FS: whole, at: r.state(lifeGuardCountName), put: true}
	r.want("first", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "count of the handoff guard's blocks could not be written")
	r.p.StopHookActive = true
	a := r.stop()
	r.want("forced", a, false, "ALLOWED_STATE_UNWRITTEN", "the handoff is not finished (step 4: no delimited resume block [armed by an earlier Stop of this session, no key holds now])")
	r.p.StopHookActive = false
	r.w.FS = lifeFaultFS{FS: whole, at: r.state(lifeArmedName), put: true}
	r.want("the armed record", r.stop(), true, "HANDOFF_GUARD_BLOCK (1/3)", "could not be recorded for the next stop")
	r.lead(lifeUser(-9, "handoff"), lifeSay(-1, lifeResume))
	r.w.FS = lifeStampFS{whole}
	r.want("the stamp", r.stop(), false, "ALLOWED_BY_PAUSE", "the handoff is complete, and that could not be recorded")
}

// The lead raised the pause itself and says nothing to the operator.
func TestLifeContinueRaised(t *testing.T) {
	r := newLifeRig(t)
	lifeSeriesIs(t, lifeSeries{})
	flag := record.HandoffPauseFlagPath(r.w)
	r.pause("")
	at := time.Unix(lifeT0-19, 0)
	if err := os.Chtimes(flag, at, at); err != nil {
		t.Fatal(err)
	}
	touch := []lifeM{lifeUse(-20, "t1", "Bash", lifeM{"command": "touch " + flag}), lifeRes(-19, "t1", nil), lifeSay(-1, "Paused.")}
	r.lead(append([]lifeM{lifeUser(-60, "go on")}, touch...)...)
	r.want("raised and silent", r.stop(), true, "PAUSE_WITHOUT_OPERATOR_ACTION", "you paused the pipeline in this turn")
	r.p.StopHookActive = true
	r.want("forced turn", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	r.p.StopHookActive = false
	o, err := record.StatefileOriginRead(r.w)
	if err != nil {
		t.Fatal(err)
	}
	tag, _ := o.NotificationTag()
	raised := ""
	for _, p := range o.Prefixes {
		if p != tag && !slices.Contains(o.CopyScanExempt, p) {
			raised = p
		}
	}
	r.lead(append(append([]lifeM{lifeUser(-60, "go on")}, touch[:2]...), lifeUser(-5, raised+" x"), touch[2])...)
	r.want("the harness spoke since", r.stop(), true, "PAUSE_WITHOUT_OPERATOR_ACTION", "")
	r.lead(append(append([]lifeM{lifeUser(-60, "go on")}, touch[:2]...), lifeUser(-5, "thanks"), touch[2])...)
	r.want("the operator spoke since", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	// A command of the operator's and a notice both give new work.
	for name, text := range map[string]string{"a command": "<command-name>/ai-dlc</command-name>", "a notice": tag + "><task-id>b9</task-id><tool-use-id>w9</tool-use-id>"} {
		r.lead(append(append([]lifeM{lifeUser(-60, "go on")}, touch[:2]...), lifeUser(-5, text), touch[2])...)
		r.want(name+" since", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	}
	// What it started and has not heard of will wake it; what was told of it is heard, on a teammate's line too.
	bg := []lifeM{lifeUser(-60, "go on"), lifeUse(-30, "w1", "Bash", lifeM{"command": "x", "run_in_background": true})}
	r.lead(append(bg, touch...)...)
	r.want("it waits for a command", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	told := lifeUser(-25, "seen "+lifeNotice("b1", "w1"))
	told["isSidechain"] = true
	r.lead(append(append(bg, told), touch...)...)
	r.put(r.p.TranscriptPath, strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(r.read(r.p.TranscriptPath))) // as the harness writes it
	r.want("the command was told of", r.stop(), true, "PAUSE_WITHOUT_OPERATOR_ACTION", "")
	r.gone(flag)
	r.lead(append([]lifeM{lifeUser(-60, "go on")}, touch...)...)
	r.want("the flag is gone again", r.stop(), true, "BLOCKED (rapid-fire 1/3)", "")
	r.pause("")
	if err := os.Chtimes(flag, at, at); err != nil {
		t.Fatal(err)
	}
	r.lead(append(append([]lifeM{lifeUser(-60, "go on")}, touch[:2]...), lifeSay(-1, "Operator action: restart it"))...)
	r.want("it says what it needs", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	// A flag file that is newer than the touch does not say that the operator paused.
	r.lead(append([]lifeM{lifeUser(-60, "go on")}, touch...)...)
	if err := os.Chtimes(flag, time.Unix(lifeT0-5, 0), time.Unix(lifeT0-5, 0)); err != nil {
		t.Fatal(err)
	}
	r.want("the flag is newer", r.stop(), true, "PAUSE_WITHOUT_OPERATOR_ACTION", "")
	r.put(record.HandoffLogPath(r.w), record.HandoffLogHeader+"## 2030-01-02T03:04:04Z -- "+record.OperKindPause+"\n- Session: s-1\n\n")
	r.lead(append([]lifeM{lifeUser(-60, "go on")}, touch...)...)
	r.want("the operator paused since", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	r.put(record.HandoffLogPath(r.w), record.HandoffLogHeader+"## sometime -- "+record.OperKindPause+"\n- Session: s-1\n\n")
	// Whether the operator paused since is not known: the pause is the lead's, held once, and the block says why.
	a := r.stop()
	r.want("the operator's pause has no time", a, true, "PAUSE_WITHOUT_OPERATOR_ACTION", "so the pause is taken as yours: the newest "+record.OperKindPause)
	r.w.FS = lifeFaultFS{FS: r.w.FS, at: record.HandoffLogPath(r.w), get: true}
	if a = r.stop(); !strings.Contains(a.Deny, "you paused the pipeline in this turn") || !strings.Contains(a.Deny, "so the pause is taken as yours: ") {
		t.Errorf("the log cannot be read: %+v", a)
	}
	r.p.StopHookActive = true
	if a = r.stop(); a.Deny != "" {
		t.Errorf("the log cannot be read, forced turn: %+v", a)
	}
}

// A finished handoff has said what the operator needs, words after its block or not; without it the same reply is held.
func TestLifeRaisedByHandoff(t *testing.T) {
	r := newLifeHandoff(t).still()
	lines := []lifeM{lifeUser(-60, "handoff"), lifeUse(-20, "t1", "Bash", lifeM{"command": "touch " + record.HandoffPauseFlagPath(r.w)}), lifeRes(-19, "t1", nil), lifeSay(-1, lifeResume+"\n\nAll done.")}
	r.lead(lines...)
	r.want("finished", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	lines[0] = lifeUser(-60, "go on")
	r.lead(lines...)
	r.want("none asked for", r.stop(), true, "PAUSE_WITHOUT_OPERATOR_ACTION", "")
}

// Words beside a tool's result: they arm the guard when they ask for a handoff, and hide no earlier request.
func TestLifeAskBesideResult(t *testing.T) {
	beside := func(text string) lifeM {
		l := lifeRes(-5, "t1", nil)
		m := l["message"].(lifeM)
		m["content"] = append(m["content"].([]any), lifeM{"type": "text", "text": text})
		return l
	}
	side := beside("handoff")
	side["isSidechain"] = true
	use := lifeUse(-6, "t1", "Bash", lifeM{"command": "ls"})
	r := newLifeHandoff(t).still()
	for name, c := range map[string]struct {
		first string
		line  lifeM
		held  bool
	}{"asks": {"go on", beside("handoff"), true}, "says something else": {"go on", beside("thanks"), false},
		"after a request": {"handoff", beside("thanks"), true}, "a teammate's": {"go on", side, false}} {
		r.row0()
		r.lead(lifeUser(-60, c.first), use, c.line, lifeSay(-1, "Operator action: x"))
		event := map[bool]string{true: "HANDOFF_GUARD_BLOCK (1/3)", false: "ALLOWED_BY_PAUSE"}[c.held]
		r.want(name, r.stop(), c.held, event, "")
	}
}

// typed is a skill's command as the harness writes it when the operator types it, and the text of the skill that it
// puts after it. The command's shape is the one core/fixtures/check-25-steering-conduct holds. That text opens as the shipped
// declaration records; the rest of it is made up here.
func (r *lifeRig) typed(args string, meta bool) []lifeM {
	r.t.Helper()
	o, err := record.StatefileOriginRead(r.w)
	at := slices.IndexFunc(o.Prefixes, func(p string) bool { return strings.HasPrefix(p, "Base ") })
	if err != nil || at < 0 {
		r.t.Fatal("the opening of a skill's text is not declared", err)
	}
	typed := lifeUser(-9, "<command-message>ai-dlc</command-message>\n<command-name>/ai-dlc</command-name>\n<command-args>"+args+"</command-args>")
	typed["origin"], typed["userType"], typed["entrypoint"] = lifeM{"kind": "human"}, "external", "cli"
	text := lifeUser(-9, "")
	text["message"].(lifeM)["content"] = []any{lifeM{"type": "text", "text": o.Prefixes[at] + " for this skill: /p/skills/ai-dlc\n\nFor a handoff read steps/handoff.md.\n\nARGUMENTS: " + args}}
	if meta {
		text["isMeta"] = true
	}
	return []lifeM{typed, text}
}

// A handoff the operator types as a command is asked for, whatever the harness puts after it; the skill's own text asks for none.
func TestLifeAskTyped(t *testing.T) {
	r := newLifeHandoff(t).still()
	for _, c := range []struct {
		args string
		meta bool
		held bool
	}{{"handoff", true, true}, {"handoff", false, true}, {"resume", true, false}, {"resume", false, false}} {
		r.row0()
		r.lead(append(r.typed(c.args, c.meta), lifeSay(-1, "x"))...)
		event := map[bool]string{true: "HANDOFF_GUARD_BLOCK (1/3)", false: "ALLOWED_BY_PAUSE"}[c.held]
		r.want(c.args, r.stop(), c.held, event, "")
	}
}

// A transcript that is there and cannot be read holds the handoff until the lead makes it readable, three blocks at most.
func TestLifeGuardShut(t *testing.T) {
	r := newLifeHandoff(t).still()
	whole, armed := r.w.FS, r.state(lifeArmedName)
	shut := lifeFaultFS{FS: whole, at: r.p.TranscriptPath, get: true}
	r.w.FS = shut
	a := r.stop()
	if a.Deny != "" || r.read(armed) != "" {
		t.Errorf("the driver's signal alone: %+v", a)
	}
	r.put(armed, "s-1\n")
	a = r.stop()
	r.want("armed", a, true, "HANDOFF_GUARD_BLOCK (1/3)", "Make that file readable")
	if !strings.Contains(a.Deny, "lets go after 3 blocks in a row") {
		t.Error("the bound is not named")
	}
	if row := r.row("HANDOFF_GUARD_BLOCK (1/3)"); !strings.Contains(row, "the transcript is there and cannot be read") || strings.Contains(row, "no transcript") {
		t.Errorf("the row:\n%s", row)
	}
	r.w.FS = whole
	block := lifeSay(-8, lifeResume)
	opens := []lifeM{lifeUse(-6, "t1", "Bash", lifeM{"command": "chmod u+r x"}), lifeRes(-5, "t1", nil)}
	r.lead(append(append([]lifeM{lifeUser(-9, "handoff"), block}, opens...), lifeSay(-1, "It is readable."))...)
	r.want("made readable, the block not printed again", r.stop(), true, "HANDOFF_GUARD_BLOCK (2/3)", "WITHOUT a copy-pasteable resume prompt")
	r.lead(append(append([]lifeM{lifeUser(-9, "handoff"), block}, opens...), lifeSay(-1, lifeResume))...)
	r.want("made readable, the block printed again", r.stop(), false, "ALLOWED_BY_PAUSE", "")
	if r.read(record.HandoffStampPath(r.w)) == "" {
		t.Error("finished and not stamped")
	}
	r.row0()
	r.put(armed, "s-1\n")
	r.w.FS = shut
	for _, n := range []string{"1", "2", "3"} {
		r.want(n, r.stop(), true, "HANDOFF_GUARD_BLOCK ("+n+"/3)", "")
	}
	r.want("let go", r.stop(), false, "BACKOFF", "")
	r.w.FS = whole
	if r.read(armed) != "" || r.read(record.HandoffStampPath(r.w)) != "" {
		t.Error("still armed, or stamped")
	}
	// A directory in its place is no transcript: nothing the lead does makes it readable.
	r.row0()
	r.put(armed, "s-1\n")
	r.gone(r.p.TranscriptPath)
	if err := os.Mkdir(r.p.TranscriptPath, 0o755); err != nil {
		t.Fatal(err)
	}
	r.want("a directory", r.stop(), false, "ALLOWED_BY_PAUSE", "whether it is finished is not known")
}

// lifeStampFS writes nothing whose name holds the stamp's, a file it is moved from included.
type lifeStampFS struct{ base.FS }

func (f lifeStampFS) WriteFile(p string, b []byte, m uint32) error {
	if strings.Contains(p, "handoff-complete") {
		return fs.ErrPermission
	}
	return f.FS.WriteFile(p, b, m)
}

func TestLifeLastWork(t *testing.T) {
	harness := []string{"<y", "Raised:"}
	for _, c := range []struct {
		name  string
		lines []lifeM
		want  int // lines after the last new work
	}{
		{"words", []lifeM{lifeUser(-9, "a"), lifeSay(-8, "x"), lifeUser(-7, "b"), lifeSay(-6, "y")}, 1},
		{"raised by the harness", []lifeM{lifeUser(-9, "a"), lifeSay(-8, "x"), lifeUser(-7, "Raised: b"), lifeSay(-6, "y")}, 3},
		{"a command", []lifeM{lifeUser(-9, "a"), lifeSay(-8, "x"), lifeUser(-7, "<command-name>/z"), lifeSay(-6, "y")}, 1},
		{"a reminder alone", []lifeM{lifeUser(-9, "a"), lifeSay(-8, "x"), lifeUser(-7, "<system-reminder>q\nr</system-reminder>\n"), lifeSay(-6, "y")}, 3},
		{"words after two reminders", []lifeM{lifeUser(-9, "a"), lifeSay(-8, "x"), lifeUser(-7, "<system-reminder>q</system-reminder>\n <system-reminder>r</system-reminder> b"), lifeSay(-6, "y")}, 1},
		{"the harness after a reminder", []lifeM{lifeUser(-9, "a"), lifeSay(-8, "x"), lifeUser(-7, "<system-reminder>q</system-reminder>Raised: b"), lifeSay(-6, "y")}, 3},
		{"nobody spoke", []lifeM{lifeSay(-8, "x")}, 1},
	} {
		if got := lifeLastWork(lifeParsed(t, c.lines...), harness); len(got) != c.want {
			t.Errorf("%s: %d lines, want %d", c.name, len(got), c.want)
		}
	}
}
