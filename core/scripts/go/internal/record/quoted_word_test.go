package record

import (
	"strings"
	"testing"
)

// A printed word or command line stays on one line; an ordinary one is printed as before.
func TestSprintPrintedWordOneLine(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{"a\nb": `$'a\012b'`, "a b": `'a b'`, "a-b": "a-b"} {
		if got := sprintSetWord(in); got != want {
			t.Errorf("sprintSetWord(%q): %s, want %s", in, got, want)
		}
	}
	program := strings.Join([]string{"scripts", "ai-dlc", "go", "ai-dlc"}, "/")
	for key, want := range map[string]string{
		"a\nb":    program + " snapshot" + " update --open-item " + `$'held: a\012b until dev/sprint-3/story-3-1 since 1900000000'`,
		"story-2": program + " snapshot" + " update --open-item 'held: story-2 until dev/sprint-3/story-3-1 since 1900000000'",
	} {
		if got := sprintHoldLine(SprintEdge{Key: key, Branch: "dev/sprint-3/story-3-1"}, 1900000000); got != want {
			t.Errorf("%q: %s, want %s", key, got, want)
		}
	}
}

// A value of a run record that is pretty-printed over several lines is quoted in the refusal, on one line.
func TestGateRunRefusalOneLine(t *testing.T) {
	t.Parallel()
	plain, err := GateRunEncode(gateRunToy())
	if err != nil {
		t.Fatal(err)
	}
	head, ok := strings.CutSuffix(string(plain), "\n}\n")
	if !ok {
		t.Fatalf("no closing brace in\n%s", plain)
	}
	for _, c := range []struct{ key, value, says string }{
		{"repaired", "[\n  \"a\",\n  \"\"\n ]", `\n`},
		{"story", "[\n  \"1\"\n ]", `\n`},
		{"story", "4", "story holds 4, which is no story index"},
	} {
		_, err := GateRunParse([]byte(head + ",\n \"" + c.key + "\": " + c.value + "\n}\n"))
		if err == nil || !strings.Contains(err.Error(), c.key+" holds ") || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s %q: %v", c.key, c.value, err)
		}
	}
}
