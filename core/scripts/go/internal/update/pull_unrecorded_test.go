package update

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// droppedKept is an update to drops, applied and finished, with its records taken away.
var droppedKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.from, k.b)
	remote = k.github()
	k.types("the apply", []string{PullApplyVerb, k.b, k.drops}, 0)
	k.types("the finish", []string{PullFinishVerb, k.b, k.drops}, 0)
	must(k.t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
	return remote, ""
})

// An update that no record here vouches for is delivered when the tree holds it whole, and nothing is committed or pushed otherwise. Each
// refusal's way on is followed to the delivery.
func TestDeliverWithoutRecords(t *testing.T) {
	const plain, mine = ".claude/skills/ai-dlc/steps/plain.md", "own.md"
	type world struct {
		*newerKit
		pair   []string
		remote string
		holds  string // what plain begins with in the commit
		said   string // by the last delivery
	}
	g := func(k *world, args ...string) string { return git(k.t, k.w, k.w.Root, args...) }
	state := func(k *world) string {
		return g(k, "rev-parse", "HEAD") + "\n" + g(k, "status", "--porcelain", "-uall") + "\n" + git(k.t, k.w, k.remote, "for-each-ref")
	}
	begin := func(t *testing.T) *world {
		k := &world{newerKit: newNewerKit(t), holds: "plain 2"}
		k.at(k.from, k.b)
		k.pair, k.remote = []string{k.b, k.th}, k.github()
		return k
	}
	finished := func(t *testing.T) *world {
		kit, remote := newFinishedKit(t)
		return &world{newerKit: kit, pair: []string{kit.b, kit.th}, remote: remote, holds: "plain 2"}
	}
	// lost is the update run to its end, with its records taken away, and lostDrops is that of the release that takes a file away.
	lost := func(t *testing.T) *world {
		k := finished(t)
		must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
		return k
	}
	lostDrops := func(t *testing.T) *world {
		kit, remote, _ := droppedKept.kit(t)
		return &world{newerKit: kit, pair: []string{kit.b, kit.drops}, remote: remote, holds: "plain 2"}
	}
	refused := func(k *world, what string, whole ...string) string {
		k.t.Helper()
		was := state(k)
		text := k.types("refused", append(append([]string{PullDeliverVerb}, whole...), k.pair...), 1)
		if !strings.Contains(text, "REFUSED "+what+" rc=1") {
			k.t.Fatalf("want %s: %s", what, text)
		}
		if now := state(k); now != was {
			k.t.Fatalf("it is refused, and it wrote:\n%s\nthen\n%s", was, now)
		}
		return text
	}
	there := func(k *world) bool { return k.read(filepath.Join(k.gitDir, "ai-dlc-pull/dirty-snapshot")) != "" }
	// delivered holds that the branch is pushed, and gives the files of its commits.
	delivered := func(k *world, command []string) []string {
		k.t.Helper()
		if k.said = k.types("the delivery", command, 0); command[2] == k.pair[1] && strings.Contains(k.said, "NOTE deliver-no-snapshot ") == there(k) {
			k.t.Errorf("records %v: %s", there(k), k.said)
		}
		if head := g(k, "rev-parse", "HEAD"); !strings.Contains(git(k.t, k.w, k.remote, "for-each-ref"), head) {
			k.t.Error("it is not pushed")
		}
		if got := g(k, "show", "HEAD:"+StampRel); !strings.Contains(got, k.pair[1][:7]) || !strings.HasPrefix(g(k, "show", "HEAD:"+plain), k.holds) {
			k.t.Errorf("the commit does not hold the update: %s", got)
		}
		return strings.Split(g(k, "diff", "--name-only", "main", "HEAD"), "\n")
	}
	again := func(k *world, text string) {
		k.t.Helper()
		for _, c := range k.printed("refused", text, append([]string{PullApplyVerb}, k.pair...), append([]string{PullFinishVerb}, k.pair...), append([]string{PullDeliverVerb}, k.pair...))[:2] {
			k.types("the way on", c, 0)
		}
	}
	back := func(k *world, text string) {
		k.t.Helper()
		k.line("refused", text, lineOf(k.t, text, "git checkout HEAD -- "), StampRel, "index:"+StampRel)
	}

	t.Run("a finished update, by another base and by its own", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		right := k.pair
		k.pair = []string{k.side, k.th}
		c := k.printed("refused", refused(k, "deliver-base-stale"), append([]string{PullDeliverVerb}, right...))[0]
		k.pair = right
		if got := delivered(k, c); !slices.Contains(got, plain) {
			t.Error(got)
		}
	})
	t.Run("a finished update that takes a file away", func(t *testing.T) {
		basetest.Beside(t)
		k := lostDrops(t)
		if got := delivered(k, append([]string{PullDeliverVerb}, k.pair...)); !slices.Contains(got, pullScripts+"one.sh") || g(k, "ls-tree", "HEAD", "--", pullScripts+"one.sh") != "" {
			t.Errorf("the file is still in the commit: %q", got)
		}
		if strings.Contains(k.said, "NOTE deliver-gone ") {
			t.Errorf("the release's own removal is told of: %s", k.said)
		}
	})
	// before gives the project's last commit these files, by path and text, as if they had been there before the update.
	before := func(k *world, files ...string) {
		k.t.Helper()
		var rels []string
		for i := 0; i < len(files); i += 2 {
			put(k.t, k.w.Root, files[i], files[i+1])
			rels = append(rels, files[i])
		}
		g(k, append([]string{"add", "--"}, rels...)...)
		g(k, append([]string{"commit", "-q", "--amend", "--no-edit", "--only", "--"}, rels...)...)
		g(k, "branch", "-f", "main", "HEAD")
	}
	t.Run("a finished update, and the project's own edits of core files", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		// The file of plain holds an edit of the project's; the other holds lines of the project's own that look like a merge's marks.
		const marked, own = ".claude/skills/ai-dlc/steps/both.md", "<<<<<<< ours\nmine\n=======\ng 2\n>>>>>>> theirs\n"
		before(k, plain, "mine\n", marked, own)
		put(t, k.w.Root, plain, "plain 2\nmine\n")
		put(t, k.w.Root, marked, own+"more\n")
		delivered(k, append([]string{PullDeliverVerb}, k.pair...))
		var notes []string
		for _, line := range strings.Split(k.said, "\n") {
			if strings.HasPrefix(line, "NOTE ") {
				notes = append(notes, line)
			}
		}
		slices.Sort(notes)
		if want := []string{
			"NOTE bmad-probe no-manifest",
			pullNoSnapshotNote,
			"NOTE deliver-unmerged " + marked + " the release changed it and so did the project, and it holds lines like the marks of a merge that was not ended: look whether they belong in it",
			"NOTE deliver-unmerged " + plain + " the release changed it and so did the project, and without a record it is not known whether the two were merged: look that the release's change is in it",
			pullUnrecordedNote,
		}; !slices.Equal(notes, want) {
			t.Errorf("the notes are %q, want %q", notes, want)
		}
		if got := g(k, "show", "HEAD:"+marked); got+"\n" != own+"more\n" {
			t.Errorf("the commit holds %q of %s", got, marked)
		}
	})
	t.Run("a finished update whose scripts directory is now a link to files that git ignores", func(t *testing.T) {
		basetest.Beside(t)
		k := &world{newerKit: newNewerKit(t), holds: "plain 2"}
		k.at(k.typedRelease(classifyFiles{"core/scripts/down.sh": "down\n", "core/scripts/up.sh": "up\n"},
			classifyFiles{"core/scripts/down.sh": "down 2\n", "core/scripts/up.sh": "up 2\n"}), k.b)
		k.pair, k.remote = []string{k.b, k.th}, k.github()
		k.types("the apply", append([]string{PullApplyVerb}, k.pair...), 0)
		k.types("the finish", append([]string{PullFinishVerb}, k.pair...), 0)
		must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
		link := strings.TrimSuffix(pullScripts, "/")
		g(k, "rm", "-r", "-q", "--cached", "--", link)
		put(t, k.gitDir, "info/exclude", "/shared/\n")
		must(t, os.Rename(filepath.Join(k.w.Root, link), filepath.Join(k.w.Root, "shared")))
		must(t, os.Symlink("../shared", filepath.Join(k.w.Root, link)))
		g(k, "add", "--", link)
		delivered(k, append([]string{PullDeliverVerb, "--whole", link}, k.pair...))
		want := []string{"NOTE bmad-probe no-manifest", pullNoSnapshotNote, pullUnrecordedNote}
		for _, name := range []string{"down.sh", "go/a.go", "go/launch", "one.sh", "up.sh"} { // all that the directory held; the release changes down.sh and up.sh
			want = append(want, "NOTE deliver-gone "+pullScripts+name+" is gone: the update commits its removal")
		}
		sameNotes(t, "told", k.said, want)
		if got := g(k, "ls-tree", "-r", "--name-only", "HEAD", "scripts", "shared"); got != link {
			t.Errorf("the commit holds %q", got)
		}
	})
	t.Run("a finished update with the marks of a merge in a file", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		before(k, plain, "mine\n")
		put(t, k.w.Root, plain, "<<<<<<< ours\nmine\n=======\nplain 2\n>>>>>>> theirs\n")
		if text := refused(k, "deliver-not-whole"); !strings.Contains(text, "NOTE deliver-not-whole "+plain+" line(s) 1 5 hold the marks") {
			t.Error(text)
		}
	})
	t.Run("a file that the release takes away still stands", func(t *testing.T) {
		basetest.Beside(t)
		k := lostDrops(t)
		g(k, "checkout", "HEAD", "--", pullScripts+"one.sh")
		text := refused(k, "deliver-not-whole")
		if !strings.Contains(text, "NOTE deliver-not-whole "+pullScripts+"one.sh ") {
			t.Error(text)
		}
		back(k, text)
		again(k, text)
		delivered(k, append([]string{PullDeliverVerb}, k.pair...))
		if k.read(k.one) != "" {
			t.Error("the file still stands")
		}
	})
	for _, word := range []string{"Delete", "Keep"} {
		t.Run("the project changed a file that the release takes away, and the answer is "+word, func(t *testing.T) {
			basetest.Beside(t)
			k := begin(t)
			k.pair[1] = k.drops
			put(t, k.w.Root, pullScripts+"one.sh", "mine\n")
			k.commit()
			digest := k.asked(k.pair, pullScripts+"one.sh", applyDropFamily, nil)
			k.answer(digest, word+" it")
			if word == "Delete" {
				must(t, os.Remove(k.one))
			}
			k.types("the finish", append([]string{PullFinishVerb}, k.pair...), 0)
			must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
			if word == "Delete" {
				put(t, k.w.Root, pullScripts+"one.sh", "mine\n")
				if text := refused(k, "deliver-not-whole"); !strings.Contains(text, "one.sh the operator answered that this file goes") {
					t.Error(text)
				}
				must(t, os.Remove(k.one))
			}
			if got := slices.Contains(delivered(k, append([]string{PullDeliverVerb}, k.pair...)), pullScripts+"one.sh"); got != (word == "Delete") {
				t.Errorf("one.sh is in the commit: %v", got)
			}
		})
	}
	t.Run("the update's files are staged, and one core file is as before", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		g(k, "add", "-A")
		was := g(k, "show", "HEAD:"+plain)
		put(t, k.w.Root, plain, was+"\n")
		text := refused(k, "deliver-not-whole")
		k.line("refused", text, lineOf(t, text, "git reset -q"), typedAll+"git reset -q -- .")
		back(k, text)
		again(k, text)
		if got := delivered(k, append([]string{PullDeliverVerb}, k.pair...)); !slices.Contains(got, ".claude/skills/ai-dlc/steps/new.md") || strings.Contains(k.said, "deliver-not-in-commit") {
			t.Errorf("not all of the update is in the commit: %q\n%s", got, k.said)
		}
	})
	t.Run("the pipeline's state, and the update's own files", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		before(k, ".claude/schemas/pipeline-state-paths.json", pullTestSchema)
		put(t, k.w.Root, classifyOut+"private/s", "state\n")
		put(t, k.w.Root, settingsPath, "{\"mine\": 1}\n")
		if text := refused(k, "deliver-not-the-releases"); !strings.Contains(text, "NOTE deliver-not-the-releases "+settingsPath+"\n") {
			t.Error(text)
		}
		must(t, os.Remove(filepath.Join(k.w.Root, settingsPath)))
		const note, agent = classifyOut + "ai-dlc-update/my note.md", applyAgentsAt + "made.md"
		put(t, k.w.Root, note, "mine\n")
		put(t, k.w.Root, agent, "---\n<!-- AI/DLC GENERATED: by a later program -->\n")
		text := refused(k, "deliver-not-the-releases")
		c := k.printed("refused", text, append([]string{PullDeliverVerb, "--whole", agent, "--whole", note}, k.pair...))[0]
		if got := delivered(k, c); slices.Contains(got, classifyOut+"private/s") || !slices.Contains(got, note) || !slices.Contains(got, agent) {
			t.Errorf("%q", got)
		}
	})
	t.Run("a finished update in the middle of a merge, a cherry-pick or a revert", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		var c []string
		for in, head := range map[string]string{"merge": "MERGE_HEAD", "cherry-pick": "CHERRY_PICK_HEAD", "revert": "REVERT_HEAD"} {
			put(t, k.gitDir, head, g(k, "rev-parse", "HEAD")+"\n")
			text := refused(k, "deliver-midway")
			if !strings.Contains(text, "a "+in+" is in progress") || strings.Contains(text, "git reset") || !midwayUnstaged(text) {
				t.Error(text)
			}
			c = k.printed("refused", text, append([]string{PullDeliverVerb}, k.pair...))[0]
			put(t, k.w.Root, "intended.md", "added with -N, which stops an abort\n")
			g(k, "add", "-N", "intended.md")
			k.line("refused", refused(k, "deliver-midway"), "git reset -q -- :/", typedAll+"git reset -q -- :/")
			must(t, os.Remove(filepath.Join(k.w.Root, "intended.md")))
			must(t, os.Remove(filepath.Join(k.gitDir, head)))
		}
		delivered(k, c)
	})
	t.Run("a shallow clone, committed already", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		g(k, "add", "-A")
		g(k, "commit", "-q", "-m", "by hand")
		g(k, "push", "-q", "origin", "main", "HEAD") // the clone has it from there
		put(t, k.gitDir, "shallow", g(k, "rev-parse", "HEAD")+"\n")
		k.pair[0] = k.side
		text := k.types("shallow", append([]string{PullDeliverVerb}, k.pair...), 2)
		k.line("shallow", text, lineOf(t, text, "git fetch --unshallow"), typedAll+"git fetch --unshallow")
		c := k.printed("refused", refused(k, "deliver-base-stale", "--whole", mine), []string{PullDeliverVerb, "--whole", mine, k.b, k.th})[0]
		k.pair[0] = k.b
		delivered(k, append([]string{PullDeliverVerb}, c[len(c)-2:]...))
	})
	t.Run("no commit holds the stamp of before", func(t *testing.T) {
		basetest.Beside(t)
		k := begin(t)
		g(k, "rm", "-q", "--cached", "--", StampRel)
		g(k, "commit", "-q", "--amend", "-m", "project")
		k.types("the apply", append([]string{PullApplyVerb}, k.pair...), 0)
		k.types("the finish", append([]string{PullFinishVerb}, k.pair...), 0)
		must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
		delivered(k, append([]string{PullDeliverVerb, "--whole", StampRel}, k.pair...))
		if !strings.Contains(k.said, "NOTE deliver-base-unverified ") {
			t.Error(k.said)
		}
	})
	t.Run("a finished update, committed already", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		g(k, "add", "-A")
		g(k, "commit", "-q", "-m", "by hand")
		delivered(k, append([]string{PullDeliverVerb}, k.pair...))
	})
	t.Run("one core file is as before, then gone", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		var text string
		for _, old := range []func(){
			func() { g(k, "checkout", "HEAD", "--", plain) },
			func() { must(t, os.Remove(filepath.Join(k.w.Root, plain))) },
		} {
			old()
			refused(k, "deliver-not-whole", "--whole", plain)
			if text = refused(k, "deliver-not-whole"); !strings.Contains(text, "NOTE deliver-not-whole "+plain+" ") || strings.Count(text, "NOTE deliver-not-whole ") != 1 {
				t.Error(text)
			}
		}
		k.line("refused", text, lineOf(t, text, "mkdir -p -- "), plain)
		back(k, text)
		again(k, text)
		delivered(k, append([]string{PullDeliverVerb}, k.pair...))
	})
	t.Run("committed already, and one core file is as before", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		g(k, "checkout", "HEAD", "--", plain)
		g(k, "add", "-A")
		g(k, "commit", "-q", "-m", "by hand")
		text := refused(k, "deliver-not-whole")
		k.line("refused", text, lineOf(t, text, "git cat-file -e "), StampRel)
		again(k, text)
		delivered(k, append([]string{PullDeliverVerb}, k.pair...))
	})
	t.Run("the stamp alone, over the files of before", func(t *testing.T) {
		basetest.Beside(t)
		k := begin(t)
		g(k, "checkout", "-q", "-b", pullBranchPrefix+"x")
		put(t, k.w.Root, StampRel, strings.ReplaceAll(k.read(filepath.Join(k.w.Root, StampRel)), k.b, k.th))
		text := refused(k, "deliver-not-whole")
		back(k, text)
		again(k, text)
		delivered(k, append([]string{PullDeliverVerb}, k.pair...))
	})
	t.Run("no update at all, and an edit of the user's", func(t *testing.T) {
		basetest.Beside(t)
		k := begin(t)
		g(k, "checkout", "-q", "-b", pullBranchPrefix+"x")
		put(t, k.w.Root, mine, "mine\n")
		refused(k, "deliver-unrecorded", "--whole", mine)
		again(k, refused(k, "deliver-unrecorded"))
		if got := delivered(k, append([]string{PullDeliverVerb}, k.pair...)); slices.Contains(got, mine) {
			t.Errorf("the user's own file is committed: %q", got)
		}
	})
	for _, way := range []string{"stashed", "whole"} {
		t.Run("a finished update beside the user's own file, "+way, func(t *testing.T) {
			basetest.Beside(t)
			k := lost(t)
			put(t, k.w.Root, typedOdd, "mine\n")
			text := refused(k, "deliver-not-the-releases")
			if !strings.Contains(text, "NOTE deliver-not-the-releases "+typedOdd) || strings.Count(text, "NOTE deliver-not-the-releases ") != 1 {
				t.Error(text)
			}
			c := k.printed("refused", text, append([]string{PullDeliverVerb, "--whole", typedOdd}, k.pair...))[0]
			if way == "stashed" {
				k.typedFor("refused", text, "git --literal-pathspecs stash push -u ", typedOdd, typedOdd, typedStashed)
				c = append([]string{PullDeliverVerb}, k.pair...)
			}
			if got := slices.ContainsFunc(delivered(k, c), func(p string) bool { return strings.Contains(p, "[b].md") }); got != (way == "whole") {
				t.Errorf("the user's file is committed: %v", got)
			}
		})
	}
	for _, c := range []struct{ part, first string }{
		{"nothing", "ready"}, {"the stamp and one file", "ready"}, {"nothing", "on main"}, {"the stamp and one file", "on main"}, {"nothing", "unreadable"},
	} {
		t.Run("a second worktree of the project, with "+c.part+" of the update, the first "+c.first, func(t *testing.T) {
			basetest.Beside(t)
			k := finished(t)
			first := k.w.Root
			second := filepath.Join(filepath.Dir(first), "second")
			basetest.MadeByGit(t, k.w, first, basetest.OtherMake("the settled copies hold one directory, so the linked worktree beside it is added in each row"),
				"worktree", "add", "-q", "-b", pullBranchPrefix+"second", second, "main")
			what := "deliver-unrecorded"
			if c.part != "nothing" {
				what = "deliver-not-whole"
				for _, rel := range []string{StampRel, ".claude/skills/ai-dlc/steps/new.md"} {
					put(t, second, rel, k.read(filepath.Join(first, rel)))
				}
			}
			switch c.first {
			case "on main":
				g(k, "checkout", "-q", "main")
			case "unreadable":
				put(t, k.gitDir, "ai-dlc-pull/pull-writes", "no record\n")
			}
			deliver, apply, finish := append([]string{PullDeliverVerb}, k.pair...), append([]string{PullApplyVerb}, k.pair...), append([]string{PullFinishVerb}, k.pair...)
			k.w.Root, k.w.Cwd = second, second
			text := refused(k, what)
			if got := strings.Contains(text, "are in the worktree "+nextQuote(first)+": "); got != (c.first == "ready") {
				t.Errorf("the first worktree is named %v: %s", got, text)
			}
			if c.first == "unreadable" && !strings.Contains(text, "could not be looked at, and may hold it: ") {
				t.Error(text)
			}
			switch {
			case c.first == "ready" && c.part == "nothing":
				k.printed("refused", text, deliver)
			case c.first == "ready":
				k.printed("refused", text, deliver, apply, finish, deliver)
			default: // the way here
				if c.part != "nothing" { // the kit's own files need a .git that is a directory
					if out := (typedProject{t: t, w: k.w}).shell(second, lineOf(t, text, "git checkout HEAD -- ")); out.Exit != 0 {
						t.Fatalf("%s", out.Stderr)
					}
				}
				again(k, text)
				// No reflog names the branch that a worktree was cut from, so what is left is that question.
				if k.said = k.types("the delivery", deliver, 1); !strings.Contains(k.said, "PENDING deliver base-confirm") {
					t.Error(k.said)
				}
				if g(k, "show", "HEAD:"+plain) != "plain 2" || !strings.Contains(git(t, k.w, k.remote, "for-each-ref"), g(k, "rev-parse", "HEAD")) {
					t.Error("the update is not pushed")
				}
				return
			}
			k.w.Root, k.w.Cwd = first, first
			delivered(k, deliver)
		})
	}
}

