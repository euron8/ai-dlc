package update

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// leaving is the update skill's working-tree check, as the skill holds it, before a change to main. The program that it starts is a stand-in
// that says what the verb says here.
func (k *newerKit) leaving(exit int) (out string) {
	k.t.Helper()
	text, err := os.ReadFile("../../../../skills/ai-dlc-update/SKILL.md")
	if os.IsNotExist(err) {
		text, err = os.ReadFile("../../../../../.claude/skills/ai-dlc-update/SKILL.md")
	}
	must(k.t, err)
	_, block, found := strings.Cut(string(text), "```\n     ( cd \"$(git rev-parse --show-toplevel)\"")
	block, _, ended := strings.Cut(block, "```")
	if !found || !ended {
		k.t.Fatal("the skill holds no working-tree check")
	}
	block = strings.ReplaceAll("( cd \"$(git rev-parse --show-toplevel)\""+block, "<working>", "main")
	r, said, _ := k.run(k.verb([]string{PullUncommittedVerb}))
	if r.Exit != exit || (said == "") != (exit == 0) {
		k.t.Fatalf("exit %d, want %d: %q", r.Exit, exit, said)
	}
	at := filepath.Join(k.w.Root, "scripts/ai-dlc/go/ai-dlc-update")
	must(k.t, os.MkdirAll(filepath.Dir(at), 0o755))
	must(k.t, os.WriteFile(at, []byte("#!/bin/sh\n[ \"$*\" = '"+PullUncommittedVerb+"' ] || exit 2\nprintf %s '"+said+"'\nexit "+strconv.Itoa(exit)+"\n"), 0o755))
	got := k.w.Run(base.Cmd{Dir: k.w.Root, Argv: []string{"bash", "-c", block}})
	must(k.t, os.Remove(at))
	if got.Err != nil || len(got.Stderr) > 0 {
		k.t.Fatalf("the check: %v %s", got.Err, got.Stderr)
	}
	return string(got.Stdout)
}

func (k *newerKit) stays(name string) {
	k.t.Helper()
	if out := k.leaving(1); !strings.HasPrefix(out, "REFUSED uncommitted rc=1\nSTOP ") {
		k.t.Errorf("%s: the check lets it go: %q", name, out)
	}
}

func (k *newerKit) leaves(name string) {
	k.t.Helper()
	if out := k.leaving(0); out != "" {
		k.t.Errorf("%s: the check stops: %q", name, out)
	}
}

