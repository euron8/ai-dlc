package base

import "testing"

func TestCommandLines(t *testing.T) {
	const root = "scripts/" + "ai-dlc/go/"
	for _, c := range []struct{ label, got, want string }{
		{"a verb alone", Command("round wait"), root + "ai-dlc round wait"},
		{"words as given", Command("round wait", "'a b'", "c d"), root + "ai-dlc round wait 'a b' c d"},
		{"by the engine", EngineCommand("/r/scripts/ai-dlc", "round mark", "a.md"), "/r/scripts/ai-dlc/go/ai-dlc round mark a.md"},
		{"by an engine a shell would cut", EngineCommand("/r x/scripts/ai-dlc", "round mark"), "'/r x/scripts/ai-dlc'/go/ai-dlc round mark"},
		{"the update program", UpdateCommand("pull apply", "a", "b"), root + "ai-dlc-update pull apply a b"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.label, c.got, c.want)
		}
	}
}