// The report holds what an answer is about, and no commit holds it before the delivery: with it gone, a file that the operator answered is to go is not
// passed over in silence.
func TestFinishWithoutAReportIsFollowed(t *testing.T) {
	for _, earlier := range []bool{false, true} { // true: the last delivery's report is what the commit holds
		t.Run(fmt.Sprint("an earlier one ", earlier), func(t *testing.T) {
			basetest.Beside(t)
			k := newNewerKit(t)
			k.at(k.from, k.b)
			if earlier {
				put(t, k.w.Root, ReportRel, "# r\n\n<!-- "+reportBegin+" -->\n_base_ `"+k.b+"` → _theirs_ `"+k.b+"`.\n<!-- "+reportEnd+" -->\n")
				k.commit()
			}
			k.github()
			one, pair := pullScripts+"one.sh", []string{k.b, k.drops}
			k.asked(pair, one, applyDropFamily, nil)
			git(t, k.w, k.w.Root, "clean", "-qfd", "--", "_bmad-output")
			if earlier {
				git(t, k.w, k.w.Root, "checkout", "HEAD", "--", "_bmad-output")
			}
			apply, finish, deliver := append([]string{PullApplyVerb}, pair...), append([]string{PullFinishVerb}, pair...), append([]string{PullDeliverVerb}, pair...)
			text := k.rows(k.types("no report", finish, 1))
			if !strings.Contains(text, "finish-report-gone\t") {
				t.Fatal(text)
			}
			c := k.printed("no report", text, apply, finish)
			k.types("the apply", c[0], 0)
			k.answer(k.digestOf(one), "Delete it")
			if text = k.rows(k.types("the file stands", c[1], 1)); !strings.Contains(text, "finish-deletion-owed\t"+one+"\t") {
				t.Error(text)
			}
			// The file comes back after the finish: the delivery is refused while the records tell that it went.
			was := k.read(k.one)
			must(t, os.Remove(k.one))
			k.types("the finish", c[1], 0)
			put(t, k.w.Root, one, was)
			git(t, k.w, k.w.Root, "clean", "-qfd", "--", "_bmad-output")
			if text = k.types("with records", deliver, 1); !strings.Contains(text, "NOTE pull-writes-moved "+one+" ") {
				t.Error(text)
			}
			// With the answer and the records gone nothing says that it goes: it stays, as the project's own.
			must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
			k.types("without", deliver, 0)
			if k.committed(one)+"\n" != was {
				t.Error("the project's file is not in the commit")
			}
		})
	}
}

