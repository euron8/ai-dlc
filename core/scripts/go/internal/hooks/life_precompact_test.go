package hooks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

func TestLifeCompactText(t *testing.T) {
	ours := lifeCompactText("")
	if !strings.HasPrefix(ours, "An AI/DLC pipeline is mid-sprint.") || !strings.Contains(ours, "LOCKED_REQUIREMENTS") {
		t.Errorf("ours: %q", ours)
	}
	const custom = "  keep\tthe é list\n"
	if got := lifeCompactText(custom); got != custom+"\n\n"+ours {
		t.Errorf("the operator's words are not first and unchanged: %q", got[:40])
	}
}

func TestLifeSidecarRender(t *testing.T) {
	var tree, log strings.Builder
	for i := 1; i <= 21; i++ {
		fmt.Fprintf(&tree, "?? f%02d\n", i)
	}
	for i := 1; i <= 41; i++ {
		fmt.Fprintf(&log, "gate %02d\n", i)
	}
	text := lifeSidecarRender(lifeSidecar{At: "T", Trigger: "auto\nx", Branch: "b", Commit: "c", Tree: tree.String(),
		Sprint: "sprint: 7", HasSprint: true, GateLog: log.String(), HasGateLog: true})
	for _, want := range []string{"- captured_at: T\n- trigger: auto x\n- branch: b\n- last_commit: c\n", "?? f20\n```\n",
		"```yaml\nsprint: 7\n```\n", "```\ngate 02\n", "gate 41\n```\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "f21") || strings.Contains(text, "gate 01") {
		t.Error("a row past the bound")
	}
	bare := lifeSidecarRender(lifeSidecar{})
	if !strings.Contains(bare, "- trigger: unknown\n") || strings.Contains(bare, "## sprint-status") || strings.Contains(bare, "## gate-log") {
		t.Errorf("nothing there:\n%s", bare)
	}
}

