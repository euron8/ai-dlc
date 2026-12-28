package update

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// On an update branch, as off it, an apply takes note of the project's own open edits before it writes. One that writes nothing
// records none of them as its own, and the next release can be applied.
func TestPullApplyOwnOnBranch(t *testing.T) {
	basetest.Beside(t)
	k := newPullKit(t)
	put(t, k.r.Dist.dir, "core/skills/ai-dlc/steps/zz.md", "zz\n")
	git(t, k.w, k.r.Dist.dir, "add", "-A")
	git(t, k.w, k.r.Dist.dir, "commit", "-qm", "the next release")
	next := git(t, k.w, k.r.Dist.dir, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: k.r.Dist.dir})
	must(t, err)
	k.lay(t, k.from)
	put(t, k.w.Root, "mine.txt", "0\n")
	git(t, k.w, k.w.Root, "add", "-A")
	git(t, k.w, k.w.Root, "commit", "-qm", "project")
	git(t, k.w, k.w.Root, "checkout", "-q", "-b", pullBranchPrefix+"self-update-x")
	record := func(name string) []byte { return []byte(k.read(filepath.Join(k.gitDir, "ai-dlc-pull", name))) }
	apply := func(theirs string, exit int, refused string) {
		t.Helper()
		r, out, errOut := k.run(func(w base.World) base.Result { return pullApply(w, []string{k.r.Base, theirs}, SelfupArtifacts) })
		if r.Exit != exit || r.Values["refused"] != refused {
			t.Fatalf("%+v\n%s%s", r, out, errOut)
		}
		s, err := pullSnapshotParse(record("dirty-snapshot"))
		if err != nil || s.Theirs != theirs || !slices.ContainsFunc(s.Rows, func(r pullStatusRow) bool { return r.Path == "mine.txt" }) {
			t.Errorf("the snapshot is %+v %v", s, err)
		}
		wrote, err := pullWritesParse(record("pull-writes"))
		if err != nil || wrote.Theirs != theirs || (len(wrote.Rows) == 0) != (exit != 0) || slices.ContainsFunc(wrote.Rows, func(r pullWrite) bool { return r.Path == "mine.txt" }) {
			t.Errorf("the writes are %+v %v", wrote, err)
		}
	}
	put(t, k.w.Root, "mine.txt", "mine\n")
	put(t, k.w.Root, applyGoTreeRel+"/a.go", "package a // mine\n")
	apply(k.r.Theirs, 1, "apply-go-tree-conflict")
	git(t, k.w, k.w.Root, "checkout", "--", applyGoTreeRel+"/a.go")
	// The update there was never delivered: what was decided for it goes on.
	const decided = "judgment\t.claude/skills/ai-dlc/steps/plain.md\t-\tmodel\tdecided\tby hand\n"
	rows := ApplyDecisionHead + "\n" + decided
	put(t, k.w.Root, KeyDecisionsRel, rows)
	apply(next, 0, "")
	if text := k.read(filepath.Join(k.w.Root, KeyDecisionsRel)); !strings.Contains(text, decided) {
		t.Errorf("the decisions are %q", text)
	}
}
