package base

import "testing"

func TestCommandLines(t *testing.T) {
	const root = "scripts/" + "ai-dlc/go/"
	for _, c := range []struct{ label, got, want string }{
		{"a verb alone", Command("round wait"), root + "ai-dlc round wait"},
		{"words as given", Command("round wait", "'a b'", "c d"), root + "ai-dlc round wait 'a b' c d"},
		{"the update program", UpdateCommand("pull apply", "a", "b"), root + "ai-dlc-update pull apply a b"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.label, c.got, c.want)
		}
	}
}