// A name with a line end writes no line of its own.
func TestLifeOddNames(t *testing.T) {
	const odd = "s/r1\n## Round state"
	text := lifeRoundRender(lifeRound{Slot: "s", Dir: odd, Next: odd, Of: 1, Beat: odd, Beats: 1, Pending: "p"})
	if n := strings.Count(text, "\n## Round state"); n != 1 {
		t.Errorf("%d headings in\n%s", n, text)
	}
	if text = lifeRoundRender(lifeRound{Slot: "s", Dir: odd, Of: 1, Pending: "p"}); strings.Count(text, "\n## Round state") != 1 {
		t.Errorf("no wait command:\n%s", text)
	}
	w, _ := basetest.World(t)
	if err := os.MkdirAll(w.Root+"/a\nb", 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := lifeRecoverRead(w, w.Root+"/a\nb"); err == nil || strings.Contains(err.Error(), "\n") {
		t.Errorf("a directory: %v", err)
	}
	c := &lifeStop{w: w}
	if got := c.show(w.Root + "/a\nb"); got != `"a\nb"` {
		t.Errorf("shown as %s", got)
	}
	// Only the fault itself says that a directory may not be written, not a file's name.
	for err, want := range map[error]bool{
		&fs.PathError{Op: "open", Path: "x", Err: fs.ErrPermission}:                                   true,
		&fs.PathError{Op: "open", Path: "x", Err: errors.New("read-only file system")}:                true,
		&fs.PathError{Op: "open", Path: "a\nb", Err: errors.New("read-only file system")}:             true,
		&fs.PathError{Op: "open", Path: "a: read-only file system", Err: errors.New("no space left")}: false,
	} {
		if lifeGateShut(err) != want {
			t.Errorf("%v: want %v", err, want)
		}
	}
}

// A number of more than 64 bits is no number, and the largest one is taken as it is.
func TestLifeNumbers(t *testing.T) {
	const most, over = "9223372036854775807", "9223372036854775808"
	if a, b := lifeSensorSet(most, 5), lifeSensorSet(over, 5); a != 1<<63-1 || b != 5 {
		t.Errorf("a setting: %d, %d", a, b)
	}
	if a, b := lifeRecoverLimit(most), lifeRecoverLimit(over); a != FrameContextCap || b != FrameContextCap {
		t.Errorf("a limit: %d, %d", a, b)
	}
	if _, ok := lifeCount(most); ok {
		t.Error("a count of nineteen digits")
	}
	if a, b := lifeStopMostOf(most), lifeStopMostOf(over); a != lifeStopMost || b != lifeStopMost {
		t.Errorf("a cap: %d, %d", a, b)
	}
	if c := lifeStopCountParse([]byte(over + "\n" + over + "\n")); c.Last != 0 || c.Count != 0 {
		t.Errorf("a counter: %+v", c)
	}
	for size, want := range map[string]string{most: lifePostYes, over: lifePostNo, "0": lifePostNo, "-1": lifePostNo, "+1": lifePostNo} {
		if got, _ := lifePostRecovery(lifeMarker{InjectedBytes: size, Degraded: "no"}, ""); got != want {
			t.Errorf("%s bytes: %s, want %s", size, got, want)
		}
	}
	if _, ok := lifeFloorParts("1.2." + over); ok {
		t.Error("a version part past 64 bits")
	}
	if lifeRecoverRangesOK("1-" + over + " 5-6") {
		t.Error("a range past 64 bits")
	}
}

func TestLifeNewest(t *testing.T) {
	at := func(s int64) time.Time { return time.Unix(s, 0) }
	for name, c := range map[string]struct {
		list          []lifeSidecarEntry
		first, second string
	}{
		"none":           {nil, "", ""},
		"one":            {[]lifeSidecarEntry{{"a", at(1)}}, "a", ""},
		"last is newest": {[]lifeSidecarEntry{{"a", at(1)}, {"b", at(2)}, {"c", at(3)}}, "c", "b"},
		"first is":       {[]lifeSidecarEntry{{"a", at(3)}, {"b", at(1)}, {"c", at(2)}}, "a", "c"},
		"of one time":    {[]lifeSidecarEntry{{"a", at(1)}, {"b", at(1)}}, "a", "b"},
	} {
		if f, s := lifeNewest(c.list); f != c.first || s != c.second {
			t.Errorf("%s: %q, %q", name, f, s)
		}
	}
}

func TestLifeEscLines(t *testing.T) {
	row := func(n int, status, class, header string, inline bool) checks.EscRow {
		return checks.EscRow{First: n, Last: n + 1, Status: status, Class: class, Header: header, Inline: inline}
	}
	rows := []checks.EscRow{
		row(1, "WAITING", "open", "one", false), row(3, "HARD_BLOCK", "open", "two", false), row(5, "OPERATOR_DECISION", "open", "**[x]**", true),
		row(7, "RESOLVED", "closed", "gone", false), row(9, "OPERATOR_DECISION", "open", "**[x]**", true), row(11, "DEFERRAL_REQUEST", "open", "three", false),
		row(13, "HARD_BLOCK", "open", "four", false), row(15, "-", "unclassified", "u", false), row(17, "-", "unclassified", "u", false),
		row(19, "?", "unclassified", "**[y]**", true), row(21, "?", "unclassified", "**[y]**", true),
	}
	got := strings.Join(lifeEscLines(rows, "P", 30), "\n")
	want := "L13-14 HARD_BLOCK four\nL3-4 HARD_BLOCK two\nL9-10 OPERATOR_DECISION **[x]**\nL11-12 DEFERRAL_REQUEST three\nL1-2 WAITING one\n" +
		"3 entry(ies) with no status, or one outside the vocabulary (read P)"
	if got != want {
		t.Errorf("got\n%s", got)
	}
	if got := lifeEscLines(rows, "P", 5); len(got) != 6 {
		t.Errorf("exactly the most: %q", got)
	}
	if got := lifeEscLines(rows, "P", 4); len(got) != 6 || got[5] != "1 more open entries (read P)" {
		t.Errorf("one past the most: %q", got)
	}
	long := lifeEscLines([]checks.EscRow{row(1, "WAITING", "open", strings.Repeat("é", 300), false)}, "P", 30)
	if utf8.RuneCountInString(long[0]) != 200 || !utf8.ValidString(long[0]) {
		t.Errorf("a long row has %d characters", utf8.RuneCountInString(long[0]))
	}
}

func TestLifeCutBytes(t *testing.T) {
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{{"abc", 3, "abc"}, {"abcd", 3, "abc"}, {"aéb", 2, "a"}, {"aéb", 3, "aé"}, {"éé", 1, ""}} {
		if got := lifeCutBytes(c.s, c.n); got != c.want {
			t.Errorf("%q at %d: %q", c.s, c.n, got)
		}
	}
}

const lifePendingAt = "/docs/escalations/pending.md"

// lifeRoundWorld is a lead's project in sprint 7 with two rounds, the second one newer, and a look and a
// listing that answer.
func lifeRoundWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control, Payload) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	schema, err := os.ReadFile("../../../../schemas/sprint-status.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := "/core/schemas/"
	if w.Layout == base.Installed {
		dir = "/.claude/schemas/"
	}
	lifePut(t, w, w.Root+dir+"sprint-status.json", string(schema))
	lifePut(t, w, record.SnapshotPath(w), "# Snapshot\n")
	lifePut(t, w, record.SprintViewPath(w.Root, record.SprintImplementation), "sprint: 7\nstatus: in-progress\n")
	lifePut(t, w, record.GatelogPath(w), "gate one\n")
	slot := record.OutputPath(w, "planning-artifacts/s7")
	for i, n := range []string{"alpha", "beta"} {
		lifePut(t, w, slot+"/shards/"+n+"/seat.md", "x\n")
		at := basetest.Start.Add(time.Duration(i) * time.Hour)
		if err := os.Chtimes(slot+"/shards/"+n, at, at); err != nil {
			t.Fatal(err)
		}
	}
	lifePut(t, w, slot+"/waits/one/join.cmd", "wait for shards/beta/seat.md")
	lifePut(t, w, slot+"/waits/two/join.cmd", "wait for shards/alpha/seat.md\n")
	rules, err := os.ReadFile("../../../../skills/ai-dlc/escalations.md")
	if err != nil {
		t.Fatal(err)
	}
	dir = "/core/skills/ai-dlc/"
	if w.Layout == base.Installed {
		dir = "/.claude/skills/ai-dlc/"
	}
	lifePut(t, w, w.Root+dir+"escalations.md", string(rules))
	lifePut(t, w, w.Root+lifePendingAt, "## 2030-01-01 -- stuck\n**Status:** HARD_BLOCK\n\n## 2030-01-01 -- over\n**Status:** RESOLVED\n\n## 2030-01-02 -- which\n\nNo status here.\n\n## 2030-01-03 -- later\n**Status:** OPERATOR_DECISION\n")
	old := lifeRoundLook
	basetest.Alone(t)
	t.Cleanup(func() { lifeRoundLook = old })
	lifeRoundLook = func(w base.World, dir string, noPlan bool, deadline time.Time) ([]string, bool) {
		return []string{dir + "/ seats=1"}, true
	}
	return w, c, Payload{Event: evPreC, Trigger: "auto", Deadline: w.Now().Add(time.Minute)}
}

