package record

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// askedWorld is a World whose questions to the file system and to git are listed, and which fails one of them,
// from a given asking on.
type askedWorld struct {
	base.FS
	run   func(base.Cmd) base.Out
	asked []string
	fail  string // the question that fails; "": none
	from  int    // from this asking of it on, 1 the first
	count map[string]int
}

func (a *askedWorld) ask(kind, what string) error {
	q := kind + " " + what
	a.asked = append(a.asked, q)
	a.count[q]++
	if q == a.fail && a.count[q] >= a.from {
		return &os.PathError{Op: kind, Path: what, Err: syscall.EIO}
	}
	return nil
}

func (a *askedWorld) Stat(p string) (base.Info, error) {
	if err := a.ask("stat", p); err != nil {
		return base.Info{}, err
	}
	return a.FS.Stat(p)
}

func (a *askedWorld) Lstat(p string) (base.Info, error) {
	if err := a.ask("lstat", p); err != nil {
		return base.Info{}, err
	}
	return a.FS.Lstat(p)
}

func (a *askedWorld) ReadFile(p string) ([]byte, error) {
	if err := a.ask("read", p); err != nil {
		return nil, err
	}
	return a.FS.ReadFile(p)
}

func (a *askedWorld) ReadDir(p string) ([]string, error) {
	if err := a.ask("list", p); err != nil {
		return nil, err
	}
	return a.FS.ReadDir(p)
}

func (a *askedWorld) Run(c base.Cmd) base.Out {
	if a.ask("run", strings.Join(c.Argv, " ")) != nil {
		return base.Out{Exit: 128}
	}
	return a.run(c)
}

func askedOf(w base.World, fail string, from int) (base.World, *askedWorld) {
	a := &askedWorld{FS: w.FS, run: w.Run, fail: fail, from: from, count: map[string]int{}}
	w.FS, w.Run = a, a.Run
	return w, a
}

// Every question the story readers ask is made to fail in turn, from each of its askings on. The answer is then
// the error, or the very answer given with nothing failed (the question did not bear on it): never another one.
func TestSprintNoFailedReadIsAnAnswer(t *testing.T) {
	x := newWorldToChange(t, basetest.OnlyThisTest, basetest.In("a/b"))
	// The second story names no file and is found by the listing; the third is found by its declared path.
	x.put(implView, viewText(3, "in_progress",
		entry("story-3-1", "review", "story-3-1-alpha.md"),
		entry("story-3-2", "review", ""),
		entry("story-3-3", "review", "story-3-3-gamma.md")))
	// The declared fields decide what derive prints, so a contract or a list passed over shows in its answer.
	x.put(".claude/skills/ai-dlc/"+sprintContractName, "consumer_story_fields_file: docs/fields.md\n")
	x.put("docs/fields.md", fieldsDecl)
	x.put(x.storyRel(3, "story-3-1-alpha.md"), storyText("review"))
	x.put(x.storyRel(3, "story-2-beta.md"), storyText("review", "needs_tip: [story-3-1]"))
	x.put(x.storyRel(3, "story-3-3-gamma.md"), storyText("review", "needs_tip: [story-3-1]"))
	head := x.commit("the views and the stories")

	verb := func(name string, args ...string) func(w base.World) (string, error) {
		return func(w base.World) (string, error) {
			r := base.Call(w, name, args...)
			if r.Exit == 2 {
				return "", fmt.Errorf("exit 2: %s", r.PrintedErr)
			}
			return fmt.Sprintf("exit %d %s %s\n%s%s%v", r.Exit, r.Status, r.Reason, r.Printed, r.PrintedErr, r.Findings), nil
		}
	}
	for _, c := range []struct {
		name string
		has  string // in the answer with nothing failed
		ask  func(w base.World) (string, error)
	}{
		{"sprint edges", "story-3-2\tstory-3-1\t", verb(SprintEdgesVerb)},
		{"sprint check", "exit 0", verb(SprintCheckVerb)},
		{"sprint check of one story", "exit 0", verb(SprintCheckVerb, "--story", "story-3-2")},
		{"sprint derive --check", "exit 0", verb(SprintDeriveVerb, "--check")},
		{"the stories", "story-2-beta.md", func(w base.World) (string, error) {
			got, err := SprintStories(w, w.Root, true)
			return fmt.Sprint(got), err
		}},
		{"the stories at a commit", "story-2-beta.md", func(w base.World) (string, error) {
			got, err := SprintStoriesAt(w, w.Root, head)
			return fmt.Sprint(got), err
		}},
		{"one story at a commit", "review", func(w base.World) (string, error) {
			got, err := SprintStoryStatusAt(w, w.Root, head, x.storyRel(3, "story-2-beta.md"))
			return fmt.Sprint(got), err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, plain := askedOf(x.w, "", 0)
			want, err := c.ask(w)
			if err != nil || !strings.Contains(want, c.has) {
				t.Fatalf("with nothing failed: %q %v", want, err)
			}
			if len(plain.asked) < 5 {
				t.Fatalf("only %d questions were seen", len(plain.asked))
			}
			nth, refused := map[string]int{}, 0
			for _, q := range plain.asked {
				nth[q]++
				w, _ := askedOf(x.w, q, nth[q])
				got, err := c.ask(w)
				switch {
				case err != nil:
					refused++
				case got != want:
					t.Errorf("%s failing from asking %d on gives another answer:\n%s\nwant an error, or\n%s", q, nth[q], got, want)
				}
			}
			if refused == 0 {
				t.Errorf("not one of %d failures was an error", len(plain.asked))
			}
		})
	}
}