// Until the delivery no commit holds an update, and the branch it is on is where the working branch is: nothing that git compares shows it.
func TestAnUpdateIsNotCarriedAlong(t *testing.T) {
	pair := func(k *newerKit, verb string) []string { return []string{verb, k.b, k.th} }
	t.Run("the ways it prints", func(t *testing.T) {
		basetest.Beside(t)
		k := newAppliedKit(t)
		k.stays("applied")
		// The operation is named first: no way on of the update is taken in the middle of it.
		put(t, k.gitDir, "CHERRY_PICK_HEAD", k.b+"\n")
		k.midway("an update and a cherry-pick", 1)
		must(t, os.Remove(filepath.Join(k.gitDir, "CHERRY_PICK_HEAD")))
		text := k.types("applied", []string{PullUncommittedVerb}, 1)
		k.printed("applied", text, pair(k, PullFinishVerb), pair(k, PullDeliverVerb))
		k.types("the finish", pair(k, PullFinishVerb), 0)
		k.stays("finished")
		text = k.types("finished", []string{PullUncommittedVerb}, 1)
		k.printed("finished", text, pair(k, PullDeliverVerb))
		k.delivers("the delivery", pair(k, "")[1:])
		k.leaves("committed")
		// The record of the update stands beside an edit of the project's own, in a file of the update.
		plain := filepath.Join(k.w.Root, ".claude/skills/ai-dlc/steps/plain.md")
		wrote := k.read(plain)
		must(t, os.WriteFile(plain, []byte("mine\n"), 0o644))
		if out := k.leaving(0); out != "DIRTY .claude/skills/ai-dlc/steps/plain.md\n" {
			t.Errorf("an edit after the commit: %q", out)
		}
		// A file is as the update wrote it and uncommitted, for the project took it back and made it again.
		git(t, k.w, k.w.Root, "checkout", "-q", "main", "--", plain)
		k.commit()
		must(t, os.WriteFile(plain, []byte(wrote), 0o644))
		mark := filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes.delivered")
		must(t, os.RemoveAll(mark))
		k.stays("not delivered")
		must(t, os.WriteFile(mark, []byte(k.th+"\n"), 0o644))
		k.leaves("delivered")
	})
	t.Run("given up", func(t *testing.T) {
		basetest.Beside(t)
		k := newAppliedKit(t)
		put(t, k.w.Root, ".git/info/exclude", KeyApplyingRel+"\n")
		put(t, k.w.Root, "own.txt", "mine\n")
		git(t, k.w, k.w.Root, "stash", "push", "-q", "-u")
		k.stays("the project ignores the marker")
		must(t, os.Remove(filepath.Join(k.w.Root, KeyApplyingRel)))
		k.leaves("put aside")
		git(t, k.w, k.w.Root, "checkout", "-q", "main")
		if left := git(t, k.w, k.w.Root, "status", "--porcelain", "-uall"); left != "" {
			t.Errorf("main has %s", left)
		}
		if own := git(t, k.w, k.w.Root, "show", "stash@{0}^3:own.txt"); own != "mine" {
			t.Errorf("the stash holds %q", own)
		}
	})
	t.Run("no record, or none that can be read", func(t *testing.T) {
		basetest.Beside(t)
		k := newAppliedKit(t)
		record, marker := filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes"), filepath.Join(k.w.Root, KeyApplyingRel)
		must(t, os.Rename(record, record+".away"))
		k.stays("a marker without a record")
		held := k.read(marker)
		must(t, os.WriteFile(marker, []byte("no marker\n"), 0o644))
		k.unread("a marker that cannot be read")
		must(t, os.Remove(marker))
		k.leaves("neither")
		must(t, os.WriteFile(record, []byte("no record\n"), 0o644))
		k.unread("a record that cannot be read")
		must(t, os.WriteFile(marker, []byte(held), 0o644))
		k.stays("the marker says it alone")
	})
	t.Run("no update", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.at(k.from, k.b)
		for _, branch := range []string{"ai-dlc-update/untangle-1", "ai-dlc-update/self-update-1"} {
			git(t, k.w, k.w.Root, "checkout", "-q", "-b", branch, "main")
			put(t, k.w.Root, "own.txt", "mine\n")
			put(t, k.w.Root, ".claude/skills/ai-dlc/steps/plain.md", "mine\n")
			k.leaves(branch)
		}
		// An operation of git that is open stops the check whatever the checkout holds, and so does one that cannot be looked for.
		mark := filepath.Join(k.gitDir, "CHERRY_PICK_HEAD")
		must(t, os.WriteFile(mark, []byte(k.b+"\n"), 0o644))
		k.midway("a cherry-pick", 1)
		must(t, os.Remove(mark))
		k.leaves("the operation ended")
		if os.Getuid() != 0 {
			shut := filepath.Join(k.gitDir, "rebase-apply")
			must(t, os.Mkdir(shut, 0))
			k.midway("a mark that cannot be looked for", 2)
			must(t, os.Remove(shut))
		}
		if r, _, said := k.run(k.verb([]string{PullUncommittedVerb, "x"})); r.Exit != 2 || !strings.Contains(said, "usage: ") {
			t.Errorf("an argument: exit %d %s", r.Exit, said)
		}
	})
}

func (k *newerKit) midway(name string, exit int) {
	k.t.Helper()
	if out := k.leaving(exit); !strings.HasPrefix(out, "REFUSED uncommitted-midway rc="+strconv.Itoa(exit)+"\nSTOP ") {
		k.t.Errorf("%s: the check lets it go: %q", name, out)
	}
}

func (k *newerKit) unread(name string) {
	k.t.Helper()
	if out := k.leaving(2); !strings.HasPrefix(out, "REFUSED uncommitted rc=2\nSTOP ") {
		k.t.Errorf("%s: the check lets it go: %q", name, out)
	}
}
