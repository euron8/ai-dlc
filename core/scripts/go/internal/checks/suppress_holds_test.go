package checks

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// holdRow is a metrics row of check 5 in a sprint, naming a story, or none for "".
func holdRow(at, sprint, story, verdict, more string) string {
	if story != "" {
		more += `,"story":"` + story + `"`
	}
	return suppressLine(at, "core", "5", verdict, `,"sprint":`+sprint+more)
}

// A story's failure holds its check until that story passes, a row with no story passes, or a later sprint
// records the check. Rows with no story read as they did.
func TestSuppressStoryHolds(t *testing.T) {
	e := suppressEntry("e", "5", "1", suppressAt)
	one := func(at, story, verdict string) string { return holdRow(at, "4", story, verdict, "") }
	first := one(suppressG1, "1-1", "FAIL")
	held := func(name, later string) suppressTry {
		return suppressTry{name: name, pending: e, metrics: first + later, rules: SuppressRuleExpired, says: "for story 1-1 (FAIL at " + suppressG1 + ")"}
	}
	suppressRun(t, []suppressTry{
		held("another story passes", one(suppressG2, "1-2", "PASS")),
		held("the story reads NA", one(suppressG2, "1-1", "NA")),
		held("the story is deferred", one(suppressG2, "1-1", "DEFERRED")),
		held("another story of the sprint reads NA", one(suppressG2, "", "NA")),
		{name: "the same story passes", pending: e, metrics: first + one(suppressG2, "1-1", "PASS")},
		{name: "a row with no story passes", pending: e, metrics: first + one(suppressG2, "1-2", "NA") + one(suppressG3, "", "PASS")},
		{name: "a later sprint records it", pending: e, metrics: first + holdRow(suppressG2, "5", "2-1", "PASS", "")},
		{name: "a later sprint with no story", pending: e, metrics: first + holdRow(suppressG2, "5", "", "NA", "")},
		{name: "all with no story", pending: e, metrics: one(suppressG1, "", "FAIL") + one(suppressG2, "", "PASS")},
		{name: "all with no story, still failing", pending: e, metrics: one(suppressG1, "", "PASS") + one(suppressG2, "", "FAIL"),
			rules: SuppressRuleExpired, says: "the check still fails: FAIL at " + suppressG2 + ", the previous gate's record"},
		{name: "a failure with no story, then a story passes", pending: e, metrics: one(suppressG1, "", "FAIL") + one(suppressG2, "1-1", "PASS")},
		{name: "a story held as 4.2a passes as 4-2a", pending: e, metrics: one(suppressG1, "4.2a", "FAIL") + one(suppressG2, "4-2a", "PASS")},
		{name: "the waiver of its own entry", pending: e, metrics: holdRow(suppressG1, "4", "1-1", "FAIL_WAIVED", suppressBy("e")) + one(suppressG2, "1-2", "PASS"),
			rules: SuppressRuleExpired, says: "story 1-1 (FAIL_WAIVED"},
		{name: "a held adopted row whose entry is gone", pending: "## x\n", metrics: holdRow(suppressG1, "4", "1-1", "FAIL", suppressVerdictFile) + one(suppressG2, "1-2", "PASS"),
			rules: SuppressRuleRemoved, says: "for story 1-1"},
		{name: "a closed entry over a held story", pending: suppressClosed("r", "RESOLVED", "Check 5 is fine"), metrics: first + one(suppressG2, "1-2", "PASS"),
			rules: SuppressRuleTerminal, says: "check 5 is held for story 1-1"},
	})
}

