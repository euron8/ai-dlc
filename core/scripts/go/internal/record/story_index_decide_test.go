package record

import "testing"

func TestStoryIndex(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]struct{ index, dotted string }{
		"story-1-greet.md":         {"1", ""},
		"story-8.md":               {"8", ""},
		"story-1-2-two.md":         {"1-2", "1.2"},
		"story-1-2fa.md":           {"1", ""},
		"story-1-2-factor-auth.md": {"1-2", "1.2"},
		"story-1-1-2.md":           {"1-1-2", "1.1.2"},
		"story-1-1-2-x.md":         {"1-1-2", "1.1.2"},
		"story-1x.md":              {"", ""},
		"story-greet.md":           {"", ""},
		"story-1-greet":            {"", ""},
		"xstory-1-greet.md":        {"", ""},
		"story-\u0661-greet.md":    {"", ""},
		"story-1-greet.md\n":       {"", ""},
	} {
		got := StoryIndex(name)
		if got != want.index || StoryDotted(got) != want.dotted {
			t.Errorf("%q: %q %q, want %q %q", name, got, StoryDotted(got), want.index, want.dotted)
		}
		// The key a set gives the file is made of the same index.
		key := ""
		if want.index != "" {
			key = "story-7-" + want.index
		}
		if k := sprintSetKey(7, name); k != key {
			t.Errorf("%q: the set's key %q, want %q", name, k, key)
		}
	}
}
