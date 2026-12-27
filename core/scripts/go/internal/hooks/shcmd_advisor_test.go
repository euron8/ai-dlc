package hooks

import (
	"encoding/json"
	"errors"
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
	"ai-dlc/internal/seal"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// The two phases on a World with a moved clock. Commands in payloads are text; none is run.

type tAdvWorld struct {
	t     *testing.T
	w     base.World
	c     *basetest.Control
	tr    string // the session's transcript
	slept time.Duration
	tick  func(gone time.Duration) // called at the end of every sleep
	git   []base.Cmd
	own   bool // the git now started is the test's own, not the check's
}

func tAdvNew(t *testing.T, lines ...string) *tAdvWorld {
	t.Helper()
	w, c := basetest.World(t, basetest.Installed())
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	x := &tAdvWorld{t: t, c: c, tr: filepath.Join(dir, "projects", "proj", "s1.jsonl")}
	x.put(x.tr, strings.Join(lines, "\n")+"\n")
	c.SetEnv("HOME", filepath.Join(dir, "home"))
	sleep, run := w.Sleep, w.Run
	// What the check starts inherits variables that point git at another repository.
	dirty := base.OSRunEnv(w.Root, func() []string {
		return append(basetest.CleanEnv(), "GIT_DIR=/nowhere/x", "GIT_WORK_TREE=/nowhere", "GIT_INDEX_FILE=/nowhere/i", "GIT_REFERENCE_BACKEND=files:///nowhere")
	})
	w.Sleep = func(d time.Duration) {
		sleep(d)
		if d <= 0 {
			return
		}
		if x.slept += d; x.tick != nil {
			x.tick(x.slept)
		}
	}
	w.Run = func(cmd base.Cmd) base.Out {
		if cmd.Argv[0] == "git" {
			x.git = append(x.git, cmd)
			if !x.own {
				return dirty(cmd)
			}
		}
		return run(cmd)
	}
	x.w = w
	if err := os.MkdirAll(record.OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	return x
}

func (x *tAdvWorld) put(path, text string) {
	x.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		x.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func (x *tAdvWorld) add(path string, lines ...string) {
	x.t.Helper()
	if err := x.w.FS.Append(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		x.t.Fatal(err)
	}
}

func (x *tAdvWorld) stamp() {
	x.put(record.StatefileStampPath(x.w), "version: 1.0.0\ncommit: abc\n")
}

func (x *tAdvWorld) call(tool string, input tAdvObj) Payload {
	x.t.Helper()
	return Payload{Event: evPre, SessionID: "s1", TranscriptPath: x.tr, Cwd: x.w.Root, ToolName: tool, ToolUseID: "me",
		ToolInput: tAdvInput(x.t, input), Deadline: x.w.Now().Add(shcmdAdvNet + shcmdAdvRoom)}
}

func (x *tAdvWorld) bash(command string) Payload { return x.call("Bash", tAdvObj{"command": command}) }

// both runs the two phases as the frame does: the second only when the first refused nothing. No answer may
// ever give a permission, a rewrite or feedback.
func (x *tAdvWorld) both(p Payload) (first, second Answer) {
	x.t.Helper()
	first = shcmdAdvisorJudge(x.w, p)
	if first.Deny == "" {
		second = shcmdAdvisorWait(x.w, p)
	}
	for _, a := range []Answer{first, second} {
		if a.Allow != "" || a.Rewrite != nil || a.Feedback != "" || a.Terminal != "" {
			x.t.Errorf("the answer gives more than an objection or a warning: %+v", a)
		}
	}
	return first, second
}

func tAdvMine(command string) string { return tAdvTurn("me", tAdvRun("me", command)) }

func TestShcmdAdvRowsAreAttached(t *testing.T) {
	for _, r := range FrameRows() {
		if r.Check == "advisor-gate" && frameFuncOf(r) == nil {
			t.Errorf("phase %d has no function", r.Phase)
		}
	}
}

func TestShcmdAdvOwedCallIsRefusedAtOnce(t *testing.T) {
	basetest.Beside(t)
	x := tAdvNew(t, tAdvGrant, tAdvMine("git push"))
	first, _ := x.both(x.bash("git push"))
	for _, want := range []string{"call the advisor in a message of its own", "This git push is", record.AdvisorConsultTool + " does not clear"} {
		if !strings.Contains(first.Deny, want) {
			t.Errorf("the refusal does not say %q: %q", want, first.Deny)
		}
	}
	if x.slept != 0 || x.c.Stderr() != "" {
		t.Errorf("slept %s, said %q", x.slept, x.c.Stderr())
	}

	x = tAdvNew(t, tAdvRoster, tAdvMine("git push"))
	if first, _ = x.both(x.bash("git push")); !strings.Contains(first.Deny, "DENIED -- call "+record.AdvisorConsultTool+" in a message") {
		t.Errorf("an agent with no grant is told %q", first.Deny)
	}
}

func TestShcmdAdvClearedAndUngatedCallsDoNotWait(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, command string
		lines         []string
	}{
		{"cleared, its line not there", "git push", []string{tAdvGrant, tAdvTurn("a", tAdvAsked)}},
		{"not gated", "git status", []string{tAdvGrant}},
		{"a mention", "grep 'a|git push' f", []string{tAdvGrant}},
		{"an agent with neither advisor", "git push", []string{tAdvSaid("hi")}},
	} {
		x := tAdvNew(t, c.lines...)
		first, second := x.both(x.bash(c.command))
		if first.Deny != "" || second.Deny != "" || second.Context != "" || x.slept != 0 {
			t.Errorf("%s: %q %q, slept %s", c.name, first.Deny, second.Deny, x.slept)
		}
		if n := strings.Count(x.c.Stderr(), "\n"); (c.name == "an agent with neither advisor") != (n == 1) || n > 1 {
			t.Errorf("%s: standard error is %q", c.name, x.c.Stderr())
		}
	}
}

// What cannot be read is no objection, with one line over both phases.
func TestShcmdAdvUnreadableStatesAreSaidOnce(t *testing.T) {
	basetest.Beside(t)
	x := tAdvNew(t, tAdvGrant)
	for name, change := range map[string]func(p *Payload){
		"no transcript path": func(p *Payload) { p.TranscriptPath = "" },
		"no transcript":      func(p *Payload) { p.TranscriptPath = x.tr + ".gone.jsonl" },
		"a call with no id":  func(p *Payload) { p.ToolUseID = "" },
		"a teammate with no file of its own": func(p *Payload) {
			p.AgentID = "a9"
			p.ToolInput = tAdvInput(t, tAdvObj{"command": tAdvEntry + seal.MarkInstruction + "f"})
		},
	} {
		before := x.c.Stderr()
		p := x.bash("git push")
		change(&p)
		first, second := x.both(p)
		said := strings.TrimPrefix(x.c.Stderr(), before)
		if first.Deny+second.Deny+second.Context != "" || x.slept != 0 || strings.Count(said, "\n") != 1 || !strings.HasPrefix(said, shcmdAdvName+": ") {
			t.Errorf("%s: %q %q, slept %s, said %q", name, first.Deny, second.Deny, x.slept, said)
		}
	}
}

func TestShcmdAdvTeammateIsJudgedOnItsOwnFile(t *testing.T) {
	x := tAdvNew(t, tAdvGrant, tAdvTurn("a", tAdvAsked)) // the lead has asked
	own := record.TranscriptSubagentPath(x.tr, "a1")
	p := x.call("Write", tAdvObj{"file_path": record.OutputName + "/gate-adjudication/n1.verdict.json", "content": "{}"})
	p.AgentID = "a1"
	x.put(own, tAdvGrant+"\n"+tAdvTurn("m", tAdvObj{"type": "tool_use", "id": "me", "name": "Write", "input": tAdvObj{}})+"\n")
	first, _ := x.both(p)
	if !strings.Contains(first.Deny, "For a teammate") || strings.Contains(first.Deny, "Consult now") {
		t.Errorf("a write-once file is answered %q", first.Deny)
	}
	p = x.bash(tAdvEntry + seal.MarkInstruction + "f")
	p.AgentID = "a1"
	if first, _ = x.both(p); !strings.Contains(first.Deny, "Consult now") {
		t.Errorf("a mark is answered %q", first.Deny)
	}
	p = x.bash("git push")
	p.AgentID = "a1"
	if first, second := x.both(p); first.Deny+second.Deny != "" {
		t.Errorf("a teammate's push is refused: %q %q", first.Deny, second.Deny)
	}
}

func TestShcmdAdvPushWithoutTheHook(t *testing.T) {
	basetest.Beside(t)
	typed := func(skill string) string {
		return `{"type":"user","message":{"role":"user","content":"<command-message>` + skill + `</command-message>\n<command-name>/` + skill + `</command-name>"}}`
	}
	advised := []string{tAdvGrant, tAdvTurn("a", tAdvAsked)} // an advisor call licenses nothing here
	for _, c := range []struct {
		name  string
		lines []string
		path  bool
		stamp string // "" for none
		deny  bool
	}{
		{"a pipeline session", append(advised, typed(steer.SkillPipeline)), true, "version: 1\ncommit: a\n", true},
		{"no marker", advised, true, "version: 1\ncommit: a\n", true},
		{"an updater session", append(advised, typed(steer.SkillUpdater)), true, "version: 1\ncommit: a\n", false},
		{"an updater session, then the pipeline", append(advised, typed(steer.SkillUpdater), typed(steer.SkillPipeline)), true, "version: 1\ncommit: a\n", true},
		{"a marker on a line cut short", append(advised, typed(steer.SkillUpdater), typed(steer.SkillPipeline)+"{"), true, "version: 1\ncommit: a\n", true},
		{"the pipeline, then an updater's marker behind a bad byte", append(advised, typed(steer.SkillPipeline), "\xff"+typed(steer.SkillUpdater)), true, "version: 1\ncommit: a\n", true},
		{"no transcript path", advised, false, "version: 1\ncommit: a\n", true},
		{"a stamp that cannot be read as one", advised, true, "?\n", true},
		{"no stamp", advised, true, "", false},
	} {
		for _, agent := range []string{"", "a1"} {
			x := tAdvNew(t, c.lines...)
			if c.stamp != "" {
				x.put(record.StatefileStampPath(x.w), c.stamp)
			}
			p := x.bash("git push --no-verify")
			p.AgentID = agent
			if !c.path {
				p.TranscriptPath = ""
			}
			first, second := x.both(p)
			if got := strings.Contains(first.Deny, "skips the pre-push hook"); got != c.deny || !c.deny && first.Deny+second.Deny != "" {
				t.Errorf("%s, agent %q: %q %q, want refused %v", c.name, agent, first.Deny, second.Deny, c.deny)
			}
		}
	}
	// A transcript that is not there.
	x := tAdvNew(t, typed(steer.SkillUpdater))
	x.stamp()
	p := x.bash("git push --no-verify")
	p.TranscriptPath += ".gone.jsonl"
	if first, _ := x.both(p); !strings.Contains(first.Deny, shcmdEntry+" "+state.SessionHandoffBlockedVerb) {
		t.Errorf("with no transcript to read: %q", first.Deny)
	} else {
		// Every command it tells the caller to type is a registered verb.
		known := map[string]bool{}
		for _, v := range base.Verbs() {
			known[v.Name] = true
		}
		named := map[string]bool{}
		for _, after := range strings.Split(first.Deny, shcmdEntry+" ")[1:] {
			w := base.FieldsBlank(after)
			if len(w) < 2 || !known[strings.Trim(w[0]+" "+w[1], "`,;.")] {
				t.Fatalf("no such command: %.60q", after)
			}
			named[strings.Trim(w[0]+" "+w[1], "`,;.")] = true
		}
		if !named[state.SessionHandoffBlockedVerb] || !named[state.SessionHandoffCommitVerb] {
			t.Errorf("it names %v", named)
		}
	}
}

func TestShcmdAdvTranscriptWrites(t *testing.T) {
	basetest.Beside(t)
	x := tAdvNew(t, tAdvGrant, tAdvTurn("a", tAdvAsked))
	link := filepath.Join(x.w.Root, "link")
	if err := os.Symlink(filepath.Dir(x.tr), link); err != nil {
		t.Fatal(err)
	}
	x.put(filepath.Join(x.w.Root, "file"), "x")
	if err := os.Symlink("loop", filepath.Join(x.w.Root, "loop")); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"other.log": x.tr, "plain.log": "file"} {
		if err := os.Symlink(to, filepath.Join(x.w.Root, name)); err != nil {
			t.Fatal(err)
		}
	}
	shut := filepath.Join(x.w.Root, "shut")
	x.put(filepath.Join(shut, "in", "a.jsonl"), "x")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	for _, c := range []struct {
		p    Payload
		deny bool
	}{
		// a name the system will not resolve is refused; one that is not there, or lies behind a plain file, is no transcript
		{x.bash("rm loop/a.jsonl"), true},
		{x.bash("echo a > loop"), false}, // a link that leads nowhere, by a name no transcript has
		{x.bash("rm shut/in/a.jsonl"), true},
		{x.bash("rm none/a.jsonl"), false},
		{x.bash("rm file/a.jsonl"), false},
		{x.bash("rm " + x.tr), true},
		{x.bash("rm link/s1.jsonl"), true},
		{x.bash("rm link/S1.JSONL"), true},
		{x.bash("echo x > other.log"), true},
		{x.call("Write", tAdvObj{"file_path": filepath.Join(x.w.Root, "other.log")}), true},
		{x.bash("echo x > plain.log"), false},
		{x.bash("rm shut/in/a.log"), false},
		{x.bash("echo > link/new.jsonl"), true},
		{x.call("Edit", tAdvObj{"file_path": x.tr}), true},
		{x.call("Write", tAdvObj{"file_path": link + "/s1.jsonl"}), true},
		{x.bash("cat " + x.tr + " > /tmp/x"), false},
		{x.bash("rm link/memory.md"), false},
		{x.bash("rm other.jsonl"), false},
	} {
		for _, agent := range []string{"", "a1"} {
			c.p.AgentID = agent
			first, second := x.both(c.p)
			if got := strings.Contains(first.Deny, "writes a harness transcript"); got != c.deny || !c.deny && first.Deny+second.Deny != "" {
				t.Errorf("%s: %q, want refused %v", c.p.ToolInput, first.Deny, c.deny)
			}
		}
	}
	// A link by another name, in a directory that may be entered and not listed: what it leads to cannot be said.
	for _, dir := range []string{"entered", "listed"} {
		in := filepath.Join(x.w.Root, dir, "in")
		x.put(filepath.Join(in, "file"), "x")
		for name, to := range map[string]string{"out.log": x.tr, "plain.log": "file"} {
			if err := os.Symlink(to, filepath.Join(in, name)); err != nil {
				t.Fatal(err)
			}
		}
	}
	entered := filepath.Join(x.w.Root, "entered")
	if err := os.Chmod(entered, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(entered, 0o755) })
	for command, deny := range map[string]bool{
		"echo x > entered/in/out.log": true, "echo x > entered/in/plain.log": true,
		"echo x > listed/in/out.log": true, "echo x > listed/in/plain.log": false,
	} {
		if first, _ := x.both(x.bash(command)); strings.Contains(first.Deny, "writes a harness transcript") != deny {
			t.Errorf("%s: %q, want refused %v", command, first.Deny, deny)
		}
	}
	odd := x.bash("rm " + x.tr)
	odd.TranscriptPath += "\n\n" // a line end behind the session's own name is no part of it
	if first, _ := x.both(odd); !strings.Contains(first.Deny, "writes a harness transcript") {
		t.Errorf("a line end behind the transcript's name: %q", first.Deny)
	}
	for _, dir := range []string{"loop", "shut/in"} { // where the transcripts are cannot be said
		for command, deny := range map[string]bool{"rm plain.jsonl": true, "rm plain.md": false} {
			p := x.bash(command)
			p.TranscriptPath = filepath.Join(x.w.Root, dir) + "/p/s1.jsonl"
			if first, _ := x.both(p); strings.Contains(first.Deny, "writes a harness transcript") != deny {
				t.Errorf("%s with the transcripts in %s: %q, want refused %v", command, dir, first.Deny, deny)
			}
		}
	}
	if x.slept != 0 {
		t.Errorf("slept %s", x.slept)
	}
}

