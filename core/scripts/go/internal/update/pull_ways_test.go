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

// typedOdd is a file whose name a shell takes apart when it is not quoted, and git takes for a pattern that typedNear matches.
const typedOdd, typedNear = "notes/it's a [b].md", "notes/it's a b.md"

// hook gives the project a git hook.
func (k *newerKit) hook(name, text string) (at string) {
	k.t.Helper()
	at = filepath.Join(k.gitDir, "hooks", name)
	must(k.t, os.MkdirAll(filepath.Dir(at), 0o755))
	must(k.t, os.WriteFile(at, []byte("#!/bin/bash\n"+text+"\n"), 0o755))
	return at
}

// waysEdited is a project with an edit of its own that no commit holds, and an update applied and finished, and its remote.
var waysEdited = settled(func(k *newerKit) (remote, said string) {
	put(k.t, k.w.Root, typedOdd, "before\n")
	k.at(k.now, k.th)
	put(k.t, k.w.Root, ".claude/schemas/pipeline-state-paths.json", pullTestSchema) // with it a deliver looks for edits since the last step
	k.commit()
	put(k.t, k.w.Root, typedOdd, "mine\n")
	remote = k.github()
	k.types("the apply", []string{PullApplyVerb, k.th, k.drops}, 0)
	k.types("the finish", []string{PullFinishVerb, k.th, k.drops}, 0)
	return remote, ""
})

// The ways on that a delivery prints, typed.
func TestDeliveryWaysAreFollowed(t *testing.T) {
	basetest.Beside(t)
	for _, way := range []string{"kept out", "let in"} {
		t.Run("a commit hook adds an edit, "+way, func(t *testing.T) {
			k, remote, _ := waysEdited.kit(t)
			pair := []string{k.th, k.drops}
			const made = "made/it's new.md"
			hook := k.hook("pre-commit", `mkdir -p made; echo made > "`+made+`"; git --literal-pathspecs add -- "`+made+`" "`+typedOdd+`"`)
			text := k.types("the delivery", append([]string{PullDeliverVerb}, pair...), 1)
			c := k.printed("the delivery", text,
				[]string{"pull record", k.th, k.drops, "--", made},
				[]string{"pull deliver", k.th, k.drops},
				[]string{"pull deliver", "--whole", typedOdd, k.th, k.drops})
			held := "mine\n"
			if way == "kept out" {
				must(t, os.Remove(hook)) // stopped, as told
				k.line("the delivery", text, "git reset --soft "+git(t, k.w, k.w.Root, "rev-parse", "HEAD")+"^", typedHead)
				if early := k.types("not recorded", c[1], 1); !strings.Contains(early, "deliver-pull-writes-moved") {
					t.Error(early)
				}
				k.types("the record", c[0], 0)
				k.types("delivered", c[1], 0)
				held = "before\n"
			} else {
				k.types("delivered", c[2], 0)
			}
			branch := git(t, k.w, remote, "for-each-ref", "--format=%(refname)")
			if got := git(t, k.w, remote, "show", branch+":"+typedOdd) + "\n"; got != held {
				t.Errorf("the update holds %q", got)
			}
			if got := git(t, k.w, remote, "show", branch+":"+made); got != "made" {
				t.Errorf("the hook's own file: %q", got)
			}
			if got := k.read(filepath.Join(k.w.Root, typedOdd)); got != "mine\n" {
				t.Errorf("on disk: %q", got)
			}
		})
	}
}

// rowOf is the row of a report that has this code.
func rowOf(t *testing.T, text, code string) string {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "\t"+code+"\t") {
			return line
		}
	}
	t.Fatalf("no row %s in %s", code, text)
	return ""
}

// lineOf is the printed shell line, between backquotes, that begins so.
func lineOf(t *testing.T, text, begins string) string {
	t.Helper()
	at := strings.Index(text, "`"+begins)
	if at < 0 {
		t.Fatalf("no `%s…` in %s", begins, text)
	}
	line, fault := typedSpan(text, at+1)
	if fault != "" {
		t.Fatalf("%s: %s", line, fault)
	}
	return line
}

