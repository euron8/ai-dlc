package extract

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// Each line that a call is judged by is one its program prints today: the format is in that program's source, and what
// it prints matches, with the value in the group.
func TestTheProgramsStillSayIt(t *testing.T) {
	const nonce = "requirements-20300102T000005Z"
	for _, c := range []struct {
		says         *regexp.Regexp
		file, format string
		args         []any
		want         string
	}{
		{saysWritten, "record/snapshot_update.go", `%s%d op(s) written to %s (stamp check passed on %d added line(s))`, []any{"x: ", 1, "y", 0}, ""},
		{saysPosition, "state/deploy_verbs.go", `RECORD: %s: %s`, []any{stepKey, "retro.md"}, "retro.md"},
		{saysPaused, "state/retro_push.go", `%s: HARD_BLOCK %s (%s); pause flag set at %s; never --no-verify`, []any{"FINISH", "x", "y", "z"}, ""},
		{saysPaused, "state/session_blocked.go", `pause flag set; the entry marker stays`, nil, ""},
		{saysPaused, "state/session_handoff.go", `driver signal touched, pause flag set, entry marker cleared.`, nil, ""},
		{saysCleared, "state/session_handoff.go", `the pause flag is absent: %s`, []any{"x"}, ""},
		{saysArms, "gate/arms_decide.go", `%s%s arms PASS nonce=%s %s`, []any{record.LookGateRun, "requirements", nonce, "pass=1"}, nonce},
		{saysArms, "gate/arms_decide.go", `%s%s arms ADJUDICATE nonce=%s %s`, []any{record.LookGateRun, "requirements", nonce, "pass=1"}, nonce},
		{saysClose, "gate/close_rows_decide.go", `%s%s close PASS nonce=%s pass=%d`, []any{record.LookGateRun, "requirements", nonce, 1}, nonce},
		{saysNoGate, "record/checkpoint.go", `%s: no gate is open at %s`, []any{"x", nonce}, ""},
		{saysFinished, "state/retro_finish.go", `FINISH: sprint %s closed and pushed`, []any{"12"}, "12"},
	} {
		src, err := os.ReadFile("../" + c.file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), c.format) {
			t.Errorf("%s does not print %q any more", c.file, c.format)
		}
		m := c.says.FindStringSubmatch(fmt.Sprintf(c.format, c.args...))
		if m == nil || c.want != "" && m[1] != c.want {
			t.Errorf("%s: %q is read as %q", c.file, c.format, m)
		}
	}
	src, err := os.ReadFile("../gate/transition.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `"lead rows owed at " + nonce + ": " + rows`) || saysOwed.FindStringSubmatch("lead rows owed at "+nonce+": none") == nil {
		t.Error("gate/transition.go does not print the rows owed as it is read")
	}
}