// The nearest passing neighbours of a failed look: nothing there, and a file where a directory was expected,
// are "no such story file"; on the way up to the tree they are "go on".
func TestSprintNothingThereIsNoError(t *testing.T) {
	x := newWorld(t, basetest.In("a/b"))
	x.put(implView, viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-alpha.md")))
	if got, err := SprintStories(x.w, x.w.Root, true); err != nil || len(got) != 1 || got[0].Resolved != "" {
		t.Errorf("no stories directory: %v %v", got, err)
	}
	dir := filepath.Dir(x.storyRel(3, "x.md"))
	x.put(dir, "a file")
	if got, err := SprintStories(x.w, x.w.Root, true); err != nil || len(got) != 1 || got[0].Resolved != "" {
		t.Errorf("a file in the stories directory's place: %v %v", got, err)
	}
	if got, err := SprintTree(x.w, ""); err != nil || got != x.w.Root {
		t.Errorf("the tree from a directory below: %s %v", got, err)
	}
	w, _ := askedOf(x.w, "lstat "+x.abs("a/b/.git"), 1)
	if got, err := SprintTree(w, ""); err == nil {
		t.Errorf("a directory whose marker could not be looked for was passed: %s", got)
	}
	w, _ = askedOf(x.w, "stat "+SprintViewPath(x.abs("a/b"), SprintImplementation), 1)
	if got, err := SprintTree(w, ""); err == nil {
		t.Errorf("a directory whose view could not be looked at was passed: %s", got)
	}
}

// oneAppend counts the writes made on a ledger.
type oneAppend struct {
	base.FS
	writes int
}

func (o *oneAppend) Append(p string, data []byte, mode uint32) error {
	o.writes++
	return o.FS.Append(p, data, mode)
}

func TestLedgerRowsStandOnLinesOfTheirOwn(t *testing.T) {
	for _, l := range []struct {
		name string
		path func(w base.World) string
		add  func(w base.World) error
	}{
		{"the spawn ledger", SpawnLedgerPath, func(w base.World) error { return SpawnAppend(w, SpawnRow{ToolUseID: "toolu_new"}) }},
		{"the stopped ledger", SpawnStoppedPath, func(w base.World) error { return SpawnStoppedAppend(w, SpawnStoppedRow{ToolUseID: "toolu_new"}) }},
		{"a seal row", ArtifactLedgerPath, func(w base.World) error { return ArtifactSealAppend(w, ArtifactSeal{ToolUseID: "toolu_new"}) }},
		{"a write row", ArtifactLedgerPath, func(w base.World) error { return ArtifactWriteAppend(w, ArtifactWrite{ToolUseID: "toolu_new"}) }},
		{"the verdict ledger", StatefileVerdictPath, func(w base.World) error {
			return StatefileVerdictAppend(w, StatefileVerdictWrite{ToolUseID: "toolu_new"})
		}},
		{"the metrics ledger", GatelogMetricsPath, func(w base.World) error {
			m := GatelogMetric{V: 1, Gate: "story", TS: "T1", Check: "5", Evidence: GatelogEvidence("a")}
			return GatelogMetricsAppend(w, []GatelogMetric{m, m})
		}},
	} {
		fresh := ""
		for _, c := range []struct{ name, had, between string }{
			{"no ledger", "", ""},
			{"a whole last line", `{"a":1}` + "\n", ""},
			{"a last line with no line end", `{"a":1}` + "\n" + `{"torn`, "\n"},
			{"a last line ended by a carriage return", `{"a":1}` + "\r", "\n"},
			{"a last line of one byte", "x", "\n"},
		} {
			w, _ := basetest.World(t)
			o := &oneAppend{FS: w.FS}
			w.FS = o
			p := l.path(w)
			if c.had != "" {
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(c.had), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := l.add(w); err != nil {
				t.Fatalf("%s, %s: %v", l.name, c.name, err)
			}
			got, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if fresh == "" {
				fresh = string(got)
				if !strings.HasSuffix(fresh, "\n") || fresh[0] != '{' {
					t.Fatalf("%s: the row alone: %q", l.name, fresh)
				}
			}
			if want := c.had + c.between + fresh; string(got) != want {
				t.Errorf("%s, %s: %q, want %q", l.name, c.name, got, want)
			}
			if o.writes != 1 {
				t.Errorf("%s, %s: %d writes, want one", l.name, c.name, o.writes)
			}
			// A ledger that cannot be read gets no row.
			bad, _ := askedOf(w, "read "+p, 1)
			if err := l.add(bad); err == nil {
				t.Errorf("%s, %s: a row was added to a ledger that cannot be read", l.name, c.name)
			}
			if now, _ := os.ReadFile(p); !bytes.Equal(now, got) {
				t.Errorf("%s, %s: the unreadable ledger changed", l.name, c.name)
			}
		}
	}
	// The write row after a torn line is read, and the ledger still says that a line of it is damaged.
	w, _ := basetest.World(t)
	p := ArtifactLedgerPath(w)
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte(`{"kind":"wri`), 0o644)
	if err := ArtifactWriteAppend(w, ArtifactWrite{Path: "a.md", ToolUseID: "toolu_new"}); err != nil {
		t.Fatal(err)
	}
	if got := ArtifactWrites(w); got.Answer != ArtifactUnparseable || got.Skipped != 1 || len(got.Rows) != 1 || got.Rows[0].Path() != "a.md" {
		t.Errorf("the row after a torn line: %+v", got)
	}
}
