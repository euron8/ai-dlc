package state

import (
	"strings"
	"testing"

	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// pathlineName is a name whose second line a raw print would begin an output line with.
const pathlineName = "a\nZZpathline"

func pathlineHeld(t *testing.T, kind, printed string) {
	t.Helper()
	if !strings.Contains(printed, `a\nZZpathline`) {
		t.Errorf("%s: the name is not printed quoted: %q", kind, printed)
	}
	for _, line := range strings.Split(printed, "\n") {
		if strings.HasPrefix(line, "ZZpathline") {
			t.Errorf("%s: a file's name begins a line: %q", kind, printed)
		}
	}
}

func TestPathNamesBeginNoLine(t *testing.T) {
	_, why := retroPushDecide(record.PrepushAnswer{State: record.PrepushGreen, Record: "/r/" + pathlineName}, "")
	pathlineHeld(t, "push record", why)

	pathlineHeld(t, "dispatch stands", storyDispatchStands(storyDispatchPlace{Worktree: "/r/" + pathlineName}, "/r/record", storyDispatchState{Worktree: true}))

	_, _, err := sprintGroundStory(pathlineName, []byte{0}, "AC1")
	if err == nil {
		t.Fatal("a story with a NUL byte was read")
	}
	pathlineHeld(t, "story ground", err.Error())

	line, _ := requirementsSealAnswer(pathlineName, "sha", seal.Recorded{Status: seal.RecordAppended}, nil)
	pathlineHeld(t, "seal line", line)
}