// Each held story is named and has its own command; a repair sets one aside for each failing row.
func TestSuppressStoryWayOut(t *testing.T) {
	w := judgedWorld(t)
	stubPut(t, w, suppressEsc, suppressEntry("e", "6", "1", suppressAt))
	stubPut(t, w, suppressLedger, checkRow(suppressG1, "6", "1-1", "FAIL")+checkRow(suppressG2, "6", "1-2", "FAIL")+checkRow(suppressG3, "6", "1-3", "PASS"))
	r := Suppress(w, []string{"--escalations", suppressEsc})
	if suppressRules(r) != SuppressRuleExpired {
		t.Fatalf("%+v", r.Findings)
	}
	said := base.FindingLine(r.Findings[0])
	for _, story := range []string{"1-1", "1-2"} {
		want := base.Command(SuppressTransitionVerb, story, "3", "--repaired", "6", "-C", "<worktree>", "--base", "<sha>", "--sprint", "4",
			"--story-file", "<path>", "--transcript-dir", "<dir>", "[--pass <next gate-3 pass>]") + " ; "
		if !strings.Contains(said, want) {
			t.Errorf("no %q in %s", want, said)
		}
	}
	after := base.Command(SuppressArmsVerb, "--gate", "bug-investigation", "--sprint", "4", "--step", "bug-investigation"+".md",
		"--repaired", "6", "--transcript", "<transcript>", "--transcript-dir", "<dir>")
	if !strings.Contains(said, after) || strings.Contains(said, "story 1-3") {
		t.Error(said)
	}
	_, aside := SuppressRepaired(w, []string{"--escalations", suppressEsc}, []string{"6"})
	var got []string
	for _, a := range aside {
		got = append(got, a.Story+"/"+strconv.Itoa(a.Sprint)+"/"+a.At)
	}
	if want := []string{"1-1/4/" + suppressG1, "1-2/4/" + suppressG2}; !slices.Equal(got, want) {
		t.Errorf("set aside %q", got)
	}
}

// Beside a newest row that is a storyless failure no story's command is printed, and the way after the merge is.
func TestSuppressStorylessWayOut(t *testing.T) {
	w := judgedWorld(t)
	stubPut(t, w, suppressEsc, suppressEntry("e", "6", "1", suppressAt))
	stubPut(t, w, suppressLedger, checkRow(suppressG1, "6", "1-1", "FAIL")+checkRow(suppressG2, "6", "", "FAIL"))
	r := Suppress(w, []string{"--escalations", suppressEsc})
	if suppressRules(r) != SuppressRuleExpired {
		t.Fatalf("%+v", r.Findings)
	}
	said := base.FindingLine(r.Findings[0])
	after := base.Command(SuppressArmsVerb, "--gate", "bug-investigation", "--sprint", "4", "--step", "bug-investigation"+".md",
		"--repaired", "6", "--transcript", "<transcript>", "--transcript-dir", "<dir>")
	if !strings.Contains(said, "The newest failing row names no story") || !strings.Contains(said, after) || strings.Contains(said, base.Command(SuppressTransitionVerb)) {
		t.Error(said)
	}
}