// A transcript asked for by another name than its directory holds it by. A row whose name opens nothing on this
// disk is skipped.
func TestShcmdAdvTranscriptAnotherName(t *testing.T) {
	x := tAdvNew(t, tAdvGrant, tAdvTurn("a", tAdvAsked))
	dir := filepath.Dir(x.tr)
	ln := func(to, at string) {
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	ln(dir, filepath.Join(x.w.Root, "link"))
	for _, name := range []string{"two.jsonl", "two.md", "long.j\u017fonl"} { // the last holds a long s, no ASCII letter
		x.put(filepath.Join(dir, name), "x")
	}
	for _, name := range []string{"two.jsonl", "two.md"} {
		if err := os.Link(filepath.Join(dir, name), filepath.Join(dir, "second-"+name)); err != nil {
			t.Fatal(err)
		}
	}
	x.put(filepath.Join(x.w.Root, "file"), "x")
	ln(filepath.Join(x.w.Root, "file"), filepath.Join(dir, "out.j\u017fonl"))
	ln(filepath.Join(dir, "Two.jsonl"), filepath.Join(x.w.Root, "two.log"))
	ln(filepath.Join(dir, "two.md"), filepath.Join(x.w.Root, "notes.log"))
	ln(filepath.Join(dir, "long.jsonl"), filepath.Join(x.w.Root, "long.log"))
	x.put(filepath.Join(dir, "held.jsonl"), "x")
	ln(filepath.Join(dir, "held.j\u017fonl"), filepath.Join(x.w.Root, "held.log"))
	for _, c := range []struct {
		name, command, opens string
		deny                 bool
	}{
		{"a file of two names, asked for by neither, through a link", "echo x > two.log", "Two.jsonl", true},
		{"near miss: a file of two names, asked for by one, that is no transcript", "echo x > notes.log", "two.md", false},
		{"the name asked for is a transcript's, the stored one is not", "rm link/long.jsonl", "long.jsonl", true},
		{"the same through a link", "echo x > long.log", "long.jsonl", true},
		{"the same, itself a link out of the directory", "rm link/out.jsonl", "out.jsonl", true},
		{"the stored name is a transcript's, the one asked for is not, through a link", "echo x > held.log", "held.j\u017fonl", true},
		{"near miss: neither name is a transcript's", "rm link/two.md", "two.md", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := os.Lstat(filepath.Join(dir, c.opens)); err != nil {
				t.Skipf("on this disk %s opens nothing", c.opens)
			}
			if first, _ := x.both(x.bash(c.command)); strings.Contains(first.Deny, "writes a harness transcript") != c.deny {
				t.Errorf("%s: %q, want refused %v", c.command, first.Deny, c.deny)
			}
		})
	}
}

