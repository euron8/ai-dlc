package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// openWorld is a project in which each operation of git can be begun and stops on own.md.
type openWorld struct {
	*pullWholeWorld
	patch string
}

// openLay is the project before the update, with a branch theirs that conflicts with main. It says the patch of that branch.
func openLay(k *newerKit) (remote, patch string) {
	k.t.Helper()
	k.at(k.from, k.b)
	remote = k.github()
	g := func(args ...string) string { return git(k.t, k.w, k.w.Root, args...) }
	own := func(text string) { put(k.t, k.w.Root, "own.md", text); k.commit() }
	own("one\n")
	g("checkout", "-q", "-b", "theirs")
	own("two\n")
	put(k.t, k.w.Root, "more.md", "more\n")
	k.commit()
	at := filepath.Join(k.t.TempDir(), "two.patch")
	g("format-patch", "-q", "-2", "--output="+at)
	g("checkout", "-q", "main")
	own("three\n")
	return remote, k.read(at)
}

var (
	openKept = settled(openLay)
	// openFinishedKept has the update applied and finished, too.
	openFinishedKept = settled(func(k *newerKit) (remote, patch string) {
		remote, patch = openLay(k)
		k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)
		k.types("the finish", []string{PullFinishVerb, k.b, k.th}, 0)
		return remote, patch
	})
)

func newOpenWorld(t *testing.T, from *settledKept) *openWorld {
	t.Helper()
	basetest.Beside(t)
	k, remote, patch := from.kit(t)
	pair := []string{k.b, k.th}
	o := &openWorld{&pullWholeWorld{newerKit: k, pair: pair, remote: remote, deliver: append([]string{PullDeliverVerb}, pair...)}, filepath.Join(t.TempDir(), "two.patch")}
	must(t, os.WriteFile(o.patch, []byte(patch), 0o644))
	return o
}

// openRows: the commands, what the refusal calls the operation, the mark that git leaves of it, and after which ends the printed apply is
// run: after away, and after git's --continue.
var openRows = []struct {
	name        string
	begin, away []string
	what, mark  string

	onAfterAway, onAfterContinue bool
}{
	{"merge", []string{"merge", "theirs"}, []string{"merge", "--abort"}, "merge", "MERGE_HEAD", true, true},
	{"cherry-pick", []string{"cherry-pick", "theirs~1"}, []string{"cherry-pick", "--abort"}, "cherry-pick", "CHERRY_PICK_HEAD", false, false},
	{"revert", []string{"revert", "--no-edit", "main~1"}, []string{"revert", "--abort"}, "revert", "REVERT_HEAD", false, false},
	{"git am", []string{"am", "-3", "the patch"}, []string{"am", "--abort"}, "git am", "rebase-apply/applying", false, false},
	{"rebase", []string{"rebase", "theirs"}, []string{"rebase", "--abort"}, "rebase", "rebase-merge", false, false},
	{"rebase by patches", []string{"rebase", "--apply", "theirs"}, []string{"rebase", "--abort"}, "rebase", "rebase-apply", false, false},
	{"a series, after a commit by hand", []string{"cherry-pick", "theirs~1", "theirs"}, nil, pullSeries, "sequencer", false, false},
	{"a series, left over after a reset", []string{"cherry-pick", "theirs", "theirs~1", "theirs~2"}, nil, pullSeries, "sequencer", true, false},
}

func (o *openWorld) git(args ...string) base.Out {
	return base.Git(o.w, o.w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "core.editor=true"}, args...)...)
}

// stops begins the operation of a row, and resolves and stages its conflict: from there git lets a checkout go through.
func (o *openWorld) stops(row int) {
	o.t.Helper()
	r := openRows[row]
	begin := append([]string{}, r.begin...)
	if r.name == "git am" {
		begin[2] = o.patch
	}
	if out := o.git(begin...); out.Exit == 0 || !strings.Contains(o.g("status", "--porcelain", "--", "own.md"), "own.md") {
		o.t.Fatalf("no conflict: %d %s%s", out.Exit, out.Stdout, out.Stderr)
	}
	if strings.HasSuffix(r.name, "a reset") {
		o.g("reset", "-q", "--hard")
		put(o.t, o.w.Root, "own.md", "staged since\n")
		o.g("add", "own.md")
		o.marked(row)
		return
	}
	put(o.t, o.w.Root, "own.md", "resolved\n")
	o.g("add", "own.md")
	if r.mark == "sequencer" {
		if out := o.git("commit", "-q", "-m", "by hand"); out.Exit != 0 {
			o.t.Fatalf("%s%s", out.Stdout, out.Stderr)
		}
		if _, err := os.Lstat(filepath.Join(o.gitDir, "CHERRY_PICK_HEAD")); err == nil {
			o.t.Fatal("the pick is still open")
		}
	}
	o.marked(row)
}

