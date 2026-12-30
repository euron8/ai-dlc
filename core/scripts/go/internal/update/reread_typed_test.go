package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// The way on that reread prints for an override reaches the program as the words it means, from a name that a shell would split, and
// goes through.
func TestRereadTyped(t *testing.T) {
	basetest.Beside(t)
	w, c, dist, r := rereadWorldToChange(t, basetest.BetweenRuns)
	const rel = classifyLayerOverrides + "/it's a b.md"
	put(t, w.Cwd, rel, "---\nshadows: steps/parts.md#1. Only names\nbase_sha: "+r.Base+"\n---\n## 1. Only names\n"+rereadOwn+"\n")
	res, out, told := rereadCall(w, c, "--record", "--dist", dist, "--theirs", r.Theirs)
	_, after, ok := strings.Cut(out, "settle it, from the project's root, with\n")
	if res.Exit != 0 || !ok || strings.Contains(after, "settle it, from") {
		t.Fatalf("exit %d\n%s%s", res.Exit, out, told)
	}
	line, _, _ := strings.Cut(after, "\n")
	want := []string{"--dist", dist, "--theirs", r.Theirs, rel}
	w.Root = w.Cwd
	for _, fault := range (typedProject{t: t, w: w}).typed(line, append([]string{"apply readopt"}, want...)) {
		t.Error(fault)
	}
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-q", "--allow-empty", "-m", "project")
	was := len(c.Stderr())
	if res := applyReadoptVerb(w, want); res.Exit != 0 {
		t.Errorf("%s: exit %d, told %q", line, res.Exit, c.Stderr()[was:])
	}
}

// What replaced prints of an old program and of the files that it does not list names the new program by its place, and each reaches it as printed.
func TestReplacedIsTyped(t *testing.T) {
	basetest.Beside(t)
	const gone = "ai_dlc/audit_layer_debt." + "py"
	k := newNewerKit(t)
	k.at(k.typedRelease(classifyFiles{"core/scripts/" + gone: "x\n"}, classifyFiles{"core/scripts/" + gone: ""}), k.b)
	put(t, k.w.Root, "README.md", "see scripts/ai-dlc/"+gone+"\n")
	put(t, k.w.Root, ".claude/agents/dev.md", "---\n<!-- AI/DLC GENERATED: rendered by scripts/ai-dlc/render-agent-definitions"+".sh from x -->\nscripts/ai-dlc/"+gone+"\n")
	k.commit()
	text := k.types("the names", []string{ReplacedVerb, "--dist", k.clone(), "--theirs", k.th}, 0)
	for begins, verb := range map[string]string{"core/scripts/" + gone + ": run ": "ai-dlc check layer-debt", "not listed: 2 places in 1 files, agent definitions": "ai-dlc sync agents"} {
		_, rest, found := strings.Cut(text, "\n"+begins)
		line, _, _ := strings.Cut(rest, "\n")
		if !found {
			t.Fatalf("no line %q in %s", begins, text)
		}
		k.printed(begins, line, []string{verb})
	}
}
