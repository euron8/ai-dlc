package steer

import (
	"reflect"
	"testing"

	"ai-dlc/internal/record"
)

func TestAuthRowSlots(t *testing.T) {
	const a, b = "2030-01-02T01:00:05Z", "2030-01-02T04:00Z"
	one, two := AuthSlot{a, "ship it now please", true}, AuthSlot{b, "and the red one too", true}
	for line, want := range map[string][]AuthSlot{
		a + ` | "ship it now please"`:                                    {one},
		a + `|"ship it now please", chosen from "Ship the whole thing"`:  {one},
		a + ` | "ship it now please"; ` + b + ` | "and the red one too"`: {one, two},
		a + ` | "ship it now please" | "and the red one too"`:            {one, {"", "and the red one too", true}},
		`2030-01-02 | "ship it now please"`:                              {{"", "ship it now please", true}},
		a + ` | the operator said "ship it now please"`:                  {{a, "", false}},
		a + ` | "ship it now please`:                                     {{a, "", false}},
		a + ` | "ship it now please" (menu: a | b)`:                      {one},
		a + ` | "ship it now please" then ` + b + ` | nothing quoted`:    {one, {b, "", false}},
		a + ` | "yes | no" and "a longer quoted text here"`:              {{a, "yes | no", true}},
		a + ` "ship it now please"`:                                      nil,
		``:                                                               nil,
	} {
		if got := AuthRowSlots(line); !reflect.DeepEqual(got, want) {
			t.Errorf("AuthRowSlots(%q)\n got %+v\nwant %+v", line, got, want)
		}
	}
}

// The verb that files a decision prints the heading its block needs: what the timed-decision check looks for, with the id
// and the minute of the entry it wrote.
func TestFiledHeadingIsTheOneLookedFor(t *testing.T) {
	w, _ := world(t)
	put(t, record.SnapshotPath(w), []byte("## Pipeline Position\n\n- current_step_file: requirements.md\n"))
	r := record.DecFile(w, []string{"S7", "--question", "which way"})
	if r.Exit != 0 {
		t.Fatalf("exit %d", r.Exit)
	}
	m := DecisionHeadingRe.FindStringSubmatch(r.Values["heading"])
	if m == nil || m[1] != r.Values["id"] {
		t.Fatalf("heading %q, id %q", r.Values["heading"], r.Values["id"])
	}
	files := record.DecPendingPaths(w)[:1]
	entries, err := record.DecEntriesRead(w, files)
	if err != nil {
		t.Fatal(err)
	}
	text, err := w.FS.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	at, ok := entryMinute(entries, []string{string(text)}, m[1])
	if !ok || formatTime(at * 60000)[11:16] != m[2]+":"+m[3] {
		t.Errorf("the entry's minute %d %v, the heading's %s:%s", at, ok, m[2], m[3])
	}
}
