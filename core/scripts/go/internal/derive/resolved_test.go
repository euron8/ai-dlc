package derive

import (
	"os"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A root or a target a caller names is the directory the system resolves: a ".." after a link climbs from
// where the link leads, never to the directory beside the link.
func TestRootIsWhatTheSystemResolves(t *testing.T) {
	w, _ := basetest.World(t)
	for _, d := range []string{"a", "far/deep"} {
		if err := os.MkdirAll(w.Root+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(w.Root+"/far/deep", w.Root+"/a/ln"); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][2]string{
		{"a/ln/..", w.Root + "/far"},
		{w.Root + "/a/ln/..", w.Root + "/far"},
		{"a/ln", w.Root + "/far/deep"},
		{"a", w.Root + "/a"},
		{"", w.Root},
		{"a/nope/../x", w.Cwd + "/a/nope/../x"}, // does not resolve: handed on as given, never cleaned to a/x
	} {
		if got := rootOf(w, c[0]); got != c[1] {
			t.Errorf("rootOf(%q) = %s, want %s", c[0], got, c[1])
		}
		if c[0] != "" {
			if s := newStarter(w, c[0], w.Now()); s.root != c[1] {
				t.Errorf("a starter's root for %q = %s, want %s", c[0], s.root, c[1])
			}
		}
	}
	// A directory target's own name is the name of the directory it is: a record directory reached through
	// a link named otherwise still holds records.
	if got := baseName(resolved(w, "a/ln/..")); got != "far" {
		t.Errorf("the target's name through the link: %s", got)
	}
}

// A root that does not resolve: the owed reader refuses (it never reads "nothing owed" off a tree it could
// not read), a command is not run in the directory the text would name, and --summary makes no directory
// for a ".." to climb out of.
func TestUnresolvedRootIsNeverReadAsText(t *testing.T) {
	w, _ := basetest.World(t)
	for _, d := range []string{"x", "closed"} {
		if err := os.MkdirAll(w.Root+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(w.Root+"/x/data.txt", []byte("alpha\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"nope/../x", w.Root + "/nope/../x", "x/data.txt/../../x"} {
		if rep := OwedCheck(w, OwedOptions{Root: root}); rep.Outcome != OwedRefused || !strings.Contains(rep.Refused, "does not resolve") {
			t.Errorf("OwedCheck under %s: %+v", root, rep)
		}
		if got := RunCommand(w, root, "grep -c alpha data.txt", time.Time{}); string(got.Output) != "" || (got.Unrun == "" && got.Refused == "" && got.Status == 0) {
			t.Errorf("a command under %s ran: %+v", root, got)
		}
	}
	// The World's own root is judged the same way when no root is given.
	bad := w
	bad.Root = w.Root + "/nope/../x"
	if rep := OwedCheck(bad, OwedOptions{}); rep.Outcome != OwedRefused {
		t.Errorf("OwedCheck under a World root that does not resolve: %+v", rep)
	}
	// A root that is not there, or is a file, is no clear record either.
	for _, root := range []string{"typo", "x/data.txt"} {
		if rep := OwedCheck(w, OwedOptions{Root: root}); rep.Outcome != OwedRefused {
			t.Errorf("OwedCheck under %s: %+v", root, rep)
		}
	}
	if rep := OwedCheck(w, OwedOptions{Root: "x"}); rep.Outcome == OwedRefused {
		t.Errorf("OwedCheck under a root that resolves: %+v", rep)
	}
	if got := RunCommand(w, "x", "grep -c alpha data.txt", time.Time{}); string(got.Output) != "1\n" {
		t.Errorf("a command under a root that resolves: %+v", got)
	}
	// A directory this process may not enter: the system climbs out of no such directory, and neither
	// does the command's shell.
	if os.Geteuid() != 0 {
		if err := os.Chmod(w.Root+"/closed", 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(w.Root+"/closed", 0o755) })
		if got := RunCommand(w, "closed/../x", "grep -c alpha data.txt", time.Time{}); string(got.Output) != "" {
			t.Errorf("a command ran through a closed directory: %+v", got)
		}
		// The run step on its own, as a caller that already holds the words reaches it.
		if r, _ := newStarter(w, "closed/../x", time.Time{}).run("grep -c alpha data.txt"); string(r.Stdout) != "" {
			t.Errorf("the run step ran a command through a closed directory: %+v", r)
		}
		// Nor are a command's words expanded there, so it is never judged by the files of that directory.
		if got := Admit(w, "closed/../x", "grep -c alpha *.txt"); got.Admitted {
			t.Errorf("a command's words were expanded through a closed directory: %+v", got)
		}
		if got := Admit(w, "x", "grep -c alpha *.txt"); !got.Admitted {
			t.Errorf("the same command under the plain root: %+v", got)
		}
	}

	var out, errOut strings.Builder
	w.Stdout, w.Stderr = &out, &errOut
	if r := base.Call(w, OwedVerb, "--summary", "nope/../x/s.txt"); r.Exit != 2 {
		t.Errorf("--summary through a missing directory: exit %d", r.Exit)
	}
	for _, stray := range []string{"nope", "x/s.txt"} {
		if _, err := os.Lstat(w.Root + "/" + stray); err == nil {
			t.Errorf("%s was made", stray)
		}
	}
	// Directories that are not there yet are still made, where the system resolves them.
	if err := os.MkdirAll(w.Root+"/far/deep", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(w.Root+"/far/deep", w.Root+"/x/ln"); err != nil {
		t.Fatal(err)
	}
	base.Call(w, OwedVerb, "--summary", "x/ln/../new/deeper/s.txt")
	if _, err := os.Stat(w.Root + "/far/new/deeper/s.txt"); err != nil {
		t.Errorf("--summary under new directories: %v", err)
	}
}

// The two places that take a name from a resolved path, driven through their callers: a directory target
// reached through a link named otherwise is judged by the name of the directory it is, and the record's
// name in a message is its path from the root where the system finds it.
func TestNamesComeFromTheResolvedPath(t *testing.T) {
	w, _ := basetest.World(t)
	rec := "story-adversarial-p1.md"
	for _, d := range []string{"far/s3/deep", "a"} {
		if err := os.MkdirAll(w.Root+"/"+d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"far/s3/" + rec, "far/s3/plain.md"} {
		if err := os.WriteFile(w.Root+"/"+f, []byte("text\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(w.Root+"/far/s3/deep", w.Root+"/a/ln"); err != nil {
		t.Fatal(err)
	}
	// a/ln/.. is far/s3, a sprint directory: its record file is left out. As text it is "a", which is none.
	rep := Run(w, Options{Targets: []string{"a/ln/.."}})
	if len(rep.Excluded) != 1 || rep.Excluded[0].Records != 1 || rep.Files != 1 {
		t.Errorf("a sprint directory through a link: files %d, excluded %+v, refused %q", rep.Files, rep.Excluded, rep.Refused)
	}
	owed := OwedCheck(w, OwedOptions{Record: "a/ln/../../owed.tsv"})
	if want := unmeasuredAbsent("far/owed.tsv"); len(owed.Lines) == 0 || owed.Lines[0] != want {
		t.Errorf("the absent record's name: %q, want %q", owed.Lines, want)
	}
}