// Each way on that a withheld finish prints is typed, and the finish then goes through. The update is then delivered: after a file that the
// apply wrote again, one that a line wrote, a mode, and a list that was mended by hand.
func TestFinishWaysAreFollowed(t *testing.T) {
	basetest.Beside(t)
	const (
		plain  = ".claude/skills/ai-dlc/steps/plain.md"
		hook   = ".claude/hooks/ai-dlc-h.sh"
		goFile = "scripts/ai-dlc/go/a.go"
	)
	schema, _ := base.MapToInstalled(applySkillSchema)
	for _, c := range []struct {
		name, code string
		harm       func(t *testing.T, k *newerKit)
		again      bool   // the row prints the apply, too
		line, file string // how its printed shell line begins, and what that writes; none: the row has none
		holds      map[string]string
		delivers   bool // the delivery is asked too: one row for each kind of way on, as the words above list them
	}{
		{name: "a file as it was", code: "finish-unapplied", harm: func(t *testing.T, k *newerKit) { put(t, k.w.Root, plain, "plain 1\n") },
			again: true, line: "mkdir -p -- ", file: plain, holds: map[string]string{plain: "plain 2\n"}, delivers: true},
		{name: "a hook gone", code: "finish-declared-missing", harm: func(t *testing.T, k *newerKit) { must(t, os.Remove(filepath.Join(k.w.Root, hook))) },
			line: "mkdir -p -- ", file: hook, holds: map[string]string{hook: "hook 1\n"}},
		{name: "a hook's mode", code: "finish-exec-owed", harm: func(t *testing.T, k *newerKit) { must(t, os.Chmod(filepath.Join(k.w.Root, hook), 0o755)) },
			line: "chmod -x ", file: hook, delivers: true},
		{name: "the old Go tree", code: "finish-go-tree", harm: func(t *testing.T, k *newerKit) { put(t, k.w.Root, goFile, "package a\n") },
			again: true, holds: map[string]string{goFile: "package a // two\n"}},
		{name: "a stopped exchange of the Go tree", code: "finish-go-tree", harm: func(t *testing.T, k *newerKit) { put(t, k.w.Root, "scripts/ai-dlc/go.incoming/a.go", "x") },
			again: true},
		{name: "a skill in core's list", code: "finish-refile-owed", harm: func(t *testing.T, k *newerKit) { put(t, k.w.Root, schema, applyKitSkills("core", "mine")) },
			line: "git -C ", file: schema, holds: map[string]string{schema: applyKitSkills("core")}, delivers: true},
		{name: "a scan that was refused", code: "finish-template-unscanned", harm: func(t *testing.T, k *newerKit) {
			at := filepath.Join(k.w.Root, applyMarkerRel)
			text := k.read(at)
			i := strings.Index(text, "template-hashes: ")
			if i < 0 {
				t.Fatal(text)
			}
			line, rest, _ := strings.Cut(text[i:], "\n")
			must(t, os.WriteFile(at, []byte(strings.Replace(text, line+"\n"+rest, "template-hashes: "+applyMarkerNoScan+"\n"+rest, 1)), 0o644))
		}, again: true},
	} {
		for _, way := range []string{"apply", "line"} {
			if way == "apply" && !c.again || way == "line" && c.line == "" {
				continue
			}
			t.Run(c.name+", "+way, func(t *testing.T) {
				k := newAppliedKit(t)
				pair := []string{k.b, k.th}
				finish := append([]string{PullFinishVerb}, pair...)
				c.harm(t, k)
				row := rowOf(t, k.rows(k.types("held", finish, 1)), c.code)
				want := [][]string{{"pull finish", k.b, k.th}}
				if c.again {
					want = [][]string{{"pull apply", k.b, k.th}, {"pull finish", k.b, k.th}}
				}
				printed := k.printed("held", row, want...)
				if way == "apply" {
					k.types("the apply again", printed[0], 0)
				}
				if way == "line" {
					if c.code == "finish-refile-owed" { // "add each to that file", by hand
						put(t, k.w.Root, applySkillsRel, "[ \"mine\" ]\n")
					}
					k.line("held", row, lineOf(t, row, c.line), c.file)
				}
				k.types("the finish", printed[len(printed)-1], 0)
				for rel, text := range c.holds {
					if got := k.read(filepath.Join(k.w.Root, rel)); got != text {
						t.Errorf("%s: %q", rel, got)
					}
				}
				if c.code == "finish-refile-owed" && !strings.Contains(k.read(filepath.Join(k.w.Root, applySkillsRel)), "mine") {
					t.Error("the project's skill is lost")
				}
				if c.delivers {
					k.delivers("then", pair)
				}
			})
		}
	}
}