func TestLifePrecompact(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, c, p := lifeRoundWorld(t, opts...)
		p.CustomInstructions = "mine first"
		a := lifePrecompact(w, p)
		if a.Deny != "" || a.Message != "" || a.Context != lifeCompactText("mine first") || c.Stderr() != "" {
			t.Fatalf("the answer: %+v, %q", a, c.Stderr())
		}
		got := lifeGet(t, w, record.OutputPath(w, lifeSidecarName))
		rel := record.OutputName + "/planning-artifacts/s7"
		for _, want := range []string{"- trigger: auto\n- branch: main\n- last_commit: (none)\n", "```yaml\nsprint: 7\n", "gate one\n",
			"shard dir " + rel + "/shards/beta (newest by mtime of 2 under " + rel + "/shards/; next alpha)\n" + rel + "/shards/beta/ seats=1\n",
			"beat command, from " + rel + "/waits/one/join.cmd (newest by mtime of 1 naming the directory):\nwait for shards/beta/seat.md\n",
			"OPEN-UNACTED OPERATOR_DECISION 1\nOPEN 3 of 4\nL1-3 HARD_BLOCK ## 2030-01-01 -- stuck\nL11-12 OPERATOR_DECISION ## 2030-01-03 -- later\n1 entry(ies) with no status, or one outside the vocabulary (read docs/escalations/pending.md)\n"} {
			if !strings.Contains(got, want) {
				t.Errorf("no %q in\n%s", want, got)
			}
		}
	}
}

