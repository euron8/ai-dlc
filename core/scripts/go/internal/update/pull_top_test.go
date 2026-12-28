package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A project below its repository's top is refused by every step of a pull, ahead of the first write. A project at the
// top is not, however the top is reached.
func TestPullAtTop(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.typedRelease(classifyFiles{applyGoTreeCore + "internal/a.go": "package internal\n"}, classifyFiles{applyGoTreeCore + "internal/b.go": "package internal\n"}), k.b)
	project, top := k.w.Root, filepath.Dir(k.w.Root)

	opens := func(name, root string) {
		t.Helper()
		w := k.w
		w.Root = root
		if _, _, err := pullProject(w); err != nil {
			t.Errorf("%s is refused: %v", name, err)
		}
	}
	link, tree := filepath.Join(t.TempDir(), "link"), filepath.Join(t.TempDir(), "tree")
	must(t, os.Symlink(project, link))
	git(t, k.w, project, "worktree", "add", "-q", "--detach", tree)
	opens("the top", project)
	opens("the top through a symlink", link)
	opens("the top of a linked worktree", tree)
	git(t, k.w, project, "worktree", "remove", tree)

	k.github()
	must(t, os.Rename(filepath.Join(project, ".git"), filepath.Join(top, ".git")))
	git(t, k.w, top, "rm", "-rq", "--cached", "--", ".")
	git(t, k.w, top, "add", "-A", "--", project)
	git(t, k.w, top, "commit", "-q", "-m", "below")
	// Every file of the repository's top, git's own included: a lock, a run's directory and a commit would each show.
	state := func() string {
		var all strings.Builder
		must(t, filepath.WalkDir(top, func(path string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() && path != filepath.Join(top, ".git", "ai-dlc-pull") {
				return err
			}
			info, err := e.Info()
			if err == nil {
				all.WriteString(path + " " + info.ModTime().String() + "\n")
			}
			return err
		}))
		return all.String()
	}
	was := state()
	for _, step := range [][]string{
		{PullResolveVerb}, {PullGateVerb, k.b, k.th}, {PullDryRunVerb, k.b, k.th}, {PullApplyVerb, k.b, k.th},
		{PullApplyVerb, pullCarriedFlag, k.b, k.th}, {PullFinishVerb, k.b, k.th}, {PullMergeVerb, k.b, k.th, "x"},
		{PullRegisterDriftVerb, k.b, k.th, "x"}, {PullRecordVerb, k.b, k.th}, {PullDeliverVerb, k.b, k.th},
	} {
		r, out, errOut := k.run(k.verb(step))
		if r.Exit != 2 || !strings.Contains(out, "consumer-git-dir rc=2\n") || !strings.Contains(errOut, "the project is the directory "+filepath.Base(project)+"/ of a larger repository") {
			t.Errorf("%v: exit %d\n%s%s", step, r.Exit, out, errOut)
		}
		if now := state(); now != was {
			t.Fatalf("%v wrote:\n%s", step, now)
		}
	}
}
