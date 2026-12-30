package hooks

import (
	"encoding/json"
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
	"ai-dlc/internal/steer"
)

// shcmdCommitRig is a project, a second working tree outside it, a snapshot and a session. What git says of the directories is
// stated (says), or asked of git in the rig that newShcmdCommitAsked makes.
type shcmdCommitRig struct {
	t          *testing.T
	w          base.World
	c          *basetest.Control
	lead, tree string // the two working trees
	plain      string // a directory in no repository
	transcript string
}

func shcmdCommitPut(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func shcmdCommitDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// shcmdCommitOdd is a directory of the other tree with a line end in its name.
const shcmdCommitOdd = "a\nb"

// says is the top of the working tree that git names for each directory a test here has the guard ask about, "" for a
// directory in none. TestShcmdCommitStated holds every line of it to git.
func (r *shcmdCommitRig) says() map[string]string {
	return map[string]string{
		r.lead: r.lead, r.lead + "/sub": r.lead, r.lead + "/commit": r.lead + "/commit",
		r.tree: r.tree, r.tree + "/sub": r.tree, r.tree + "/" + shcmdCommitOdd: r.tree,
		filepath.Dir(r.tree): "", r.plain: "",
	}
}

const shcmdCommitNone = "fatal: not a git repository (or any of the parent directories): .git\n"

func shcmdCommitStated(top string) base.Out {
	if top == "" {
		return base.Out{Exit: 128, Stderr: []byte(shcmdCommitNone)}
	}
	return base.Out{Stdout: []byte(top + "\n")}
}

func shcmdCommitIsAsk(c base.Cmd) bool {
	return slices.Equal(c.Argv, []string{"git", "rev-parse", "--show-toplevel"})
}

// newShcmdCommitRig states git's answers: a directory with none stated fails the test.
func newShcmdCommitRig(t *testing.T, rows ...string) *shcmdCommitRig {
	t.Helper()
	w, c := basetest.World(t)
	r := shcmdCommitRigOf(t, w, c, filepath.Join(shcmdCommitDir(t), "wt"), rows)
	says, run := r.says(), r.w.Run
	r.w.Run = func(c base.Cmd) base.Out {
		if !shcmdCommitIsAsk(c) {
			return run(c)
		}
		top, stated := says[c.Dir]
		if !stated {
			t.Errorf("git is asked about %q, for which no answer is stated", c.Dir)
			return base.Out{Exit: 128}
		}
		return shcmdCommitStated(top)
	}
	return r
}

// newShcmdCommitAsked is the rig over a real repository with a linked worktree: git itself is asked.
func newShcmdCommitAsked(t *testing.T, rows ...string) *shcmdCommitRig {
	t.Helper()
	w, c, places := shcmdCommitMade.Copy(t)
	return shcmdCommitRigOf(t, w, c, places[madeTree], rows)
}

func shcmdCommitRigOf(t *testing.T, w base.World, c *basetest.Control, tree string, rows []string) *shcmdCommitRig {
	t.Helper()
	r := &shcmdCommitRig{t: t, w: w, c: c, lead: w.Root, tree: tree, plain: shcmdCommitDir(t)}
	for _, d := range []string{filepath.Join(r.lead, "sub"), filepath.Join(r.tree, "sub")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.transcript = filepath.Join(r.plain, "s1.jsonl")
	shcmdCommitPut(t, r.transcript, `{"type":"user","message":{"role":"user","content":"hello"}}`+"\n")
	r.table(rows...)
	return r
}

func (r *shcmdCommitRig) table(rows ...string) {
	r.t.Helper()
	text := "# Snapshot\n\n## " + record.InflightSection + "\n\n" + record.InflightHeader + "\n"
	for _, l := range rows {
		text += l + "\n"
	}
	shcmdCommitPut(r.t, record.InflightSnapshotPath(r.w), text)
}

func (r *shcmdCommitRig) say(line string) {
	r.t.Helper()
	if err := r.w.FS.Append(r.transcript, []byte(line+"\n"), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// dispatch starts a teammate: the session's call, its ledger row and its meta file.
func (r *shcmdCommitRig) dispatch(id, agent, name string) {
	r.t.Helper()
	r.say(`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"` + id + `","name":"Agent","input":{}}]}}`)
	if err := record.SpawnAppend(r.w, record.SpawnRow{ToolUseID: id, Name: name, Role: "dev", TS: "2030-01-02T03:04:05Z", MarkFile: "made/" + name + ".md"}); err != nil {
		r.t.Fatal(err)
	}
	shcmdCommitPut(r.t, record.TranscriptSubagentMetaPath(r.transcript, agent), `{"toolUseId":"`+id+`"}`)
}

func (r *shcmdCommitRig) ask(command, cwd, agent string) string {
	r.t.Helper()
	in, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		r.t.Fatal(err)
	}
	ans := shcmdCommitRow(r.w, Payload{Event: evPre, ToolName: "Bash", ToolInput: in, Cwd: cwd, TranscriptPath: r.transcript, AgentID: agent})
	if ans.Allow != "" || ans.Rewrite != nil || ans.Feedback != "" || ans.Terminal != "" {
		r.t.Errorf("%q: %+v", command, ans)
	}
	return ans.Deny
}

// first is whether the guard's first reading, asked alone, puts a commit of the line in the lead's tree.
func (r *shcmdCommitRig) first(command, cwd string) bool {
	calls := shcmdCommitCalls(command, func(name string) string {
		if name == "PWD" {
			return cwd
		}
		return r.w.Env(name)
	})
	if len(calls) == 0 {
		return false
	}
	hit, _ := shcmdCommitHits(r.w, cwd, calls)
	return hit
}

const shcmdCommitBusy = "dev-1 | dev | a.md | t | in-flight"

// Every answer the tables here state is the one git gives to the guard's own question.
func TestShcmdCommitStated(t *testing.T) {
	r := newShcmdCommitAsked(t, shcmdCommitBusy)
	basetest.EmptyAt(t, r.w, r.lead+"/commit")
	if err := os.MkdirAll(r.tree+"/"+shcmdCommitOdd, 0o755); err != nil {
		t.Fatal(err)
	}
	said, run := map[string]base.Out{}, r.w.Run
	r.w.Run = func(c base.Cmd) base.Out {
		out := run(c)
		if shcmdCommitIsAsk(c) {
			said[c.Dir] = out
		}
		return out
	}
	for dir, top := range r.says() {
		clear(said)
		r.first("git commit", dir)
		got, asked := said[dir]
		want := shcmdCommitStated(top)
		// What follows these words names where git's search ended, which is the disk's to say.
		none := "fatal: not a git repository (or any"
		if !asked || got.Err != nil || got.Exit != want.Exit || string(got.Stdout) != string(want.Stdout) || strings.HasPrefix(string(got.Stderr), none) != (top == "") {
			t.Errorf("%q: git was asked %v and says exit %d, %q, %q, %v; stated is exit %d, %q", dir, asked, got.Exit, got.Stdout, got.Stderr, got.Err, want.Exit, want.Stdout)
		}
	}
}

func TestShcmdCommitTarget(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	r.c.SetEnv("LEAD_DIR", r.lead)
	third := r.plain
	link := filepath.Join(r.plain, "link")
	if err := os.Symlink(r.lead, link); err != nil {
		t.Fatal(err)
	}
	fill := strings.NewReplacer("{L}", r.lead, "{W}", r.tree, "{link}", link)
	for _, c := range []struct {
		command, cwd string
		deny         bool
	}{
		{"git commit -m x", r.lead, true},
		{"git commit -m x", r.tree, false},
		{"git commit -m x", filepath.Join(r.lead, "sub"), true},
		{"git commit -m x", filepath.Join(r.tree, "sub"), false},
		{"cd {L} && git commit", r.tree, true},
		{"cd {W} && git commit", r.lead, false},
		{"cd {W}/sub; cd ..; git commit", r.tree, false},
		{"cd {L}/sub && cd .. && git commit", r.tree, true},
		{"git -C {L} commit", r.tree, true},
		{"git -C {W} commit", r.lead, false},
		{"git -C {link}/sub commit", r.tree, true},
		{"/usr/bin/git -C {L}/sub commit", r.tree, true},
		{"nohup env A=1 git -C {L} commit", r.tree, true},
		{"bash -c 'cd {L} && git commit'", r.tree, true},
		{"bash -c 'cd {W} && git commit'", r.lead, false},
		{`flock f -c "cd {L}; git commit"`, r.tree, true},
		{`flock f -c "cd {W}; git commit"`, r.lead, true},
		{`flock f -c "cd {W}; git commit"`, r.tree, false},
		{"cd {W} && git --git-dir={W}/.git --work-tree={W} commit", r.lead, false},
		{"pushd {W}; git commit", r.lead, true},
		{"( cd {L}; git commit )", r.tree, true},
		{"( cd {W}; git commit )", r.lead, false},
		{"( cd {W}; ls ); git commit", r.lead, true},
		{"( cd {L}; ls ); git commit", r.tree, false},
		{"x=$(cd {W} && pwd); git commit", r.lead, true},
		{"git --git-dir={L}/.git --work-tree={W} commit", r.tree, true},
		{"git --git-dir={W}/.git --work-tree={W} commit", r.tree, false},
		{"git --work-tree {L} commit", r.tree, true},
		{"GIT_WORK_TREE={L} git commit", r.tree, true},
		{"GIT_WORK_TREE={W} git commit", r.tree, false},
		{"GIT_DIR={L}/.git git commit", r.tree, true},
		{"export GIT_DIR={L}/.git; git commit", r.tree, true},
		{`T={L}; git -C "$T" commit`, r.tree, true},
		{`cd "$LEAD_DIR" && git commit`, r.tree, true},
		{`cd "$PWD" && git commit`, r.tree, false},
		// A text not read whole holds a commit the guard cannot place: it is judged as one into the lead tree.
		{"x=" + strings.Repeat("$(", 70) + "git -C {L} commit -m x" + strings.Repeat(")", 70), r.tree, true},
		{"x=" + strings.Repeat("$(", 70) + "cd {L}; git commit -m x" + strings.Repeat(")", 70), r.tree, true},
		{"x=" + strings.Repeat("$(", 70) + "ls" + strings.Repeat(")", 70), r.tree, false},
		// A first word that may come out empty leaves the words behind it as the command.
		{"$(true) git commit -m x", r.lead, true},
		{"$(true)git commit", r.lead, true},
		{"$() git -C {L} commit", r.tree, true},
		{"$(true) cd {L} && git commit", r.tree, true},
		{"`true` git commit", r.lead, true},
		{"$NOT_SET git commit", r.lead, true},
		{"${NOT_SET} git -C {L} commit", r.tree, true},
		{"$(true) git commit -m x", r.tree, false},
		{"$(true) ls", r.lead, false},
		{`"$(true)" ls`, r.lead, false},
		// A change of directory run by another program is that program's own: the shell stays where it was.
		{"sudo -u me cd {W}; git commit -m x", r.lead, true},
		{"nice cd {W}; git commit", r.lead, true},
		{"nice -n 5 cd {W}; git commit", r.lead, true},
		{"stdbuf -oL cd {W}; git commit", r.lead, true},
		{"nohup cd {W}; git commit", r.lead, true},
		{"env cd {W}; git commit", r.lead, true},
		{"timeout 5 cd {W}; git commit", r.lead, true},
		{"command cd {W}; git commit", r.lead, false},
		{"command cd {L}; git commit", r.tree, true},
		// The quoted text behind a counting option of a program that looks for patterns is a pattern while it
		// holds no separator; with one it is read as commands.
		{"pgrep -c 'git commit'", r.lead, false},
		{"zgrep -c 'git commit' f", r.lead, false},
		{"pgrep -lc \"x; git commit\"", r.lead, true},
		{"zgrep -c 'a; git commit' f", r.lead, true},
		{"rg -c 'a; git commit' f", r.lead, true},
		{"grep -c 'a; { git commit; }' f", r.lead, true},
		{"pgrep -c x; git commit", r.lead, true},
		{"grep -Ec '(a; git commit)' f", r.lead, true},
		{"rg -c \"(x) y; git commit\" f", r.lead, true},
		{"flock -c 'a; git commit' f", r.lead, true},
		// Expansions that head the first word, one after another, in quotes or behind assignments and wrappers.
		{"$X$(true)git commit -m x", r.lead, true},
		{"A='$(true)' $(true) git commit -m x", r.lead, true},
		{"A=\"$(true)\" $(true) git commit -m x", r.lead, true},
		{"$(true)\"git\" commit", r.lead, true},
		{"$(true)$X\"git\" commit", r.lead, true},
		{"\"$(true)\"git commit", r.lead, true},
		{"${X}`true`git commit", r.lead, true},
		{"nohup $(true) git commit", r.lead, true},
		{"$X$(true)git commit -m x", r.tree, false},
		{"\"$X\" ls", r.lead, false},
		// More changes of directory than are kept: the commit behind them is one the guard could not place.
		{"cd {L}; " + strings.Repeat("true||cd sub;", 65) + "git commit", r.tree, true},
		{"cd {L}; " + strings.Repeat("true||cd sub;", 5) + "git commit", r.tree, true},
		// A change of directory on a line of its own, after a command left running on the line before, is sure.
		{"sleep 1 &\ncd {W} && git commit -m x", r.lead, false},
		{"npm start > log 2>&1 &\ncd {W}\ngit add -A\ngit commit -m x", r.lead, false},
		{"sleep 1 &\ncd {L} && git commit -m x", r.tree, true},
		// A quoted value of a git option with the word commit behind its first word, and a line joined by a
		// backslash in a text given with -c, are read as a commit.
		{"git -c \"git commit &\"", r.lead, true},
		{"git -c 'a commit b' status", r.lead, true},
		{"git -C \"a -x commit b\" status", r.lead, true},
		{"git --work-tree ' commit ' status", r.lead, true},
		{"git -c 'git commit'", r.lead, true},
		{"git -c \"user.name=A B\" log", r.lead, false},
		{"git -c \"a b commit c\" status", r.lead, false},
		{"git -c 'a\tcommit\tb' status", r.lead, true},
		{"sh -c \"cd {W}\\\ngit commit\"", r.lead, true},
		{"bash -c \"cd {W}\\\n&& git commit\"", r.lead, true},
		{"bash -c \"a\\\nb\\\ncd {L}; git commit\"", r.tree, true},
		{"git -c'a commit b' status", r.lead, true},
		{"git --no-pager --exec-path=\"a commit b\" status", r.lead, true},
		{"git -c \"a b\" -c'x commit y' status", r.lead, true},
		{"git log --grep=\"fix commit hook\"", r.lead, false},
		{"git status 'a commit b'", r.lead, false},
		{"git 'a commit b'", r.lead, false},
		{"A='a commit b' git status", r.lead, false},
		{"bash -c \"cd {W} && \\\n git commit -m x\"", r.lead, false},
		{"bash -c \"cd {W}; a \\\n b; git commit\"", r.lead, false},
		{"git log --grep \"the commit x\"", r.lead, false},
		{"bash -c \"x\\\ngit commit\"", r.lead, true},
		{"grep -c \"x\\\ngit commit -m y\" f", r.lead, true},
		{"grep -c \"x\\\ny\" f", r.lead, false},
		// Behind a command left running, a change of directory is not taken as sure.
		{"sleep 1 & cd {W} && git commit -m x", r.lead, true},
		{"sleep 1 & cd {W} && git commit -m x", r.tree, false},
		// a place that does not resolve is the caller's tree, and the lead's when that does not resolve
		{`git -C "$NOT_SET" commit`, r.lead, true},
		{`git -C "$NOT_SET" commit`, r.tree, false},
		{"cd {W}/none && git commit", r.lead, true},
		{"cd {W}/none && git commit", r.tree, false},
		{"git -C {L}/none commit", r.tree, false},
		{"git -C {L}/none commit", third, true},
		{"git commit", third, true},
		{"git commit", "", true},
		{"git commit", "sub", true},
		{"cd {W} && git commit", "", false},
		{"git commit --dry-run", r.lead, false},
		{"git status", r.lead, false},
	} {
		command := fill.Replace(c.command)
		if got := r.first(command, c.cwd); got != c.deny {
			t.Errorf("%q from the lead's tree %v: the first reading alone says %v, want %v", c.command, c.cwd == r.lead, got, c.deny)
		}
		if got := r.ask(command, c.cwd, ""); (got != "") != c.deny {
			t.Errorf("%q in %s: refused %v, want %v", c.command, strings.Replace(strings.Replace(c.cwd, r.tree, "{W}", 1), r.lead, "{L}", 1), got != "", c.deny)
		}
	}
}

// A repository named by the environment is not the one asked about, and no question goes on without an end.
func TestShcmdCommitInheritedRepository(t *testing.T) {
	r := newShcmdCommitAsked(t, shcmdCommitBusy)
	run := r.w.Run
	elsewhere := basetest.EmptyAt(t, r.w, shcmdCommitDir(t))
	pointed, asked := elsewhere, 0
	r.w.Run = func(c base.Cmd) base.Out {
		asked++
		if c.Timeout != 10*time.Second || c.Dir == "" {
			t.Errorf("git started with %v in %q", c.Timeout, c.Dir)
		}
		for name, value := range map[string]string{"GIT_DIR": pointed + "/.git", "GIT_WORK_TREE": pointed, "GIT_COMMON_DIR": pointed + "/.git"} {
			if !slices.Contains(c.Unset, name) {
				c.Env = append(c.Env, name+"="+value)
			}
		}
		return run(c)
	}
	for _, pointed = range []string{elsewhere, r.lead, r.tree} {
		if r.ask("git commit", r.lead, "") == "" {
			t.Errorf("GIT_DIR in %s: a commit in the lead tree passes", pointed)
		}
		if got := r.ask("git commit", r.tree, ""); got != "" {
			t.Errorf("GIT_DIR in %s: a commit in the other tree: %s", pointed, got)
		}
	}
	if asked == 0 {
		t.Error("git was not asked")
	}
	// git that gives no answer in its time refuses the call
	r.w.Run = func(base.Cmd) base.Out { return base.Out{Err: base.ErrTimeout} }
	if r.ask("git commit", r.tree, "") == "" {
		t.Error("git timed out and the commit passes")
	}
	// git that gives no answer about the target alone refuses it as well: the directory is there
	r.w.Run = func(c base.Cmd) base.Out {
		if c.Dir == filepath.Join(r.lead, "sub") {
			return base.Out{Err: base.ErrTimeout}
		}
		return run(c)
	}
	if r.ask("git -C "+r.lead+"/sub commit", r.tree, "") == "" {
		t.Error("git timed out on the target and the commit passes")
	}
	if got := r.ask("git commit", r.tree, ""); got != "" {
		t.Errorf("another directory answered: %s", got)
	}
	// more places than are asked about
	r.w.Run = run
	var line strings.Builder
	for i := 0; i < 100; i++ {
		d := filepath.Join(r.tree, "d", strings.Repeat("x", i+1))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		line.WriteString("git -C " + d + " commit; ")
	}
	if r.ask(line.String(), r.tree, "") == "" {
		t.Error("past the bound on questions the commit passes")
	}
}

// A segment is found where it stands and at no later copy of its text, and what stands behind the parts among its
// words is read however many there are.
func TestShcmdCommitStandsWhereItIsWritten(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	fill := strings.NewReplacer("{L}", r.lead, "{W}", r.tree)
	parts := func(n int) string { return strings.Repeat("$(date) ", n) }
	for _, c := range []struct {
		command, cwd string
		deny         bool
	}{
		// a message that repeats a command given with -c, and the change of directory on a line of its own
		{"bash -c \"echo \\\"a\\\"\" & cd {W} && git commit -m 'echo \"a\"\ncd {W}'", r.lead, true},
		{"bash -c \"echo \\\"a\\\"\" & cd {W} && git commit -m 'echo \"a\" &\ncd {W}'", r.lead, true},
		{"sh -c \"a \\\"b\\\"\" & cd {W} && git commit -F - <<'EOF'\na \"b\"\ncd {W}\nEOF", r.lead, true},
		{"bash -c \"a \\$b\" & cd {W} && git commit -m 'a $b\ncd {W}'", r.lead, true},
		{"bash -c \"a \\$b $d \\\"e\\\"\" & cd {W} && git commit -m 'a $b $d \"e\"\ncd {W}'", r.lead, true},
		{"sh -c \"a \\`b\\`\" & cd {W} && git commit -m 'a `b`\ncd {W}'", r.lead, true},
		{"bash -c 'echo '\\''a'\\''' & cd {W} && git commit -m \"echo 'a'\ncd {W}\"", r.lead, true},
		{"bash -c \"echo a\\\nb\" & cd {W} && git commit -m 'echo ab\ncd {W}'", r.lead, true},
		{"bash -c $'echo \\x61' & cd {W} && git commit -m 'echo a\ncd {W}'", r.lead, true},
		{"bash -c \"a \\\"b\\\"\" &\ncd {W} && git commit -m x", r.lead, false},
		// parentheses that group nothing, counted from the same place
		{"bash -c \"echo \\\"a\\\"\"; echo \\(; cd {W}; echo \\); git commit -m 'echo \"a\"'", r.lead, true},
		{"bash -c \"echo \\\"a\\\"\"; : # (\ncd {W}; : # )\ngit commit -m 'echo \"a\"'", r.lead, true},
		{"bash -c \"echo $\"a\" & cd {W} && git commit -m 'echo a\ncd {W}'", r.lead, true},
		{"bash -c 'echo '$\"a b\" & cd {W} && git commit -m 'echo a b\ncd {W}'", r.lead, true},
		{"bash -c 'echo \\'\"\n1\" & cd {W} && git commit -m 'echo 1\ncd {W}'", r.lead, true},
		{"bash -c \"echo \\\\\"'\n1' & cd {W} && git commit -m 'echo 1\ncd {W}'", r.lead, true},
		{"bash -c bash\\ -c\\ $\\'echo\\ \\\\x61\\' & cd {W} && git commit -m 'echo a\ncd {W}'", r.lead, true},
		{"bash -c \"echo $\"a\"; echo \\(; cd {W}; echo \\); git commit -m 'echo a'", r.lead, true},
		{"flock f bash -c 'echo a' $(zz) & cd {W} && git commit -m 'echo a\ncd {W}'", r.lead, true},
		{"xargs sh -c 'echo a' `b` & cd {W} && git commit -m 'echo a\ncd {W}'", r.lead, true},
		{"su me -c 'echo a' > $(b) & cd {W} && git commit -m 'echo a\ncd {W}'", r.lead, true},
		{"find . -exec sh -c 'rm x' <(b) \\; & cd {W} && git commit -F - <<'EOF'\nrm x\ncd {W}\nEOF", r.lead, true},
		{"echo 'echo (; cd {W}'; echo \\(; cd {W}; echo \\); git commit -m x", r.lead, true},
		{"echo \"echo (; cd {W}\"; echo \\(; cd {W}; echo \\); git commit -m x", r.lead, true},
		{"bash -c $'echo (; cd {W}'; echo \\(; cd {W}; echo \\); git commit -m x", r.lead, true},
		{"sleep 1 & \\\ncd {W} && git commit", r.lead, true},
		{"(cd {W} && ls); cd {W} && git commit", r.lead, false},
		{"x=$(cd sub && pwd); cd {W} && git commit -m 'a (b'", r.lead, false},
		{"cd {W} && git commit -m x # done :)", r.lead, false},
		{"npm start &\ncd {W}\ngit add -A && git commit -m 'npm start &\ncd {W}'", r.lead, false},
		{"echo '" + strings.Repeat(`"`, 200) + "'; f() { :; cd {W}; }; git commit", r.lead, true},
		{"echo '" + strings.Repeat(`"`, 200) + "'; cd {W}; git commit", r.lead, false},
		{"cd {W} && git \\\ncommit -m 'git commit'", r.lead, false},
		{"echo \\(; cd {W}; X=git\\) git commit -m x", r.lead, true},
		{"X=git\\( cd {W}; echo \\); git commit -m x", r.lead, true},
		{"cd {W}; echo git \\) git commit -m x", r.lead, true},
		{"echo \\(; cd {W}; echo \\); g\"it\" commit -m x", r.lead, true},
		{"echo \\(; cd {W}; echo \\); bash <<'E'\ngit commit\nE", r.lead, true},
		{"(cd {W}); flock f -c 'echo \\); git commit -m x'", r.lead, true},
		{"echo \\(; cd {W}; flock f -c 'echo \\); git commit -m x'", r.lead, true},
		{"echo \\(; cd {W}; eval 'git commit -m x'; echo \\)", r.lead, false},
		{"sleep 1 & { cd {W}; git commit; }", r.lead, true},
		{"true || { cd {W}; }; git commit", r.lead, true},
		{"true && { cd {W}; git commit; }", r.lead, false},
		{"cat > m <<'gitmsg'\nx\ngitmsg\ncd {W} && git commit -F m", r.lead, false},
		{"echo \\(; cd {W}; echo \\); git commit -m 'a\x02'", r.lead, true},
		{"sleep $(zz) & { cd {W}; git commit; }", r.lead, true},
		{"bash -c 'echo a' & { cd {W}; git commit; }", r.lead, true},
		{"(a) & { cd {W}; git commit; }", r.lead, true},
		{"for i in 1; do a; done & { cd {W}; git commit; }", r.lead, true},
		{"[ -n \"$(ls)\" ] || { cd {W}; }; git commit", r.lead, true},
		{"a | { cd {W}; }; git commit", r.lead, true},
		{"cd {W}; $(git a \\))/git commit -m x", r.lead, true},
		{"(cd {W} && xargs -n1 sh -c 'git commit -m x')", r.lead, false},
		{"(cd {W} && xargs -n1 sh -c 'ls; git commit -m x')", r.lead, false},
		{"(cd {W} && xargs -n1 sh -c 'ls'); git commit -m x", r.lead, true},
		{"(cd {W} && xargs -n1 sh -c ''); (bash -c 'git commit -m x')", r.lead, true},
		{"(cd {W} && xargs -n1 sh -c 'cd {L}; ls'); (bash -c 'git commit -m x')", r.lead, true},
		{"(cd {W} && xargs -n1 sh -c 'ls'); bash -c 'git commit -m x'", r.lead, true},
		{"(cd {W} && env $(cat .env) git commit -m x)", r.lead, false},
		{"cd {W} || { git commit; }", r.lead, true},
		{"f() { :; }; cd {W}; git commit", r.lead, false},
		{"function f { :; }\ncd {W}; git commit", r.lead, false},
		{"f() { if a; then { b; }; fi; }; g() { :; }; cd {W}; git commit", r.lead, false},
		{"f() { :; cd {W}; }; git commit", r.lead, true},
		{"f() { { a; }; cd {W}; }; git commit", r.lead, true},
		{"f() { echo } ; cd {W}; }; git commit", r.lead, true},
		{"f() ( :; cd {W} ); git commit", r.lead, true},
		{"cd() { :; }; cd {W}; git commit", r.lead, true},
		{"function cd { :; }; cd {W}; git commit", r.lead, true},
		{"'cd'() { :; }; cd {W}; git commit", r.lead, true},
		{"f() { :; }; g() { :; cd {W}; }; git commit", r.lead, true},
		{"a; bash -c 'cd {W}; git commit'", r.lead, false},
		{"a &\nbash -c 'cd {W}; git commit'", r.lead, false},
		{"(cd {W}; (cd {L}; ls); git commit)", r.lead, false},
		{"cd {W} && git -C {L} commit", r.lead, true},
		{"cd {L} && git -C {W} commit", r.lead, false},
		{"cd {L} && git commit --dry-run", r.lead, false},
		{"{\ncd {W}\ngit commit\n}", r.lead, false},
		{"a && {\n  ! cd {W}\n  git commit\n}", r.lead, false},
		{"{\ncd {L}\ngit commit\n}", r.lead, true},
		{"{\ncd \\\n{W}\ngit commit\n}", r.lead, true},
		{"git -C \"a/b -C {W}\" commit -m x", r.tree, false},
		{"cat <<'EOF' ; cd {W} ; git commit -m m\nEOF\n", r.lead, false},
		{"echo \\'; cd {W}; git commit -m x", r.lead, false},
		{"{ # build\ncd {W}\ngit commit -m x\n}", r.lead, false},
		{"{ # build\n# {W}\ncd {L}\ngit commit -m x\n}", r.lead, true},
		{"cd a/b\r\ngit -C {L} commit -m x\r\n", r.tree, true},
		{"cd a/b\r\ngit -C {L} status\r\n", r.tree, false},
		{"cd {W} & git commit\r", r.lead, true},
		{"x=\"$(git commit\r\n)\"", r.lead, true},
		{"cd {W}; git commit\r", r.lead, false},
		// a second reading that comes out shorter, or a text with the mark in it, places nothing
		{"cd {W}; cat <<cd\nx\ncd\ngit commit", r.lead, true},
		{"cd {W}; cat <<E\nx\nE\ngit commit", r.lead, false},
		{"cd {W}<<E\ngit commit -m x\x02", r.lead, true},
		// a segment written with other quotes than its text has no known start or end
		{"bash -c \"a & A=\\\"x\\\" cd {W}; git commit\"", r.lead, true},
		{"bash -c \"A=\\\"x\\\" cd {W}; git commit\"", r.lead, false},
		{"bash -c \"(cd {W}; flock f -c '\\\"git\\\" commit')\"", r.lead, true},
		{"cd {W}; cd sub && cd() { fi; X=git f() { eval git commit -m x", r.lead, true},
		// the last number of a program's word is its own
		{"a; cd {W}; $(git a \\))/git commit", r.lead, true},
		// a group ends with the text it gives a program, and what is handed in was made in front of the text
		{"eval \"(cd {L} && xargs sh -c 'ls')\"; git commit", r.tree, false},
		{"eval \"cd {L}\"; git commit", r.tree, true},
		{"(cd {W}; xargs sh -c \" # c\ngit commit\")", r.lead, true}, // stricter on purpose: the text is not told apart from its comment, so its place is not sure
		{"cd {W}; echo cd() { git commit -m x", r.lead, true},
		// a NUL is dropped before a shell reads the command
		{"git -C {L}\x00 commit", r.tree, true},
		{"git -C \x00{L} commit", r.tree, true},
		{"cd {L}\x00 && git commit", r.tree, true},
		{"git com\x00mit", r.lead, true},
		{"git\x00 commit", r.tree, false},
		{strings.Repeat("eval ", 12) + "\"git com\x00mit\"", r.lead, true},
		// many parts among the words are no text inside a text
		{"echo " + parts(9) + "commits", r.lead, false},
		{"echo " + parts(30) + "commits", r.tree, false},
		{"paste " + strings.Repeat("<(cut -f1 a) ", 9) + "> commit.tsv", r.lead, false},
		{"echo $A $B $C $D $E $F $G $H $I $J commits", r.lead, false},
		{"$A $B $C $D $E $F $G $H $I $J commits", r.lead, false},
		{"cat " + strings.Repeat("$(date).txt ", 10) + "> commit.txt", r.lead, false},
		{"foo " + parts(12) + "git commit", r.lead, true},
		{"foo " + parts(12) + "git commit", r.tree, false},
	} {
		if got := r.first(fill.Replace(c.command), c.cwd); got != c.deny {
			t.Errorf("%q from the lead's tree %v: the first reading alone says %v, want %v", c.command, c.cwd == r.lead, got, c.deny)
		}
		if got := r.ask(fill.Replace(c.command), c.cwd, ""); (got != "") != c.deny {
			t.Errorf("%q from the lead's tree %v: refused %v, want %v", c.command, c.cwd == r.lead, got != "", c.deny)
		}
	}
}

// A row that is in flight to some locales only holds a commit like any other, but for the teammate whose own it is.
func TestShcmdCommitRowsOfEitherLocale(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t)
	odd := "dev-1 | dev | a.md | t | in-flight\u00a0(retrying)"
	for _, c := range []struct {
		rows   []string
		caller string
		deny   bool
	}{
		{[]string{odd}, "", true},
		{[]string{odd}, "dev-1", false},
		{[]string{odd}, "dev-2", true},
		{[]string{"dev-2 | dev | a.md | t | in-flight", odd}, "dev-2", true},
		{[]string{"dev-2 | dev | a.md | t | in-flight"}, "dev-2", false},
		{[]string{"| dev-1 | dispatched-at | in-flight |"}, "", true},
		{[]string{"dev-1 | dispatched-at | in-flight"}, "", false}, // no bar in front, and not as long as the header
		{[]string{"dev-1 | dev | a.md | t | delivered\u00a0in-flight"}, "", false},
	} {
		r.table(c.rows...)
		if got := r.ask("git commit -m x", r.lead, c.caller); (got != "") != c.deny {
			t.Errorf("rows %q, caller %q: refused %v, want %v", c.rows, c.caller, got != "", c.deny)
		}
	}
}

// A home directory that is not set, and a caller's directory with a line end in its name, name no place the
// guard knows; the name behind -C that reads "commit" is taken for the verb.
func TestShcmdCommitUnnamedPlaces(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	odd := filepath.Join(r.tree, shcmdCommitOdd)
	if err := os.MkdirAll(odd, 0o755); err != nil {
		t.Fatal(err)
	}
	basetest.EmptyAt(t, r.w, r.lead+"/commit") // another repository, named as the verb is
	for _, c := range []struct {
		command, cwd, home string
		deny               bool
	}{
		{"cd ~; git commit -m x", r.tree, "", true},
		{"cd ~; git commit -m x", r.lead, r.tree, false},
		{"cd ~/sub && git commit -m x", r.lead, r.tree, false},
		{"cd ~/sub && git commit -m x", r.tree, r.lead, true},
		{"git commit -m x", odd, r.tree, true},
		{"git commit -m x", filepath.Join(r.tree, "sub"), r.tree, false},
		{"git status", odd, r.tree, false},
		{"git -C commit commit -m x", r.lead, r.tree, true},
		{"git -C ./commit commit -m x", r.lead, r.tree, false},
	} {
		r.c.SetEnv("HOME", c.home)
		if got := r.ask(c.command, c.cwd, ""); (got != "") != c.deny {
			t.Errorf("%q in %q, home %q: refused %v, want %v", c.command, c.cwd, c.home, got != "", c.deny)
		}
	}
}

// shcmdCommitShutFS has one name whose Stat the system refuses.
type shcmdCommitShutFS struct {
	base.FS
	at string
}

func (f shcmdCommitShutFS) Stat(path string) (base.Info, error) {
	if path == f.at {
		return base.Info{}, fs.ErrPermission
	}
	return f.FS.Stat(path)
}

// A target that is not there, or lies behind a plain file, is judged as the caller's tree. One the system will not
// resolve for another reason is refused, and so is a call for which git fails for a reason of its own.
func TestShcmdCommitErrorsAreRefused(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitAsked(t, shcmdCommitBusy)
	shcmdCommitPut(t, filepath.Join(r.plain, "file"), "x")
	if err := os.Symlink("loop", filepath.Join(r.plain, "loop")); err != nil {
		t.Fatal(err)
	}
	shut := filepath.Join(r.plain, "shut")
	if err := os.MkdirAll(filepath.Join(shut, "in"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	for at, deny := range map[string]bool{"none": false, "none/in": false, "file": false, "file/in": false, strings.Repeat("n", 300): false, "loop": true, "loop/in": true, "shut/in": true} {
		for _, command := range []string{"git -C " + r.plain + "/" + at + " commit", "cd " + r.plain + "/" + at + " && git commit"} {
			if got := r.ask(command, r.tree, ""); (got != "") != deny {
				t.Errorf("%s: refused %v, want %v", strings.ReplaceAll(command, r.plain, "{P}"), got != "", deny)
			}
		}
	}
	system := r.w.FS
	r.w.FS = shcmdCommitShutFS{system, r.plain}
	if got := r.ask("git -C "+r.plain+" commit", r.tree, ""); got == "" {
		t.Error("a directory the system will not describe passes")
	}
	r.w.FS = system
	run := r.w.Run
	for _, dir := range []string{r.lead, filepath.Join(r.tree, "sub")} {
		for said, deny := range map[string]bool{"fatal: not a git repository (or any of the parent directories): .git\n": false,
			"fatal: this operation must be run in a work tree\n": false, "fatal: detected dubious ownership in repository\n": true,
			"fatal: not a git repository: /gone/worktrees/x\n": true, "": true} {
			r.w.Run = func(c base.Cmd) base.Out {
				if !slices.Contains(c.Env, "LC_ALL=C") {
					t.Error("git may answer in another language")
				}
				if c.Dir == dir {
					return base.Out{Exit: 128, Stderr: []byte(said)}
				}
				return run(c)
			}
			if got := r.ask("git -C sub commit", r.tree, ""); (got != "") != deny {
				t.Errorf("git says %q in %s: refused %v, want %v", said, filepath.Base(dir), got != "", deny)
			}
		}
	}
}

func TestShcmdCommitNoTree(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitAsked(t, shcmdCommitBusy)
	if err := os.RemoveAll(filepath.Join(r.lead, ".git")); err != nil {
		t.Fatal(err)
	}
	if got := r.ask("git commit", r.lead, ""); got != "" {
		t.Errorf("a project in no working tree: %s", got)
	}
	r = newShcmdCommitRig(t, shcmdCommitBusy)
	if err := os.Remove(record.InflightSnapshotPath(r.w)); err != nil {
		t.Fatal(err)
	}
	r.dispatch("toolu_1", "a1", "ann")
	if got := r.ask("git commit", r.lead, ""); got != "" {
		t.Errorf("a project with no snapshot: %s", got)
	}
	if err := os.Mkdir(record.InflightSnapshotPath(r.w), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := r.ask("git commit", r.lead, ""); !strings.Contains(got, "the snapshot cannot be read") {
		t.Errorf("a snapshot that cannot be read: %q", got)
	}
}

func TestShcmdCommitSession(t *testing.T) {
	basetest.Beside(t)
	typed := func(skill string) string {
		b, _ := json.Marshal("<command-message>" + skill + "</command-message>\n<command-name>/" + skill + "</command-name>")
		text := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(string(b))
		return `{"type":"user","message":{"role":"user","content":` + text + `}}`
	}
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	refused := func(label string, want bool) {
		t.Helper()
		if got := r.ask("git commit", r.lead, ""); (got != "") != want {
			t.Errorf("%s: refused %v, want %v", label, got != "", want)
		}
	}
	refused("no marker", true)
	r.say(typed(steer.SkillPipeline))
	refused("the pipeline's session", true)
	r.say(typed(steer.SkillUpdater))
	refused("the updater's session", false)
	r.say(`{"type":"assistant","message":{"content":[{"type":"text","text":"the updater ran"}]}}`)
	refused("the updater's session, later", false)
	r.say(typed(steer.SkillPipeline))
	refused("the pipeline's session after the updater's", true)
	r.say("\xff" + typed(steer.SkillUpdater))
	refused("the updater's marker behind a bad byte", true)
	r.say(typed(steer.SkillUpdater))
	r.table()
	r.dispatch("toolu_1", "a1", "ann")
	refused("the updater's session with a teammate", false)

	if err := os.Chmod(r.transcript, 0); err != nil {
		t.Fatal(err)
	}
	if got := r.ask("git commit", r.lead, ""); !strings.Contains(got, "could not be read whole") {
		t.Errorf("a transcript that cannot be read: %q", got)
	}
	// A session with no transcript has no dispatch to read: the table alone is judged, and that is said.
	r.transcript = filepath.Join(r.plain, "none.jsonl")
	refused("no transcript, nobody in the table", false)
	if !strings.Contains(r.c.Stderr(), "no session transcript") {
		t.Errorf("standard error: %q", r.c.Stderr())
	}
	r.table(shcmdCommitBusy)
	refused("no transcript, a row in flight", true)
	r.transcript = ""
	refused("no transcript path, a row in flight", true)
}

// shcmdCommitOrigin puts the real harness-origin declaration into the World and gives its notification's tag.
func shcmdCommitOrigin(t *testing.T, w base.World) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		for _, rel := range []string{"core/schemas", ".claude/schemas"} {
			data, err := os.ReadFile(filepath.Join(d, rel, "harness-origin.json"))
			if err != nil {
				continue
			}
			p, err := record.StatefileOriginPath(w)
			if err != nil {
				p, _ = record.OursPath(w, "core/schemas/harness-origin.json")
			}
			shcmdCommitPut(t, p, string(data))
			o, err := record.StatefileOriginRead(w)
			if err != nil {
				t.Fatal(err)
			}
			tag, ok := o.NotificationTag()
			if !ok {
				t.Fatal("the declaration names no notification")
			}
			return tag
		}
		if d == filepath.Dir(d) {
			t.Fatal("the declaration is in neither layout above the test")
		}
	}
}

func TestShcmdCommitLive(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t)
	refused := func(label, agent string, want bool) string {
		t.Helper()
		got := r.ask("git commit", r.lead, agent)
		if (got != "") != want {
			t.Errorf("%s: refused %v, want %v\n%s", label, got != "", want, got)
		}
		return got
	}
	refused("nobody was dispatched", "", false)
	r.dispatch("toolu_1", "a1", "ann")
	refused("a dispatch no row names", "", true)
	refused("the teammate itself, by its dispatch", "a1", false)
	refused("a teammate that is not known", "zz", true)
	r.table("ann toolu_1 | dev | a.md | t | in-flight")
	refused("its row in flight", "", true)
	refused("the teammate itself, by its row's dispatch id", "a1", false)
	r.table("ann toolu_1 | dev | a.md | t | delivered-reachable")
	refused("its row delivered", "", false)
	r.table()
	r.dispatch("toolu_2", "a2", "bob")
	if got := refused("one teammate while another writes", "a1", true); !strings.Contains(got, "toolu_2") || strings.Contains(got, "toolu_1") || !strings.Contains(got, "Do not retry") {
		t.Errorf("%s", got)
	}

	// a completed notification closes a dispatch, once the declaration that names it can be read
	tag := shcmdCommitOriginTag
	note := func(id string) {
		body := tag + ">\n<tool-use-id>" + id + "</tool-use-id>\n<status>completed</status>\n</" + tag[1:] + ">"
		b, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": body}})
		r.say(string(b))
	}
	note("toolu_1")
	if got := refused("no declaration to read", "", true); !strings.Contains(got, "toolu_1") {
		t.Errorf("a notification counted with no declaration: %s", got)
	}
	if real := shcmdCommitOrigin(t, r.w); real != tag {
		t.Fatalf("the declaration's tag is %q", real)
	}
	if got := refused("one completed, one live", "", true); strings.Contains(got, "toolu_1") || !strings.Contains(got, "toolu_2") {
		t.Errorf("%s", got)
	}
	// so does a stop record
	if err := record.SpawnStoppedAppend(r.w, record.SpawnStoppedRow{ToolUseID: "toolu_2", AgentID: "a2"}); err != nil {
		t.Fatal(err)
	}
	refused("both have ended", "", false)

	// ledgers that cannot say
	r.dispatch("toolu_3", "a3", "cat")
	ledger := record.SpawnLedgerPath(r.w)
	good, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(good), "\n")
	shcmdCommitPut(t, ledger, strings.Join(lines[:2], "")+"{torn\n")
	if got := refused("its ledger line is damaged", "", true); !strings.Contains(got, "1 damaged line(s) in "+ledger) || !strings.Contains(got, "What clears the reading") {
		t.Errorf("%s", got)
	}
	if err := os.Remove(ledger); err != nil {
		t.Fatal(err)
	}
	refused("no ledger: the dispatch counts", "", true)
	r.table("cat toolu_3 | dev | a.md | t | stopped")
	refused("no ledger: a row clears it", "", false)
	if err := os.Mkdir(ledger, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := refused("a ledger that cannot be read", "", true); !strings.Contains(got, "cannot be told") {
		t.Errorf("%s", got)
	}
}

// The notification's opening, built from parts; TestShcmdCommitLive holds it to the declaration's.
const shcmdCommitOriginTag = "<" + "task" + "-notification"

// Every command a refusal prints for the lead is run through the verb it names, and then the commit passes.
func TestShcmdCommitRemediesClear(t *testing.T) {
	for name, rows := range map[string][]string{
		"an open dispatch":                  nil,
		"its row in flight, by name alone":  {"ann | dev | a.md | 2030-01-02T03:04:05Z | in-flight"},
		"its row delivered, by name alone":  {"ann | dev | a.md | 2030-01-02T03:04:05Z | delivered-reachable"},
		"its row in flight, by agent id":    {"a1b2c3d4e5 | dev | a.md | 2030-01-02T03:04:05Z | in-flight"},
		"another teammate's row beside it":  {"bob | dev | b.md | 2030-01-02T03:04:05Z | in-flight, since then"},
		"its row in flight, by dispatch id": {"ann toolu_1 | dev | a.md | 2030-01-02T03:04:05Z | in-flight"},
	} {
		r := newShcmdCommitRig(t, rows...)
		r.dispatch("toolu_1", "a1b2c3d4e5", "ann")
		reason := r.ask("git commit", r.lead, "")
		if reason == "" {
			t.Errorf("%s: not refused", name)
			continue
		}
		ran := 0
		_, clears, _ := strings.Cut(reason, "What clears each one:")
		for _, line := range strings.Split(clears, "\n") {
			parts := strings.Split(line, "`")
			if !strings.HasPrefix(line, "  - `") || len(parts) < 4 {
				continue
			}
			segs := FrameShell(parts[3]).Segs
			if len(segs) != 1 {
				t.Fatalf("%s: %q is not one command", name, parts[3])
			}
			args, ok := shcmdVerb(segs[0], record.SnapshotUpdateVerb)
			if !ok {
				t.Fatalf("%s: %q does not run the snapshot verb", name, parts[3])
			}
			var words []string
			for _, a := range args {
				words = append(words, a.Text)
			}
			if res := base.Call(r.w, record.SnapshotUpdateVerb, words...); res.Exit != 0 {
				t.Errorf("%s: %q: exit %d %s", name, parts[3], res.Exit, res.PrintedErr)
			}
			ran++
		}
		if ran == 0 {
			t.Errorf("%s: no command in %s", name, reason)
		}
		if got := r.ask("git commit", r.lead, ""); got != "" {
			t.Errorf("%s: the remedies ran and the commit is refused: %s", name, got)
		}
	}
	w, _ := basetest.World(t)
	for _, op := range []string{shcmdCommitRowAdd, shcmdCommitRowReplace, shcmdCommitRowStatus} {
		if res := base.Call(w, record.SnapshotUpdateVerb, "--help", op); res.Exit != 0 || !strings.Contains(string(res.Printed), op) {
			t.Errorf("the snapshot verb has no %s: %+v", op, res)
		}
	}
}

// The row is the one the table runs for a Bash call, and a call that is no command is not judged.
func TestShcmdCommitAttached(t *testing.T) {
	if frameFuncOf(Row{Check: "commit-inflight-guard", Event: evPre, Phase: 1}) == nil {
		t.Error("the row has no function")
	}
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	for _, in := range []string{"", "{}", `{"command":1}`, `[]`, `{"command":"ls"}`} {
		if ans := shcmdCommitRow(r.w, Payload{Event: evPre, Cwd: r.lead, ToolInput: json.RawMessage(in)}); ans.Deny != "" {
			t.Errorf("%q: %s", in, ans.Deny)
		}
	}
	// a lone surrogate behind the command does not hide it
	if ans := shcmdCommitRow(r.w, Payload{Event: evPre, Cwd: r.lead, ToolInput: json.RawMessage(`{"command":"git commit -m x \ud800"}`)}); ans.Deny == "" {
		t.Error("a lone surrogate hides the commit")
	}
}

// The git the guard asks keeps the configuration the caller's environment carries: in a tree git answers
// about only with that configuration, a commit into the lead tree is still refused.
func TestShcmdCommitKeepsTheCallersGitConfiguration(t *testing.T) {
	r := newShcmdCommitAsked(t, shcmdCommitBusy)
	run := r.w.Run
	answered := 0
	r.w.Run = func(c base.Cmd) base.Out {
		c.Env = append(c.Env, "GIT_TEST_ASSUME_DIFFERENT_OWNER=1")
		for _, v := range []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.directory", "GIT_CONFIG_VALUE_0=*"} {
			if !slices.Contains(c.Unset, v[:strings.IndexByte(v, '=')]) {
				c.Env = append(c.Env, v)
			}
		}
		out := run(c)
		if out.Exit == 0 {
			answered++
		}
		return out
	}
	if r.ask("git commit -m x", r.lead, "") == "" {
		t.Errorf("a commit in the lead tree passes when git answers only with the caller's configuration")
	}
	if got := r.ask("git commit -m x", r.tree, ""); got != "" {
		t.Errorf("a commit in the other tree: %s", got)
	}
	if answered == 0 {
		t.Errorf("git answered nothing: the test saw no tree")
	}
}

// A first word the shell expands may come out empty or be a program that runs the rest: either way the words
// behind it are read as a command, a redirection written against it included.
func TestShcmdCommitExpandedFirstWord(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	fill := strings.NewReplacer("{L}", r.lead, "{W}", r.tree)
	for _, c := range []struct {
		command, cwd string
		deny         bool
	}{
		{"$X>/dev/null git commit -m x", r.lead, true},
		{"$(true)>/dev/null git commit -m x", r.lead, true},
		{"$X<<<a git commit", r.lead, true},
		{"`true`>f git commit", r.lead, true},
		{"${X}>f git commit", r.lead, true},
		{"$X&>f git commit", r.lead, true},
		{"$X<f git commit", r.lead, true},
		{"nohup $X>f git commit", r.lead, true},
		{"$SUDO>>log git commit -am x", r.lead, true},
		{"$X>f git -C {L} commit", r.tree, true},
		{"$X<(true) git commit", r.lead, true},
		{"$X>(cat) git commit", r.lead, true},
		{"$HOME/bin/retry git commit -m x", r.lead, true},
		{"tools/$X/retry git commit -m x", r.lead, true},
		{"$X/foo git commit", r.lead, true},
		{"$X-w git commit", r.lead, true},
		{"${X:-\"}\"} git commit", r.lead, true},
		{"A=$(b $X c) $X git commit", r.lead, true},
		{"A=\"b $X c\" $X git commit", r.lead, true},
		{"\"$X$Y\"git commit", r.lead, true},
		{"$@ git commit", r.lead, true},
		{"\"$@\" git commit", r.lead, true},
		{"\"$HOME/bin/retry\" git commit -m x", r.lead, true},
		{"\"$X\"/r<(true) git commit -m x", r.lead, true},
		{"A=\"$X>y\" $X>f git commit", r.lead, true},
		{"> $Xa $X git commit", r.lead, true},
		{"A=\"$X y\" $X>f git commit", r.lead, true},
		{"> \"$X\"a \"$X\" git commit", r.lead, true},
		{"$@git commit -m x", r.lead, true},
		{"$1git commit -m x", r.lead, true},
		// What stands behind a command or process substitution among the words is read too.
		{"foo<(true) git commit -m x", r.lead, true},
		{"foo <(a) <(b) git commit", r.lead, true},
		{"foo >(cat) git -C {L} commit", r.tree, true},
		{"foo <(true) cd {L} && git commit", r.tree, true},
		{"foo a$(true) git commit", r.lead, true},
		{"foo <(true) git commit", r.tree, false},
		{"diff <(git show a) <(git show b)", r.lead, false},
		{"echo " + strings.Repeat("$(date) ", 40) + "&& git status", r.lead, false},
		{"echo " + strings.Repeat("$(date) ", 40) + "git commit", r.lead, true},
		{"git log $(git rev-parse commit) commit", r.lead, false},
		{"git commit -m \"$(cat f)\" --dry-run", r.lead, false},
		{"$HOME/bin/retry git commit -m x", r.tree, false},
		{"$X>f git commit", r.tree, false},
		{"$HOME/bin/retry git status", r.lead, false},
		{"$HOME/bin/git status", r.lead, false},
		{"$X>f ls", r.lead, false},
	} {
		if got := r.first(fill.Replace(c.command), c.cwd); got != c.deny {
			t.Errorf("%q from the lead's tree %v: the first reading alone says %v, want %v", c.command, c.cwd == r.lead, got, c.deny)
		}
		if got := r.ask(fill.Replace(c.command), c.cwd, ""); (got != "") != c.deny {
			t.Errorf("%q in %s: refused %v, want %v", c.command, fill.Replace(c.cwd), got != "", c.deny)
		}
	}
}

// More changes of directory than are kept, in a text read inside another, leave a place that is not placed in
// the text around it too.
func TestShcmdCommitManyMovesInsideAText(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	fill := strings.NewReplacer("{L}", r.lead, "{W}", r.tree)
	for _, c := range []struct {
		command string
		deny    bool
	}{
		{"cd {W}; " + strings.Repeat("cd .; ", 63) + "eval 'cd {L}'; git commit", true},
		{"cd {W}\n" + strings.Repeat("cd .\n", 63) + "eval 'cd {L}'\ngit commit", true},
		{"cd {W}; " + strings.Repeat("cd .; ", 20) + "eval 'cd {L}'; git commit", true},
		{"cd {W}; " + strings.Repeat("cd .; ", 20) + "eval 'cd .'; git commit", false},
	} {
		if got := r.first(fill.Replace(c.command), r.tree); got != c.deny {
			t.Errorf("%q: the first reading alone says %v, want %v", c.command, got, c.deny)
		}
		if got := r.ask(fill.Replace(c.command), r.tree, ""); (got != "") != c.deny {
			t.Errorf("%.60q: refused %v, want %v", c.command, got != "", c.deny)
		}
	}
}

// A change of directory behind a command left running is the shell's only when it is itself on a line of its
// own: a copy of its text that stands in quotes on one says nothing about it.
func TestShcmdCommitOwnLineIsItsOwn(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	fill := strings.NewReplacer("{L}", r.lead, "{W}", r.tree)
	for _, c := range []struct {
		command string
		deny    bool
	}{
		{"echo \"x\ncd {W}\" & cd {W} && git commit", true},
		{"sleep 1 &\n \tcd {W} && git commit", false},
		{strings.Repeat("(a &\ncd b\n)\n", 5) + "sleep 1 &\ncd {W} && git commit", false},
		{strings.Repeat("(a &\ncd b\n)\n", 65) + "sleep 1 &\ncd {W} && git commit", false},
	} {
		if got := r.first(fill.Replace(c.command), r.lead); got != c.deny {
			t.Errorf("%q: the first reading alone says %v, want %v", c.command, got, c.deny)
		}
		if got := r.ask(fill.Replace(c.command), r.lead, ""); (got != "") != c.deny {
			t.Errorf("%q: refused %v, want %v", c.command, got != "", c.deny)
		}
	}
}

// A long run of options or of blank lines is read whole: the commit behind it, or around it, is judged by where
// it goes, and both readings find it there.
func TestShcmdCommitLongRunsAreReadWhole(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	options := "git " + strings.Repeat("-c ", 40) + "x; git -C {T} commit -m x"
	blanks := "git -C {T} commit -F - <<'EOF'\nfirst" + strings.Repeat("\n", 5001) + "last\nEOF"
	for name, command := range map[string]string{"options": options, "blank lines": blanks} {
		for _, c := range []struct {
			target string
			deny   bool
		}{{r.tree, false}, {r.lead, true}} {
			line := strings.ReplaceAll(command, "{T}", c.target)
			for reading, calls := range map[string][]shcmdCommitCall{
				"first":  shcmdCommitCalls(line, func(string) string { return "" }),
				"second": shcmdCommitPlain(line, ""),
			} {
				if len(calls) != 1 || calls[0].Unread || len(calls[0].Places) != 1 || !slices.Equal(calls[0].Places[0], shcmdCommitPlace{c.target}) {
					t.Errorf("%s into %s: the %s reading has %+v", name, c.target, reading, calls)
				}
			}
			for _, cwd := range []string{r.lead, r.tree} {
				if got := r.ask(line, cwd, ""); (got != "") != c.deny {
					t.Errorf("%s into %s, asked in %s: refused %v, want %v", name, c.target, cwd, got != "", c.deny)
				}
			}
		}
	}
}

// These the first reading alone puts elsewhere: the plain second one refuses them.
func TestShcmdCommitSecondReading(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitRig(t, shcmdCommitBusy)
	fill := strings.NewReplacer("{L}", r.lead, "{W}", r.tree)
	for _, c := range []struct {
		command, cwd string
		deny         bool
	}{
		{"a & bash -c 'cd {W}; git commit'", r.lead, true},
		{"a |& bash -c '{ cd {W}; git commit; }'", r.lead, true},
		{"git -C \"a/b -C {L}\" commit -m x", r.tree, true},
		{"cat <<'EOF' ; cd {W} ; echo 'x' ; git commit -m m\nEO\n", r.lead, true},
		{"echo \\'; cd {W}; echo \\'; git commit -m x", r.lead, true},
		{"cd zz\x1f{L}; git commit", r.tree, true},
	} {
		command := fill.Replace(c.command)
		if r.first(command, c.cwd) {
			t.Errorf("%q: the first reading refuses it too: the row belongs in a table that asks both", c.command)
		}
		if got := r.ask(command, c.cwd, ""); (got != "") != c.deny {
			t.Errorf("%q: refused %v, want %v", c.command, got != "", c.deny)
		}
	}
}

// A directory's tree is asked of git once in a command line, whatever its places are called there; every place still counts
// against the bound, and a directory in no tree is asked about again each time.
func TestShcmdCommitAsksOnceForADirectory(t *testing.T) {
	basetest.Beside(t)
	r := newShcmdCommitAsked(t, shcmdCommitBusy)
	asked, run := 0, r.w.Run
	r.w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "--show-toplevel") {
			asked++
		}
		return run(c)
	}
	// Each commit names its directory in another way.
	line := func(dir string, n int) string {
		text := ""
		for i := range n {
			text += "git -C " + dir + strings.Repeat("/.", i) + " commit -m x; "
		}
		return text
	}
	for _, c := range []struct {
		name, command string
		hit           bool
		asked         int
	}{
		{"one directory by ten names", line(r.tree, 10), false, 2}, // the lead's tree and that one
		{"two directories", line(r.tree, 3) + line(r.tree+"/sub", 3), false, 3},
		{"a directory in no tree, and the caller's", line(r.plain, 3), false, 5},
		{"more places than the bound", line(r.tree, shcmdCommitAsks+2), true, 2},
	} {
		asked = 0
		if hit := r.first(c.command, r.tree); hit != c.hit || asked != c.asked {
			t.Errorf("%s: %v and git was asked %d times, want %v and %d", c.name, hit, asked, c.hit, c.asked)
		}
	}
}
