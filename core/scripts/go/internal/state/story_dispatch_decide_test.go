package state

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// Must-not 1, 34
func TestStoryDispatchParse(t *testing.T) {
	for _, args := range [][]string{nil, {"s3-1-1"}} {
		if _, usage, _ := storyDispatchParse(args); !usage {
			t.Errorf("%q: no usage", args)
		}
	}
	for _, c := range []struct {
		args []string
		want storyDispatchCall
	}{
		{[]string{"s323-3-1", "HEAD"}, storyDispatchCall{"s323-3-1", "323", "3-1", "HEAD", "dev"}},
		{[]string{"s3-a_B", "b", "--teammate", "dev.2"}, storyDispatchCall{"s3-a_B", "3", "a_B", "b", "dev.2"}},
	} {
		if got, usage, bad := storyDispatchParse(c.args); usage || bad != "" || got != c.want {
			t.Errorf("%q: %+v %v %q", c.args, got, usage, bad)
		}
	}
	for _, args := range [][]string{
		{"s3-1.1", "HEAD"}, {"s3-", "HEAD"}, {"s3--1", "HEAD"}, {"s-1", "HEAD"}, {"s3x-1", "HEAD"}, {"3-1", "HEAD"},
		{"S3-1", "HEAD"}, {"s3-1/2", "HEAD"}, {"s3-\u00e9", "HEAD"}, {"s3-1", ""}, {"s3-1", "--all"},
		{"s3-1", "HEAD", "x"}, {"s3-1", "HEAD", "--teammate"}, {"s3-1", "HEAD", "--teammate", ""},
		{"s3-1", "HEAD", "--teammate", "a b"}, {"s3-1", "HEAD", "--teammate", "a", "b"},
	} {
		if _, usage, bad := storyDispatchParse(args); usage || bad == "" {
			t.Errorf("%q was taken", args)
		}
	}
}

// Must-not 2
func TestStoryDispatchAsked(t *testing.T) {
	for _, c := range []struct {
		declared   string
		exit       int
		dispatched string
		ask, bad   bool
	}{
		{"", 0, "", false, false},
		{"cmd", 0, "yes", false, false},
		{"cmd", 0, "no", true, false},
		{" ", 0, "no", true, false},
		{"cmd", 0, "", false, true},
		{"cmd", 2, "", false, true},
		{"cmd", 2, "yes", false, true},
	} {
		if ask, bad := storyDispatchAsked(c.declared, c.exit, c.dispatched); ask != c.ask || bad != c.bad {
			t.Errorf("%+v: %v %v", c, ask, bad)
		}
	}
}

