package update

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// What is printed gives the program the same words back, in the two shells it may be pasted into.
func TestNextStep(t *testing.T) {
	basetest.Beside(t)
	if at, ok := base.MapToInstalled("core/scripts/go/ai-dlc-update"); !ok || at != NextProgram {
		t.Errorf("the program is installed at %q", at)
	}
	if _, err := os.Stat("../../ai-dlc-update"); err != nil {
		t.Error(err)
	}
	if got, want := NextStep("pull status", "--only", "layers", "core/a-b_c.md"), NextProgram+" pull status --only layers core/a-b_c.md"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	words := []string{"--only", "", "a b", "it's", "'", "$HOME", "`id`", `a\b`, `"q"`, "=ls", "~", "*", "?", "[a]", "{a,b}", "a;b", "a&b", "a|b", "(x)", "<x>", "#x", "!x", "é", "a\tb", "a\nb", "x=y", "^a"}
	w, _ := basetest.World(t)
	for _, shell := range []string{"/bin/bash", "/bin/zsh"} {
		out := w.Run(base.Cmd{Argv: []string{shell, "-c", `f() { shift; printf '%s\0' "$@"; }; f ` + strings.TrimPrefix(NextStep("v", words...), NextProgram+" ")}})
		if got := string(out.Stdout); out.Exit != 0 || got != strings.Join(words, "\x00")+"\x00" {
			t.Errorf("%s read %q: %s", shell, got, out.Stderr)
		}
	}
}
