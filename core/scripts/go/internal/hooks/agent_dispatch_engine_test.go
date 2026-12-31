package hooks

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
)

// agentEngineMade is a lead checkout a story can be dispatched from: one commit and a snapshot.
var agentEngineMade = basetest.Prepare(func(m *basetest.Making) error {
	w := m.World
	err := errors.Join(madeFile(w.Root+"/a", "one\n"), madeGit(w, []string{"add", "-f", "a"}, []string{"commit", "-q", "-m", "one"}),
		madeFile(record.OutputDir(w)+"/.keep", ""))
	if err != nil {
		return err
	}
	if res := record.SnapshotUpdate(w, []string{"--init", "step-01.md", "3"}); res.Exit != 0 {
		return fmt.Errorf("no snapshot: exit %d %v", res.Exit, res.Findings)
	}
	return nil
}, basetest.Installed())

const agentEngineNone = "no `<lead engine>:` line"

// agentEngineTree is the guard's project with the engine's directory in it.
func agentEngineTree(t *testing.T, root string) {
	t.Helper()
	agentTestPlant(t, root, agentTestTree(), map[string]string{"scripts/ai-dlc/go/keep": ""})
}

// agentEngineJudge takes a prompt through both phases and answers the refusal and the ledger's row.
func agentEngineJudge(t *testing.T, w base.World, prompt string) (deny, row string) {
	t.Helper()
	in := map[string]any{"prompt": prompt, "model": "opus", "description": "d"}
	first, _ := agentTestRun(w, agentTestCase{in: in}.payload(t, w.Root))
	return first.Deny, agentTestNewRow(w.Root)
}

// agentEngineAllowed: not refused, and recorded.
func agentEngineAllowed(t *testing.T, name string, w base.World, prompt string) {
	t.Helper()
	if deny, row := agentEngineJudge(t, w, prompt); deny != "" || row == "" {
		t.Errorf("%s: refused %q, row %q", name, deny, row)
	}
}

// agentEngineMended refuses the prompt for want of the line, then adds the line the refusal prints and nothing
// else.
func agentEngineMended(t *testing.T, name string, w base.World, prompt, want string) {
	t.Helper()
	deny, row := agentEngineJudge(t, w, prompt)
	if !strings.Contains(deny, want) || row != "" {
		t.Fatalf("%s: %q, want %q; row %q", name, deny, want, row)
	}
	line := deny[strings.LastIndexByte(deny, '\n')+1:]
	if own := record.BriefEngineKey + " " + w.Root + "/scripts/ai-dlc"; line != own {
		t.Fatalf("%s: the refusal's last line is %q, want %q", name, line, own)
	}
	head, rest, _ := strings.Cut(prompt, "\n")
	agentEngineAllowed(t, name+", mended", w, head+"\n"+line+"\n"+rest)
}

func TestAgentDispatchWorktreeNeedsTheEngine(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	head := "Read ." + agentTestRoles[1:] + "dev.md first."
	for _, row := range []struct {
		name, more, want string // want "": allowed
	}{
		{"no worktree line", "", ""},
		{"a worktree and no engine", "\nWorktree: /w", agentEngineNone},
		{"the engine", "\nWorktree: /w\n<lead engine>: ROOT/scripts/ai-dlc", ""},
		{"the engine by another spelling", "\nWorktree: /w\n<lead engine>: ROOT/scripts/../scripts/ai-dlc", ""},
		{"the worktree's engine", "\nWorktree: ROOT/w\n<lead engine>: ROOT/w/scripts/ai-dlc", "names ROOT/w/scripts/ai-dlc, which is not the engine"},
		{"a relative engine", "\nWorktree: /w\n<lead engine>: scripts/ai-dlc", "names scripts/ai-dlc, which is not the engine"},
		{"an empty engine line", "\nWorktree: /w\n<lead engine>:", "names no path. In a worktree"},
		{"an empty engine line, the remedy's place", "\nWorktree: /w\n<lead engine>:", "above any other `<lead engine>:` line"},
		// A link to the root, and one to the worktree in it: only the file system tells where either leads.
		{"the engine through a link", "\nWorktree: /w\n<lead engine>: ROOT/ln/scripts/ai-dlc", ""},
		{"the worktree's engine through a link", "\nWorktree: ROOT/w\n<lead engine>: ROOT/lnw/scripts/ai-dlc", "names ROOT/lnw/scripts/ai-dlc, which is not the engine"},
	} {
		w := agentTestOwn(t, shared)
		agentEngineTree(t, w.Root)
		agentTestPlant(t, w.Root, map[string]string{"w/scripts/ai-dlc/go/keep": ""})
		if err := errors.Join(os.Symlink(w.Root, w.Root+"/ln"), os.Symlink(w.Root+"/w", w.Root+"/lnw")); err != nil {
			t.Logf("%s: skipped, no link can be made here: %v", row.name, err)
			if strings.Contains(row.name, "link") {
				continue
			}
		}
		prompt := head + strings.ReplaceAll(row.more, "ROOT", w.Root) + agentTestDL
		if row.want == "" {
			agentEngineAllowed(t, row.name, w, prompt)
			continue
		}
		agentEngineMended(t, row.name, w, prompt, strings.ReplaceAll(row.want, "ROOT", w.Root))
	}
}