// The sprint and the story of a row are read for doubt only on a row that names a story.
func TestSuppressStoryKeyDoubt(t *testing.T) {
	old := suppressLine(suppressG1, "core", "5", "FAIL", `,"evidence":{"sprint":12},"Sprint":4`) + suppressLine(suppressG2, "core", "5", "FAIL", "")
	for name, c := range map[string]struct {
		metrics string
		exit    int
	}{
		"no row names a story":            {old, 1},
		"a later row does":                {old + holdRow(suppressG3, "4", "1-1", "FAIL", ""), 1},
		"the storied row has the odd key": {old + holdRow(suppressG3, "4", "1-1", "FAIL", `,"Sprint":4`), 2},
	} {
		w, _ := suppressWorld(t)
		stubPut(t, w, suppressEsc, suppressEntry("e", "5", "1", suppressAt))
		stubPut(t, w, suppressLedger, c.metrics)
		if r := Suppress(w, []string{"--escalations", suppressEsc}); r.Exit != c.exit {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

// A story that holds two checks is printed one command naming both, in each finding, and the way after the merge
// names every expired check.
func TestSuppressStoryCombinedCommand(t *testing.T) {
	w := judgedWorld(t)
	stubPut(t, w, suppressEsc, suppressEntry("e", "6", "1", suppressAt)+suppressEntry("f", "11", "1", suppressAt))
	stubPut(t, w, suppressLedger, checkRow(suppressG1, "6", "1-1", "FAIL")+checkRow(suppressG1, "11", "1-1", "FAIL")+checkRow(suppressG2, "6", "1-2", "FAIL")+
		checkRow(suppressG3, "6", "9-9", "PASS")+checkRow(suppressG3, "11", "9-9", "PASS"))
	r := Suppress(w, []string{"--escalations", suppressEsc})
	if len(r.Findings) != 2 {
		t.Fatalf("%+v", r.Findings)
	}
	command := func(story string, flags ...string) string {
		words := append([]string{story, "3"}, flags...)
		return base.Command(SuppressTransitionVerb, append(words, "-C", "<worktree>", "--base", "<sha>", "--sprint", "4",
			"--story-file", "<path>", "--transcript-dir", "<dir>", "[--pass <next gate-3 pass>]")...) + " ; "
	}
	both := command("1-1", "--repaired", "11", "--repaired", "6")
	after := base.Command(SuppressArmsVerb, "--gate", "bug-investigation", "--sprint", "4", "--step", "bug-investigation"+".md",
		"--repaired", "11", "--repaired", "6", "--transcript", "<transcript>", "--transcript-dir", "<dir>")
	for n, want := range [][]string{{both, command("1-2", "--repaired", "6"), after}, {both, after}} {
		said := base.FindingLine(r.Findings[n])
		for _, s := range want {
			if !strings.Contains(said, s) {
				t.Errorf("finding %d: no %q in %s", n, s, said)
			}
		}
	}
}

// The command names a story by the word it was asked as, for its plans are filed under it.
func TestSuppressStoryPrintedAsAsked(t *testing.T) {
	w := judgedWorld(t)
	stubPut(t, w, suppressEsc, suppressEntry("e", "6", "1", suppressAt))
	stubPut(t, w, suppressLedger, checkRow(suppressG1, "6", "4.2a", "FAIL")+checkRow(suppressG2, "6", "9-9", "PASS"))
	r := Suppress(w, []string{"--escalations", suppressEsc})
	if suppressRules(r) != SuppressRuleExpired {
		t.Fatalf("%+v", r.Findings)
	}
	if said := base.FindingLine(r.Findings[0]); !strings.Contains(said, base.Command(SuppressTransitionVerb, "4.2a", "3", "--repaired", "6")+" -C ") {
		t.Error(said)
	}
}

// judgedWorld is suppressWorld with checks the bug investigation judges in its catalog.
func judgedWorld(t *testing.T) base.World {
	t.Helper()
	w, _ := suppressWorld(t)
	dir := "core/skills/ai-dlc/"
	if w.Layout == base.Installed {
		dir = ".claude/skills/ai-dlc/"
	}
	stubPut(t, w, dir+"enforcement-map.yaml", "catalog: core\nchecks:\n  - id: \"5\"\n    title: five\n  - id: \"6\"\n    title: six\n  - id: \"11\"\n    title: eleven\n  - id: \"22\"\n    title: waivers\n")
	return w
}

// checkRow is holdRow of a check the caller names.
func checkRow(at, check, story, verdict string) string {
	more := `,"sprint":4`
	if story != "" {
		more += `,"story":"` + story + `"`
	}
	return suppressLine(at, "core", check, verdict, more)
}

// With an expired check the bug investigation does not judge, its command is not printed and the check is named.
func TestSuppressStoryUnjudgedAfterMerge(t *testing.T) {
	w := judgedWorld(t)
	stubPut(t, w, suppressEsc, suppressEntry("e", "6", "1", suppressAt)+suppressEntry("f", "5", "1", suppressAt))
	stubPut(t, w, suppressLedger, checkRow(suppressG1, "6", "1-1", "FAIL")+checkRow(suppressG1, "5", "1-1", "FAIL")+
		checkRow(suppressG2, "6", "9-9", "PASS")+checkRow(suppressG2, "5", "9-9", "PASS"))
	r := Suppress(w, []string{"--escalations", suppressEsc})
	if len(r.Findings) != 2 {
		t.Fatalf("%+v", r.Findings)
	}
	for _, f := range r.Findings {
		said := base.FindingLine(f)
		if !strings.Contains(said, "does not judge check 5:") || strings.Contains(said, base.Command(SuppressArmsVerb)) {
			t.Error(said)
		}
	}
}

// Row 22 is judged by no adjudicator, so a story it holds is printed no transition command.
func TestSuppressStoryRow22(t *testing.T) {
	w := judgedWorld(t)
	stubPut(t, w, suppressEsc, suppressEntry("e", "22", "1", suppressAt))
	stubPut(t, w, suppressLedger, checkRow(suppressG1, "22", "1-1", "FAIL")+checkRow(suppressG2, "22", "9-9", "PASS"))
	r := Suppress(w, []string{"--escalations", suppressEsc})
	if suppressRules(r) != SuppressRuleExpired {
		t.Fatalf("%+v", r.Findings)
	}
	said := base.FindingLine(r.Findings[0])
	if !strings.Contains(said, "which --repaired does not take") || strings.Contains(said, base.Command(SuppressTransitionVerb)) {
		t.Error(said)
	}
}