// With a directory of core's files gone, the finish names a way back for each file: the apply writes the new one, and the others
// come back by the line of their own rows.
func TestFinishAfterALostDirectory(t *testing.T) {
	basetest.Beside(t)
	const steps = ".claude/skills/ai-dlc/steps"
	k := newAppliedKit(t)
	pair := []string{k.b, k.th}
	finish := append([]string{PullFinishVerb}, pair...)
	must(t, os.RemoveAll(filepath.Join(k.w.Root, steps)))
	text := k.rows(k.types("held", finish, 1))
	k.types("the apply again", k.printed("held", rowOf(t, text, "finish-unapplied"), []string{"pull apply", k.b, k.th}, []string{"pull finish", k.b, k.th})[0], 0)
	text = k.rows(k.types("held again", finish, 1))
	n := 0
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "\tfinish-declared-missing\t") {
			for _, name := range []string{"both.md", "new.md", "plain.md"} {
				if strings.Contains(line, "/"+name) {
					k.line("held again", line, lineOf(t, line, "mkdir -p -- "), steps+"/"+name)
					n++
				}
			}
		}
	}
	k.types("the finish", finish, 0)
	if got := k.read(filepath.Join(k.w.Root, steps, "plain.md")); n != 2 || got != "plain 2\n" {
		t.Errorf("%d rows, plain.md %q", n, got)
	}
	k.delivers("then", pair)
}

// killed runs an apply that is killed at a write: no way out runs, so the record of the writes stays as it was at that moment.
func (k *newerKit) killed(pair []string, at string) {
	k.t.Helper()
	record := ""
	was, wrote := k.w.FS, filepath.Join(k.gitDir, "ai-dlc-pull/pull-writes")
	k.w.FS = pullKillFS{was, at, func() { record = k.read(wrote) }}
	k.types("the apply is killed", append([]string{PullApplyVerb}, pair...), 2)
	k.w.FS = was
	must(k.t, os.WriteFile(wrote, []byte(record), 0o644))
}

var (
	// waysKilled is a project whose apply was killed at a write, back on main, with a file of its own that is committed.
	waysKilled = settled(func(k *newerKit) (remote, said string) {
		put(k.t, k.w.Root, typedOdd, "before\n")
		k.at(k.from, k.b)
		put(k.t, k.w.Root, ".claude/schemas/pipeline-state-paths.json", pullTestSchema)
		k.commit()
		k.killed([]string{k.b, k.th}, "steps/plain.md")
		git(k.t, k.w, k.w.Root, "checkout", "-q", "main")
		return "", ""
	})
	// waysUnpushed is an update that was finished and committed, and whose push the project's hook refused; the tool has updated itself since:
	// the stamp changed, and not its commit line.
	waysUnpushed = settled(func(k *newerKit) (remote, said string) {
		k.at(k.now, k.th)
		remote = k.github()
		k.unpushed(remote)
		put(k.t, k.w.Root, StampRel, strings.Replace(k.read(filepath.Join(k.w.Root, StampRel)), "skill_version: ", "skill_version: 9", 1))
		git(k.t, k.w, k.w.Root, "commit", "-q", "-m", "self-update", "--", StampRel)
		return remote, ""
	})
	// waysStopped is a project whose apply a HARD row stopped before it wrote anything, on a branch as an update has it.
	waysStopped = settled(func(k *newerKit) (remote, said string) {
		k.at(k.now, k.th)
		remote = k.github()
		put(k.t, k.w.Root, wholePlain, "mine\n")
		k.commit()
		if said := k.types("it stops", []string{PullApplyVerb, k.th, k.drops}, 1); !strings.Contains(said, "PENDING apply hard\n") {
			k.t.Fatal(said)
		}
		git(k.t, k.w, k.w.Root, "checkout", "-q", "-b", pullBranchPrefix+"x")
		return remote, ""
	})
)

