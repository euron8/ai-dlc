package shard

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A map, a split and the digests of a subject's rows, each scoped to a commit, are refused when the GIT_DIR they
// inherit names another repository or none, and a split then writes nothing. The document's own repository changes
// no answer, and without a scope git is not asked. The other repository is a copy that holds every commit.
func TestPartDocInheritedGitDir(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	doc := w.Root + "/doc.txt"
	partDocWrite(t, doc, "## A\n")
	partDocCommit(t, w)
	first := strings.TrimSpace(string(base.Git(w, w.Root, "rev-parse", "HEAD").Stdout))
	partDocWrite(t, doc, partDocThree)
	partDocCommit(t, w)
	partDocWrite(t, doc, strings.ReplaceAll(strings.Replace(partDocThree, "bbbb", "BBBB", 1), "cccc", "CCCC"))
	own, other := w.Root+"/.git", filepath.Join(t.TempDir(), "other.git")
	if err := os.CopyFS(other, os.DirFS(own)); err != nil {
		t.Fatal(err)
	}
	refs := basetest.Refs(t, w, own, first)
	rows := []record.PartSubjectRow{{Ordinal: "1", File: "doc.txt", First: 1, Last: 2}, {Ordinal: "2", File: "doc.txt", First: 3, Last: 6}}
	const mapped = "1\t3\t4\t## B\n2\t5\t6\t## C\n"
	for env, plain := range map[string]string{"": own, own: own, other: other, other + "/nowhere": ""} {
		x, good := w, env == "" || env == own
		if env != "" {
			x = basetest.Inherit(w, "GIT_DIR", env)
		}
		if env == own { // with the document's own, no ref is read from elsewhere
			x = basetest.Inherit(x, "GIT_REFERENCE_BACKEND", refs)
		}
		if out := base.Git(x, w.Root, "rev-parse", "--absolute-git-dir"); strings.TrimSpace(string(out.Stdout)) != plain || (out.Exit == 0) != (plain != "") {
			t.Fatalf("the control: plain git under GIT_DIR=%s says %q, exit %d", env, out.Stdout, out.Exit)
		}
		run := x.Run
		x.Run = func(c base.Cmd) base.Out {
			for _, name := range base.GitVars() {
				if !slices.Contains(c.Argv, "--absolute-git-dir") && !slices.Contains(c.Unset, name) { // base.OwnGitDir asks what GIT_DIR names
					t.Errorf("%q keeps the caller's %s", c.Argv, name)
				}
			}
			return run(c)
		}
		dir := filepath.Join(t.TempDir(), "out")
		for _, args := range [][]string{{PartMapVerb, "doc.txt", "--scope-ref", "HEAD"}, {PartSplitVerb, "doc.txt", dir, "--scope-ref", "HEAD"}} {
			r, out, errb := partDocVerb(x, args[0], args[1:]...)
			if good && (r.Exit != 0 || errb != "" || args[0] == PartMapVerb && out != mapped) {
				t.Errorf("%s with GIT_DIR=%q: %d %q %s", args[0], env, r.Exit, out, errb)
			}
			if !good && (r.Exit != 2 || out != "" || !strings.Contains(errb, "GIT_DIR") || !strings.Contains(errb, env)) {
				t.Errorf("%s with GIT_DIR=%s: %d %q %s, want a refusal that names it", args[0], env, r.Exit, out, errb)
			}
		}
		if _, err := os.Lstat(dir + "/sections"); (err == nil) != good {
			t.Errorf("GIT_DIR=%q: the split's sections: %v", env, err)
		}
		if d, err := PartDigestRows(x, PartSubjectMapped{Root: w.Root, Rows: rows, Base: "HEAD"}); (err == nil) != good || good && len(d.Parts) != 2 || !good && !strings.Contains(err.Error(), "GIT_DIR") {
			t.Errorf("the rows with GIT_DIR=%q: %v %v", env, d, err)
		}
		if r, out, errb := partDocVerb(x, PartMapVerb, "doc.txt"); r.Exit != 0 || partDocNewlines(out) != 3 {
			t.Errorf("no scope, GIT_DIR=%q: %d %q %s", env, r.Exit, out, errb)
		}
		if d, err := PartDigestRows(x, PartSubjectMapped{Root: w.Root, Rows: rows, Base: ""}); err != nil || len(d.Parts) != 2 {
			t.Errorf("no scope, the rows with GIT_DIR=%q: %v %v", env, d, err)
		}
	}
}
