package hooks

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/derive"
)

// Under variables that point git at another repository, as a git hook exports them, the hook program answers for its
// project as without them, and a command that names GIT_DIR is still judged by what it holds. Only the program does
// that: a verb started with the same GIT_DIR refuses it.
func TestFrameInheritedRepository(t *testing.T) {
	frameSet(t, "derivation-capture", evPost, 1, writeDeriv)
	frameSet(t, "commit-inflight-guard", evPre, 1, shcmdCommitRow)
	b := writeDerivNewToChange(t, basetest.OnlyThisTest)
	b.put("data.txt", "one\n")
	b.git(b.w.Root, "add", "-A")
	b.git(b.w.Root, "commit", "-q", "-m", "x")
	twin := basetest.Twin(t, b.w) // before the second commit
	b.put("data.txt", "two\n")
	b.git(b.w.Root, "commit", "-q", "-a", "-m", "y")
	r := newShcmdCommitAsked(t, shcmdCommitBusy)

	head := func(w base.World) string {
		return string(base.Git(w, b.w.Root, "show", "HEAD:data.txt").Stdout)
	}
	if got := head(basetest.Inherit(b.w, "GIT_DIR", twin)); got != "one\n" || head(b.w) != "two\n" {
		t.Fatalf("the control: plain git under the other GIT_DIR shows %q, without it %q", got, head(b.w))
	}
	ask := func(w base.World, c *basetest.Control, call map[string]any) string {
		t.Helper()
		in, err := json.Marshal(call)
		if err != nil {
			t.Fatal(err)
		}
		stop, had := make(chan struct{}), len(c.Stdout())
		defer close(stop)
		w.Sleep = func(time.Duration) { <-stop }
		c.SetStdin(in)
		if exit := frameMain(w, []string{call["hook_event_name"].(string)}); exit != 0 {
			t.Errorf("%v: exit %d %s", call, exit, c.Stderr())
		}
		return c.Stdout()[had:]
	}
	doc := func(says string) map[string]any {
		text := writeDerivFenced("$ git show HEAD:data.txt", says)
		b.put("notes/n.md", text)
		return map[string]any{"hook_event_name": evPost, "tool_name": "Write", "cwd": b.w.Root,
			"tool_input": map[string]any{"file_path": b.path("notes/n.md"), "content": text}}
	}
	commit := func(command string) map[string]any {
		return map[string]any{"hook_event_name": evPre, "tool_name": "Bash", "cwd": r.tree,
			"transcript_path": r.transcript, "tool_input": map[string]any{"command": command}}
	}
	for _, v := range []struct{ name, value string }{
		{"GIT_NOTHING", ""}, {"GIT_DIR", twin}, {"GIT_DIR", twin + "/nowhere"}, {"GIT_DIR", r.lead + "/.git"},
		{"GIT_REFERENCE_BACKEND", "files://" + twin},
	} {
		w, lead := basetest.Inherit(b.w, v.name, v.value), basetest.Inherit(r.w, v.name, v.value)
		if got := ask(w, b.c, doc("two")); got != "{}\n" {
			t.Errorf("%s=%s: a true derivation: %s", v.name, v.value, got)
		}
		if got := ask(w, b.c, doc("one")); !strings.Contains(got, "actual: two") {
			t.Errorf("%s=%s: a false derivation: %s", v.name, v.value, got)
		}
		if got := ask(lead, r.c, commit("cd "+r.lead+" && git commit -m x")); !strings.Contains(got, "deny") {
			t.Errorf("%s=%s: a commit in the lead's tree: %s", v.name, v.value, got)
		}
		if got := ask(lead, r.c, commit("git commit -m x")); got != "{}\n" {
			t.Errorf("%s=%s: a commit in another tree: %s", v.name, v.value, got)
		}
		if got := ask(lead, r.c, commit(`cd "$GIT_DIR/.." && git commit -m x`)); strings.Contains(got, "deny") != (v.value == r.lead+"/.git") {
			t.Errorf("%s=%s: a commit where GIT_DIR stands: %s", v.name, v.value, got)
		}
	}
	doc("two")
	had := len(b.c.Stderr())
	if res := base.Call(basetest.Inherit(b.w, "GIT_DIR", twin), derive.CheckVerb, b.path("notes/n.md")); res.Exit != 2 ||
		!strings.Contains(string(res.PrintedErr)+b.c.Stderr()[had:], "GIT_DIR names") {
		t.Errorf("the verb under another GIT_DIR: exit %d %s", res.Exit, res.PrintedErr)
	}
}
