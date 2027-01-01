package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A path a brief names is refused when it ends a line: every program that reads the brief takes the path back by
// splitting the line it stands on, so such a path cannot be read back whatever the printed line looks like. Each
// refusal is held beside the names that must stay accepted, and an accepted name comes back byte for byte what was
// given. The four ways in are the four a caller has: an absolute argument, a relative one from the project root, a
// relative one from elsewhere, and a path that reaches the odd name through a link, which the argument does not
// carry and so which briefParse cannot see.
func TestBriefRefusesAPathThatEndsALine(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	place, no := briefPlaceOf(w)
	if no != nil {
		t.Fatalf("the place cannot be taken: %s", no.Text)
	}
	if !place.atRoot {
		t.Fatal("the caller does not stand in the project root, so no row can ask for the branch that shows a path as given")
	}

	// An absolute argument, and a relative one from the project root. Both are shown as given. A line feed and a carriage
	// return are not among them: briefParse has refused an argument that holds one.
	const odd = "out\u2028put"
	for _, arg := range []string{w.Root + "/" + odd, odd} {
		refuseOddPath(t, "shown as given", place, arg, arg, false)
	}

	// A relative one given from elsewhere comes back from the project root.
	in := w.Root + "/in"
	if err := os.Mkdir(in, 0o755); err != nil {
		t.Fatal(err)
	}
	w.Cwd = in
	elsewhere, no := briefPlaceOf(w)
	if no != nil {
		t.Fatalf("the place cannot be taken from inside the project: %s", no.Text)
	}
	if elsewhere.atRoot {
		t.Fatal("a directory inside the project reads as the project root")
	}
	refuseOddPath(t, "shown from the root", elsewhere, odd, "in/"+odd, false)

	// The same three names from elsewhere stay accepted, and come back as the root names them.
	for _, name := range []string{"out put", "oût", "out\tput"} {
		got, no := elsewhere.shown(name, false)
		if no != nil {
			t.Errorf("%q from elsewhere was refused: %s", name, no.Text)
			continue
		}
		if want := "in/" + name; got != want {
			t.Errorf("%q from elsewhere came back as %q, want %q", name, got, want)
		}
	}

	// A path that reaches the odd name through a link on the way. The argument carries no line end. The caller
	// stands elsewhere: one in the project root is shown the argument as given and never follows it.
	real := w.Root + "/real\nname"
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real+"/one.md", []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, w.Root+"/dirlink"); err != nil {
		t.Fatal(err)
	}
	refuseOddPath(t, "through a link", elsewhere, "../dirlink/one.md", "real\nname/one.md", true)

	// The names that must stay accepted, byte for byte: none of them ends a line.
	for _, arg := range []string{w.Root + "/out put", w.Root + "/oût", w.Root + "/out\tput", "out put", "oût", "out\tput"} {
		got, no := place.shown(arg, false)
		if no != nil {
			t.Errorf("%q was refused: %s", arg, no.Text)
			continue
		}
		if got != arg {
			t.Errorf("%q came back as %q", arg, got)
		}
	}
}

// refuseOddPath is one argument of a project's place that must be refused with exit 2, naming the path the brief's
// reader would have taken back.
func refuseOddPath(t *testing.T, label string, p briefPlace, arg, named string, file bool) {
	t.Helper()
	got, no := p.shown(arg, file)
	if no == nil || no.Exit != 2 {
		t.Errorf("%s: %q was taken as %q, %+v", label, arg, got, no)
		return
	}
	if !strings.Contains(no.Text, base.ShownName(named)) {
		t.Errorf("%s: the refusal of %q does not name %q:\n%s", label, arg, named, no.Text)
	}
	if n := strings.Count(no.Text, "\n"); n != 0 {
		t.Errorf("%s: the refusal holds %d line end(s):\n%s", label, n, no.Text)
	}
}
