package update

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullSmallRecords(t *testing.T) {
	basetest.Beside(t)
	a := strings.Repeat("a", 40)
	if got, err := pullOneID([]byte(a + "\n")); err != nil || got != a {
		t.Errorf("one id: %q %v", got, err)
	}
	for _, bad := range []string{"", "\n", a, a + "\n\n", a[:39] + "\n", a + " \n"} {
		if _, err := pullOneID([]byte(bad)); err == nil {
			t.Errorf("one id: %q was read", bad)
		}
	}
	names := []string{"a b", "dir/", "tab\there", "caf\xc3\xa9", "x non-machinery-diff"}
	ig := pullIgnored{Theirs: a, Run: "run-1", Paths: names}
	if got, err := pullIgnoredRecord(pullIgnoredFormat(ig)); err != nil || !reflect.DeepEqual(got, ig) {
		t.Errorf("ignored: %+v %v", got, err)
	}
	var rows []pullDropped
	for _, n := range names {
		rows = append(rows, pullDropped{Path: n, Why: pullHardNoHead})
	}
	theirs, got, err := pullDroppedParse(pullDroppedFormat(a, append(rows, rows[0])))
	if err != nil || theirs != a || !reflect.DeepEqual(got, rows) {
		t.Errorf("dropped: %q %+v %v", theirs, got, err)
	}
	for _, bad := range []string{"", "x 1 " + a + "\n", pullIgnoredWord + " 2 " + a + " r\n", pullIgnoredWord + " 1 " + a + "\n",
		pullIgnoredWord + " 1 " + a + " r\n?? x\n"} {
		if _, err := pullIgnoredRecord([]byte(bad)); err == nil {
			t.Errorf("ignored: %q was read", bad)
		}
	}
	for _, bad := range []string{"", pullDroppedWord + " 2 " + a + "\n", pullDroppedWord + " 1 abc\n", pullDroppedWord + " 1 " + a + "\nx\n",
		pullDroppedWord + " 1 " + a + "\nx no-such-reason\n"} {
		if _, _, err := pullDroppedParse([]byte(bad)); err == nil {
			t.Errorf("dropped: %q was read", bad)
		}
	}
}

func TestPullSnapChoose(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		branch, have, delivered, wrote string
		facts                          string // m: the mark stands; r: an apply has run
		want                           pullSnapStep
	}{
		{"ai-dlc-update/x", "", "", "", "", pullSnapFresh},
		{"ai-dlc-update/x", "", "", "", "m", pullSnapKeep},
		{"ai-dlc-update/x", "", "", "T", "", pullSnapKeep},
		{"ai-dlc-update/x", "O", "", "T", "", pullSnapKeep},
		{"ai-dlc-update/x", "O", "O", "O", "r", pullSnapFresh},
		{"ai-dlc-update/x", "T", "", "", "", pullSnapFresh},
		{"ai-dlc-update/x", "T", "", "", "r", pullSnapKeep},
		{"ai-dlc-update/x", "T", "T", "T", "", pullSnapKeep},
		{"ai-dlc-update/x", "T", "T", "", "", pullSnapAgain},
		{"ai-dlc-update", "", "", "", "", pullSnapFresh},
		{"", "", "", "", "", pullSnapFresh},
		{"main", "", "", "", "m", pullSnapKeep},
		{"main", "O", "", "", "m", pullSnapFresh},
		{"main", "O", "", "T", "", pullSnapFresh},
		{"main", "O", "T", "", "", pullSnapFresh},
		{"main", "T", "", "", "", pullSnapFresh},
		{"main", "T", "", "", "r", pullSnapRetry},
		{"main", "T", "", "", "m", pullSnapRetry},
		{"main", "T", "O", "T", "", pullSnapRetry},
		{"main", "T", "O", "O", "", pullSnapFresh},
		{"main", "T", "T", "T", "r", pullSnapAgain},
	} {
		if got := pullSnapChoose(c.branch, c.have, c.delivered, c.wrote, "T", strings.Contains(c.facts, "m"), strings.Contains(c.facts, "r")); got != c.want {
			t.Errorf("%+v: %d", c, got)
		}
	}
}