// The ways on that the pull steps print about another pull, a wrong pair or an edit. Where rows come to one state of the project, one of
// them takes the update on from there. The others end where they reach it.
func TestPullWaysAreFollowed(t *testing.T) {
	pulls := func(k *newerKit, pair []string, verbs ...string) {
		k.t.Helper()
		for _, verb := range verbs {
			k.types(verb, append([]string{verb}, pair...), 0)
		}
	}
	for _, state := range []string{"edited", "staged", "staged and edited again"} {
		t.Run("the project's own file after a killed apply, from main, "+state, func(t *testing.T) {
			basetest.Beside(t)
			k, _, _ := waysKilled.kit(t)
			pair := []string{k.b, k.th}
			put(t, k.w.Root, typedOdd, "mine\n")
			if state != "edited" {
				git(t, k.w, k.w.Root, "add", "--", typedOdd)
			}
			if state == "staged and edited again" {
				put(t, k.w.Root, typedOdd, "mine, later\n")
			}
			text := k.types("refused", append([]string{PullApplyVerb}, pair...), 1)
			if !strings.Contains(text, " recorded none ") {
				t.Fatal(text)
			}
			_, told, _ := strings.Cut(text, "Then run")
			c := k.printed("refused", told, []string{"pull apply", k.b, k.th}, []string{"pull finish", k.b, k.th})
			k.typedFor("refused", text, "git --literal-pathspecs stash push -u ", typedOdd, typedOdd, "index:"+typedOdd, typedStashed)
			if got := k.read(filepath.Join(k.w.Root, typedOdd)); got != "before\n" {
				t.Errorf("after it the file holds %q", got)
			}
			if left := git(t, k.w, k.w.Root, "status", "--porcelain", "--", ":(literal)"+typedOdd); left != "" {
				t.Errorf("after it git shows %q", left)
			}
			if state == "staged and edited again" {
				k.types("the apply", c[0], 0)
				k.types("the finish", c[1], 0)
			}
			// Nothing of the user's is lost: the stash holds the file as it was on disk, and as it was staged.
			disk, staged := "mine\n", "before\n"
			if state != "edited" {
				staged = "mine\n"
			}
			if state == "staged and edited again" {
				disk = "mine, later\n"
			}
			holds := func(at string) string {
				return string(k.w.Run(base.Cmd{Dir: k.w.Root, Argv: []string{"git", "show", at + ":" + typedOdd}}).Stdout)
			}
			if holds("stash@{0}") != disk || holds("stash@{0}^2") != staged {
				t.Errorf("the stash holds %q, staged %q", holds("stash@{0}"), holds("stash@{0}^2"))
			}
		})
	}
	t.Run("a file the pull took away, made again, from another branch", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.at(k.from, k.b)
		pair := []string{k.b, k.drops}
		was := k.w.FS
		k.w.FS = pullKillFS{was, "go.incoming/a.go", func() {}} // the apply ends in the middle, and its exit records what it did
		k.types("the apply stops", append([]string{PullApplyVerb}, pair...), 2)
		k.w.FS = was
		if k.read(k.one) != "" {
			t.Fatal("the apply stops before it takes the file away")
		}
		git(t, k.w, k.w.Root, "checkout", "-q", "-b", "elsewhere")
		put(t, k.w.Root, pullScripts+"one.sh", "again\n")
		text := k.types("refused", append([]string{PullApplyVerb}, pair...), 1)
		if !strings.Contains(text, " recorded - now ") || strings.Contains(text, "the record names it") {
			t.Fatal(text)
		}
		_, told, _ := strings.Cut(text, "Then run")
		c := k.printed("refused", told, []string{"pull apply", k.b, k.drops}, []string{"pull finish", k.b, k.drops})
		must(t, os.Remove(k.one)) // moved out of the project, as told
		k.types("the finish", k.printed("the apply", k.types("the apply", c[0], 0), c[1])[0], 0)
		if k.read(filepath.Join(k.w.Root, applyGoTreeRel, "a.go")) == "" {
			t.Error("the Go tree is not there")
		}
	})
	// shown is the base that the printed `git show` names.
	shown := func(k *newerKit, text string) string {
		k.t.Helper()
		line := lineOf(k.t, text, "git show ")
		out := typedProject{t: k.t, w: k.w}.line(line)
		stamp, err := StampParse(out.Stdout)
		if out.Exit != 0 || err != nil {
			k.t.Fatalf("`%s`: exit %d %v\n%s", line, out.Exit, err, out.Stderr)
		}
		return stamp.Commit.Value
	}
	for _, recorded := range []bool{true, false} {
		t.Run(fmt.Sprintf("committed and not pushed, a wrong base, the report recorded %v", recorded), func(t *testing.T) {
			basetest.Beside(t)
			k, remote, _ := waysUnpushed.kit(t)
			deliver := []string{PullDeliverVerb, k.th, k.drops}
			if recorded {
				text := k.types("again", []string{PullApplyVerb, k.drops, k.drops}, 1)
				deliver = k.printed("told", text, []string{"pull deliver", k.th, k.drops})[0]
			} else {
				must(t, os.Remove(filepath.Join(k.gitDir, reportRecordName)))
				text := k.types("again", []string{PullApplyVerb, k.drops, k.drops}, 1)
				k.printed("told", text, []string{"pull deliver"})
				deliver[1] = shown(k, text)
			}
			if deliver[1] != k.th {
				t.Errorf("the base is %s, want %s", deliver[1], k.th)
			}
			k.types("the delivery", deliver, 0)
			if git(t, k.w, remote, "for-each-ref") == "" {
				t.Error("not pushed")
			}
		})
	}
	t.Run("no release clone, and a short id", func(t *testing.T) {
		basetest.Beside(t)
		k := newNewerKit(t)
		k.at(k.now, k.th)
		c := k.printed("a short id", k.types("a short id", []string{PullApplyVerb, k.th, k.drops[:9]}, 2), []string{"pull resolve"})
		must(t, os.RemoveAll(pullCloneOf(t, k)))
		c = append(c, k.printed("no clone", k.types("no clone", []string{PullApplyVerb, k.th, k.drops}, 2), []string{"pull resolve"})...)
		for _, one := range c {
			if out := k.types("resolve", one, 0); !strings.Contains(out, "RESOLVE base="+k.th+" theirs="+k.drops) {
				t.Error(out)
			}
		}
		pulls(k, []string{k.th, k.drops}, PullApplyVerb, PullFinishVerb)
	})
	for _, from := range []string{"its branch", "main", "its branch, no record"} {
		t.Run("another update finished and not delivered, from "+from, func(t *testing.T) {
			basetest.Beside(t)
			k, _ := newFinishedKit(t)
			branch := git(t, k.w, k.w.Root, "branch", "--show-current")
			if from == "main" {
				git(t, k.w, k.w.Root, "checkout", "-q", "main")
			}
			text := k.types("the next", []string{PullApplyVerb, k.th, k.drops}, 1)
			var c [][]string
			if from == "its branch, no record" {
				must(t, os.Remove(filepath.Join(k.gitDir, reportRecordName)))
				text = k.types("the next, no record", []string{PullApplyVerb, k.th, k.drops}, 1)
				k.printed("the next", text, []string{"pull deliver"}, []string{PullApplyVerb, k.th, k.drops})
				c = [][]string{{PullDeliverVerb, shown(k, text), k.th}}
				if c[0][1] != k.b {
					t.Errorf("the base is %s, want %s", c[0][1], k.b)
				}
			} else {
				c = k.printed("the next", text, []string{"pull deliver", k.b, k.th}, []string{PullApplyVerb, k.th, k.drops})[:1]
				if from == "its branch" {
					c = k.printed("the next one's delivery", k.types("the next one's delivery", []string{PullDeliverVerb, k.th, k.drops}, 1), c[0])
				}
			}
			if from == "main" {
				if !strings.Contains(text, "on the "+pullBranchPrefix+"* branch it was made on: ") {
					t.Error(text)
				}
				git(t, k.w, k.w.Root, "checkout", "-q", branch)
			}
			k.types("that one's delivery", c[0], 0)
			if from != "main" { // back on its branch, it is where the first row is
				pulls(k, []string{k.th, k.drops}, PullApplyVerb, PullFinishVerb)
			}
		})
	}
	// An apply that a HARD row stopped wrote nothing: its records are there, and the update is not. settle does what the row asks.
	stopped := func(t *testing.T) (k *newerKit, settle func()) {
		k, _, _ = waysStopped.kit(t)
		return k, func() {
			git(t, k.w, k.w.Root, "checkout", "-q", "HEAD~1", "--", wholePlain)
			git(t, k.w, k.w.Root, "commit", "-q", "-m", "settled", "--", wholePlain)
		}
	}
	t.Run("deliver, no apply", func(t *testing.T) {
		basetest.Beside(t)
		k, settle := stopped(t)
		pair := []string{k.th, k.drops}
		c := k.printed("refused", k.types("refused", append([]string{PullDeliverVerb}, pair...), 1), []string{"pull apply", k.th, k.drops})
		settle()
		k.types("the apply", c[0], 0)
		pulls(k, pair, PullFinishVerb, PullDeliverVerb)
	})
	for _, staged := range []bool{false, true} { // a finish of an earlier engine named the release without its apply
		t.Run(fmt.Sprintf("deliver, no apply, and the stamp names the release, staged %v", staged), func(t *testing.T) {
			basetest.Beside(t)
			k, _ := stopped(t)
			pair := []string{k.th, k.drops}
			state := func() string { // the project's files, and the records that the next apply reads
				all := git(t, k.w, k.w.Root, "status", "--porcelain", "-uall")
				records, err := os.ReadDir(filepath.Join(k.gitDir, "ai-dlc-pull"))
				must(t, err)
				for _, r := range records {
					if !r.IsDir() { // a delivery keeps a directory for each run
						all += "\n" + r.Name() + ": " + k.read(filepath.Join(k.gitDir, "ai-dlc-pull", r.Name()))
					}
				}
				return all
			}

			was := state()
			put(t, k.w.Root, StampRel, strings.Replace(k.read(filepath.Join(k.w.Root, StampRel)), k.th, k.drops, 1))
			if staged {
				git(t, k.w, k.w.Root, "add", "--", StampRel)
			}
			text := k.types("refused", append([]string{PullDeliverVerb}, pair...), 1)
			k.printed("refused", text, []string{PullApplyVerb, k.th, k.drops})
			may := []string{StampRel}
			if staged {
				may = append(may, "index:"+StampRel)
			}
			k.line("refused", text, lineOf(t, text, "git checkout HEAD -- "), may...)
			if now := state(); now != was { // the row before goes on from there
				t.Errorf("after it the project has\n%s\nand before\n%s", now, was)
			}
		})
	}
	t.Run("deliver, another update", func(t *testing.T) {
		basetest.Beside(t)
		k, _ := stopped(t)
		c := k.printed("refused", k.types("refused", []string{PullDeliverVerb, k.b, k.drops}, 1), []string{"pull resolve"})
		if out := k.types("resolve", c[0], 0); !strings.Contains(out, "RESOLVE base="+k.th+" theirs="+k.drops) {
			t.Error(out)
		}
	})

}

