package state

import "testing"

// The command that puts the views back names a worktree whose path holds a line end on one line.
func TestStoryTransitionUndoOneLine(t *testing.T) {
	t.Parallel()
	for wt, want := range map[string]string{
		"a\nb":  `git -C $'a\012b'`,
		"/x/wt": "git -C '/x/wt'",
	} {
		if got := storyTransitionAt(wt); got != want {
			t.Errorf("%q: %s, want %s", wt, got, want)
		}
		if got := storyTransitionUndo(wt, []string{"v"}); got != want+" checkout -- v" {
			t.Errorf("%q: %s", wt, got)
		}
	}
}