func TestPullHardJudge(t *testing.T) {
	basetest.Beside(t)
	rec := pullHard{Known: true, Run: "r", Head: "h"}
	core := func(p string) (bool, bool) { return p != "mine", p != "?" }
	for _, c := range []struct {
		name string
		r    pullHard
		f    pullHardFacts
		ok   bool
		why  string
	}{
		{"same commit", rec, pullHardFacts{Run: "r", Head: "h"}, true, ""},
		{"no run in the snapshot", pullHard{}, pullHardFacts{Head: "h"}, false, ""},
		{"another version", pullHard{Run: "r", Head: "h"}, pullHardFacts{Run: "r", Head: "h"}, false, pullHardOtherVersion},
		{"another run", rec, pullHardFacts{Run: "q", Head: "h"}, false, ""},
		{"applied", rec, pullHardFacts{Run: "r", Head: "h", Applied: true}, false, ""},
		{"no commit now", rec, pullHardFacts{Run: "r"}, false, pullHardNoHead},
		{"no commit then", pullHard{Known: true, Run: "r"}, pullHardFacts{Run: "r", Head: "h"}, false, pullHardNoHead},
		{"another line", rec, pullHardFacts{Run: "r", Head: "i"}, false, pullHardOtherLine},
		{"after it, only the update's files", rec, pullHardFacts{Run: "r", Head: "i", Follows: true, Changed: []string{"a", "b"}, Upstream: core}, true, ""},
		{"after it, the project's own", rec, pullHardFacts{Run: "r", Head: "i", Follows: true, Changed: []string{"a", "mine"}, Upstream: core}, false, pullHardOtherWork},
		{"after it, no answer", rec, pullHardFacts{Run: "r", Head: "i", Follows: true, Changed: []string{"?"}, Upstream: core}, false, pullHardCannotTell},
	} {
		if ok, why := pullHardJudge(c.r, c.f); ok != c.ok || why != c.why {
			t.Errorf("%s: %v %q", c.name, ok, why)
		}
	}
}

func TestPullCarry(t *testing.T) {
	basetest.Beside(t)
	row := func(path, work, pair string) pullStatusRow {
		return pullStatusRow{XY: " M", Index: "-", Work: work, Path: path, Pair: pair}
	}
	now := []pullStatusRow{row("new remedy", "n", "-"), row("remedy", "n", "-"), row("mine", "n", "1")}
	before := []pullStatusRow{row("remedy", "o", "1"), row("mine", "o", "-"), row("gone", "o", "1o")}
	got := pullCarry(now, before, []string{"remedy", "new remedy", "gone"})
	want := []pullStatusRow{row("mine", "n", "1"), row("remedy", "o", "4"), row("gone", "o", "4o")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestPullUnfinishedOf(t *testing.T) {
	basetest.Beside(t)
	r := pullWrites{Theirs: "O", Rows: []pullWrite{{Path: "same", Blob: "1"}, {Path: "edited", Blob: "1"}, {Path: "clean", Blob: "1"}}}
	held := func(p string) (string, error) {
		return map[string]string{"same": "1", "edited": "2", "clean": "1"}[p], nil
	}
	dirty := map[string]bool{"same": true, "edited": true}
	for _, c := range []struct {
		theirs, delivered string
		want              []string
	}{{"T", "", []string{"same"}}, {"T", "O", nil}, {"O", "", nil}, {"T", "T", []string{"same"}}} {
		if got, err := pullUnfinishedOf(r, c.delivered, c.theirs, dirty, held); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %q %v", c, got, err)
		}
	}
	if got, err := pullUnfinishedOf(pullWrites{}, "", "T", dirty, held); err != nil || got != nil {
		t.Errorf("no record: %q %v", got, err)
	}
}