// lifeNoGit is a git that answers nothing, for rows about the part of the file that git has no say in.
func lifeNoGit(base.Cmd) base.Out {
	return base.Out{Exit: 128, Stderr: []byte("fatal: bad config line 8\n")}
}

// What git was asked and did not say is written down as that, not as what it says of a project in no repository.
func TestLifePrecompactGitFails(t *testing.T) {
	w, _, _ := lifeRoundWorld(t)
	want := func(name string, w base.World, branch, commit, tree string) {
		t.Helper()
		if s := lifeSidecarRead(w, "auto"); s.Branch != branch || s.Commit != commit || s.Tree != tree {
			t.Errorf("%s: %q %q %q, want %q %q %q", name, s.Branch, s.Commit, s.Tree, branch, commit, tree)
		}
	}
	bad, slow := w, w
	bad.Run = lifeNoGit
	said := "(git did not answer: fatal: bad config line 8)"
	want("git fails", bad, said, said, said)
	slow.Run = func(base.Cmd) base.Out { return base.Out{Err: base.ErrTimeout} }
	said = "(git did not answer: command timed out)"
	want("git does not end", slow, said, said, said)
	part, run := w, w.Run // on a branch with no commit yet
	part.Run = func(c base.Cmd) base.Out {
		if a := strings.Join(c.Argv, " "); strings.Contains(a, " log ") || strings.Contains(a, "HEAD^{commit}") {
			return bad.Run(c)
		}
		return run(c)
	}
	if s := lifeSidecarRead(part, "auto"); s.Branch != "main" || s.Commit != "(git did not answer: fatal: bad config line 8)" {
		t.Errorf("git fails for the commit alone: %q %q", s.Branch, s.Commit)
	}
	w, _, _ = remedCommitMade[0].Copy(t)
	file := w.Root + "/.git/refs/heads/main"
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	if s := lifeSidecarRead(w, "auto"); !strings.HasPrefix(s.Commit, "(git did not answer: ") {
		t.Errorf("a branch that cannot be read: %q", s.Commit)
	}
	if err := os.RemoveAll(w.Root + "/.git"); err != nil {
		t.Fatal(err)
	}
	want("no repository", w, "(not a git repo)", "(none)", "(not readable)")
}

func TestLifePrecompactStandsDown(t *testing.T) {
	for name, change := range map[string]func(w base.World, p *Payload){
		"a teammate":        func(w base.World, p *Payload) { p.AgentID = "a-1" },
		"an update session": func(w base.World, p *Payload) { p.TranscriptPath = lifeUpdaterTranscript(t, w) },
		"no pipeline":       func(w base.World, p *Payload) { w.FS.Remove(record.SnapshotPath(w)) },
	} {
		w, _, p := lifeRoundWorld(t)
		change(w, &p)
		lifePut(t, w, record.OutputPath(w, lifeSidecarName), "the lead's\n")
		if a := lifePrecompact(w, p); a.Context != "" {
			t.Errorf("%s: %q", name, a.Context)
		}
		if got := lifeGet(t, w, record.OutputPath(w, lifeSidecarName)); got != "the lead's\n" {
			t.Errorf("%s wrote the lead's file: %q", name, got)
		}
	}
}