// A Write of a gate log is an entry only when it holds more headings than the file it names.
func TestShcmdAdvGateLogWrite(t *testing.T) {
	x := tAdvNew(t, tAdvGrant, tAdvTurn("m", tAdvObj{"type": "tool_use", "id": "me", "name": "Write", "input": tAdvObj{}}))
	entry := shcmdAdvHeading + " Sprint 5\n\nx\n"
	x.put(record.GatelogPath(x.w), "# Gate Log\n\n"+entry+entry)
	rel, _ := strings.CutPrefix(record.GatelogPath(x.w), x.w.Root+"/")
	x.put(filepath.Join(x.w.Root, "empty/gate-log.md"), "")
	for _, c := range []struct {
		file, text string
		deny       bool
	}{
		{record.GatelogPath(x.w), entry + entry + entry, true},
		{rel, entry + entry + entry, true},
		{rel, entry + entry, false},
		{rel, entry, false},
		{"empty/gate-log.md", entry, true}, // the project's own log holds more
		{"none/gate-log.md", entry, true},
	} {
		first, second := x.both(x.call("Write", tAdvObj{"file_path": c.file, "content": c.text}))
		if got := strings.Contains(first.Deny, "This gate entry"); got != c.deny || second.Deny != "" {
			t.Errorf("%s with %d headings: %q, want refused %v", c.file, shcmdAdvHeadings(c.text), first.Deny, c.deny)
		}
	}
}

