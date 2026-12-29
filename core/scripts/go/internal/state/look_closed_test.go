package state

import (
	"os"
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
	dir := scenePlanning + "/s3/shards/stories-repair-p1"
	s.put(dir+"/1.md", scenePart)
	basetest.NoPipe(t, &s.w)
	for _, p := range []string{record.JoinPartitionPath(s.abs(dir)), record.LeasePath(s.w)} {
		s.pipe(p)
	}
	for want, c := range map[string][]string{
		"UNRESOLVED " + lookRel(s.w.Root, record.JoinPartitionPath(s.abs(dir))) + " …": {LookRoundVerb, "--dir", dir},
	} {
		s.has(string(base.Call(s.w, c[0], c[1:]...).Printed), want)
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