// Each program that writes a brief writes one the guard takes in a worktree.
func TestAgentDispatchTakesTheEngineOfEachBriefWriter(t *testing.T) {
	t.Run("story dispatch", func(t *testing.T) {
		basetest.Stub(t, "check snapshot-conservation", func(base.World, []string) base.Result { return base.Result{} })
		basetest.Stub(t, "check held-stories", func(base.World, []string) base.Result { return base.Result{} })
		basetest.Stub(t, "check artifact-budget", func(base.World, []string) base.Result {
			return base.Result{Values: map[string]string{"tokens": "1", "budget": "100000", "ceiling": "200000", "bytes_per_token": "4"}}
		})
		w, c, _ := agentEngineMade.Copy(t)
		run := w.Run
		w.Run = func(cmd base.Cmd) base.Out {
			if cmd.Argv[0] == "gh" { // the dispatch asks whether gh is signed in; no test asks the real one
				return base.Out{}
			}
			return run(cmd)
		}
		if res := state.StoryDispatch(w, []string{"s3-1-1", "HEAD"}); res.Exit != 0 {
			t.Fatalf("%+v %s", res, c.Stderr())
		}
		_, brief, found := strings.Cut(c.Stdout(), state.StoryDispatchBrief+"\n")
		if !found || !strings.Contains(brief, "\nWorktree: ") {
			t.Fatalf("no brief: %q", c.Stdout())
		}
		agentEngineTree(t, w.Root)
		prompt := "Read ." + agentTestRoles[1:] + "dev.md first.\n" + brief
		agentEngineAllowed(t, "as printed", w, prompt)
		engine := record.BriefEngineKey + " " + w.Root + "/scripts/ai-dlc\n"
		if !strings.Contains(prompt, engine) {
			t.Fatalf("the brief holds no line %q: %q", engine, brief)
		}
		if err := w.FS.Remove(w.Root + "/" + agentTestState + "spawn-ledger.jsonl"); err != nil {
			t.Fatal(err)
		}
		agentEngineMended(t, "without its line", w, strings.Replace(prompt, engine, "", 1), agentEngineNone)
	})
	t.Run("round brief dispatch", func(t *testing.T) {
		shared, c := basetest.World(t, basetest.Installed())
		w := agentTestOwn(t, shared)
		agentEngineTree(t, w.Root)
		before := len(c.Stdout())
		if res := round.BriefDispatch(w, []string{"--role", "dev", "--step", "build", "--deliverable", "out/r.md", "--mark-step", "build",
			"--field", "Worktree=/w", "--out", agentTestState + "planning-artifacts/s291/rounds/d"}); res.Exit != 0 {
			t.Fatalf("%+v %s", res, c.Stderr())
		}
		path := strings.TrimSuffix(c.Stdout()[before:], "\n")
		agentEngineAllowed(t, "the brief", w, "Read ."+agentTestRoles[1:]+"dev.md first.\nBrief: "+path)
	})
	t.Run("a repair brief", func(t *testing.T) {
		basetest.Stub(t, round.BriefAgentsCheckVerb, func(base.World, []string) base.Result { return base.Result{Exit: 1} })
		shared, c := basetest.World(t, basetest.Installed())
		w := agentTestOwn(t, shared)
		agentEngineTree(t, w.Root)
		shards := agentTestState + "planning-artifacts/s291/shards/"
		agentTestPlant(t, w.Root, map[string]string{"in/map.tsv": "1\ta.md\n2\tb.md\n", "stories/a.md": "# A\n", "stories/b.md": "# B\n",
			"in/find/1.txt": shards + "stories-p1/1.md#F-1 the gap\n", "in/find/cross.txt": ""})
		before := len(c.Stdout())
		out := agentTestState + "planning-artifacts/s291/rounds/r1"
		if res := round.BriefRepair(w, []string{"--axis", "files", "--sprint", "291", "--artifact", "stories", "--pass", "1", "--shard-dir",
			shards + "stories-repair-p1", "--map", "in/map.tsv", "--findings-dir", "in/find", "--out-dir", out, "--subject-dir", "stories"}); res.Exit != 0 {
			t.Fatalf("%+v %s", res, c.Stderr())
		}
		_, prompt, found := strings.Cut(c.Stdout()[before:], "dispatch prompts, one per brief:\n")
		brief, err := w.FS.ReadFile(filepath.Join(w.Root, out, "1.brief"))
		if !found || err != nil || !strings.Contains(string(brief), "\n"+record.BriefEngineKey+" "+w.Root+"/scripts/ai-dlc\n") {
			t.Fatalf("no prompt or no engine line: %q %v %q", prompt, err, brief)
		}
		agentEngineAllowed(t, "the repair brief", w, strings.TrimRight(prompt, "\n")+"\nWorktree: /w")
	})
}