// pullCloneOf is the release clone that a project keeps.
func pullCloneOf(t *testing.T, k *newerKit) string {
	t.Helper()
	dir, there, err := CloneFind(k.w, k.w.Root)
	must(t, err)
	if !there {
		t.Fatal("no clone")
	}
	return dir
}

// typedFor types a printed shell line that names its file as <path>, with the file in its place.
func (k *newerKit) typedFor(name, text, begins, path string, may ...string) string {
	k.t.Helper()
	line := lineOf(k.t, text, begins)
	if strings.Count(line, "<path>") != 1 {
		k.t.Fatalf("%s: `%s` names no <path>", name, line)
	}
	out := typedProject{t: k.t, w: k.w}.line(typedFill(line, path), may...)
	if out.Err != nil || out.Exit != 0 {
		k.t.Fatalf("%s: `%s`: exit %d %v\n%s", name, line, out.Exit, out.Err, out.Stderr)
	}
	return string(out.Stdout)
}

// typedFill is the line with its <path>, or <path>..., given as a user types it.
func typedFill(line, path string) string {
	word := "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	if strings.Contains(line, ":<path>'") { // it stands in a quoted word
		word = strings.ReplaceAll(path, "'", `'\''`)
	}
	return strings.Replace(strings.Replace(line, "<path>...", "<path>", 1), "<path>", word, 1)
}

