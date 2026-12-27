package state

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// closed takes a path's permissions away while f runs.
func (s *scene) closed(path string, f func()) {
	s.t.Helper()
	if os.Geteuid() == 0 {
		s.t.Skip("root reads every file")
	}
	i, err := os.Stat(s.abs(path))
	if err == nil {
		err = os.Chmod(s.abs(path), 0)
	}
	if err != nil {
		s.t.Fatal(err)
	}
	f()
	if err := os.Chmod(s.abs(path), i.Mode()); err != nil {
		s.t.Fatal(err)
	}
}

func (s *scene) pipe(path string) {
	s.t.Helper()
	s.put(path, "")
	if err := os.Remove(s.abs(path)); err != nil {
		s.t.Fatal(err)
	}
	if err := syscall.Mkfifo(s.abs(path), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// Must-not 7: a pipe where a record is expected is said at once, and never opened.
func TestLookPipes(t *testing.T) {
	s, _ := lookSprint(t)
	const nonce = "planning-20300101T000000Z"
	s.put(record.CheckpointDir(s.w)+"/"+nonce+".tsv", "1\tPASS\tT\t\n")
	list, err := record.LookWorklistPath(s.w, nonce)
	if err != nil {
		t.Fatal(err)
	}
	dir := scenePlanning + "/s3/shards/stories-repair-p1"
	s.put(dir+"/1.md", scenePart)
	s.put("tasks/a.output", "x\n")
	for _, p := range []string{list, record.JoinPartitionPath(s.abs(dir)), record.SpawnLedgerPath(s.w), record.LeasePath(s.w)} {
		s.pipe(p)
	}
	for want, c := range map[string][]string{
		"UNRESOLVED worklist: …": {LookGateVerb, "planning", "--tasks-dir", s.abs("tasks")},
		"UNRESOLVED " + lookRel(s.w.Root, record.JoinPartitionPath(s.abs(dir))) + " …": {LookRoundVerb, "--dir", dir},
		"UNRESOLVED " + lookRel(s.w.Root, record.SpawnLedgerPath(s.w)) + " …":          {LookStoryVerb, "3-1"},
		"UNRESOLVED " + lookRel(s.w.Root, record.LeasePath(s.w)) + " …":                {LookStoryVerb, "3-1"},
	} {
		done := make(chan string, 1)
		go func() { done <- string(base.Call(s.w, c[0], c[1:]...).Printed) }()
		select {
		case out := <-done:
			s.has(out, want)
		case <-time.After(20 * time.Second):
			t.Fatalf("%q still waits", c)
		}
	}
	if _, ok := LookRoundDir(s.w, dir, false, time.Time{}); !ok {
		t.Error("the directory was not answered")
	}
	if _, err := lookAt(s.w, s.w.Root).FS.ReadTail(record.LeasePath(s.w), 9); err != errLookNoFile {
		t.Errorf("the end of a pipe: %v", err)
	}
	s.link("nowhere", "dead")
	for _, d := range []string{"dead", s.abs("dead"), "dead/x", s.abs("dead/x")} {
		out, _ := s.run(0, LookRoundVerb, "--dir", d)
		s.has(out, "UNRESOLVED shard directory "+d+" (…")
	}
}

// Must-not 1, 17: the installed skill is the one that binds, and one that cannot be read is no reason to answer from
// the other copy.
func TestLookRuleSkill(t *testing.T) {
	s := sceneNew(t)
	const installed, core = ".claude/skills/ai-dlc", "core/skills/ai-dlc"
	s.put(installed+"/steps/plan.md", "# Installed\n")
	s.put(core+"/steps/plan.md", "# Core\n")
	out, _ := s.run(0, LookRuleVerb, "plan")
	s.has(out, installed+"/steps/plan.md:1 offset=1 limit=1 # Installed")
	s.hasNot(out, core)
	for _, c := range []string{installed, installed + "/steps"} {
		s.closed(c, func() {
			out, _ := s.run(0, LookRuleVerb, "plan")
			s.has(out, "UNRESOLVED "+installed+"/steps…")
			s.hasNot(out, core, "ABSENT")
		})
	}
	s.put(installed+"/steps/gate-validation.md", "x\n")
	s.put(core+"/steps/gate-validation.md", "# Gate\n\n<!-- GATE_MANIFEST"+" v1 -->\n| planning | 7 |\n<!-- GATE_MANIFEST"+"_END -->\n\n### 7. Seven\n<!-- CHECK_LOADED: 7 -->\n")
	s.closed(installed+"/steps/gate-validation.md", func() {
		out, _ := s.run(0, LookRuleVerb, "gate", "planning")
		s.has(out, "UNRESOLVED "+installed+"/steps/gate-validation.md …")
		s.hasNot(out, core)
	})
	if err := os.RemoveAll(s.abs(installed)); err != nil {
		t.Fatal(err)
	}
	for _, dead := range []string{installed + "/steps", installed} {
		s.link("nowhere", dead)
		out, _ = s.run(0, LookRuleVerb, "plan")
		s.has(out, "UNRESOLVED "+installed+"/steps…")
		s.hasNot(out, core)
		if err := os.RemoveAll(s.abs(installed)); err != nil {
			t.Fatal(err)
		}
	}
	s.put(core+"/extensions/x.md", "# X\n")
	s.link("nowhere", core+"/extensions/layer")
	out, _ = s.run(0, LookRuleVerb, "check", "9")
	s.has(out, "UNRESOLVED "+core+"/extensions/layer (cannot be read: …", "ABSENT anchor of check 9 …")
	out, _ = s.run(0, LookRuleVerb, "plan")
	s.has(out, core+"/steps/plan.md:1 offset=1 limit=1 # Core")
}

// otherFS refuses what is under a directory, as the system does for another user's.
type otherFS struct {
	base.FS
	dir string
}

func (f otherFS) Lstat(path string) (base.Info, error) {
	if strings.HasPrefix(path, f.dir+"/") {
		return base.Info{}, os.ErrPermission
	}
	return f.FS.Lstat(path)
}

// Must-not 16: a directory of this project's that cannot be read may hold the newest output, and is said; one of
// another user's is not this project's.
func TestLookTaskDirsClosed(t *testing.T) {
	s := sceneNew(t)
	slug := record.TranscriptSlug(s.w.Root)
	own := "r/claude-5/" + slug
	s.put(own+"/one/tasks/a.output", "x")
	s.put(own+"/two/tasks/a.output", "x")
	s.put("r/claude-6/"+slug+"/one/file", "x")
	s.put("r/claude-7/other/one/tasks/a.output", "x")
	s.put("r/cl/"+slug+"/one/tasks/a.output", "x")
	s.put("r/claude-ps.1", "a file")
	for _, user := range []string{"5", "6", "7"} {
		if err := os.Chmod(s.abs("r/claude-"+user), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	ask := func() (dirs []string, rows string) {
		l, _, _ := lookStart(s.w, LookTaskVerb, nil, nil)
		dirs = l.taskDirs([]string{s.abs("r")})
		for _, r := range lookCap(l.rows, 1).Rows {
			rows += r + "\n"
		}
		return dirs, rows
	}
	one, two := s.abs(own+"/one/tasks"), s.abs(own+"/two/tasks")
	if dirs, rows := ask(); !slices.Equal(dirs, []string{one, two}) || rows != "" {
		t.Errorf("open: %q %q", dirs, rows)
	}
	s.closed(own+"/two", func() {
		if dirs, rows := ask(); !slices.Equal(dirs, []string{one}) || !strings.HasPrefix(rows, "UNRESOLVED task output directory "+two) {
			t.Errorf("a session: %q %q", dirs, rows)
		}
	})
	s.closed(own, func() {
		if dirs, rows := ask(); len(dirs) != 0 || !strings.HasPrefix(rows, "UNRESOLVED task directories in "+s.abs(own)+" ") {
			t.Errorf("the project: %q %q", dirs, rows)
		}
	})
	// Another user's, closed to all but that user: the system refuses it and shows its mode.
	open := s.w.FS
	s.w.FS = otherFS{open, s.abs("r/claude-6")}
	if dirs, rows := ask(); !slices.Equal(dirs, []string{one, two}) || rows != "" {
		t.Errorf("another user: %q %q", dirs, rows)
	}
	s.w.FS = open
	s.closed("r/claude-5", func() {
		if dirs, rows := ask(); len(dirs) != 0 || !strings.HasPrefix(rows, "UNRESOLVED task directories in "+s.abs("r/claude-5")+" (cannot be read: ") {
			t.Errorf("the user: %q %q", dirs, rows)
		}
	})
	// One that others can enter may be another user's, whether this user's own is there or not.
	if err := os.Chmod(s.abs("r/claude-6"), 0o755); err != nil {
		t.Fatal(err)
	}
	if dirs, rows := ask(); !slices.Equal(dirs, []string{one, two}) || !strings.HasPrefix(rows, "UNRESOLVED task directories in "+s.abs("r/claude-6/"+slug)+" (open to other users") {
		t.Errorf("one open to all: %q %q", dirs, rows)
	}
	if err := os.Chmod(s.abs("r/claude-6"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.closed("r", func() {
		if dirs, rows := ask(); len(dirs) != 0 || !strings.HasPrefix(rows, "UNRESOLVED "+s.abs("r")+" ") {
			t.Errorf("the root: %q %q", dirs, rows)
		}
	})
}

// Must-not 1, 15, 16: what cannot be listed or read is an open row of the gate, never an absent one.
func TestLookGateClosed(t *testing.T) {
	s := sceneNew(t)
	dir := record.CheckpointDir(s.w)
	s.put(dir+"/planning-20300101T000000Z.tsv", "1\tPASS\tT\t\n")
	s.at(s.put("tasks/a.output", record.LookGateRun+"old\n"), 1)
	s.at(s.put("tasks/b.output", record.LookGateRun+"new\n"), 2)
	ask := func() string {
		out, _ := s.run(0, LookGateVerb, "planning", "--tasks-dir", s.abs("tasks"))
		return out
	}
	s.closed(dir, func() {
		out := ask()
		s.has(out, "UNRESOLVED "+lookRel(s.w.Root, dir)+" (cannot be listed: …")
		s.hasNot(out, "ABSENT checkpoint")
	})
	s.closed("tasks/b.output", func() {
		s.has(ask(), "UNRESOLVED tasks/b.output (cannot be read: …", "task tasks/a.output")
	})
	s.has(ask(), "task tasks/b.output")
}

// goneFS loses a file after the first look at it.
type goneFS struct {
	base.FS
	path string
	seen *int
}

func (f goneFS) Stat(path string) (base.Info, error) {
	if path == f.path {
		if *f.seen++; *f.seen > 1 {
			return base.Info{}, os.ErrPermission
		}
	}
	return f.FS.Stat(path)
}

// Must-not 1, 15: a newer plan that was listed and can then not be looked at is an open row beside the older one.
func TestLookGatePlanGone(t *testing.T) {
	s := sceneNew(t)
	dir := record.MergePlanDir(s.w, "3")
	s.put(dir+"/3-1-g1-p1.plan", "sha: a\n")
	last := s.put(dir+"/3-1-g1-p2.plan", "sha: b\n")
	seen := 0
	s.w.FS = goneFS{s.w.FS, last, &seen}
	s.put("tasks/README", "x")
	out, _ := s.run(0, LookGateVerb, "3-1", "--sprint", "3", "--tasks-dir", s.abs("tasks"))
	s.has(out, "UNRESOLVED "+lookRel(s.w.Root, last)+" (cannot be read: …", lookRel(s.w.Root, dir)+"/3-1-g1-p1.plan:1:sha: a")
}

// Must-not 8: a view that is damaged is no absent one, and a file whose mode alone moved is not HEAD's.
func TestLookStoryAtHead(t *testing.T) {
	s, story := lookSprint(t)
	if err := os.Chmod(s.abs(story), 0o755); err != nil {
		t.Fatal(err)
	}
	out, _ := s.run(0, LookStoryVerb, "3-1")
	s.has(out, "DIRTY "+story+" …")
	run := s.w.Run
	for _, verb := range []string{"ls-tree", "config"} {
		s.w.Run = func(c base.Cmd) base.Out {
			if slices.Contains(c.Argv, verb) {
				return base.Out{Exit: 128}
			}
			return run(c)
		}
		out, _ = s.run(0, LookStoryVerb, "3-1")
		s.has(out, "UNRESOLVED "+story+" against HEAD's (git could not say whether it differs)")
		s.hasNot(out, "DIRTY")
	}
	s.w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "config") {
			return base.Out{Stdout: []byte("false\n")}
		}
		return run(c)
	}
	out, _ = s.run(0, LookStoryVerb, "3-1")
	s.has(out, "row story-3-1 …")
	s.hasNot(out, "DIRTY", "git could not say")
	for want, part := range map[string]string{"UNRESOLVED implementation view at HEAD (…": "sprint-status.yaml", "UNRESOLVED story status at HEAD for …": filepath.Base(story)} {
		s.w.Run = func(c base.Cmd) base.Out {
			if slices.Contains(c.Argv, "cat-file") && strings.Contains(string(c.Stdin), part) && (part == "sprint-status.yaml" || slices.Contains(c.Argv, "--batch")) {
				return base.Out{Exit: 128}
			}
			return run(c)
		}
		out, _ = s.run(0, LookStoryVerb, "3-1", "--sprint", "3")
		s.has(out, want)
		s.hasNot(out, "ABSENT implementation view", "ABSENT story status")
	}
	s.w.Run = run
	s.put(sceneImpl+"/sprint-status.yaml", "stories: is no block\n")
	s.commit()
	out, _ = s.run(0, LookStoryVerb, "3-1", "--sprint", "3")
	s.has(out, "UNRESOLVED implementation view at HEAD (…")
	if err := os.Remove(s.abs(sceneImpl + "/sprint-status.yaml")); err != nil {
		t.Fatal(err)
	}
	s.commit()
	out, _ = s.run(0, LookStoryVerb, "3-1", "--sprint", "3")
	s.has(out, "ABSENT implementation view at HEAD (…")
}

// Must-not 12: a file is judged by the name it was asked for, whole, from wherever the caller stands.
func TestLookCitesFrom(t *testing.T) {
	s := sceneNew(t)
	s.put("docs/real/1.md", "SECRET words\n")
	s.put("docs/plain/2.md", "OPEN words\n")
	s.link("real", "docs/stories")
	s.link("docs/stories", "way")
	s.put("src/f.md", "### F-1 MAJOR a\nquote: 1: SECRET words\n")
	s.put("src/g.md", "### F-1 MAJOR a\nquote: 2: OPEN words\n")
	for from, dirs := range map[string][]string{"": {"docs/stories", "./docs/stories", "docs/plain/../stories", "way/../stories", s.w.Root + "/docs/stories"}, "docs": {"stories", "./stories", "plain/../stories"}, "docs/plain": {"../stories"}, "docs/stories": {"../stories"}} {
		w := s.w
		if from != "" {
			w.Cwd += "/" + from
			w.FS = base.OSFS(w.Cwd)
		}
		for _, dir := range dirs {
			res := base.Call(w, LookCitesVerb, s.abs("src/f.md"), "--subject-dir", dir)
			s.has(string(res.Printed), "UNRESOLVED quote:1 protected", "PLAN docs/stories/1.md offset=1 limit=1")
			s.hasNot(string(res.Printed), "SECRET")
		}
	}
	// A protected name between the name asked for and the file.
	s.link("docs/stories/1.md", "leaf.md")
	for _, cite := range []string{"way/1.md", "leaf.md", "docs/stories/1.md"} {
		out, _ := s.run(0, LookCitesVerb, "--cite", cite+":1")
		s.has(out, "UNRESOLVED "+cite+":1 protected", "PLAN "+cite+" offset=1 limit=1")
		s.hasNot(out, "SECRET")
	}
	// A protected link asked for by another form of its accented letter: the text differs in every letter case, and only
	// the directory says that it is the same name.
	for _, at := range []string{"core", ".claude"} {
		s.put(at+"/skills/ai-dlc/extensions/protected-paths.json", "{\"protected_paths\":[\"docs/menu/caf\u00e9/*\"]}")
	}
	s.put("docs/menu/x.md", "x\n")
	s.link("../real", "docs/menu/caf\u00e9") // alone in its directory: two links to one place are withheld as unclear
	if _, err := os.Stat(s.abs("docs/menu/cafe\u0301/1.md")); err == nil {
		s.link("docs/menu/cafe\u0301", "accent") // the link's own text has the other form
		out, _ := s.run(0, LookCitesVerb, "--cite", "accent/1.md:1")
		s.has(out, "UNRESOLVED accent/1.md:1 protected")
		s.hasNot(out, "SECRET")
		for _, dir := range []string{"docs/menu/caf\u00e9", "docs/menu/cafe\u0301"} {
			out, _ := s.run(0, LookCitesVerb, s.abs("src/f.md"), "--subject-dir", dir)
			s.has(out, "UNRESOLVED quote:1 protected")
			s.hasNot(out, "SECRET")
		}
	} else {
		t.Log("not asked: on this disk a name opens by its stored form alone")
	}
	for _, at := range []string{"core/skills", ".claude"} {
		if err := os.RemoveAll(s.abs(at)); err != nil {
			t.Fatal(err)
		}
	}
	s.link("docs/plain", "path")
	if out, _ := s.run(0, LookCitesVerb, "--cite", "path/2.md:1"); !strings.Contains(out, "1: OPEN words") {
		t.Errorf("a link to an open file: %s", out)
	}
	// The same name in another tree, and a name of this tree's own that is reached through a link to the tree.
	other := t.TempDir()
	if err := os.MkdirAll(other+"/docs/real", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other+"/docs/real/1.md", []byte("SECRET words\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.link("real", other+"/docs/stories")
	out, _ := s.run(0, LookCitesVerb, "src/f.md", "--subject-dir", other+"/docs/stories")
	s.has(out, "UNRESOLVED quote:1 protected")
	s.hasNot(out, "SECRET")
	s.put("core/skills/ai-dlc/extensions/protected-paths.json", `{"protected_paths":["1.md"]}`)
	s.put(".claude/skills/ai-dlc/extensions/protected-paths.json", `{"protected_paths":["1.md"]}`)
	s.link("docs/real/1.md", "1.md")
	s.link(s.w.Root, "again")
	out, _ = s.run(0, LookCitesVerb, "--cite", "again/1.md:1")
	s.has(out, "UNRESOLVED again/1.md:1 protected")
	s.hasNot(out, "SECRET")
	w := s.w
	w.Cwd += "/docs"
	w.FS = base.OSFS(w.Cwd)
	res := base.Call(w, LookCitesVerb, s.abs("src/g.md"), "--subject-dir", "plain")
	s.has(string(res.Printed), "1: OPEN words")
	s.hasNot(string(res.Printed), "protected")
}

// Must-not 2, 8: a story whose file's name goes on with a digit is asked for by its index, its key or its name, and its
// records are those of its index.
func TestLookStoryDigitName(t *testing.T) {
	s, _ := lookSprint(t)
	s.put(sceneImpl+"/sprint-status.yaml", "sprint: 3\nstatus: in_progress\nstories:\n  story-4-1-903b-window:\n    status: review\n    file: story-4-1-903b-window.md\n")
	s.put(scenePlanning+"/s3/stories/story-4-1-903b-window.md", "---\n"+"status"+": review\n---\n")
	s.commit()
	s.put("docs/reviews/s3/4-1-code-review.md", "verdict: BLOCKED\n")
	s.put(record.SpawnLedgerPath(s.w), `{"ts":"T1","sprint":3,"name":"dev-4-1","role":"dev"}`+"\n")
	s.put(record.DecPendingPaths(s.w)[0], "## Story 4-1 stuck\n")
	s.put(sceneImpl+"/gate-log.md", "## Gate 1 story-4-1 FAIL\n")
	for _, word := range []string{"4-1", "story-4-1-903b-window", "4-1-903b-window", "4-1-903b"} {
		out, _ := s.run(0, LookStoryVerb, word)
		s.has(out, "row story-4-1-903b-window …", "docs/reviews/s3/4-1-code-review.md:1:verdict: BLOCKED", lookRel(s.w.Root, record.SpawnLedgerPath(s.w))+":1 …",
			lookRel(s.w.Root, record.DecPendingPaths(s.w)[0])+":1:## Story 4-1 stuck", sceneImpl+"/gate-log.md:1:## Gate 1 story-4-1 FAIL")
	}
	// With no entry the id stays as it was asked for.
	out, _ := s.run(0, LookStoryVerb, "4-1-2")
	s.has(out, "ABSENT implementation-view entry for story 4-1-2 at HEAD", "ABSENT review file docs/reviews/s3/4-1-2-*.md", "ABSENT spawn-ledger row naming story 4-1-2")
	s.hasNot(out, "BLOCKED", "stuck", "FAIL")
}

// Must-not 26: the command names the tree when the runner would take another one.
func TestLookCommandRoot(t *testing.T) {
	s := sceneNew(t)
	l, _, _ := lookStart(s.w, LookRoundVerb, nil, nil)
	if got := l.command(LookRoundVerb, "x"); got != sceneProgram+" "+LookRoundVerb+" x" {
		t.Errorf("in the tree: %q", got)
	}
	w, other := s.w, sceneNew(t)
	w.Root = other.w.Root // what AI_DLC_PROJECT_ROOT names, while the caller stands in the first
	l, _, _ = lookStart(w, LookRoundVerb, []string{"--root", s.w.Root}, nil)
	if got := l.command(LookRoundVerb, "x"); got != sceneProgram+" "+LookRoundVerb+" --root "+l.w.Root+" x" {
		t.Errorf("another tree: %q", got)
	}
}

// lateFS makes the clock pass the deadline when a path is looked at.
type lateFS struct {
	base.FS
	path string
	hit  *bool
}

func (f lateFS) Stat(path string) (base.Info, error) {
	*f.hit = *f.hit || path == f.path
	return f.FS.Stat(path)
}

// Must-not 7, 11: a deadline that passes at the last read is seen before the detail is made, and a directory that
// cannot be reached is no absent one.
func TestLookRoundLate(t *testing.T) {
	s, dir, _ := joinReady(t, scenePart, basetest.Installed())
	hit, start := false, s.w.Now()
	w := s.w
	w.FS = lateFS{s.w.FS, record.JoinPartitionPath(s.abs(dir)), &hit}
	s.put(record.JoinPartitionPath(s.abs(dir)), "")
	w.Now = func() time.Time {
		if hit {
			return start.Add(time.Hour)
		}
		return start
	}
	if rows, ok := LookRoundDir(w, dir, false, start.Add(time.Minute)); ok || !hit {
		t.Errorf("answered %v %q, the last file looked at: %v", ok, rows, hit)
	}
	s.closed(scenePlanning+"/s7/shards", func() {
		out, _ := s.run(0, LookRoundVerb, "--dir", dir)
		s.has(out, "UNRESOLVED shard directory "+dir+" (…")
		s.hasNot(out, "ABSENT")
		if _, ok := LookRoundDir(s.w, dir, false, time.Time{}); ok {
			t.Error("a directory behind a closed one was answered")
		}
	})
}
