package state

import (
	"slices"
	"testing"

	"ai-dlc/internal/record"
)

func TestLookStoryID(t *testing.T) {
	for word, want := range map[string]string{
		"1-2": "1-2", "1.2": "1-2", "story-1-2": "1-2", "1-2-login": "1-2", "12.34.x": "12-34", "1-2a": "1-2a", "1-2a-x": "1-2a",
		"1": "", "": "", "a1-2": "", "1-": "", "-1-2": "", "1_2": "", "story": "", "Story-1-2": "", "1-2A": "", "1-2ab": "",
		"1-2-3": "1-2-3", "1-2-3.4-x": "1-2-3-4", "story-1.2.3-x": "1-2-3", "1-2-3fa-login": "1-2-3fa", "1-2-3a": "1-2-3a", "1-2-": "1-2", "1 -2": "", "\u0661-2": "", "1-2\xff": "",
	} {
		if got := lookStoryID(word); got != want {
			t.Errorf("%q: %q, want %q", word, got, want)
		}
	}
}

func TestLookStoryIndex(t *testing.T) {
	for name, want := range map[string]string{
		"story-4-1-903b-window.md": "4-1", "4-1-x.md": "4-1", "story-4-1.md": "4-1", "4-1a-x.md": "4-1a", "story-4-1-2.md": "4-1", "4-10-x.md": "4-10",
		"4-1ab.md": "", "x-4-1.md": "", "": "", "notes.md": "",
	} {
		if got := lookStoryIndex(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

// Must-not 8: another story's rows are not this one's.
func TestLookNamesStory(t *testing.T) {
	for text, want := range map[string]bool{
		"1-2": true, "1.2": true, "story-1-2": true, "S324-1-2": true, "x 1-2 y": true, "1-2-login": true, "1-2: x": true, "1-2_x": true,
		"(1.2)": true, "1-2\u2014x": true, "1-2\xff": true, "\xff1-2": true, "1-1-2": true, "11-2 and 1-2": true, "1-21 1-2": true,
		"11-2": false, "1-21": false, "1-2a": false, "1-2A": false, "1_2": false, "1 2": false, "12": false, "": false, "1-": false, "1": false,
		"1--2": false, "1-02": false, "01-2": false,
	} {
		if got := lookNamesStory(text, "1-2"); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	if !lookNamesStory("x 1-2a-b", "1-2a") || lookNamesStory("x 1-2-a", "1-2a") {
		t.Error("the id with a letter")
	}
}

func TestLookStoryRow(t *testing.T) {
	row := func(key, file, resolved string) record.SprintStory {
		return record.SprintStory{Key: key, File: file, Resolved: resolved}
	}
	rows := []record.SprintStory{row("1-20-a", "story-1-20-a.md", ""), row("k", "x.md", "d/story-1-2-b.md"), row("1-3-c", "1-3-c.md", ""),
		row("1-4-d", "a.md", "d/1-4-d.md"), row("1-4-e", "story-1-4-e.md", ""),
		row("1-6-x", "1-6-x.md", ""), row("1-6-2-y", "1-6-2-y.md", ""), row("1-7-2-z", "1-7-2-z.md", ""), row("1-8-2fa", "1-8-2fa.md", "")}
	for _, c := range []struct {
		word, id, key string
		several       []string
	}{
		{"1-2", "1-2", "k", nil}, {"1-3", "1-3", "1-3-c", nil}, {"1-4", "1-4", "", []string{"1-4-d", "1-4-e"}},
		{"1-4-e", "1-4", "1-4-e", nil}, {"1-5", "1-5", "", nil}, {"1-20", "1-20", "1-20-a", nil},
		{"1-6", "1-6", "", []string{"1-6-x", "1-6-2-y"}}, {"1-6-2", "1-6-2", "1-6-2-y", nil}, {"1-7", "1-7", "1-7-2-z", nil}, {"1-8-2fa", "1-8-2fa", "1-8-2fa", nil}, {"1-6-3", "1-6-3", "", nil},
	} {
		got, found, several := lookStoryRow(rows, c.word, c.id)
		if got.Key != c.key || found != (c.key != "") || !slices.Equal(several, c.several) {
			t.Errorf("%s: %q %v %q", c.word, got.Key, found, several)
		}
	}
}

func TestLookSpawnRows(t *testing.T) {
	n, other := int64(7), int64(70)
	var rows []record.SpawnRow
	for i := 1; i <= 7; i++ {
		rows = append(rows, record.SpawnRow{Sprint: &n, Name: "dev-1-2", Line: i})
	}
	rows = append(rows, record.SpawnRow{Sprint: &other, Name: "dev-1-2", Line: 8}, record.SpawnRow{Name: "dev-1-2", Line: 9},
		record.SpawnRow{Sprint: &n, Name: "dev-1-21", Line: 10}, record.SpawnRow{Sprint: &n, Name: "x", Shard: "1.2/3", Line: 11})
	var lines []int
	for _, r := range lookSpawnRows(rows, "7", "1-2") {
		lines = append(lines, r.Line)
	}
	if !slices.Equal(lines, []int{4, 5, 6, 7, 11}) {
		t.Errorf("%v", lines)
	}
	if got := lookSpawnRows(rows, "", "1-2"); got != nil {
		t.Errorf("no sprint: %v", got)
	}
}