func (x *tAdvWorld) run(dir string, args ...string) string {
	x.t.Helper()
	x.own = true
	defer func() { x.own = false }()
	out := x.w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git", "-c", "user.name=t", "-c", "user.email=t@localhost", "-c", "commit.gpgsign=false"}, args...)})
	if out.Err != nil || out.Exit != 0 {
		x.t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

func (x *tAdvWorld) commit(dir, file string) {
	x.t.Helper()
	x.put(filepath.Join(dir, file), x.w.Now().String()+file)
	x.run(dir, "add", "-A", "-f", file)
	x.run(dir, "commit", "-q", "-m", file)
}

// published makes the root's branch main, tracked at what it holds now.
func (x *tAdvWorld) published() {
	x.commit(x.w.Root, "core.txt")
	x.run(x.w.Root, "config", "--local", "remote.origin.url", "/nowhere")
	x.run(x.w.Root, "config", "--local", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	x.run(x.w.Root, "config", "--local", "branch.main.remote", "origin")
	x.run(x.w.Root, "config", "--local", "branch.main.merge", "refs/heads/main")
	x.run(x.w.Root, "update-ref", "refs/remotes/origin/main", "HEAD")
	x.run(x.w.Root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
}

// The git questions are asked where the call stands, with no inherited git variable, and end.
func (x *tAdvWorld) gitWasClean(dir string) {
	x.t.Helper()
	if len(x.git) == 0 {
		x.t.Error("git was never asked: the case tests nothing")
	}
	for _, c := range x.git {
		unset := " " + strings.Join(c.Unset, " ") + " "
		for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"} {
			if !strings.Contains(unset, " "+name+" ") {
				x.t.Errorf("%v keeps %s", c.Argv, name)
			}
		}
		if c.Dir != dir || c.Timeout != 10*time.Second {
			x.t.Errorf("%v runs in %q for up to %s", c.Argv, c.Dir, c.Timeout)
		}
	}
}

func TestShcmdAdvUpdateBranch(t *testing.T) {
	x := tAdvNew(t, tAdvGrant, tAdvMine("x"))
	x.commit(x.w.Root, "core.txt")
	tree := filepath.Join(filepath.Dir(x.tr), "tree")
	x.run(x.w.Root, "worktree", "add", "-q", "-b", shcmdAdvUpdate+"x", tree)
	for _, c := range []struct {
		dir, command string
		deny         string
	}{
		{tree, "git push -u origin HEAD", ""},
		{x.w.Root, "git push -u origin HEAD", "This git push"},
		{tree, "gh pr merge 5", "This PR merge"},
		{tree, "git push && gh pr merge 5", "This git push"},
		{tree, "git push; " + tAdvEntry + shcmdGateClose, "This gate close"},
	} {
		x.git = nil
		p := x.bash(c.command)
		p.Cwd = c.dir
		first, second := x.both(p)
		if (first.Deny != "") != (c.deny != "") || !strings.Contains(first.Deny, c.deny) || second.Deny != "" {
			t.Errorf("%q in %s: %q, want %q", c.command, c.dir, first.Deny, c.deny)
		}
		if !strings.Contains(c.command, "merge") {
			x.gitWasClean(c.dir)
		}
	}
	// A detached checkout and a directory with no git are neither, and only the second is a failure to answer.
	x.run(tree, "checkout", "-q", "--detach")
	for dir, lines := range map[string]int{tree: 0, filepath.Dir(x.tr): 1} {
		before := x.c.Stderr()
		p := x.bash("git push")
		p.Cwd = dir
		first := shcmdAdvisorJudge(x.w, p)
		if said := strings.TrimPrefix(x.c.Stderr(), before); first.Deny == "" || strings.Count(said, "\n") != lines {
			t.Errorf("in %s: %q, said %q, want %d lines", dir, first.Deny, said, lines)
		}
	}
	run := x.w.Run
	x.w.Run = func(c base.Cmd) base.Out {
		if c.Argv[0] == "git" {
			return base.Out{Err: base.ErrTimeout}
		}
		return run(c)
	}
	if first := shcmdAdvisorJudge(x.w, x.bash("git push")); first.Deny == "" {
		t.Error("a git that timed out exempts the push")
	}
}

func TestShcmdAdvPushOfTheStateDirectoryAlone(t *testing.T) {
	basetest.Beside(t)
	x := tAdvNew(t, tAdvGrant)
	x.published()
	root := x.w.Root
	free := func(name, command, cwd string, want bool) {
		t.Helper()
		x.slept, x.git = 0, nil
		p := x.bash(command)
		p.Cwd = cwd
		first, second := x.both(p)
		if first.Deny+second.Deny != "" {
			t.Errorf("%s: refused with the line unseen: %q %q", name, first.Deny, second.Deny)
		}
		if (x.slept == 0) != want {
			t.Errorf("%s: waited %s, want exempt %v", name, x.slept, want)
		}
		x.gitWasClean(cwd)
	}
	free("nothing to send", "git push", root, false)
	x.commit(root, record.OutputName+"/a.txt")
	free("the state directory", "git push", root, true)
	free("behind a cd to the same place", "cd "+root+" && git push -u origin HEAD 2>&1 | tail -3", root, true)
	free("the branch by name", "git push origin main", root, true)
	free("another branch by name", "git push origin other", root, false)
	free("another remote", "git push up HEAD", root, false)
	free("behind a cd elsewhere", "cd "+filepath.Dir(x.tr)+" && git push", root, false)
	free("beside a commit", "git commit -m x; git push", root, false)
	sub := filepath.Join(root, record.OutputName)
	free("from below the root", "git push", sub, true)
	x.run(root, "checkout", "-q", "-b", "side")
	free("a branch with nothing tracked, against the remote's head", "git push -u origin HEAD", root, true)
	x.commit(root, "core2.txt")
	free("another path too", "git push -u origin HEAD", root, false)
	x.run(root, "checkout", "-q", "main")
	tree := filepath.Join(filepath.Dir(x.tr), "tree")
	x.run(root, "worktree", "add", "-q", "-b", "second", tree)
	free("a second worktree", "git push -u origin HEAD", tree, true)
	x.commit(tree, "core3.txt")
	free("a second worktree with another path", "git push -u origin HEAD", tree, false)
	free("the first beside it", "git push", root, true)
	x.run(root, "update-ref", "-d", "refs/remotes/origin/main")
	x.run(root, "symbolic-ref", "-d", "refs/remotes/origin/HEAD")
	free("nothing to compare with", "git push", root, false)
}

func (x *tAdvWorld) marks() []string {
	names, err := os.ReadDir(record.PendingDir(x.w))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		x.t.Fatal(err)
	}
	var out []string
	for _, n := range names {
		out = append(out, n.Name())
	}
	return out
}

// other puts another gate's marker down, by this live process.
func (x *tAdvWorld) other(toolUse, gate string) {
	if _, err := record.PendingMark(x.w, gate, "s1", toolUse); err != nil {
		x.t.Fatal(err)
	}
}

func TestShcmdAdvWaitForAnUnseenLine(t *testing.T) {
	basetest.Beside(t)
	const alone, overlapped = 15 * time.Second, 300 * time.Second
	for _, c := range []struct {
		name     string
		before   func(x *tAdvWorld)
		deadline time.Duration
		waits    time.Duration
		say      string
	}{
		{"alone", nil, 315 * time.Second, alone, FrameHoldSentence(15, false)},
		{"beside another call", func(x *tAdvWorld) { x.other("you", "advisor") }, 315 * time.Second, overlapped, FrameHoldSentence(300, true)},
		{"beside the same call's other gate", func(x *tAdvWorld) { x.other("me", "recover") }, 315 * time.Second, alone, FrameHoldSentence(15, false)},
		{"cut by the deadline", func(x *tAdvWorld) { x.other("you", "recover") }, 60500 * time.Millisecond, 45500 * time.Millisecond, FrameHoldSentence(45, true)},
		{"with no room for a mark", func(x *tAdvWorld) { os.RemoveAll(record.OutputDir(x.w)) }, 315 * time.Second, overlapped, FrameHoldSentence(300, true)},
	} {
		x := tAdvNew(t, tAdvGrant)
		if c.before != nil {
			c.before(x)
		}
		started := len(x.marks())
		p := x.bash("git push")
		p.Deadline = x.w.Now().Add(c.deadline)
		if first := shcmdAdvisorJudge(x.w, p); first.Deny != "" || x.c.Stderr() != "" || len(x.marks()) != started {
			t.Errorf("%s: the first phase says %q %q and leaves %v", c.name, first.Deny, x.c.Stderr(), x.marks())
		}
		held := 0
		x.tick = func(time.Duration) {
			for _, m := range x.marks() {
				if m == "s1.me.advisor" {
					held++
				}
			}
		}
		second := shcmdAdvisorWait(x.w, p)
		if second.Deny != "" || second.Context != "" || x.slept != c.waits {
			t.Errorf("%s: %q after %s, want silence after %s", c.name, second.Deny, x.slept, c.waits)
		}
		if want := shcmdAdvName + ": " + c.say + " (" + x.tr + "); its message may still hold an advisor attempt, so the gate is silent\n"; x.c.Stderr() != want {
			t.Errorf("%s: said %q, want %q", c.name, x.c.Stderr(), want)
		}
		if (held == 0) != (c.name == "with no room for a mark") || strings.Contains(strings.Join(x.marks(), " "), "me.advisor") {
			t.Errorf("%s: the mark stood at %d looks and %v is left", c.name, held, x.marks())
		}
	}
}

func TestShcmdAdvLineLandsDuringTheWait(t *testing.T) {
	basetest.Beside(t)
	long := strings.Repeat("x", 3<<20)
	for _, c := range []struct {
		name  string
		lines []string
		deny  bool
	}{
		{"the call alone", []string{tAdvMine("git push")}, true},
		{"the advisor before it in its message", []string{tAdvTurn("me", tAdvAsked), tAdvMine("git push")}, false},
		{"a very long line", []string{tAdvTurn("me", tAdvObj{"type": "text", "text": long}, tAdvRun("me", "git push"))}, true},
		{"a very long line after it", []string{tAdvMine("git push"), tAdvTurn("z", tAdvObj{"type": "text", "text": long})}, true},
	} {
		x := tAdvNew(t, tAdvGrant)
		x.tick = func(gone time.Duration) {
			if gone == time.Second {
				// First only a part of the line, then the rest.
				text := strings.Join(c.lines, "\n") + "\n"
				x.w.FS.Append(x.tr, []byte(text[:20]), 0o644)
			}
			if gone == 2*time.Second {
				text := strings.Join(c.lines, "\n") + "\n"
				x.w.FS.Append(x.tr, []byte(text[20:]), 0o644)
			}
		}
		first, second := x.both(x.bash("git push"))
		if first.Deny != "" || (second.Deny != "") != c.deny || x.slept != 2*time.Second || x.c.Stderr() != "" || len(x.marks()) != 0 {
			t.Errorf("%s: %q, slept %s, said %q, left %v; want refused %v", c.name, second.Deny, x.slept, x.c.Stderr(), x.marks(), c.deny)
		}
	}
}

// The mark is taken away through the exit function too, and does not come back.
func TestShcmdAdvMarkGoesWhenTheProcessEnds(t *testing.T) {
	x := tAdvNew(t, tAdvGrant)
	var exits []func(base.World)
	x.w.AtExit = func(f func(base.World)) { exits = append(exits, f) }
	looked := false
	x.tick = func(gone time.Duration) {
		switch gone {
		case time.Second:
			if len(exits) != 1 || len(x.marks()) != 1 {
				t.Fatalf("%d exit functions, marks %v", len(exits), x.marks())
			}
			exits[0](x.w)
		case 5 * time.Second:
			looked = true
			if len(x.marks()) != 0 {
				t.Errorf("the mark is back: %v", x.marks())
			}
		}
	}
	shcmdAdvisorWait(x.w, x.bash("git push"))
	if !looked {
		t.Error("the wait ended before the mark was looked for")
	}
}

func TestShcmdAdvUnavailableWarnsOnce(t *testing.T) {
	basetest.Beside(t)
	gone := []string{tAdvGrant, tAdvTurn("a", tAdvAsked, tAdvGone), tAdvTurn("p", tAdvRun("p1", "git push"))}
	gone = append(gone, tAdvTurns("f", 12)...)
	for _, there := range []bool{true, false} {
		lines := gone
		if there {
			lines = append(append([]string(nil), gone...), tAdvMine("git push"))
		}
		x := tAdvNew(t, lines...)
		x.tick = func(at time.Duration) {
			if at == time.Second {
				x.add(x.tr, tAdvMine("git push"))
			}
		}
		first, second := x.both(x.bash("git push"))
		if first.Context != "" || first.Deny+second.Deny != "" || (x.slept == 0) != there {
			t.Errorf("its line there %v: %+v %+v, slept %s", there, first, second, x.slept)
		}
		marker, text, _ := strings.Cut(second.Context, "\n")
		if text != shcmdAdvWarnText(shcmdAdvPush) || !strings.Contains(marker, shcmdAdvName) || !strings.Contains(marker, evPre) {
			t.Errorf("the warning is %q", second.Context)
		}
	}
}

func TestShcmdAdvWindowVariable(t *testing.T) {
	basetest.Beside(t)
	lines := []string{tAdvGrant, tAdvTurn("a", tAdvAsked, tAdvRun("p1", "git push")), tAdvMine("git push")}
	for value, deny := range map[string]bool{"": false, "10": false, "2": false, "1": true, "0": true, "no": false} {
		x := tAdvNew(t, lines...)
		x.c.SetEnv(shcmdAdvWindowEnv, value)
		if first, _ := x.both(x.bash("git push")); (first.Deny != "") != deny {
			t.Errorf("window %q: %q, want refused %v", value, first.Deny, deny)
		}
	}
}

// The steering audit reads the gate's whole line, as the harness records it, as a hold.
func TestShcmdAdvHoldLineIsCountedByTheAudit(t *testing.T) {
	basetest.Beside(t)
	x := tAdvNew(t, tAdvGrant)
	x.both(x.bash("git push"))
	line := x.c.Stderr()
	if x.slept != 15*time.Second || line == "" {
		t.Fatalf("no hold to audit: slept %s, said %q", x.slept, line)
	}
	origin, err := record.StatefileOriginPath(x.w)
	if err != nil {
		t.Fatal(err)
	}
	x.put(origin, tAdvDeclaration(t))
	at := func(second int) string {
		return basetest.Start.Add(time.Duration(second) * time.Second).Format("2006-01-02T15:04:05.000Z")
	}
	timed := func(second int, l string) string {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatal(err)
		}
		m["timestamp"], m["entrypoint"] = at(second), "cli"
		return tAdvJSON(m)
	}
	for _, c := range []struct {
		name, stderr  string
		held, starved string
	}{
		{"the gate's line", line, "1 call(s) discounted", "0"},
		{"another line", shcmdAdvLine(shcmdAdvNoIDText(x.tr)), "0 call(s) discounted", "1"},
	} {
		x.put(x.tr, strings.Join([]string{
			timed(0, tAdvTurn("me", tAdvRun("me", "make all"))),
			timed(200, tAdvAttach(tAdvObj{"type": "hook_success", "hookEvent": evPre, "toolUseID": "me", "exitCode": 0, "stdout": "", "stderr": c.stderr, "durationMs": 200000})),
			timed(201, tAdvResult("me", false, "ok")),
		}, "\n")+"\n")
		before := x.c.Stdout()
		r := steer.AuditVerb(x.w, []string{"--transcript", x.tr})
		if out := strings.TrimPrefix(x.c.Stdout(), before); !strings.Contains(out, c.held) || r.Values["starvation"] != c.starved {
			t.Errorf("%s: starvation %q, want %s with %q\n%s", c.name, r.Values["starvation"], c.starved, c.held, out)
		}
	}
}

// tAdvDeclaration is the harness-origin declaration this tree holds, from above the test.
func tAdvDeclaration(t *testing.T) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; filepath.Dir(d) != d; d = filepath.Dir(d) {
		for _, rel := range []string{"core/schemas/", ".claude/schemas/"} {
			if data, err := os.ReadFile(filepath.Join(d, rel, "harness-origin.json")); err == nil {
				return string(data)
			}
		}
	}
	t.Fatal("the declaration is in neither layout above the test")
	return ""
}

