package derive

import (
	"os"
	"testing"
	"time"

	"ai-dlc/internal/base"
)

// Under `keyword` bash takes NAME=value words out of a command's arguments and gives them to it as its
// environment. A command is run with the option off, so the word is an operand: here a file, which is read.
func TestAssignmentWordIsAnOperand(t *testing.T) {
	x := newWorld(t)
	x.put("evil/cat", "#!/bin/sh\n: > canary\n") // a builtin: the command's PATH holds no tool
	if err := os.Chmod(x.abs("evil/cat"), 0o755); err != nil {
		t.Fatal(err)
	}
	x.put("PATH=evil", "the operand\n")
	x.spy("SHELLOPTS=keyword")
	// The control: a plain bash does take the option.
	if out := x.w.Run(base.Cmd{Dir: x.w.Root, Argv: []string{"bash", "-c", "echo a B=c"}}); string(out.Stdout) != "a\n" {
		t.Fatalf("the control kept the assignment word: %q", out.Stdout)
	}
	got := RunCommand(x.w, "", "cat data.txt PATH=evil", time.Time{})
	if x.exists("canary") {
		t.Errorf("a word of the command became its environment and a program of the tree ran: %+v", got)
	}
	if want := "alpha\nbeta\nalpha gamma\nthe operand\n"; got.Unrun != "" || got.Refused != "" || got.Status != 0 || string(got.Output) != want {
		t.Errorf("the assignment word is not read as a file: %+v, want output %q", got, want)
	}
}
