package round

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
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
	var out bytes.Buffer
	waitStatusRun(base.World{Stdout: &out, Stderr: &out}, []string{"--" + pathlineName})
	pathlineHeld(t, "wait refusal", out.String())

	pathlineHeld(t, "brief", briefMapNo(pathlineName, errors.New("unread")).Text)
	pathlineHeld(t, "brief error", briefMapNo("doc", errors.New(pathlineName)).Text)

	pathlineHeld(t, "refusal list", strings.Join(mergeAdvShownAll([]string{"first", pathlineName}), "\n"))
}
