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
	// lost is the update run to its end, with its records taken away.
	lost := func(t *testing.T, theirs ...string) *world {
		var k *world
		if len(theirs) == 0 {
			k = finished(t)
		} else {
			k = begin(t)
			k.pair[1] = k.drops
			k.types("the apply", append([]string{PullApplyVerb}, k.pair...), 0)
			k.types("the finish", append([]string{PullFinishVerb}, k.pair...), 0)
		}
		must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
		return k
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
		for _, c := range k.printed("refused", text, append([]string{PullApplyVerb}, k.pair...), append([]string{PullFinishVerb}, k.pair...)) {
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
		k := lost(t, "drops")
		if got := delivered(k, append([]string{PullDeliverVerb}, k.pair...)); !slices.Contains(got, pullScripts+"one.sh") || g(k, "ls-tree", "HEAD", "--", pullScripts+"one.sh") != "" {
			t.Errorf("the file is still in the commit: %q", got)
		}
		if strings.Contains(k.said, "NOTE deliver-gone ") {
			t.Errorf("the release's own removal is told of: %s", k.said)
		}
	})
	// before gives the project's last commit a file as if it had been there before the update.
	before := func(k *world, rel, text string) {
		k.t.Helper()
		put(k.t, k.w.Root, rel, text)
		g(k, "add", "--", rel)
		g(k, "commit", "-q", "--amend", "--no-edit", "--only", "--", rel)
		g(k, "branch", "-f", "main", "HEAD")
	}
	t.Run("a finished update, and the project's own edit of a core file", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		before(k, plain, "mine\n")
		put(t, k.w.Root, plain, "plain 2\nmine\n")
		delivered(k, append([]string{PullDeliverVerb}, k.pair...))
		if !strings.Contains(k.said, "NOTE deliver-unmerged "+plain+" ") {
			t.Error(k.said)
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
	t.Run("a finished update with such lines of the project's own in a file", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t)
		const own = "<<<<<<< ours\nmine\n=======\nplain 2\n>>>>>>> theirs\n"
		before(k, plain, own)
		put(t, k.w.Root, plain, own+"more\n")
		k.holds = "<<<<<<< ours"
		delivered(k, append([]string{PullDeliverVerb}, k.pair...))
		if !strings.Contains(k.said, "NOTE deliver-unmerged "+plain+" ") || !strings.Contains(k.said, "marks of a merge") {
			t.Error(k.said)
		}
	})
	t.Run("a file that the release takes away still stands", func(t *testing.T) {
		basetest.Beside(t)
		k := lost(t, "drops")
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
			g(k, "worktree", "add", "-q", "-b", pullBranchPrefix+"second", second, "main")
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
				k.printed("refused", text, deliver, apply, finish)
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

// A file made from a template goes in or stays out by the operator's word alone.
func TestDeliverATemplatesFile(t *testing.T) {
	for _, way := range []string{"stashed", "whole"} {
		t.Run(way, func(t *testing.T) {
			basetest.Beside(t)
			k := newNewerKit(t)
			k.at(k.typedRelease(classifyFiles{settingsTemplatePath: "{}\n"}, classifyFiles{settingsTemplatePath: `{"aiDlcModels": {"A": "1"}}` + "\n"}), k.b)
			put(t, k.w.Root, settingsPath, "{\"mine\": 1}\n")
			k.commit()
			k.github()
			pair := []string{k.b, k.th}
			k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
			put(t, k.w.Root, settingsPath, "{\"mine\": 1, \"aiDlcModels\": {\"A\": \"1\"}}\n")
			k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
			must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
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

// What the release gives up and leaves to the project, and a directory of the project's own where a dropped file stood, hold no delivery.
func TestDeliverPassesWhatIsTheProjects(t *testing.T) {
	for _, records := range []bool{true, false} {
		t.Run(fmt.Sprint("records ", records), func(t *testing.T) {
			basetest.Beside(t)
			k := newNewerKit(t)
			k.typedRelease(classifyFiles{"core/fixtures/fx/run.sh": "a\n", "core/fixtures/fx/old.sh": "b\n", "core/scripts/aa.sh": "a\n"},
				classifyFiles{"core/fixtures/fx/.dist-only": "why\n", "core/fixtures/fx/old.sh": "", "core/scripts/aa.sh": "", "core/nowhere/x.md": "x\n"})
			k.at(k.now, k.b)
			for at, text := range map[string]string{"tests/fixtures/fx/run.sh": "a\n", "tests/fixtures/fx/old.sh": "b\n", pullScripts + "aa.sh/mine.md": "mine\n"} {
				put(t, k.w.Root, at, text)
			}
			k.commit()
			k.github()
			pair := []string{k.b, k.th}
			k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
			k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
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

// A release that spells the name of a core file another way, by letter case or by the Unicode form, is delivered: no file is lost, no command
// deletes one, and the commit holds one name, with the release's text.
func TestDeliverACaseRename(t *testing.T) {
	const composed, decomposed = "caf\u00e9.sh", "cafe\u0301.sh"
	for _, c := range []struct{ name, old, new, was, now string }{
		{"records", "Up.sh", "up.sh", "up\n", "up\n"},
		{"no records", "Up.sh", "up.sh", "up\n", "up\n"},
		{"another text", "Up.sh", "up.sh", "up\n", "up two\n"},
		{"another text, no records", "Up.sh", "up.sh", "up\n", "up two\n"},
		{"the decomposed form", composed, decomposed, "up\n", "up two\n"},
		{"a directory", "Dir/up.sh", "dir/up.sh", "up\n", "up two\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			basetest.Beside(t)
			k := newNewerKit(t)
			files, dist := k.typedRelease(classifyFiles{"core/scripts/" + c.old: c.was}, classifyFiles{"core/scripts/one.md": "one\n"}), k.r.Dist.dir
			blob := strings.TrimSpace(string(k.w.Run(base.Cmd{Dir: dist, Argv: []string{"git", "hash-object", "-w", "--stdin"}, Stdin: []byte(c.now)}).Stdout))
			index := "0 " + strings.Repeat("0", 40) + "\tcore/scripts/" + c.old + "\x00100644 " + blob + "\tcore/scripts/" + c.new + "\x00"
			if out := k.w.Run(base.Cmd{Dir: dist, Argv: []string{"git", "update-index", "-z", "--index-info"}, Stdin: []byte(index)}); out.Exit != 0 {
				t.Fatalf("%s", out.Stderr)
			}
			git(t, k.w, dist, "commit", "-qm", "rename")
			k.th = git(t, k.w, dist, "rev-parse", "HEAD")
			_, err := CloneFetch(k.w, CloneSpec{Project: k.w.Root, Upstream: dist})
			must(t, err)
			k.at(files, k.b)
			_, err = os.Lstat(filepath.Join(k.w.Root, pullScripts+c.new))
			one := err == nil // the volume takes the two for one name
			k.github()
			pair := []string{k.b, k.th}
			k.types("the apply", append([]string{PullApplyVerb}, pair...), 0)
			if again := k.rows(k.types("the apply again", append([]string{PullApplyVerb}, pair...), 0)); strings.Contains(again, "\tcore/scripts/"+c.old+"\t") && strings.Contains(again, "it stays") {
				t.Error("the release's own file is said to stay:", again)
			}
			if got := k.read(filepath.Join(k.w.Root, pullScripts+c.new)); got != c.now {
				t.Errorf("after the second apply the file holds %q", got)
			}
			k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
			if strings.HasSuffix(c.name, "no records") {
				must(t, os.RemoveAll(filepath.Join(k.gitDir, "ai-dlc-pull")))
			}
			said := k.types("the delivery", append([]string{PullDeliverVerb}, pair...), 0)
			if strings.Contains(said, "`rm ") || strings.Contains(said, "NOTE deliver-not-in-commit ") || strings.Contains(said, "NOTE deliver-kept ") {
				t.Error(said)
			}
			if got := k.read(filepath.Join(k.w.Root, pullScripts+c.new)); got != c.now {
				t.Errorf("the file holds %q", got)
			}
			held := c.new
			if one && c.old == composed { // git itself reads the names of this disk in the composed form
				held = composed
			}
			if one && c.name == "a directory" { // its other files keep the old spelling, and a note tells it
				held = c.old
			}
			if note := pullScripts + c.new + " (held as " + pullScripts + c.old + ")"; strings.Contains(said, note) != (held == c.old && c.old != composed) {
				t.Errorf("held as %s: %s", held, said)
			}
			names := strings.Split(git(t, k.w, k.w.Root, "ls-tree", "-r", "-z", "--name-only", "HEAD", "--", pullScripts), "\x00")
			other := map[string]string{c.old: c.new, c.new: c.old}[held]
			if !slices.Contains(names, pullScripts+held) || slices.Contains(names, pullScripts+other) {
				t.Errorf("the commit holds %q\n%s", names, said)
			}
			if got := git(t, k.w, k.w.Root, "show", "HEAD:"+pullScripts+held); got+"\n" != c.now {
				t.Errorf("the commit holds the text %q", got)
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
