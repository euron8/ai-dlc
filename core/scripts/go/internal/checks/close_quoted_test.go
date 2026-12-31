package checks

import (
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A commit's line opens with its verdict whatever its class, reasons or file name hold, and each odd one is quoted.
func TestCloseTrunkCommitLineQuoted(t *testing.T) {
	t.Parallel()
	got := closeTrunkCommitLine("abc", "k", "", []string{"ok", "a\nb"}, "", "")
	if want := "  FAIL    abc (k): ok; " + strconv.Quote("a\nb") + ";"; got != want {
		t.Errorf("odd reason: %q, want %q", got, want)
	}
	got = closeTrunkCommitLine("abc", "k\x01", closeTrunkUnjudge, nil, closeTrunkTreeShell, "s\n.sh")
	if want := "  NOT-JUDGED abc (" + strconv.Quote("k\x01") + "): this program's own lines were not re-run: its tree holds " + strconv.Quote("s\n.sh") + " and not this program"; got != want {
		t.Errorf("odd file name: %q, want %q", got, want)
	}
}

// The answers that name the log keep its name on their line.
func TestCloseCycleLogNameQuoted(t *testing.T) {
	t.Parallel()
	path := "a\nb.md"
	if got := closeCycleNoLog(path).Err; len(got) != 1 || got[0] != "ERROR: validation log file missing: "+strconv.Quote(path) {
		t.Errorf("no log: %q", got)
	}
	if got := closeCycleNoSections(path, 3).Out; len(got) == 0 || !strings.Contains(got[0], strconv.Quote(path)+" exists") || strings.Contains(got[0], "\n") {
		t.Errorf("no section: %q", got)
	}
}

// A violation's key that would not print on one line is quoted in its row.
func TestSpawnViolationKeyQuoted(t *testing.T) {
	basetest.Beside(t)
	w, _ := spawnWorld(t, `{"name":"d\u2028x","role":"dev","tier_pinned":"opus"}`)
	spawnWant(t, "an odd name", Spawn(w, spawnTestArgs), 1, SpawnOutcomeFindings, "violation-rows", strconv.Quote("d\u2028x")+"\tcite\t-")
}
