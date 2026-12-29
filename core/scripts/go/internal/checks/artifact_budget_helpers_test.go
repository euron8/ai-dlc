package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// artifactBudgetDocs is the second of the two trees the sweep looks in.
const artifactBudgetDocs = "docs/"

// artifactBudgetFx is one project. Its clock stands at 2030-01-02T03:04:05Z.
type artifactBudgetFx struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

func artifactBudgetWorld(t *testing.T, opts ...basetest.Option) *artifactBudgetFx {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return &artifactBudgetFx{t: t, w: w, c: c}
}

// put writes a file of the project, its path from the root.
func (f *artifactBudgetFx) put(rel, text string) string {
	f.t.Helper()
	p := filepath.Join(f.w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return p
}

// out is a path under the state directory, from the root.
func (f *artifactBudgetFx) out(rel string) string { return record.OutputName + "/" + rel }

func (f *artifactBudgetFx) snap(text string) string { return f.put(f.out(record.SnapshotName), text) }

func (f *artifactBudgetFx) ledger(text string) string {
	return f.put(f.out(filepath.Base(record.SpawnLedgerPath(f.w))), text)
}

// schema puts the real schema of the sprint status file in the project, and one view that names sprint 7.
func (f *artifactBudgetFx) sprint(text string) {
	f.t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		f.t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	const dist = "core/schemas/sprint-status.json"
	from, _ := base.InLayout(base.LayoutOf(root, has), dist)
	data, err := os.ReadFile(filepath.Join(root, from))
	if err != nil {
		f.t.Fatal(err)
	}
	to, _ := base.InLayout(f.w.Layout, dist)
	f.put(to, string(data))
	f.put(f.out("implementation-artifacts/sprint-status.yaml"), text)
}

// run is one call and what it wrote.
func (f *artifactBudgetFx) run(args ...string) (res base.Result, stdout, stderr string) {
	f.t.Helper()
	o, e := len(f.c.Stdout()), len(f.c.Stderr())
	res = ArtifactBudget(f.w, args)
	return res, f.c.Stdout()[o:], f.c.Stderr()[e:]
}

// want runs a call and holds it to an exit and to texts its two streams together hold ("!x": do not hold).
func (f *artifactBudgetFx) want(exit int, args []string, texts ...string) base.Result {
	f.t.Helper()
	res, o, e := f.run(args...)
	artifactBudgetHold(f.t, strings.Join(args, " "), res, exit, o+e, texts)
	return res
}

func artifactBudgetHold(t *testing.T, what string, res base.Result, exit int, all string, texts []string) {
	t.Helper()
	if res.Exit != exit {
		t.Errorf("%s: exit %d, want %d\n%s", what, res.Exit, exit, all)
	}
	for _, x := range texts {
		if no, ok := strings.CutPrefix(x, "!"); ok {
			if strings.Contains(all, no) {
				t.Errorf("%s: says %q\n%s", what, no, all)
			}
		} else if !strings.Contains(all, x) {
			t.Errorf("%s: does not say %q\n%s", what, x, all)
		}
	}
}

// session gives the World a session that started the teammates named: each has a file naming its dispatch, `toolu_` and
// its name. One written with a leading ! has a file that cannot be read as text.
func (f *artifactBudgetFx) session(agents ...string) {
	f.t.Helper()
	const id = "5e55-10"
	f.c.SetEnv("HOME", f.t.TempDir())
	f.c.SetEnv("CLAUDE_CODE_SESSION_ID", id)
	lead := filepath.Join(record.TranscriptProjectsDir(f.w), record.TranscriptSlug(f.w.Root), id+".jsonl")
	if err := os.MkdirAll(record.TranscriptSubagentDir(lead), 0o755); err != nil {
		f.t.Fatal(err)
	}
	files := map[string]string{lead: ""}
	for _, a := range agents {
		name, bad := strings.CutPrefix(a, "!")
		text := `{"toolUseId":"toolu_` + name + `"}`
		if bad {
			text += "\x00"
		}
		files[record.TranscriptSubagentMetaPath(lead, name)] = text
	}
	for p, text := range files {
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			f.t.Fatal(err)
		}
	}
}

// lead writes the transcript of the session.
func (f *artifactBudgetFx) lead(text string) {
	f.t.Helper()
	conservePut(f.t, filepath.Join(record.TranscriptProjectsDir(f.w), record.TranscriptSlug(f.w.Root), f.w.Env("CLAUDE_CODE_SESSION_ID")+".jsonl"), text)
}

func artifactBudgetAgo(minutes int) string {
	return basetest.Start.Add(-time.Duration(minutes) * time.Minute).UTC().Format("2006-01-02T15:04:05Z")
}

func artifactBudgetSpawn(ts, role, name string) string {
	return string(record.SpawnEncode(record.SpawnRow{TS: ts, Role: role, Name: name, ToolUseID: "toolu_" + name}))
}

const artifactBudgetHead = "## In-Flight Teammates\n\n| agent | role | deliverable | dispatched-at | status |\n|---|---|---|---|---|\n"

func artifactBudgetFlight(agent, role, at, status string) string {
	return fmt.Sprintf("| %s | %s | a file | %s | %s |\n", agent, role, at, status)
}

func artifactBudgetDoc(text string) record.SnapshotDoc { return record.SnapshotParse([]byte(text)) }