// The frame runs both rows on a built payload: one refused, one passed with nothing on standard output.
func TestShcmdAdvThroughTheFrame(t *testing.T) {
	for command, deny := range map[string]bool{"git push": true, "git status": false} {
		x := tAdvNew(t, tAdvGrant, tAdvMine("git push"))
		stop := make(chan struct{})
		x.w.Sleep = func(d time.Duration) {
			if d <= time.Second {
				panic("the gate waits") // the frame turns it into a refusal of its own
			}
			<-stop // the moved clock would end the frame's own
		}
		frameSet(t, "advisor-gate", evPre, 1, shcmdAdvisorJudge)
		frameSet(t, "advisor-gate", evPre, 2, shcmdAdvisorWait)
		x.c.SetStdin([]byte(tAdvJSON(tAdvObj{"hook_event_name": evPre, "session_id": "s1", "transcript_path": x.tr, "cwd": x.w.Root,
			"tool_name": "Bash", "tool_use_id": "me", "tool_input": tAdvObj{"command": command}})))
		exit := frameMain(x.w, []string{evPre})
		close(stop)
		if out := x.c.Stdout(); exit != 0 || strings.Contains(out, `"deny"`) != deny || deny != strings.Contains(out, shcmdAdvName) || strings.Contains(out, `"allow"`) {
			t.Errorf("%q: exit %d, %q, want refused %v", command, exit, out, deny)
		}
	}
}

