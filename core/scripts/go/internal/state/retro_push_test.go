package state

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestRetroPushDecide(t *testing.T) {
	basetest.Beside(t)
	line := "1 REFUSED abc"
	for _, c := range []struct {
		state          record.PrepushState
		line, answered string
		want           string
	}{
		{record.PrepushBlocked, "1 BLOCKED abc", "", retroPushRefused},
		{record.PrepushRefusedTwice, line, "", retroPushRefused},
		{record.PrepushRefusedTwice, line, line, retroPushRefused},
		{record.PrepushRefusedOnce, line, "", retroPushAgain},
		{record.PrepushRefusedOnce, line, "0 REFUSED abc", retroPushAgain},
		{record.PrepushRefusedOnce, line, line, retroPushNoVerdict},
		{record.PrepushGreen, "1 GREEN abc", "", retroPushNoVerdict},
		{record.PrepushNone, "", "", retroPushNoVerdict},
		{record.PrepushUnreadable, "", "", retroPushNoVerdict},
	} {
		if got, why := retroPushDecide(record.PrepushAnswer{State: c.state, Line: c.line, Record: "/r"}, c.answered); got != c.want || why == "" {
			t.Errorf("%s answered %q: %s (%s), want %s", c.state, c.answered, got, why, c.want)
		}
	}
}

func TestRetroBlocked(t *testing.T) {
	basetest.Beside(t)
	k := retroFrom(t, retroOne, nil)
	head := k.git("rev-parse", "HEAD")
	path := record.PrepushStateFor(k.w, k.w.Root, "").Record
	flag := record.HandoffPauseFlagPath(k.w)
	records := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	paused := func(label string, want bool) {
		t.Helper()
		if _, err := os.Stat(flag); (err == nil) != want {
			t.Errorf("%s: the pause flag is up: %v", label, err == nil)
		}
		os.Remove(flag)
	}
	verb := func(label string, exit int, outcome string, prints ...string) {
		t.Helper()
		if out := k.want(label, exit, outcome, RetroBlocked, nil, prints...); strings.Count(out, "ever --no-verify") != 1 {
			t.Errorf("%s: %s", label, out)
		}
		paused(label, outcome != retroPushAgain)
	}
	verb("no record", 1, retroPushNoVerdict, "PUSH: HARD_BLOCK push failed and the pre-push hook recorded no refusal", "REPORT to the operator in ONE line")
	records("1 REFUSED " + head + "\n")
	verb("refused once", 1, retroPushAgain, "PUSH: REPUSH ", "run `scripts/ai-dlc/go/ai-dlc retro blocked` again")
	verb("the push again never reached the hook", 1, retroPushNoVerdict, "already answered with a re-push")
	records("1 REFUSED " + head + "\n2 REFUSED " + head + "\n")
	verb("refused twice", 0, retroPushRefused, "PUSH: HARD_BLOCK push refused by the pre-push hook")
	records("1 GREEN " + head + "\n")
	verb("green", 1, retroPushNoVerdict, "is GREEN")
	records("1 BLOCKED " + head + "\n2 REFUSED " + head + "\n")
	verb("a new refusal", 1, retroPushAgain)
	records("1 BLOCKED " + strings.Repeat("0", 40) + "\n")
	verb("another commit's", 1, retroPushNoVerdict)
	k.want("an argument", 2, "", RetroBlocked, []string{"x"})
	paused("an argument", false)
	if err := os.MkdirAll(flag, 0o755); err != nil {
		t.Fatal(err)
	}
	k.want("the flag cannot be put up", 2, "", RetroBlocked, nil, "REPORT to the operator in ONE line", "HARD_BLOCK could not touch")
}

func TestRetroSprintClose(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	k.schema("sprint-status.json")
	view := retroStateRel(retroImpl, "sprint-status"+".yaml")
	k.put(view, "sprint: 7\nstatus: in-progress\n")
	k.want("another sprint", 1, "refused", RetroSprintClose, []string{"8", "done"}, "SPRINT-CLOSE: HARD_BLOCK")
	if k.get(view) != "sprint: 7\nstatus: in-progress\n" {
		t.Error("a refusal wrote")
	}
	k.want("closed", 0, "closed", RetroSprintClose, []string{"7", "all merged"}, "SPRINT-CLOSE: sprint 7 envelope closed")
	got := k.get(view)
	for _, want := range []string{"all merged", retroDocRel("7"), "envelope_status: done"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in\n%s", want, got)
		}
	}
	k.want("again", 0, "closed", RetroSprintClose, []string{"7", "all merged"})
	if k.get(view) != got {
		t.Error("a second close wrote")
	}
	for name, args := range map[string][]string{"no evidence": {"7"}, "blank evidence": {"7", " "}, "no number": {"s7", "x"}} {
		k.want(name, 2, "", RetroSprintClose, args)
	}
	k.want("evidence of two lines", 2, "refused", RetroSprintClose, []string{"7", "a\nstatus: open"})
}