// releaseIds is what a state says of the releases that its own recipe made, and releasedAs puts them in a copy.
func releaseIds(k *newerKit) string { return k.b + " " + k.th }

func releasedAs(k *newerKit, said string) []string {
	k.b, k.th, _ = strings.Cut(said, " ")
	return []string{k.b, k.th}
}

// templateKept is an update whose release changed the settings' template, in a project with settings of its own that took the change:
// applied, finished, and with the records gone.
var templateKept = settled(func(k *newerKit) (remote, said string) {
	k.at(k.typedRelease(classifyFiles{settingsTemplatePath: "{}\n"}, classifyFiles{settingsTemplatePath: `{"aiDlcModels": {"A": "1"}}` + "\n"}), k.b)
	put(k.t, k.w.Root, settingsPath, "{\"mine\": 1}\n")
	k.commit()
	remote = k.github()
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	put(k.t, k.w.Root, settingsPath, "{\"mine\": 1, \"aiDlcModels\": {\"A\": \"1\"}}\n")
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	must(k.t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
	return remote, releaseIds(k)
})

// A file made from a template goes in or stays out by the operator's word alone.
func TestDeliverATemplatesFile(t *testing.T) {
	for _, way := range []string{"stashed", "whole"} {
		t.Run(way, func(t *testing.T) {
			basetest.Beside(t)
			k, _, ids := templateKept.kit(t)
			pair := releasedAs(k, ids)
			text := k.types("refused", append([]string{PullDeliverVerb}, pair...), 1)
			if !strings.Contains(text, "NOTE deliver-not-the-releases "+settingsPath+" the release changed its template") {
				t.Fatal(text)
			}
			c := k.printed("refused", text, append([]string{PullDeliverVerb, "--whole", settingsPath}, pair...))[0]
			if way == "stashed" {
				k.typedFor("refused", text, "git --literal-pathspecs stash push -u ", settingsPath, settingsPath, typedStashed)
				c = append([]string{PullDeliverVerb}, pair...)
			}
			said := k.types("the delivery", c, 0)
			if got := strings.Contains(said, "NOTE deliver-template-left "+settingsPath+" "); got != (way == "stashed") {
				t.Errorf("told %v: %s", got, said)
			}
			if got := strings.Contains(git(t, k.w, k.w.Root, "show", "HEAD:"+settingsPath), "aiDlcModels"); got != (way == "whole") {
				t.Errorf("the commit holds the release's settings: %v", got)
			}
		})
	}
}

// However many files the release takes away, the pull request holds the notes.
func TestDeliverManyNotes(t *testing.T) {
	basetest.Beside(t)
	var many []string
	for i := range 1300 {
		many = append(many, fmt.Sprintf("NOTE deliver-gone some/long/directory/of/the/project/file-%d.md is gone: the update commits its removal", i))
	}
	few, more := pullFewNotes(append(many, "NOTE deliver-unmerged a"), "list")
	if len(few) != pullNotesOfAKind+2 || !more || !strings.Contains(few[pullNotesOfAKind], "+1280 more of these, in list in ") || few[len(few)-1] != "NOTE deliver-unmerged a" {
		t.Errorf("%d: %q", len(few), few[pullNotesOfAKind:])
	}
	if _, err := pullBodyRender(pullBodyIn{DeliverNotes: few}); err != nil {
		t.Error(err)
	}
	if _, err := pullBodyRender(pullBodyIn{DeliverNotes: many}); err == nil {
		t.Error("all of them fit, so this shows nothing")
	}
	if few, more = pullFewNotes(many[:pullNotesOfAKind], "list"); len(few) != pullNotesOfAKind || more {
		t.Errorf("%d", len(few))
	}
}

// givenUpKept is a finished update whose release gives up files of the project's, one of them under a directory of the project's own.
var givenUpKept = settled(func(k *newerKit) (remote, said string) {
	k.typedRelease(classifyFiles{"core/fixtures/fx/run.sh": "a\n", "core/fixtures/fx/old.sh": "b\n", "core/scripts/aa.sh": "a\n"},
		classifyFiles{"core/fixtures/fx/.dist-only": "why\n", "core/fixtures/fx/old.sh": "", "core/scripts/aa.sh": "", "core/nowhere/x.md": "x\n"})
	k.at(k.now, k.b)
	for at, text := range map[string]string{"tests/fixtures/fx/run.sh": "a\n", "tests/fixtures/fx/old.sh": "b\n", pullScripts + "aa.sh/mine.md": "mine\n"} {
		put(k.t, k.w.Root, at, text)
	}
	k.commit()
	remote = k.github()
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
	return remote, releaseIds(k)
})

// What the release gives up and leaves to the project, and a directory of the project's own where a dropped file stood, hold no delivery.
func TestDeliverPassesWhatIsTheProjects(t *testing.T) {
	for _, records := range []bool{true, false} {
		t.Run(fmt.Sprint("records ", records), func(t *testing.T) {
			basetest.Beside(t)
			k, _, ids := givenUpKept.kit(t)
			pair := releasedAs(k, ids)
			if !records {
				must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
			}
			said := k.types("the delivery", append([]string{PullDeliverVerb}, pair...), 0)
			if got := strings.Contains(said, "NOTE deliver-unverified core/nowhere/x.md "); got == records {
				t.Errorf("told %v: %s", got, said)
			}
		})
	}
}

const composed, decomposed = "caf\u00e9.sh", "cafe\u0301.sh"

// spellingRenames are core files that one release spells another way, each under a name of its own.
var spellingRenames = []struct{ name, old, new, was, now string }{
	{"the same text", "Same.sh", "same.sh", "same\n", "same\n"},
	{"another text", "Up.sh", "up.sh", "up\n", "up two\n"},
	{"the decomposed form", composed, decomposed, "cafe\n", "cafe two\n"},
	{"a directory", "Dir/in.sh", "dir/in.sh", "in\n", "in two\n"},
}

// renamedKept is a project that holds those files, with the release that renames them fetched and nothing applied.
var renamedKept = settled(func(k *newerKit) (remote, said string) {
	was := classifyFiles{}
	for _, c := range spellingRenames {
		was["core/scripts/"+c.old] = c.was
	}
	files, dist := k.typedRelease(was, classifyFiles{"core/scripts/one.md": "one\n"}), k.r.Dist.dir
	var index string
	for _, c := range spellingRenames {
		blob := k.w.Run(base.Cmd{Dir: dist, Argv: []string{"git", "hash-object", "-w", "--stdin"}, Stdin: []byte(c.now)})
		index += "0 " + strings.Repeat("0", 40) + "\tcore/scripts/" + c.old + "\x00100644 " + strings.TrimSpace(string(blob.Stdout)) + "\tcore/scripts/" + c.new + "\x00"
	}
	if out := k.w.Run(base.Cmd{Dir: dist, Argv: []string{"git", "update-index", "-z", "--index-info"}, Stdin: []byte(index)}); out.Exit != 0 {
		k.t.Fatalf("%s", out.Stderr)
	}
	git(k.t, k.w, dist, "commit", "-qm", "rename")
	k.th = git(k.t, k.w, dist, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
	must(k.t, err)
	k.at(files, k.b)
	return k.github(), releaseIds(k)
})

// A release that spells the name of a core file another way, by letter case or by the Unicode form, is delivered: no file is lost, no command
// deletes one, and the commit holds one name, with the release's text.
func TestDeliverACaseRename(t *testing.T) {
	for _, records := range []bool{true, false} {
		t.Run(fmt.Sprint("records ", records), func(t *testing.T) {
			basetest.Beside(t)
			k, _, ids := renamedKept.kit(t)
			pair := releasedAs(k, ids)
			one := map[string]bool{} // the volume takes the two names for one
			for _, c := range spellingRenames {
				_, err := os.Lstat(filepath.Join(k.w.Root, pullScripts+c.new))
				one[c.new] = err == nil
			}
			// disk holds each file to the release's text.
			disk := func(when string) {
				t.Helper()
				for _, c := range spellingRenames {
					if got := k.read(filepath.Join(k.w.Root, pullScripts+c.new)); got != c.now {
						t.Errorf("%s: %s: %s holds %q", c.name, when, c.new, got)
					}
				}
			}
			k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
			again := k.rows(k.types("the apply again", append([]string{PullApplyVerb}, pair...), 0))
			for _, row := range strings.Split(again, "\n") {
				for _, c := range spellingRenames {
					if strings.Contains(row, "\tcore/scripts/"+c.old+"\t") && strings.Contains(row, "it stays") {
						t.Errorf("%s: the release's own file is said to stay: %s", c.name, row)
					}
				}
			}
			disk("after the second apply")
			k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
			if !records {
				must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
			}
			said := k.types("the delivery", append([]string{PullDeliverVerb}, pair...), 0)
			disk("after the delivery")
			if strings.Contains(said, "`rm ") {
				t.Error(said)
			}
			held, spelled := map[string]string{}, []string(nil) // the name in the commit, by the new name; the files that a note tells
			for _, c := range spellingRenames {
				held[c.new] = c.new
				if one[c.new] && c.old == composed { // git itself reads the names of this disk in the composed form
					held[c.new] = composed
				}
				if one[c.new] && c.name == "a directory" { // the directory keeps the old spelling, and a note tells it
					held[c.new] = c.old
					spelled = append(spelled, pullScripts+c.new+" (held as "+pullScripts+c.old+")")
				}
			}
			var notes []string
			want := []string{"NOTE bmad-probe no-manifest"}
			for _, line := range strings.Split(said, "\n") {
				if strings.HasPrefix(line, "NOTE ") {
					if head, rest, ok := strings.Cut(line, "(full list: "); ok { // a file of the run
						_, rest, _ = strings.Cut(rest, ")")
						line = head + "(full list: )" + rest
					}
					line = strings.Replace(line, k.w.Root, "<root>", 1) // the project's own place
					notes = append(notes, line)
				}
			}
			if !records {
				want = append(want, pullNoSnapshotNote, pullUnrecordedNote)
			} else {
				want = append(want, "NOTE deliver-state-unfiltered open <root>/.claude/schemas/pipeline-state-paths.json: no such file or directory -- pipeline state files changed since the first apply may be in this commit, and so may files of yours made, removed or edited since the last step: none is looked for")
			}
			if len(spelled) > 0 {
				want = append(want, pullSpelledNote(spelled, "", pullDeliverAgain(pullPair{from: pair[0], theirs: pair[1]}, nil)))
			}
			slices.Sort(notes)
			slices.Sort(want)
			if !slices.Equal(notes, want) {
				t.Errorf("the notes are %q, want %q", notes, want)
			}
			committed := map[string]string{} // the blob, by the name
			for _, row := range strings.Split(git(t, k.w, k.w.Root, "ls-tree", "-r", "-z", "HEAD", "--", pullScripts), "\x00") {
				if ids, name, ok := strings.Cut(row, "\t"); ok {
					committed[name] = ids[strings.LastIndex(ids, " ")+1:]
				}
			}
			for _, c := range spellingRenames {
				t.Run(c.name, func(t *testing.T) {
					name := pullScripts + held[c.new]
					other := pullScripts + map[string]string{c.old: c.new, c.new: c.old}[held[c.new]]
					if _, there := committed[other]; there || committed[name] != projBlobID([]byte(c.now)) {
						t.Errorf("the commit holds %q\n%s", committed, said)
					}
				})
			}
			if got := git(t, k.w, k.w.Root, "status", "--porcelain", "--", pullScripts); got != "" {
				t.Errorf("left: %q", got)
			}
		})
	}
}

// A link to a file of the release, and a second name of it, are files of their own; another spelling of its name is not.
func TestShippedUnderAnotherSpelling(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	put(t, w.Root, pullScripts+"up.sh", "up\n")
	at := func(name string) string { return filepath.Join(w.Root, pullScripts+name) }
	must(t, os.Symlink("up.sh", at("link.sh")))
	must(t, os.Link(at("up.sh"), at("hard.sh")))
	a := applyPull{w: w}
	for name, is := range map[string]bool{"link.sh": false, "hard.sh": false, "Up.sh": true} {
		t.Run(name, func(t *testing.T) {
			if _, err := os.Lstat(at(name)); is && err != nil {
				t.Skip("this volume finds a file by its stored spelling alone")
			}
			if got, err := a.shippedAs(map[string]bool{pullScripts + "up.sh": true, pullScripts + "none.sh": true}, pullScripts+name); err != nil || got != is {
				t.Errorf("%v %v", got, err)
			}
		})
	}
}

// A project's own edit of a core file that the release renames by letter case alone, answered Delete: no command deletes the release's file.
func TestCaseRenameOfAnEditedFile(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	files, dist := k.typedRelease(classifyFiles{"core/scripts/Up.sh": "up\n"}, classifyFiles{"core/scripts/one.md": "one\n"}), k.r.Dist.dir
	git(t, k.w, dist, "mv", "core/scripts/Up.sh", "core/scripts/up.sh")
	git(t, k.w, dist, "commit", "-qm", "rename")
	k.th = git(t, k.w, dist, "rev-parse", "HEAD")
	_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
	must(t, err)
	k.at(files, k.b)
	if _, err := os.Lstat(filepath.Join(k.w.Root, pullScripts+"uP.sh")); err != nil {
		t.Skip("this volume finds a file by its stored spelling alone")
	}
	pair := []string{k.b, k.th}
	put(t, k.w.Root, pullScripts+"Up.sh", "mine\n")
	k.commit()
	if said := k.types("the apply", append([]string{PullApplyVerb}, pair...), 0); strings.Contains(said, " kept\n") {
		t.Error("the release's own file is said to be kept:", said)
	}
	k.answer(k.digestOf(pullScripts+"Up.sh"), "Delete it")
	if text := k.rows(k.types("the finish", append([]string{PullFinishVerb}, pair...), 1)); strings.Contains(text, "`rm ") || !strings.Contains(text, pullScripts+"up.sh") {
		t.Error(text)
	}
	put(t, k.w.Root, pullScripts+"up.sh", "up\nmine\n")
	k.types("the finish of the merged file", append([]string{PullFinishVerb}, pair...), 0)
	if said := k.types("no origin", append([]string{PullDeliverVerb}, pair...), 1); !strings.Contains(said, "NOTE deliver-old-spelling the update's commit holds 1 file(s) ") || !strings.Contains(said, pullScripts+"up.sh (held as "+pullScripts+"Up.sh)") {
		t.Error("the commit keeps the old name, and nothing tells it:", said)
	}
}

// Without records, a file of the Go tree that the release deletes and that is there again: the tree is named, and no answer keeps a part of it.
func TestDeliverHoldsForTheGoTree(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	const old = "core/scripts/go/internal/old.go"
	k.at(k.typedRelease(classifyFiles{old: "package internal\n"}, classifyFiles{old: ""}), k.b)
	k.github()
	pair := []string{k.b, k.th}
	k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
	put(t, k.w.Root, applyGoTreeRel+"/internal/old.go", "package internal\n")
	must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
	deliver := append([]string{PullDeliverVerb}, pair...)
	if said := k.types("refused", deliver, 1); !strings.Contains(said, "NOTE deliver-not-whole "+applyGoTreeRel+" it is not, whole, the release's") || strings.Contains(said, "`Keep`") {
		t.Error(said)
	}
	must(t, os.Remove(filepath.Join(k.w.Root, applyGoTreeRel+"/internal/old.go")))
	k.types("the delivery", deliver, 0)
}

// midwayUnstaged says whether a refusal in the middle of an operation, with nothing staged, names the abort alone and what it takes.
func midwayUnstaged(text string) bool {
	return strings.Contains(text, "Nothing is staged, so as it stands a finish would record none of its changes.") && strings.Contains(text, midwayTakes) && !strings.Contains(strings.ToLower(text), "finish it")
}

const midwayTakes = "it can discard uncommitted and staged changes and the commits that the operation has made. Save what you want to keep first. Then "

const midwayPlain = ".claude/skills/ai-dlc/steps/plain.md"

// midwayKept is an applied update in a project whose branch theirs has two commits on one file, the second in conflict with main, and has
// changed a file that main deletes. The two commits are in two.patch, in the git directory.
var midwayKept = settled(func(k *newerKit) (remote, said string) {
	t := k.t
	k.at(k.from, k.b)
	remote = k.github()
	put(t, k.w.Root, midwayPlain, "plain 2\n") // as the release has it already
	put(t, k.w.Root, "own.md", "one\n2\n3\n")
	put(t, k.w.Root, "gone.md", "one\n")
	k.commit()
	git(t, k.w, k.w.Root, "checkout", "-q", "-b", "theirs")
	put(t, k.w.Root, "own.md", "one\n2\n3\n4\n")
	k.commit()
	put(t, k.w.Root, midwayPlain, "plain of theirs\n")
	put(t, k.w.Root, "own.md", "two\n2\n3\n4\n")
	put(t, k.w.Root, "gone.md", "two\n")
	k.commit()
	git(t, k.w, k.w.Root, "format-patch", "-2", "--output="+filepath.Join(k.gitDir, "two.patch"))
	git(t, k.w, k.w.Root, "checkout", "-q", "main")
	put(t, k.w.Root, "own.md", "three\n2\n3\n")
	must(t, os.Remove(filepath.Join(k.w.Root, "gone.md")))
	k.commit()
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
	return remote, ""
})

// A merge, a cherry-pick, a revert or a git am that the user has begun holds the delivery, with records too. Aborting it takes
// nothing of the update, and once it is finished the update is delivered whole and without the user's file.
func TestDeliverInTheMiddle(t *testing.T) {
	for _, row := range []string{"merge finish", "cherry-pick finish", "revert finish", "am finish", "merge abort", "cherry-pick abort", "revert abort", "am abort"} {
		op, end, _ := strings.Cut(row, " ")
		t.Run(row, func(t *testing.T) {
			basetest.Beside(t)
			k, _, _ := midwayKept.kit(t)
			g := func(args ...string) base.Out {
				return base.Git(k.w, k.w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.editor=true"}, args...)...)
			}
			ok := func(args ...string) string {
				t.Helper()
				out := g(args...)
				if out.Exit != 0 {
					t.Fatalf("git %q: %s%s", args, out.Stdout, out.Stderr)
				}
				return string(out.Stdout)
			}
			patch := filepath.Join(k.gitDir, "two.patch")
			begin := map[string][]string{"merge": {"merge", "theirs"}, "cherry-pick": {"cherry-pick", "theirs~1", "theirs"}, "revert": {"revert", "HEAD~1"}, "am": {"am", "-3", patch}}[op]
			began := func() {
				t.Helper()
				if out := g(begin...); out.Exit == 0 {
					t.Fatal("it went through")
				}
			}
			// A finish as it stands, with nothing staged, records nothing: a merge goes through with the tree of its first parent, and
			// the others refuse. The merge is then put back as it was.
			finishes := func() {
				t.Helper()
				head, state := ok("rev-parse", "HEAD"), map[string]string{}
				if op == "merge" {
					for _, name := range []string{"MERGE_HEAD", "MERGE_MODE", "MERGE_MSG"} {
						state[name] = k.read(filepath.Join(k.gitDir, name))
					}
				}
				if out := g(op, "--continue"); (out.Exit == 0) != (op == "merge") {
					t.Fatalf("a finish: exit %d %s%s", out.Exit, out.Stdout, out.Stderr)
				}
				if op == "merge" {
					if ok("rev-parse", "HEAD^1") != head || ok("rev-parse", "HEAD^2") != ok("rev-parse", "theirs") || ok("rev-parse", "HEAD^{tree}") != ok("rev-parse", "HEAD^1^{tree}") {
						t.Error("the merge was recorded with changes")
					}
					ok("reset", "-q", "--soft", "HEAD^1")
					for name, body := range state {
						must(t, os.WriteFile(filepath.Join(k.gitDir, name), []byte(body), 0o644))
					}
				} else if ok("rev-parse", "HEAD") != head {
					t.Error("a finish made a commit")
				}
			}
			tree := func() string { return ok("status", "--porcelain", "-uall") + ok("diff", "HEAD") }
			pair := []string{k.b, k.th}
			deliver := append([]string{PullDeliverVerb}, pair...)
			held := func() string {
				t.Helper()
				head := ok("rev-parse", "HEAD")
				text := k.types("in the middle", deliver, 1)
				if !strings.Contains(text, "a "+strings.Replace(op, "am", "git am", 1)+" is in progress") {
					t.Error(text)
				}
				k.printed("in the middle", text, append([]string{"pull deliver"}, pair...))
				if ok("rev-parse", "HEAD") != head {
					t.Error("something was committed")
				}
				return text
			}
			began()
			held() // before a finish is asked for
			ok(op, "--abort")
			put(t, k.w.Root, "mine.md", "of the user, in no commit\n")
			put(t, k.w.Root, applyAgentsAt+"made.md", "---\n<!-- AI/DLC GENERATED: by a later program -->\n") // as a renderer leaves it
			k.types("the finish", k.printed("not finished", k.types("not finished", deliver, 1), append([]string{"pull finish"}, pair...))[0], 0)
			was, from := tree(), ok("rev-parse", "HEAD")
			if op == "am" { // without -3 the second patch stops with nothing staged, and the first is a commit by then
				if out := g("am", "-C1", patch); out.Exit == 0 {
					t.Fatal("it went through")
				}
				if ok("rev-parse", "HEAD~1") != from {
					t.Error("the first patch is no commit")
				}
				if text := held(); !midwayUnstaged(text) {
					t.Error(text)
				}
				finishes()
				ok("am", "--abort")
				if now := tree(); now != was || ok("rev-parse", "HEAD") != from {
					t.Errorf("aborted:\n%s\nthen\n%s", was, now)
				}
			}
			began()
			if text := held(); !strings.Contains(text, "Files are staged: a finish commits them") || !strings.Contains(text, midwayTakes) {
				t.Errorf("stopped on a conflict: %s", text)
			}
			put(t, k.w.Root, "later.md", "made after the last step\n")
			ok("add", "-A", "--", ".claude", "scripts", "_bmad-output", "mine.md", "later.md") // the conflicts stay open
			if conflict := ok("ls-files", "-u", "--", "gone.md") != ""; conflict == (op == "revert") {
				t.Errorf("gone.md in conflict: %v", conflict)
			}
			text := held()
			k.line("staged", text, lineOf(t, text, "git reset -q"), typedAll+"git reset -q -- :/")
			if got := ok("diff", "--cached", "--name-only", "HEAD"); got != "" {
				t.Errorf("still staged: %s", got)
			}
			if again := held(); !midwayUnstaged(again) { // as after a session that was cut off here
				t.Error(again)
			}
			finishes()
			if made := ok("rev-parse", "HEAD") != from; made != (op == "cherry-pick" || op == "am") {
				t.Errorf("a commit made already: %v", made)
			}
			for _, p := range []string{"own.md", midwayPlain, "gone.md"} { // what it had changed is put away, as the text says
				if ok("status", "--porcelain", "--", p) != "" {
					ok("stash", "push", "-q", "-u", "--", p)
				}
			}
			ok(op, "--abort")
			if ok("rev-parse", "HEAD") != from {
				t.Error("the abort left a commit of the operation")
			}
			if k.read(filepath.Join(k.w.Root, "later.md")) != "made after the last step\n" {
				t.Error("later.md is gone")
			}
			must(t, os.Remove(filepath.Join(k.w.Root, "later.md")))
			if now := tree(); now != was || !strings.Contains(was, "steps/new.md") || !strings.Contains(was, "+one 2") || !strings.Contains(was, "report") || !strings.Contains(was, "mine.md") || !strings.Contains(was, applyAgentsAt+"made.md") || strings.Contains(was, "own.md") {
				t.Errorf("aborted:\n%s\nthen\n%s", was, now)
			}
			if end == "finish" {
				began()
				put(t, k.w.Root, "own.md", "resolved\n")
				ok("add", "own.md")
				g("rm", "-q", "-f", "gone.md") // where it is in conflict
				ok(op, "--continue")
			}
			if row == "revert finish" { // the revert took back the project's own commit of the release's text: the update is not whole
				text := k.types("after the revert", deliver, 1)
				if !strings.Contains(text, "NOTE deliver-not-whole "+midwayPlain+" it is still as it was before the update") || strings.Count(text, "NOTE deliver-not-whole ") != 1 {
					t.Error(text)
				}
				k.line("after the revert", text, lineOf(t, text, "mkdir -p"), midwayPlain)
			}
			k.types("the delivery", deliver, 0)
			if got := ok("show", "--name-only", "--format=%P", "HEAD"); strings.Contains(got, "own.md") || !strings.Contains(got, "steps/new.md") || strings.Contains(strings.TrimSpace(strings.Split(got, "\n")[0]), " ") {
				t.Error(got)
			}
		})
	}
}

// With no record of the update and everything staged in the middle of a merge, the printed line and the abort lose nothing: the settings
// that the update changed are named by the next delivery, and go into the commit when they are taken.
func TestDeliverInTheMiddleWithoutRecords(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	k.github()
	put(t, k.w.Root, settingsPath, "{\"mine\": 1}\n")
	put(t, k.w.Root, "own.md", "one\n")
	k.commit()
	git(t, k.w, k.w.Root, "checkout", "-q", "-b", "theirs")
	put(t, k.w.Root, "own.md", "two\n")
	k.commit()
	git(t, k.w, k.w.Root, "checkout", "-q", "main")
	put(t, k.w.Root, "own.md", "three\n")
	k.commit()
	pair := []string{k.b, k.th}
	deliver := append([]string{PullDeliverVerb}, pair...)
	k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
	k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
	const settings = "{\"mine\": 1, \"ofTheUpdate\": 2}\n"
	put(t, k.w.Root, settingsPath, settings)
	must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
	if out := base.Git(k.w, k.w.Root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "merge", "theirs"); out.Exit != 1 {
		t.Fatal("it went through")
	}
	put(t, k.w.Root, "own.md", "resolved\n")
	put(t, k.w.Root, "later.md", "later\n")
	git(t, k.w, k.w.Root, "add", "-A")
	text := k.types("in the middle", deliver, 1)
	k.line("in the middle", text, lineOf(t, text, "git reset -q"), typedAll+"git reset -q -- :/")
	git(t, k.w, k.w.Root, "merge", "--abort")
	for name, want := range map[string]string{settingsPath: settings, "later.md": "later\n", "own.md": "resolved\n"} {
		if got := k.read(filepath.Join(k.w.Root, name)); got != want {
			t.Errorf("%s holds %q", name, got)
		}
	}
	text = k.types("after the abort", k.printed("in the middle", text, append([]string{"pull deliver"}, pair...))[0], 1)
	for _, name := range []string{settingsPath, "later.md", "own.md"} {
		if !strings.Contains(text, "NOTE deliver-not-the-releases "+name) {
			t.Errorf("%s is not named: %s", name, text)
		}
	}
	git(t, k.w, k.w.Root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "stash", "push", "-q", "--", "own.md")
	must(t, os.Remove(filepath.Join(k.w.Root, "later.md")))
	k.types("the delivery", append([]string{PullDeliverVerb, "--whole", settingsPath}, pair...), 0)
	if got := git(t, k.w, k.w.Root, "show", "HEAD:"+settingsPath) + "\n"; got != settings || git(t, k.w, k.w.Root, "show", "-s", "--format=%P", "HEAD") == "" {
		t.Errorf("the commit holds %q", got)
	}
}