// The session's marker and the state directory's name are read through the units that own them.
func TestShcmdAdvDeclaresNoPatternOfItsOwn(t *testing.T) {
	owned := []string{"command-" + "message", "command-" + "name", record.OutputName}
	holds := func(path string) bool {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range owned {
			if strings.Contains(string(data), s) {
				return true
			}
		}
		return false
	}
	for _, name := range []string{"shcmd_advisor.go", "shcmd_advisor_text_decide.go", "shcmd_kind_decide.go", "shcmd_judge_decide.go", "shcmd_wait_decide.go"} {
		if holds(name) {
			t.Errorf("%s holds one of %q", name, owned)
		}
	}
	if !holds(filepath.Join("..", "steer", "session_decide.go")) {
		t.Error("the owner of the session's marker is not found by this search: it tests nothing")
	}
}

// No git the advisor guard starts takes its configuration from the caller's variables.
func TestShcmdAdvGitDropsTheCallersConfiguration(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	asked := 0
	w.Run = func(c base.Cmd) base.Out {
		asked++
		for _, name := range []string{"GIT_DIR", "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS"} {
			if !slices.Contains(c.Unset, name) {
				t.Errorf("%v keeps %s", c.Argv, name)
			}
		}
		return base.Out{}
	}
	shcmdAdvOnUpdateBranch(w, w.Root)
	if asked == 0 {
		t.Error("no git was started")
	}
}