// typed types the commands of the program that text prints, in the rig's own terms.
func (g *pullDeliverRig) typed(name, text string, want ...[]string) {
	g.t.Helper()
	for _, fault := range (typedProject{t: g.t, w: g.w}).typed(text, want...) {
		g.t.Errorf("%s: %s", name, fault)
	}
}

// The commands in the notes of a deliver, for a file whose name a shell takes apart. What the two on an override do is followed where
// the row override-readopt is.
func TestDeliverNotesAreTyped(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	put(t, w.Root, typedOdd, "one\n")
	typedBystanders(t, w.Root)
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-q", "-m", "one")
	put(t, w.Root, typedOdd, "two\n")
	index := func() string { return git(t, w, w.Root, "diff", "--cached", "--name-only", "-z") }

	line := pullOverrideLine{pullOverride: pullOverride{typedOdd, pullLate, "a"}, Blob: "a", Changed: true}
	stamp := []string{"apply readopt-stamp", "--theirs", "T", typedOdd, "readopt"}
	record := []string{"pull record", "B", "T", "--", typedOdd}
	unsure, _ := pullOverrideNote(line, "B", "T")
	line.Live = OvrMerged
	merged, _ := pullOverrideNote(line, "B", "T")
	line.Head, line.Blob = "-", "-"
	fresh, _ := pullOverrideNote(line, "B", "T")
	p := typedProject{t: t, w: w}
	for _, c := range []struct {
		text string
		want [][]string
	}{{unsure, [][]string{{"pull merge", "B", "T", typedOdd}, stamp, record}}, {merged, [][]string{stamp, record}}, {fresh, nil}} {
		for _, fault := range p.typed(c.text, c.want...) {
			t.Error(fault)
		}
	}
	for _, note := range []string{unsure, pullAskedNotes([]KeyLedgerRow{{Family: "conflict-hunk", Path: typedOdd, Theirs: "t"}}, pullSet([]string{typedOdd}), nil)[0]} {
		if out := string(p.line(lineOf(t, note, "git --literal-pathspecs diff -- ")).Stdout); !strings.Contains(out, "+two") {
			t.Errorf("%s shows %q", note, out)
		}
	}
	for _, note := range []string{fresh, pullAgentsNote([]string{typedOdd}, "it")} {
		p.line(lineOf(t, note, "git --literal-pathspecs add -- "), "index:"+typedOdd)
		if got := index(); got != typedOdd+"\x00" {
			t.Errorf("%s stages %q", note, got)
		}
		p.line(lineOf(t, pullKeptNote(typedOdd), "git --literal-pathspecs restore --staged -- "), "index:"+typedOdd)
		if got := index(); got != "" {
			t.Errorf("still staged: %q", got)
		}
	}
}

