package update

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// One apply and one finish each read the release through one reader: no whole commit, tree or file of it is asked for twice.
func TestPullReadsTheReleaseOnce(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	asked := map[string]int{}
	run := k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		line := strings.Join(c.Argv, " ")
		for _, kind := range []string{"git cat-file blob ", "git ls-tree -r -t -l -z --full-tree ", "git rev-parse -q --verify --end-of-options " + k.b, "git rev-parse -q --verify --end-of-options " + k.th} {
			if strings.HasPrefix(line, kind) && strings.Contains(c.Dir, cloneDir) {
				asked[line]++
			}
		}
		return run(c)
	}
	for _, verb := range []string{PullApplyVerb, PullFinishVerb} {
		clear(asked)
		k.types(verb, []string{verb, k.b, k.th}, 0)
		if len(asked) < 5 {
			t.Errorf("%s: only %d questions about the release were seen: %v", verb, len(asked), asked)
		}
		for line, n := range asked {
			if n != 1 {
				t.Errorf("%s: %d times: %s", verb, n, line)
			}
		}
	}
}

// One delivery reads the files of the release once too, its look at whether the update is whole, its commit's notes and its subject included. The drain of the ledger
// opens a reader of its own and looks up one file, so the list of the release's files is read once more.
func TestDeliverReadsTheReleaseOnce(t *testing.T) {
	basetest.Beside(t)
	k, _ := newFinishedKit(t)
	asked := map[string]int{}
	looks, run := 0, k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		line := strings.Join(c.Argv, " ")
		if c.Dir == k.w.Root && line == "git rev-parse --show-prefix" {
			looks++
		}
		if strings.Contains(c.Dir, cloneDir) && (strings.HasPrefix(line, "git cat-file blob ") || strings.HasPrefix(line, "git ls-tree -r -t -l -z --full-tree ")) {
			asked[line]++
		}
		return run(c)
	}
	k.types("the delivery", []string{PullDeliverVerb, k.b, k.th}, 0)
	if looks != 3 { // the step's own, and the two of the pull request's body, which is measured before the commit and made after it
		t.Errorf("the delivery looks at the project %d times", looks)
	}
	if len(asked) < 5 {
		t.Errorf("only %d questions about the release were seen: %v", len(asked), asked)
	}
	for line, n := range asked {
		want := 1
		if line == "git ls-tree -r -t -l -z --full-tree "+k.th {
			want = 2
		}
		if n != want {
			t.Errorf("%d times: %s", n, line)
		}
	}
}

// A step opens the project once through pullProject before its first write. A step that leaves a record opens it once more at its end.
func TestPullLooksAtTheProjectOnce(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	looks, run := 0, k.w.Run
	k.w.Run = func(c base.Cmd) base.Out {
		if c.Dir == k.w.Root && slices.Equal(c.Argv, []string{"git", "rev-parse", "--show-prefix"}) {
			looks++
		}
		return run(c)
	}
	for _, c := range []struct {
		verb string
		want int
	}{{PullDryRunVerb, 1}, {PullApplyVerb, 2}, {PullFinishVerb, 2}} {
		looks = 0
		k.types(c.verb, []string{c.verb, k.b, k.th}, 0)
		if looks != c.want {
			t.Errorf("%s looks %d times, not %d", c.verb, looks, c.want)
		}
	}
}

// What a step wrote is recorded at its end through the World the end is given, never through the step's own reader: after a
// signal a command of the step's World does not come back.
func TestPullLeavesWithAReaderOfItsOwn(t *testing.T) {
	basetest.Beside(t)
	k := newNewerKit(t)
	k.at(k.from, k.b)
	put(t, k.w.Root, "mine.txt", "one\n")
	k.commit()
	put(t, k.w.Root, "mine.txt", "two\n") // changed before the update and after it: the release is asked whether it ships it
	k.types("the apply", []string{PullApplyVerb, k.b, k.th}, 0)

	asked := 0
	spent := k.w
	spent.Run = func(base.Cmd) base.Out {
		asked++
		return base.Out{Exit: -1, Err: errors.New("the step's World is spent")}
	}
	read, run := 0, k.w.Run
	w := k.w
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "ls-tree") && strings.Contains(c.Dir, cloneDir) {
			read++
		}
		return run(c)
	}
	dir, there, err := CloneFind(k.w, k.w.Root)
	if err != nil || !there {
		t.Fatal(there, err)
	}
	err = pullLeave(w, pullPair{root: k.w.Root, dist: dir, from: k.b, theirs: k.th, rel: DistOpen(spent, dir)}, SelfupArtifacts)
	if err != nil || asked != 0 {
		t.Errorf("the step's reader was asked %d times: %v", asked, err)
	}
	if read == 0 {
		t.Error("the control: the release was not read, so this shows nothing")
	}
}
