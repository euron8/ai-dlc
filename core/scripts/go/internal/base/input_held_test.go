package base

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// heldSocket is one end of a socket on which the text has come. The other end is closed, so that a reader which does
// read it gets the text and an end, and the test never waits.
func heldSocket(t *testing.T, text string) *os.File {
	t.Helper()
	ends, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs := os.NewFile(uintptr(ends[0]), "ours"), os.NewFile(uintptr(ends[1]), "theirs")
	t.Cleanup(func() { ours.Close() })
	if _, err := theirs.WriteString(text); err != nil {
		t.Fatal(err)
	}
	theirs.Close()
	return ours
}

// The kinds of input that `check` meets: what a push hook gives is read to its end, what may never end is not read.
func TestGroupInput(t *testing.T) {
	const lines = "refs/heads/x 1111 refs/heads/x 0000\n"
	var saw string
	name := fresh("zzheld") + " a"
	Register(Verb{Name: name, Group: GroupReleasePush, Run: func(w World, args []string) Result {
		var b bytes.Buffer
		b.ReadFrom(w.Stdin)
		saw = "read:" + b.String()
		return Result{}
	}})
	t.Cleanup(func() {
		regMu.Lock()
		delete(verbs, name)
		regMu.Unlock()
	})
	open := func(path string) *os.File {
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.Close() })
		return f
	}
	doc := filepath.Join(t.TempDir(), "lines")
	if err := os.WriteFile(doc, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	out, in, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { out.Close() })
	in.WriteString(lines)
	in.Close()
	for _, c := range []struct {
		kind  string
		input *os.File
		held  bool
		want  string
	}{
		{"a file, as a here-document of the hook's shell", open(doc), false, lines},
		{"a pipe that ends, as a here-document of a newer shell", out, false, lines},
		{"the null device", open(os.DevNull), false, ""},
		{"a socket", heldSocket(t, lines), true, ""},
		{"a device that never ends", open("/dev/zero"), true, ""},
	} {
		var said, errb bytes.Buffer
		w := World{Root: "/nowhere", Stdin: c.input, Stdout: &said, Stderr: &errb}
		if InputHeld(w) != c.held { // first: a device taken for a file would be read without end
			t.Errorf("%s: held is %v", c.kind, !c.held)
			continue
		}
		saw = ""
		if exit := RunProgram(w, "ai-dlc-release", []string{GroupWord}); exit != 0 || saw != "read:"+c.want {
			t.Errorf("%s: exit %d, the verb %q", c.kind, exit, saw)
		}
		if strings.Contains(errb.String(), "was not read") != c.held {
			t.Errorf("%s: standard error %q", c.kind, errb.String())
		}
	}
	if InputHeld(World{}) || InputHeld(World{Stdin: strings.NewReader(lines)}) {
		t.Error("no input, or a reader that is no file, is held")
	}
}