// A definition the project had changed before the pull, and that changed since: the note's way takes it into the update.
func TestDeliverAgentsNoteIsFollowed(t *testing.T) {
	basetest.Beside(t)
	g := newPullDeliverRig(t)
	at := applyAgentsAt + "it's mine.md"
	put(t, g.w.Root, at, "one\n")
	g.git("add", "-f", "--", at)
	g.git("commit", "-q", "-m", "agent", "--", at)
	put(t, g.w.Root, at, "two\n"+pullAgentStart+"\n")
	p, gitDir, err := pullProject(g.w)
	must(t, err)
	file := filepath.Join(gitDir, "ai-dlc-pull/dirty-snapshot")
	text, err := os.ReadFile(file)
	must(t, err)
	snap, err := pullSnapshotParse(text)
	must(t, err)
	now, err := pullStatusNow(p, true)
	must(t, err)
	for _, r := range now {
		if r.Path == at {
			snap.Rows = append(snap.Rows, r)
		}
	}
	must(t, os.WriteFile(file, pullSnapshotFormat(snap), 0o644))
	put(t, g.w.Root, at, "three\n"+pullAgentStart+"\n")
	r, out, errOut := g.deliver()
	_, note, found := strings.Cut(out, "NOTE deliver-agents-uncommitted ")
	if !found {
		t.Fatalf("no note: %d %s%s", r.Exit, out, errOut)
	}
	typedProject{t: t, w: g.w}.line(lineOf(t, note, "git --literal-pathspecs add -- "), "index:"+at)
	g.typed("the note", note, []string{PullDeliverVerb, "--whole", at, g.base, g.ships})
	r, out, errOut = g.deliver(at)
	if got := g.git("show", "HEAD:"+at); r.Exit != 0 || got != "three\n"+pullAgentStart {
		t.Errorf("deliver again: %d, the commit holds %q\n%s%s", r.Exit, got, out, errOut)
	}
}

// creates types a printed `gh pr create` with a gh that only notes its words. "" for the last one: any file that is there.
func (g *pullDeliverRig) creates(line string, want ...string) {
	g.t.Helper()
	bin := g.t.TempDir()
	must(g.t, os.WriteFile(filepath.Join(bin, "gh"), []byte("#!/bin/bash\nprintf '%s\\0' \"$@\" > \"${0%/*}/got\"\n"), 0o755))
	out := typedProject{t: g.t, w: g.w}.shell(g.w.Root, "PATH="+nextQuote(bin)+":$PATH; "+line)
	got, err := os.ReadFile(filepath.Join(bin, "got"))
	if err != nil {
		g.t.Fatalf("%s: %d %s", line, out.Exit, out.Stderr)
	}
	words := strings.Split(strings.TrimSuffix(string(got), "\x00"), "\x00")
	want = append([]string{"pr", "create"}, want...)
	if n := len(want) - 1; want[n] == "" && len(words) == len(want) {
		if _, err := os.Stat(words[n]); err == nil {
			want[n] = words[n]
		}
	}
	if !slices.Equal(words, want) {
		g.t.Errorf("%s: gh is given %q, want %q", line, words, want)
	}
}

// The gates that a finished step names are typed in a project in which each of the five can tell, with something for one to find: they
// find it, and after its repair the same command passes.
func TestGatesAreFollowed(t *testing.T) {
	basetest.Beside(t)
	const skill = "core/skills/ai-dlc/"
	w, _, r := applyTree(t, skill+"core-manifest.md", skill+"steps/deploy-validate.md", skill+"steps/implementation.md", "core/team-roles/dev.md", "core/team-roles/qa.md")
	_, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: r.Dist.dir})
	must(t, err)
	then := applyAfterPull{Base: r.Base, Theirs: r.Theirs, InFlight: true}.then()
	gates := []string{ApplyGatesVerb, "--base", r.Base, "--theirs", r.Theirs}
	for _, fault := range (typedProject{t: t, w: w}).typed(then, gates, []string{PullFinishVerb, r.Base, r.Theirs}) {
		t.Error(fault)
	}
	ask := func(exit int, says string) {
		t.Helper()
		if got := base.Call(w, gates[0], gates[1:]...); got.Exit != exit || !strings.Contains(string(got.Printed), "POST-WRITE-GATES "+says+"\n") {
			t.Errorf("exit %d, want %d and %s\n%s%s", got.Exit, exit, says, got.Printed, got.PrintedErr)
		}
	}
	applyAt(t, w, ".claude/team-roles/own.md", "use {tool_name}\n", func() { ask(1, "FAIL gates=5/5 pass=4 fail=1 undecided=0") })
	ask(0, "PASS gates=5/5 pass=5 fail=0 undecided=0")
}