// The mark line of a brief whose engine stands in a directory with a blank is one the guard reads.
func TestAgentDispatchReadsAQuotedEngineMark(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	root := filepath.Join(agentTestOwn(t, w).Root, "a b")
	agentTestPlant(t, root, map[string]string{".claude/keep": ""})
	w.Root, w.Cwd, w.FS = root, root, base.OSFS(root)
	if res := round.BriefDispatch(w, []string{"--role", "reviewer", "--step", "review-1", "--deliverable", "out/r.md", "--mark-step", "review",
		"--out", agentTestState + "planning-artifacts/s291/rounds/d"}); res.Exit != 0 {
		t.Fatalf("%+v %s", res, c.Stderr())
	}
	brief, err := w.FS.ReadFile(filepath.Join(root, strings.TrimSuffix(c.Stdout(), "\n")))
	if err != nil || !strings.Contains(string(brief), "`'"+root+"/scripts/ai-dlc'/go/ai-dlc round mark out/r.md ") {
		t.Fatalf("%v %q", err, brief)
	}
	if m := agentMarkScan("/e", string(brief), ""); m.Mark != agentMarkRendered || m.File != "out/r.md" {
		t.Errorf("the guard reads %+v in %q", m, brief)
	}
}

// A root whose name cannot be printed as it is stands quoted on the engine line, in the program's brief and in the
// refusal, and the guard reads both back.
func TestAgentDispatchTakesAQuotedEngineLine(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	root := filepath.Join(agentTestOwn(t, w).Root, "a\x1bb")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Skipf("skipped: no directory of that name can be made here: %v", err)
	}
	w.Root, w.Cwd, w.FS = root, root, base.OSFS(root)
	agentEngineTree(t, root)
	if res := round.BriefDispatch(w, []string{"--role", "dev", "--step", "build", "--deliverable", "out/r.md", "--mark-step", "build",
		"--field", "Worktree=/w", "--out", agentTestState + "planning-artifacts/s291/rounds/d"}); res.Exit != 0 {
		t.Fatalf("%+v %s", res, c.Stderr())
	}
	path := strings.TrimSuffix(c.Stdout(), "\n")
	brief, err := w.FS.ReadFile(filepath.Join(root, path))
	engine := record.BriefEngineKey + " " + base.ShellWord(root+"/scripts/ai-dlc") + "\n"
	if err != nil || !strings.HasPrefix(engine, record.BriefEngineKey+` $'`) || !strings.Contains(string(brief), engine) {
		t.Fatalf("no quoted engine line %q: %v %q", engine, err, brief)
	}
	prompt := "Read ." + agentTestRoles[1:] + "dev.md first.\nBrief: " + path
	agentEngineAllowed(t, "as written", w, prompt)
	if err := errors.Join(w.FS.Remove(root+"/"+agentTestState+"spawn-ledger.jsonl"),
		w.FS.WriteFile(filepath.Join(root, path), []byte(strings.Replace(string(brief), engine, "", 1)), 0o644)); err != nil {
		t.Fatal(err)
	}
	deny, row := agentEngineJudge(t, w, prompt)
	if !strings.Contains(deny, agentEngineNone) || row != "" {
		t.Fatalf("without its line: %q, row %q", deny, row)
	}
	// The line to add is taken from the hook's output as it is decoded.
	total := frameTotal{Event: evPre}
	total.add(frameResult{Row: rowOf("dispatch-guard", evPre, 2), Answer: Answer{Deny: deny}})
	out, _ := frameRender(total)
	reason, _ := frameSpecificOf(frameObjectOf(t, out))["permissionDecisionReason"].(string)
	line := reason[strings.LastIndexByte(reason, '\n')+1:]
	if line+"\n" != engine {
		t.Fatalf("the reason's last line is %q, want %q", line, engine)
	}
	agentEngineAllowed(t, "mended", w, prompt+"\n"+line)
	// A line written as a Go string, as briefs were before, is still read.
	old := strings.Replace(string(brief), engine, record.BriefEngineKey+" "+base.ShownName(root+"/scripts/ai-dlc")+"\n", 1)
	if err := errors.Join(w.FS.Remove(root+"/"+agentTestState+"spawn-ledger.jsonl"),
		w.FS.WriteFile(filepath.Join(root, path), []byte(old), 0o644)); err != nil {
		t.Fatal(err)
	}
	agentEngineAllowed(t, "quoted as a Go string", w, prompt)
}

// The line the refusal says to add is written as a shell reads it back.
func TestAgentDispatchEngineRefusalPrintsAShellWord(t *testing.T) {
	if got := agentEngineText("dev", "", false, "/r x/scripts/ai-dlc"); !strings.HasSuffix(got, ":\n<lead engine>: '/r x/scripts/ai-dlc'") {
		t.Errorf("%q", got)
	}
}