// away ends the operation: a series by the command that the refusal prints, which leaves every commit and what is staged.
func (o *openWorld) away(row int, text string) {
	o.t.Helper()
	takes := strings.Contains(text, midwayTakes)
	if args := openRows[row].away; args != nil {
		if o.g(args...); !takes {
			o.t.Errorf("what an abort takes is not said: %s", text)
		}
		return
	}
	state := func() string { return o.g("rev-parse", "HEAD") + o.g("status", "--porcelain", "-uall") }
	was := state()
	o.line("refused", text, "git cherry-pick --quit", "git:sequencer/abort-safety", "git:sequencer/head", "git:sequencer/todo")
	if _, err := os.Lstat(filepath.Join(o.gitDir, "sequencer")); err == nil || state() != was || takes || strings.Contains(text, "none of its changes") {
		o.t.Errorf("%s\nthen\n%s\n%s", was, state(), text)
	}
}

func (o *openWorld) marked(row int) {
	o.t.Helper()
	if _, err := os.Lstat(filepath.Join(o.gitDir, openRows[row].mark)); err != nil {
		o.t.Fatalf("the operation is not open: %v", err)
	}
}

// says is the refusal: it names the operation, and leaves everything as it was, the mark too.
func (o *openWorld) says(row int, what string, command []string) string {
	o.t.Helper()
	state := func() string {
		all := o.g("rev-parse", "HEAD") + o.g("branch", "--show-current") + o.g("status", "--porcelain", "-uall")
		if dir, _ := os.ReadDir(filepath.Join(o.gitDir, "ai-dlc-pull")); command[0] == PullApplyVerb { // a delivery keeps a record of each run
			for _, d := range dir {
				all += "\n" + d.Name()
			}
		}
		return all
	}
	was := state()
	text := o.types("refused", command, 1)
	if !strings.Contains(text, "REFUSED "+what+" rc=1") || !strings.Contains(text, "a "+openRows[row].what+" is ") {
		o.t.Fatalf("not refused as %s: %s", openRows[row].what, text)
	}
	if now := state(); now != was {
		o.t.Errorf("something was written:\n%s\nthen\n%s", was, now)
	}
	o.marked(row)
	return text
}

// ended says that the operation is over for the one question that an apply, a finish and a delivery ask about it.
func (o *openWorld) ended() {
	o.t.Helper()
	if what, err := pullOpen(o.w, o.gitDir); what != "" || err != nil {
		o.t.Errorf("a %q is still open: %v", what, err)
	}
}

// An apply makes a branch, and git's checkout ends a merge there without a word. The user's operation is still open after the refusal,
// its abort works, and no operation is open then. The printed apply goes through where the project stands otherwise than before: after an
// abort, after a commit that ends the operation, and with a file still staged.
func TestApplyInTheMiddle(t *testing.T) {

	goesOn := func(o *openWorld, command []string) {
		o.t.Helper()
		o.types("the apply", command, 0)
		o.does(PullFinishVerb, 0)
	}
	for i, row := range openRows {
		if row.away != nil {
			t.Run(row.name+", finished", func(t *testing.T) {
				o := newOpenWorld(t, openKept)
				o.stops(i)
				command := append([]string{PullApplyVerb}, o.pair...)
				o.says(i, "apply-midway", command)
				if out := o.git(row.away[0], "--continue"); out.Exit != 0 {
					t.Fatalf("%s%s", out.Stdout, out.Stderr)
				}
				if o.ended(); row.onAfterContinue {
					goesOn(o, command)
				}
			})
		}
		t.Run(row.name, func(t *testing.T) {
			o := newOpenWorld(t, openKept)
			o.stops(i)
			command := append([]string{PullApplyVerb}, o.pair...)
			text := o.says(i, "apply-midway", command)
			again := o.printed("refused", text, command)[0]
			o.away(i, text)
			if o.ended(); row.onAfterAway {
				goesOn(o, again)
			}
		})
	}
	t.Run("begun on the update's own branch", func(t *testing.T) {
		o := newOpenWorld(t, openKept)
		o.does(PullApplyVerb, 0)
		o.stops(0)
		again := append([]string{PullApplyVerb}, o.pair...)
		o.says(0, "apply-midway", again)
		o.g("merge", "--abort")
		o.types("the apply", again, 0)
		o.does(PullFinishVerb, 0)
		o.delivered(o.deliver)
	})
}

// A series whose stopped commit the user made by hand is open for a delivery too. In a rebase git has no branch: that is refused by name.
func TestDeliverInASeries(t *testing.T) {
	for i, row := range openRows {
		if row.what != pullSeries {
			continue
		}
		t.Run(row.name, func(t *testing.T) {
			o := newOpenWorld(t, openFinishedKept)
			if row.name == "a series, left over after a reset" { // the reset would take the update
				o.g("add", "-A")
				o.g("commit", "-q", "-m", "the update, by hand")
			}
			o.stops(i)
			text := o.says(i, "deliver-midway", o.deliver)
			again := o.printed("refused", text, o.deliver)[0]
			o.away(i, text)
			o.delivered(again)
		})
	}
}