// With nothing put in its place, the look is the real one: it reads the round as it stands on disk, by the way the
// project is reached and under any name a directory can have.
func TestLifePrecompactRealLook(t *testing.T) {
	real := lifeRoundLook
	for name, c := range map[string]struct {
		opts   []basetest.Option
		change func(w *base.World, slot string)
		want   string
	}{
		"the distribution":  {nil, nil, "beta/ seats=2 marked=0 kind="},
		"an installed tree": {[]basetest.Option{basetest.Installed()}, nil, "beta/ seats=2 marked=0 kind="},
		"a root through a link": {nil, func(w *base.World, _ string) {
			link := t.TempDir() + "/link"
			if err := os.Symlink(w.Root, link); err != nil {
				t.Fatal(err)
			}
			w.Root, w.Cwd = link, link
		}, "beta/ seats=2 marked=0 kind="},
		"a name that is shown quoted": {nil, func(_ *base.World, slot string) {
			if err := os.Rename(slot+"/shards/beta", slot+"/shards/be\nta"); err != nil {
				t.Fatal(err)
			}
		}, "seats=2 marked=0 kind="},
	} {
		w, ctl, p := lifeRoundWorld(t, c.opts...)
		w.Run = lifeNoGit
		lifeRoundLook = real
		slot := record.OutputPath(w, "planning-artifacts/s7")
		lifePut(t, w, slot+"/shards/beta/two.md", "x\n")
		lifePut(t, w, slot+"/shards/beta/.join-plan", "JOINED: r\n")
		at := basetest.Start.Add(time.Hour)
		if err := os.Chtimes(slot+"/shards/beta", at, at); err != nil {
			t.Fatal(err)
		}
		if c.change != nil {
			c.change(&w, slot)
		}
		lifePrecompact(w, p)
		got := lifeGet(t, w, record.OutputPath(w, lifeSidecarName))
		if !strings.Contains(got, "\n## Round state\n") || !strings.Contains(got, c.want) || !strings.Contains(got, "JOINED: r\n") || !strings.Contains(got, "OPEN 3 of 4\n") || ctl.Stderr() != "" {
			t.Errorf("%s: %q\n%s", name, ctl.Stderr(), got)
		}
	}
}

// A round that is a link, or stands in a directory that is one, is left out and said so: the look would name the place the
// link leads to. A link at the sprint's directory or above it changes neither the name nor the record's place.
func TestLifePrecompactLinkedRound(t *testing.T) {
	real := lifeRoundLook
	for name, c := range map[string]struct {
		from, to string // moved out of the way, with a link left in its place
		kept     bool
	}{
		"the round":            {"planning-artifacts/s7/shards/beta", "planning-artifacts/s7/parked", false},
		"the rounds":           {"planning-artifacts/s7/shards", "planning-artifacts/far", false},
		"the sprint":           {"planning-artifacts/s7", "planning-artifacts/real", true},
		"above the sprint":     {"planning-artifacts", "elsewhere", true},
		"the output directory": {"", "../out", true},
	} {
		w, ctl, p := lifeRoundWorld(t)
		w.Run = lifeNoGit
		lifeRoundLook = real
		from, to := strings.TrimSuffix(record.OutputPath(w, c.from), "/"), record.OutputPath(w, c.to)
		if c.from == "" {
			to = w.Root + "/out"
		}
		if err := os.Rename(from, to); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, from); err != nil {
			t.Fatal(err)
		}
		lifePrecompact(w, p)
		got := lifeGet(t, w, record.OutputPath(w, lifeSidecarName))
		if has := strings.Contains(got, "/beta/ seats=1 "); has != c.kept || strings.Contains(ctl.Stderr(), "is reached through a link") == c.kept || strings.Contains(got, "parked") {
			t.Errorf("%s: %q\n%s", name, ctl.Stderr(), got)
		}
	}
	// The look stands in the project, wherever the caller stands.
	w, _, p := lifeRoundWorld(t)
	w.Run = lifeNoGit
	w.Cwd = t.TempDir()
	cwd := ""
	lifeRoundLook = func(w base.World, _ string, _ bool, _ time.Time) ([]string, bool) {
		cwd = w.Cwd
		return nil, false
	}
	lifePrecompact(w, p)
	if cwd != w.Root {
		t.Errorf("the look stood in %q", cwd)
	}
}