// Must-not 6
func TestStoryDispatchOwed(t *testing.T) {
	call := storyDispatchCall{"s3-1-1", "3", "1-1", "HEAD", "dev-2"}
	at := storyDispatchPlaces("/r/p", call)
	if at.Worktree != "/r/p-s3-story-1-1" || at.Branch != "dev/sprint-3/story-1-1" || at.Deliverable != at.Worktree+"/"+record.OutputName+"/implementation-artifacts/s3/dev-1-1.md" {
		t.Fatalf("%+v", at)
	}
	steps := map[string]string{ // what is missing, and how its step reads
		"dispatch":    "the dispatch commit: scripts/ai-dlc/go/ai-dlc round merge record-dispatch s3-1-1 <the commit " + at.Worktree + " was cut from> (<base> names SHA now)",
		"worktree":    "the line `worktree: " + at.Worktree + "` at the end of /rec",
		"deliverable": "the line `deliverable: " + at.Deliverable + "` at the end of /rec",
		"row":         "the snapshot row: scripts/ai-dlc/go/ai-dlc story transition s3-1-1 ready-for-dev in-progress dev-2 --no-seam",
	}
	order := []string{"dispatch", "worktree", "deliverable", "row"}
	for mask := 0; mask < 1<<len(order); mask++ {
		st := storyDispatchState{Worktree: true, Has: map[string]string{}}
		var want []string
		for i, k := range order {
			switch {
			case mask&(1<<i) == 0:
				want = append(want, steps[k])
			case k == "row":
				st.Row = true
			default:
				st.Has[k] = "v"
			}
		}
		want = append(want, "the brief to the teammate, its first line `Deliverable: "+at.Deliverable+"`, with the line `<lead engine>: /e`")
		if got := storyDispatchOwed(call, at, "/rec", "SHA", "/e", st); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%04b:\n%s\nwant\n%s", mask, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	for branch, want := range map[bool]string{false: "the whole dispatch: scripts/ai-dlc/go/ai-dlc story dispatch s3-1-1 <base>", true: "the whole dispatch: scripts/ai-dlc/go/ai-dlc story dispatch s3-1-1 <base>, once the branch " + at.Branch + " is removed"} {
		if got := storyDispatchOwed(call, at, "/rec", "SHA", "/e", storyDispatchState{Branch: branch}); len(got) != 1 || got[0] != want {
			t.Errorf("no worktree, branch %v: %q", branch, got)
		}
	}
	// A part that could not be looked at is named with the reason, and is neither owed nor done.
	no := errors.New("made to fail")
	for _, c := range []struct {
		st      storyDispatchState
		owed    int
		unknown string
	}{
		{storyDispatchState{Worktree: true}, 5, ""},
		{storyDispatchState{Worktree: true, HasErr: no}, 2, "whether /rec holds the dispatch commit, the worktree line and the deliverable line: made to fail"},
		{storyDispatchState{Worktree: true, RowErr: no}, 4, "whether the snapshot holds the row of this dispatch: made to fail"},
		{storyDispatchState{WorktreeErr: no}, 5, "whether the worktree " + at.Worktree + " was made: made to fail"},
		{storyDispatchState{BranchErr: no}, 1, "whether the branch " + at.Branch + " was made: made to fail"},
		{storyDispatchState{BranchErr: errors.New("a\x1b\nowed: b")}, 1, "whether the branch " + at.Branch + " was made: " + `"a\x1b\nowed: b"`},
	} {
		owed := storyDispatchOwed(call, at, "/rec", "SHA", "/e", c.st)
		if got := strings.Join(storyDispatchUnchecked(at, "/rec", c.st), "\n"); got != c.unknown || len(owed) != c.owed {
			t.Errorf("%+v: %q, %d owed %q", c.st, got, len(owed), owed)
		}
	}
	if got := storyDispatchStands(at, "/rec", storyDispatchState{}); got != "nothing" {
		t.Errorf("nothing stands: %q", got)
	}
}

// Must-not 5
func TestStoryDispatchDiffers(t *testing.T) {
	at := storyDispatchPlaces("/r/p", storyDispatchCall{"s3-1-1", "3", "1-1", "HEAD", "dev"})
	for _, c := range []struct {
		has  map[string]string
		want bool
	}{
		{nil, false},
		{map[string]string{"dispatch": "x"}, false},
		{map[string]string{"worktree": at.Worktree, "deliverable": at.Deliverable}, false},
		{map[string]string{"worktree": at.Worktree + "/"}, true},
		{map[string]string{"worktree": at.Worktree, "deliverable": "/elsewhere"}, true},
	} {
		if got := storyDispatchDiffers(c.has, at); (got != "") != c.want {
			t.Errorf("%v: %q", c.has, got)
		}
	}
}

// Must-not 6
func TestStoryDispatchRowIn(t *testing.T) {
	for text, want := range map[string]bool{
		"- T story s3-1-1 ready-for-dev->in-progress (dev-9)\n": true,
		"- T story s3-1-10 ready-for-dev->in-progress (dev)\n":  false,
		"- T story xs3-1-1 ready-for-dev->in-progress (dev)\n":  false,
		"- T story s3-1-1 in-progress->review (dev)\n":          false,
		"- T story s3-1-1 ready-for-dev->in-progress-2 (dev)\n": false,
	} {
		if storyDispatchRowIn([]byte(text), "s3-1-1") != want {
			t.Errorf("%q: not %v", text, want)
		}
	}
}

// The engine of the brief, and of the step that says to send it, is written as a shell reads it back.
func TestStoryDispatchEngineLineIsAShellWord(t *testing.T) {
	call := storyDispatchCall{Name: "s3-1-1", Teammate: "dev-2"}
	at := storyDispatchPlaces("/r/p", call)
	const want = "<lead engine>: '/e x/scripts/ai-dlc'"
	if got := storyDispatchText(call, at, "SHA", "/e x/scripts/ai-dlc"); !strings.Contains(got, "\n"+want+"\n") {
		t.Errorf("brief: %q", got)
	}
	owed := storyDispatchOwed(call, at, "/rec", "SHA", "/e x/scripts/ai-dlc", storyDispatchState{Worktree: true, Has: map[string]string{}})
	if last := owed[len(owed)-1]; !strings.HasSuffix(last, ", with the line `"+want+"`") {
		t.Errorf("owed: %q", last)
	}
}