// The shell lines that the pull steps print without a command of the program, each typed where it does what the text says of it.
func TestPullLinesAreTyped(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	p := typedProject{t: t, w: w}
	g := func(args ...string) string { return git(t, w, w.Root, args...) }
	put(t, w.Root, typedOdd, "one\n")
	put(t, w.Root, "gone.md", "one\n")
	put(t, w.Root, ".gitignore", "kept/\n")
	typedBystanders(t, w.Root)
	g("add", "-A")
	g("commit", "-q", "-m", "one")
	does := func(text, begins, path string, may ...string) string {
		t.Helper()
		line := typedFill(lineOf(t, text, begins), path)
		if strings.Contains(line, " commit -- ") { // it opens the user's editor
			line = "GIT_EDITOR='echo m >' " + line
		}
		out := p.line(line, may...)
		if out.Exit != 0 {
			t.Fatalf("`%s`: exit %d %s", line, out.Exit, out.Stderr)
		}
		return string(out.Stdout)
	}

	const left = "kept/it's left.md"
	put(t, w.Root, left, "left\n")
	lacks := pullLacksNote([]string{left}, "list")
	does(lacks, "git --literal-pathspecs add -f -- ", left, "index:"+left)
	does(lacks, "git --literal-pathspecs commit -- ", left, typedHead)
	if got := g("show", "HEAD:"+left); got != "left" {
		t.Errorf("the commit holds %q", got)
	}
	must(t, os.Remove(filepath.Join(w.Root, "gone.md")))
	does(pullKeepsNote([]string{"gone.md"}, "list"), "git --literal-pathspecs commit -- ", "gone.md", typedHead, "index:gone.md")
	if got := g("ls-tree", "-r", "--name-only", "HEAD", "--", "gone.md"); got != "" {
		t.Errorf("still in the commit: %s", got)
	}

	if got := does(pullReplacedNote(typedOdd, g("rev-parse", "HEAD:"+typedOdd)), "git show ", ""); got != "one\n" {
		t.Errorf("the staged version is %q", got)
	}

	put(t, w.Root, typedOdd, "two\n")
	untangle := pullUntangleWords("ai-dlc-update/untangle-1")
	const fresh, staged = "it's untangled.md", "staged by the user.md"
	put(t, w.Root, fresh, "one\n")
	put(t, w.Root, staged, "mine\n")
	g("add", "--", staged)
	does(untangle, "git --literal-pathspecs add -- ", fresh, "index:"+fresh)
	does(untangle, "git --literal-pathspecs commit -- ", fresh, typedHead)
	if got := g("show", "--format=", "--name-only", "HEAD"); got != fresh {
		t.Errorf("the untangle's commit holds %q", got)
	}
	g("rm", "-q", "-f", "--", staged)
	does(untangle, "git --literal-pathspecs add -- ", typedOdd, "index:"+typedOdd)
	for _, form := range []string{"apply", "finish"} {
		id := does(pullMovedWords(form, "B", "T", "it", []string{typedOdd}), "git hash-object ", typedOdd)
		if id != g("rev-parse", ":"+typedOdd)+"\n" {
			t.Errorf("%s: the blob is %q", form, id)
		}
	}
	does(pullMovedWords("finish", "B", "T", "it", []string{typedOdd}), "git --literal-pathspecs restore --staged -- ", typedOdd, "index:"+typedOdd)
	if got := g("diff", "--cached", "--name-only"); got != "" {
		t.Errorf("still staged: %s", got)
	}
	does(pullMovedWords("finish", "B", "T", "it", []string{typedOdd}), "git --literal-pathspecs stash push -u -- ", typedOdd, typedOdd, typedStashed)
	if got := g("show", "stash@{0}:"+typedOdd); got != "two" {
		t.Errorf("the stash holds %q", got)
	}
}

// A finish that goes through says that a heading of the project's own has a number of core's, and the command it prints labels it.
func TestLabelOwedIsFollowed(t *testing.T) {
	basetest.Beside(t)
	k := newAppliedKit(t) // the apply labelled the headings that were there
	const more = ".claude/skills/ai-dlc/extensions/other.md"
	pair := []string{k.b, k.th}
	for at, id := range map[string]string{applyOpenExt: "my", more: "other"} {
		put(t, k.w.Root, at, "---\nid: "+id+"\nkind: check\nhooks: steps/new.md\n---\n## 7. Mine\n")
	}
	text := k.types("the finish", append([]string{PullFinishVerb}, pair...), 0)
	if !strings.Contains(text, applyOpenExt+":6: ") || !strings.Contains(text, "pull: 1 more heading(s) ") {
		t.Fatal(text)
	}
	label := k.printed("the finish", text, []string{ApplyRelabelVerb, "--theirs", k.th, "--write"})[0]
	k.types("the label", label, 0)
	if got := k.read(filepath.Join(k.w.Root, more)); !strings.Contains(got, "\n## 7. [ext:other] Mine\n") {
		t.Errorf("no label: %q", got)
	}
}