// However the second part goes wrong, the first part stands, no half of the second does, and the summarizer
// gets its instructions.
func TestLifePrecompactRoundFails(t *testing.T) {
	for name, c := range map[string]struct {
		change func(w base.World, c *basetest.Control)
		said   bool
	}{
		"the look fails": {func(w base.World, c *basetest.Control) {
			lifeRoundLook = func(base.World, string, bool, time.Time) ([]string, bool) { return nil, false }
		}, true},
		"the look has no time": {func(w base.World, c *basetest.Control) {
			lifeRoundLook = func(w base.World, dir string, _ bool, end time.Time) ([]string, bool) {
				c.SetNow(end)
				return []string{dir + "/ seats=1"}, false
			}
		}, true},
		"the sprint cannot be told": {func(w base.World, c *basetest.Control) {
			lifePut(t, w, record.SprintViewPath(w.Root, record.SprintImplementation), "sprint: 7\n")
			lifePut(t, w, record.SprintViewPath(w.Root, record.SprintPlanning), "sprint: 9\nstatus: in-progress\n")
		}, true},
		"no round": {func(w base.World, c *basetest.Control) {
			if err := os.RemoveAll(record.OutputPath(w, "planning-artifacts")); err != nil {
				t.Fatal(err)
			}
		}, false},
	} {
		w, ctl, p := lifeRoundWorld(t)
		w.Run = lifeNoGit
		c.change(w, ctl)
		a := lifePrecompact(w, p)
		got := lifeGet(t, w, record.OutputPath(w, lifeSidecarName))
		if a.Context == "" || !strings.Contains(got, "gate one\n") || strings.Contains(got, "## Round state") {
			t.Errorf("%s: context %d, file\n%s", name, len(a.Context), got)
		}
		if (ctl.Stderr() != "") != c.said {
			t.Errorf("%s: said %q", name, ctl.Stderr())
		}
	}
}

