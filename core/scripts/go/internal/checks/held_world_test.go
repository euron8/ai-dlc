package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// heldWorld is a test World with the sprint schema in place.
type heldWorld struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

const (
	heldNow      = int64(1900000000)
	heldKeyLine  = "current_step" + "_file"
	heldOutDir   = "_bmad" + "-output"
	heldViewPath = heldOutDir + "/implementation-artifacts/sprint-status" + ".yaml"
)

func newHeld(t *testing.T, opts ...basetest.Option) *heldWorld {
	t.Helper()
	w, c := basetest.World(t, opts...)
	x := &heldWorld{t: t, w: w, c: c}
	data, err := heldSchema()
	if err != nil {
		t.Fatal(err)
	}
	to, _ := base.InLayout(w.Layout, heldSchemaPath)
	x.put(to, string(data))
	c.SetNow(heldTime())
	return x
}

const heldSchemaPath = "core/schemas/sprint-status.json"

// heldSchema is this tree's own sprint schema.
func heldSchema() ([]byte, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	from, _ := base.InLayout(base.LayoutOf(root, has), heldSchemaPath)
	return os.ReadFile(filepath.Join(root, from))
}

func (x *heldWorld) abs(p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(x.w.Root, p)
}

func (x *heldWorld) put(p, text string) {
	x.t.Helper()
	p = x.abs(p)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func (x *heldWorld) git(dir string, args ...string) string {
	x.t.Helper()
	argv := append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false", "-c", "maintenance.auto=false"}, args...)
	out := x.w.Run(base.Cmd{Dir: x.abs(dir), Argv: argv})
	if out.Err != nil || out.Exit != 0 {
		x.t.Fatalf("git %v: exit %d %v\n%s%s", args, out.Exit, out.Err, out.Stdout, out.Stderr)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

// testTip is the commit a branch of a test's project stands at, read from the file git keeps it in rather than asked
// of git, which would be one more start of git for every commit a test makes. No branch named means the one checked
// out.
func testTip(t *testing.T, root, branch string) string {
	t.Helper()
	ref := "refs/heads/" + branch
	if branch == "" {
		head, err := os.ReadFile(filepath.Join(root, ".git", "HEAD"))
		if err != nil {
			t.Fatal(err)
		}
		ref = strings.TrimSpace(strings.TrimPrefix(string(head), "ref: "))
	}
	id, err := os.ReadFile(filepath.Join(root, ".git", ref))
	if err != nil {
		t.Fatal(err)
	}
	tip := strings.TrimSpace(string(id))
	if len(tip) != 40 || strings.Trim(tip, "0123456789abcdef") != "" {
		t.Fatalf("%s holds no commit id: %q", ref, tip)
	}
	return tip
}

// heldTestStory is one entry of a test sprint: its file is s<sprint>/stories/story-<index>-x.md unless file is set.
type heldTestStory struct {
	key, status, index, file, tip string
	sprint                        int
}

func (x *heldWorld) sprint(stories ...heldTestStory) {
	x.t.Helper()
	for files := heldSprint(stories...); len(files) > 0; files = files[2:] {
		x.put(files[0], files[1])
	}
}

// heldSprint is the files of a sprint, a path and a text by turns.
func heldSprint(stories ...heldTestStory) (files []string) {
	view := "sprint: 7\nstatus: in_progress\n"
	if len(stories) > 0 {
		view += "stories:\n"
	}
	for _, s := range stories {
		if s.sprint == 0 {
			s.sprint = 7
		}
		if s.file == "" {
			s.file = fmt.Sprintf("%s/planning-artifacts/s%d/stories/story-%s-x.md", heldOutDir, s.sprint, s.index)
		}
		view += "  " + s.key + ":\n    status: " + s.status + "\n    file: " + s.file + "\n"
		text := "---\nstatus: " + s.status + "\n"
		if s.tip != "" {
			text += "needs_tip: [" + s.tip + "]\n"
		}
		files = append(files, s.file, text+"---\n\n# Story\n")
	}
	return append(files, heldViewPath, view)
}

// heldText is a snapshot at a step, with Open Items lines and In-Flight rows (`role | deliverable`).
func heldText(step string, items []string, rows ...string) string {
	s := "# Snapshot\n\n## Pipeline Position\n\n- " + heldKeyLine + ": " + step + "\n\n## In-Flight Teammates\n\n| " + record.InflightHeader + " |\n|---|---|---|---|---|\n"
	for _, r := range rows {
		s += "| a1 | " + r + " | - | delivered |\n"
	}
	return s + "\n## Open Items\n\n" + strings.Join(append(items, ""), "\n")
}

func (x *heldWorld) snapshot(text string) { x.put(record.SnapshotPath(x.w), text) }

func (x *heldWorld) run(verb string, args ...string) (int, string, string) {
	x.t.Helper()
	r := base.Call(x.w, verb, args...)
	return r.Exit, string(r.Printed), string(r.PrintedErr)
}

// want runs held-stories and compares its lines, the closing summary apart, with want.
func (x *heldWorld) want(exit int, want ...string) {
	x.t.Helper()
	got, out, errOut := x.run(HeldStoriesVerb)
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	last := lines[len(lines)-1]
	lines = lines[:len(lines)-1]
	word := map[int]string{0: "held-stories: OK -- ", 1: "held-stories: FAIL -- "}[exit]
	if got != exit || errOut != "" || !strings.HasPrefix(last, word) || strings.Join(lines, "\n") != strings.Join(want, "\n") {
		x.t.Fatalf("exit %d, want %d\nprinted:\n%s\nwant:\n%s\nstderr: %s", got, exit, out, strings.Join(want, "\n"), errOut)
	}
}

// refused runs a verb that has to answer Exit 2 with no line on standard output and part on standard error.
func (x *heldWorld) refused(verb, part string, args ...string) {
	x.t.Helper()
	got, out, errOut := x.run(verb, args...)
	if got != 2 || out != "" || !strings.Contains(errOut, part) {
		x.t.Fatalf("%s %q: exit %d, want 2 naming %q\nstdout: %s\nstderr: %s", verb, args, got, part, out, errOut)
	}
}

const heldPendingEdges = "edges: PENDING -- no story declares needs_tip"
