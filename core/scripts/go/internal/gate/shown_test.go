package gate

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A name of a file or directory that holds a line end is printed on one line, and a command that names it is one
// line that a shell reads back to the same name.
func TestShownNames(t *testing.T) {
	const odd = "a\nGATE-RUN 'x' \\12\x7f3"
	w, _ := basetest.World(t)
	word := ShellWord(odd)
	if out := w.Run(base.Cmd{Argv: []string{"/bin/bash", "-c", "printf %s " + word}}); strings.Contains(word, "\n") || string(out.Stdout) != odd {
		t.Errorf("%s reads back as %q", word, out.Stdout)
	}
	if got := ShellWord("it's\u00e9"); got != `'it'\''sé'` {
		t.Errorf("a name with no control character: %s", got)
	}
	put(t, w, "f\nile", "")
	if err := os.Symlink("loop\n", w.Root+"/loop\n"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{odd, "f\nile", "loop\n", odd + "/x"} {
		if _, err := namedRoot(w, name); err == nil || strings.Contains(err.Error(), "\n") || !strings.Contains(err.Error(), base.ShownName(name)) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// A word that a print would quote as a name, and that holds no ordinary control character, is still one line in a
// command, and a shell reads it back to the same bytes. It starts bash because only bash says what a word reads as.
func TestShellWordLineEnds(t *testing.T) {
	w, _ := basetest.World(t)
	for _, name := range []string{"a\u2028b", "a\u0085b", "\xff"} {
		word := ShellWord(name)
		if base.ShownName(word) != word {
			t.Errorf("%q: the word %q does not stand on one line", name, word)
		}
		if out := w.Run(base.Cmd{Argv: []string{"/bin/bash", "-c", "printf %s " + word}}); out.Err != nil || out.Exit != 0 || string(out.Stdout) != name {
			t.Errorf("%q: %q reads back as %q", name, word, out.Stdout)
		}
	}
}

// A root whose files are laid out neither way for a file in a directory's place is still told apart from one that
// cannot be read.
func TestNamedRootFileInTheWay(t *testing.T) {
	w, _ := basetest.World(t)
	put(t, w, "p/core", "a file")
	if _, err := namedRoot(w, "p"); err != nil {
		t.Errorf("a file where a directory was looked for: %v", err)
	}
	if err := os.MkdirAll(w.Root+"/q/core/scripts", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(w.Root+"/q/core", 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(w.Root+"/q/core", 0o755)
	if _, err := os.ReadDir(w.Root + "/q/core"); err == nil {
		t.Skip("this user reads every directory")
	}
	if at, err := namedRoot(w, "q"); err == nil {
		t.Errorf("a root that cannot be read has a layout: %+v", at.Layout)
	}
}

// Only git's own first words say that there is no repository; a directory's name in what it says does not.
func TestInOwnRepoReadsItsWords(t *testing.T) {
	w, _ := basetest.World(t)
	for said, none := range map[string]bool{
		"fatal: not a git repository (or any of the parent directories): .git\n":                 true,
		"fatal: detected dubious ownership in repository at '/x/not a git repository (or any'\n": false,
		"fatal: not a git repository: '/x'\n":                                                    false,
	} {
		w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128, Stderr: []byte(said)} }
		in, err := inOwnRepo(w, t.TempDir())
		if in || (err == nil) != none {
			t.Errorf("%q: %v %v", said, in, err)
		}
	}
}