func TestLifePrecompactListingFails(t *testing.T) {
	var got string
	unjudged := "it could not be judged; " + lifeRun(checks.EscOpenVerb) + " says why"
	for name, d := range map[string]struct {
		change func(w *base.World)
		why    string
	}{
		"the file cannot be read": {func(w *base.World) { w.FS = lifeFaultFS{FS: w.FS, at: w.Root + lifePendingAt, get: true} }, unjudged},
		"the rules are gone":      {func(w *base.World) { w.FS.Remove(w.Root + "/core/skills/ai-dlc/escalations.md") }, unjudged},
		"a blank line the rule cannot place": {func(w *base.World) {
			lifePut(t, *w, w.Root+lifePendingAt, "**[E-1]** Status: HARD_BLOCK\n\u00a0\n## 2030-01-01 -- stuck\n**Status:** HARD_BLOCK\n")
		}, unjudged},
		"the file is gone":  {func(w *base.World) { w.FS.Remove(w.Root + lifePendingAt) }, "it is not there or holds no entry"},
		"the file is blank": {func(w *base.World) { lifePut(t, *w, w.Root+lifePendingAt, "\n") }, "it is not there or holds no entry"},
		"it holds no entry": {func(w *base.World) { lifePut(t, *w, w.Root+lifePendingAt, "# Pending\n\nNothing.\n") }, "it is not there or holds no entry"},
	} {
		w, _, p := lifeRoundWorld(t)
		w.Run = lifeNoGit
		d.change(&w)
		lifePrecompact(w, p)
		got = lifeGet(t, w, record.OutputPath(w, lifeSidecarName))
		if !strings.Contains(got, "seats=1\n") || !strings.HasSuffix(got, "ABSENT listing of docs/escalations/pending.md ("+d.why+")\n") {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	// The look took all the time: neither search is started, and each says so.
	w, c, p := lifeRoundWorld(t)
	w.Run = lifeNoGit
	lifeRoundLook = func(w base.World, dir string, _ bool, _ time.Time) ([]string, bool) {
		c.SetNow(p.Deadline.Add(-lifeRoundMargin))
		return []string{dir + "/ seats=1"}, true
	}
	lifePrecompact(w, p)
	got = lifeGet(t, w, record.OutputPath(w, lifeSidecarName))
	if !strings.Contains(got, "ABSENT beat command: not every directory was read (no time was left)") || !strings.Contains(got, "(no time was left to read it)") {
		t.Errorf("no time left:\n%s", got)
	}
}

// The look ends in time for the rest: thirty seconds, or less when the row's own time is shorter.
func TestLifePrecompactLookBound(t *testing.T) {
	for _, c := range []struct{ row, want time.Duration }{{time.Minute, lifeLookWait}, {20 * time.Second, 20*time.Second - lifeRoundMargin}} {
		w, _, p := lifeRoundWorld(t)
		w.Run = lifeNoGit
		p.Deadline = w.Now().Add(c.row)
		var got time.Duration
		lifeRoundLook = func(w base.World, _ string, _ bool, end time.Time) ([]string, bool) {
			got = end.Sub(w.Now())
			return nil, false
		}
		lifePrecompact(w, p)
		if got != c.want {
			t.Errorf("a row of %v: the look gets %v", c.row, got)
		}
	}
}

func TestLifeRoundsAndBeats(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/d"
	if got, err := lifeRounds(w, dir); got != nil || err != nil {
		t.Errorf("no directory: %v, %v", got, err)
	}
	lifePut(t, w, dir+"/file", "x")
	lifePut(t, w, dir+"/.hidden/x", "x")
	lifePut(t, w, dir+"/r\u00a0é/join.cmd", "a shards/r/ b")
	lifePut(t, w, dir+"/s/other.cmd", "a shards/r/ b")
	lifePut(t, w, dir+"/t/join.cmd", "a shards/rr/ b\x00\xff")
	if got, err := lifeRounds(w, dir); err != nil || len(got) != 3 || got[0].Name != "r\u00a0é" {
		t.Errorf("rounds: %v, %v", got, err)
	}
	end := w.Now().Add(time.Second)
	if got, err := lifeBeats(w, dir, "shards/r/", end); err != nil || len(got) != 1 || got[0].Name != "d/r\u00a0é/join.cmd" {
		t.Errorf("beats: %v, %v", got, err)
	}
	if got, err := lifeBeats(w, dir, "shards/r/", w.Now()); err == nil {
		t.Errorf("no time left gave %v", got)
	}
	if got, err := lifeBeats(w, dir+"/none", "shards/r/", end); err == nil {
		t.Errorf("a directory that cannot be read gave %v", got)
	}
}

// What the saved state holds of the sprint status: its bytes as they stand, in a project with no schema too; nothing for one
// that is not there; and for anything else why it was not read.
func TestLifePrecompactSprintStatus(t *testing.T) {
	put := func(text string) func(string) error {
		return func(p string) error { return os.WriteFile(p, []byte(text), 0o644) }
	}
	for name, c := range map[string]struct {
		make func(p string) error
		has  bool
		want string // <at> is the path
	}{
		"a file":                    {put("sprint: 7\n"), true, "sprint: 7\n"},
		"no text":                   {put("sprint: \x00\xff\n"), true, "sprint: \x00\xff\n"},
		"absent":                    {func(string) error { return nil }, false, ""},
		"a link that leads nowhere": {func(p string) error { return os.Symlink("nowhere", p) }, false, ""},
		"a directory":               {func(p string) error { return os.Mkdir(p, 0o755) }, true, "(not readable: read <at>: is a directory)"},
		"unreadable": {func(p string) error {
			if err := os.WriteFile(p, []byte("sprint: 7\n"), 0o644); err != nil {
				return err
			}
			return os.Chmod(p, 0)
		}, true, "(not readable: open <at>: permission denied)"},
	} {
		w, _ := basetest.World(t)
		w.Run = lifeNoGit
		at := record.SprintViewPath(w.Root, record.SprintImplementation)
		if err := os.MkdirAll(at[:strings.LastIndex(at, "/")], 0o755); err != nil {
			t.Fatal(err)
		}
		if err := c.make(at); err != nil {
			t.Fatal(err)
		}
		s := lifeSidecarRead(w, "auto")
		if s.HasSprint != c.has || c.has && s.Sprint != strings.ReplaceAll(c.want, "<at>", at) {
			t.Errorf("%s: %v %q", name, s.HasSprint, s.Sprint)
		}
		if strings.Contains(lifeSidecarRender(s), "## sprint-status") != c.has {
			t.Errorf("%s: the saved text does not say the same", name)
		}
	}
}
