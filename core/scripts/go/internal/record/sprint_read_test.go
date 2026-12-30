package record

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/basetest"
)

// A view's bytes come back as they stand, in a project with no schema. Nothing there is no error; anything there that
// gives no bytes is one.
func TestSprintViewBytes(t *testing.T) {
	for name, c := range map[string]struct {
		make  func(p string) error
		found bool
		data  string
		fails string
	}{
		"absent":                      {func(p string) error { return os.Mkdir(filepath.Dir(p), 0o755) }, false, "", ""},
		"a file where its place goes": {func(p string) error { return os.WriteFile(filepath.Dir(p), nil, 0o644) }, false, "", ""},
		"a link that leads nowhere":   {func(p string) error { return os.Symlink("nowhere", p) }, false, "", ""},
		"a directory":                 {func(p string) error { return os.Mkdir(p, 0o755) }, false, "", "is a directory"},
		"a link to itself":            {func(p string) error { return os.Symlink(p, p) }, false, "", "too many levels"},
		"empty":                       {func(p string) error { return os.WriteFile(p, nil, 0o644) }, true, "", ""},
		"no text":                     {func(p string) error { return os.WriteFile(p, []byte("a\x00\xff\r\n"), 0o644) }, true, "a\x00\xff\r\n", ""},
	} {
		w, _ := basetest.World(t)
		p := SprintViewPath(w.Root, SprintPlanning)
		up := filepath.Dir(p)
		if name == "absent" || strings.HasPrefix(name, "a file") {
			up = filepath.Dir(up)
		}
		if err := os.MkdirAll(up, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := c.make(p); err != nil {
			t.Fatal(err)
		}
		data, found, err := SprintViewBytes(w, w.Root, SprintPlanning)
		if found != c.found || string(data) != c.data || (err != nil) != (c.fails != "") || err != nil && !strings.Contains(err.Error(), c.fails) {
			t.Errorf("%s: %q %v %v", name, data, found, err)
		}
	}
}

// intensityOne puts one status file into an empty sprint directory and asks for a sprint: the value and whether the file
// answered, "of another sprint", "no plain number" or "cannot be read".
func intensityOne(x *tw, text, sprint string) string {
	x.t.Helper()
	dir := x.abs("st/planning-artifacts/s9")
	at := dir + "/" + sprintFileName
	x.put(at, text)
	got, from, unread, err := SprintIntensity(x.w, dir, sprint)
	switch {
	case err != nil:
		if got+from+unread != "" {
			x.t.Errorf("%q: %q %q %q beside %v", text, got, from, unread, err)
		}
		return "cannot be read"
	case from == at && unread == "":
		return "answers " + got
	case unread == at && got+from == "":
		return "no plain number"
	case got+from+unread == "":
		return "of another sprint"
	}
	return fmt.Sprintf("%q %q %q", got, from, unread)
}

// Every value is the one this package reads for its other readers.
func TestSprintIntensityReads(t *testing.T) {
	x := newWorld(t)
	const full = "validation_intensity: full\n"
	for _, c := range []struct{ name, text, want string }{
		{"plain", "sprint: 9\n" + full, "answers full"},
		{"no blank", "sprint:9\nvalidation_intensity:full", "answers full"},
		{"tabs and comments", "sprint:\t9\t# x\nvalidation_intensity:\t\"full\" \t# why\n", "answers full"},
		{"no intensity", "sprint: 9\n", "answers "},
		{"the sprint without a value, then with one", "sprint:\nsprint: 9\nsprint: 8\n" + full, "answers full"},
		{"the intensity without a value, then with one", "sprint: 9\nvalidation_intensity:\n" + full + "validation_intensity: standard\n", "answers full"},
		{"an empty quoted intensity, then a filled one", "sprint: 9\nvalidation_intensity: \"\"\n" + full, "answers "},
		{"line ends of two bytes", "sprint: 9\r\nvalidation_intensity: full\r\n", "answers full"},
		{"a lone carriage return", "name: x\rsprint: 9\rvalidation_intensity: full\r", "answers full"},
		{"indented", " sprint: 9\n" + full, "of another sprint"},
		{"no sprint", full, "of another sprint"},
		{"an empty quoted sprint", "sprint: \"\"\n" + full, "of another sprint"},
		{"another sprint", "sprint: 8\n" + full, "of another sprint"},
		{"another sprint that ends the same", "sprint: 19\n" + full, "of another sprint"},
		{"a zero before the sprint", "sprint: 09\n" + full, "answers full"},
		{"the sprint in double quotes", "sprint: \"9\"\n" + full, "no plain number"},
		{"the sprint in single quotes", "sprint: '9'\n" + full, "no plain number"},
		{"another sprint in quotes", "sprint: \"8\"\n" + full, "no plain number"},
		{"words after the sprint", "sprint: 9 of 12\n" + full, "no plain number"},
		{"a letter after the sprint", "sprint: 9é\n" + full, "no plain number"},
		{"a no-break space before the sprint", "sprint:\u00a09\n" + full, "no plain number"},
		{"a comment that touches the sprint", "sprint: 9# x\n" + full, "answers full"},
		{"a word for a sprint, then a number", "sprint: nine\nsprint: 9\n" + full, "answers full"},
		{"the sprint in quotes, then another", "sprint: \"9\"\nsprint: 8\n" + full, "of another sprint"},
		{"a NUL after the sprint", "sprint: 9\x00\n" + full, "no plain number"},
		{"the largest number", "sprint: " + numberMost + "\n" + full, "of another sprint"},
		{"a number too large", "sprint: " + numberLast + "\n" + full, "cannot be read"},

		{"a comment", "sprint: 9\nvalidation_intensity: full # why\n", "answers full"},
		{"a tab before the comment", "sprint: 9\nvalidation_intensity: full\t# why\n", "answers full"},
		{"a tab before a comment that touches", "sprint: 9\nvalidation_intensity: full\t#why\n", "answers full"},
		{"a comment that touches", "sprint: 9\nvalidation_intensity: full#why\n", "answers full#why"},
		{"a vertical tab before the comment", "sprint: 9\nvalidation_intensity: full\v# why\n", "answers full\v# why"},
		{"a no-break space before the comment", "sprint: 9\nvalidation_intensity: full\u00a0# why\n", "answers full\u00a0# why"},
		{"a comment alone", "sprint: 9\nvalidation_intensity: # why\n", "answers # why"},
		{"single quotes", "sprint: 9\nvalidation_intensity: 'full'\n", "answers full"},
		{"a quote that nothing closes", "sprint: 9\nvalidation_intensity: 'full\n", "answers full"},
		{"text after the closing quote", "sprint: 9\nvalidation_intensity: \"full\" of it\n", "answers full"},
		{"a word cut by its quotes", "sprint: 9\nvalidation_intensity: \"fu\"ll\n", "answers fu"},
		{"a quote inside the word", "sprint: 9\nvalidation_intensity: fu\"ll\n", "answers fu\"ll"},
		{"a backslash in quotes", "sprint: 9\nvalidation_intensity: \"fu\\ll\"\n", "answers full"},
		{"a comment in the quotes", "sprint: 9\nvalidation_intensity: \"full # why\"\n", "answers full # why"},
		{"a blank in the quotes", "sprint: 9\nvalidation_intensity: \"full \"\n", "answers full "},
		{"a form feed before", "sprint: 9\nvalidation_intensity:\ffull\n", "answers full"},
		{"a form feed after", "sprint: 9\nvalidation_intensity: full\f\n", "answers full"},
		{"a no-break space", "sprint: 9\nvalidation_intensity:\u00a0full\n", "answers full"},
		{"a NUL", "sprint: 9\nvalidation_intensity: full\x00\n", "answers full\x00"},
		{"a byte of no letter", "sprint: 9\nvalidation_intensity: full\xff\n", "answers full\xff"},
	} {
		if got := intensityOne(x, c.text, "9"); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// The sprint asked for: its zeros count for nothing, and it may be more than a number holds.
	for _, c := range []struct{ file, asked, want string }{
		{"9", "09", "answers full"}, {"09", "09", "answers full"}, {"9", "90", "of another sprint"},
		{"0", "0", "answers full"}, {"0", "00", "answers full"}, {"00", "0", "answers full"},
		{"9", "0", "of another sprint"}, {"0", "9", "of another sprint"}, {"", "0", "of another sprint"}, {"", "00", "of another sprint"},
		{"0", "", "of another sprint"}, {"\"0\"", "0", "no plain number"},
		{"9", numberLong, "of another sprint"}, {numberLong, numberLong, "cannot be read"},
	} {
		if got := intensityOne(x, "sprint: "+c.file+"\n"+full, c.asked); got != c.want {
			t.Errorf("a file of sprint %q asked for %q: %q, want %q", c.file, c.asked, got, c.want)
		}
	}
	if got := intensityOne(x, full, "0"); got != "of another sprint" {
		t.Errorf("a file that names no sprint is sprint 0's: %q", got)
	}
}

// The three places are asked in order, up to the first that is the sprint's. The directory may lie outside the project.
func TestSprintIntensityPlaces(t *testing.T) {
	x := newWorld(t)
	for _, state := range []string{x.abs(sprintOutput), t.TempDir() + "/elsewhere"} {
		dir := state + "/planning-artifacts/s9"
		places := []string{dir + "/sprint-status.yaml", state + "/planning-artifacts/sprint-status.yaml", state + "/implementation-artifacts/sprint-status.yaml"}
		want := func(name, intensity, from, unread string) {
			t.Helper()
			if i, f, u, err := SprintIntensity(x.w, dir, "9"); i != intensity || f != from || u != unread || err != nil {
				t.Errorf("%s: %q from %q, unread %q, %v", name, i, f, u, err)
			}
		}
		want("nothing there", "", "", "")
		values := []string{"standard", "lightweight", "full"}
		for i := 2; i >= 0; i-- {
			x.put(places[i], "sprint: 9\nvalidation_intensity: "+values[i]+"\n")
			want("the first that is there", values[i], places[i], "")
		}
		x.put(places[1], "sprint: "+numberLong+"\n")
		want("one behind it that cannot be read", "standard", places[0], "")
		x.put(places[0], "sprint: \"9\"\nvalidation_intensity: standard\n")
		if i, f, u, err := SprintIntensity(x.w, dir, "9"); err == nil || i+f+u != "" {
			t.Errorf("one before the answer that cannot be read: %q %q %q %v", i, f, u, err)
		}
		x.put(places[1], "sprint: 8\n")
		want("no plain number, and a later one answers", "full", places[2], "")
		x.put(places[2], "sprint: 8\n")
		want("no plain number, and none answers", "", "", places[0])
		x.put(places[2], "sprint: nine\n")
		want("the last of two", "", "", places[2])
		if err := os.Remove(places[1]); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(places[1], 0o755); err != nil {
			t.Fatal(err)
		}
		want("a directory in a file's place", "", "", places[2])
		if err := os.Remove(places[1]); err != nil {
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(places[1], 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := SprintIntensity(x.w, dir, "9"); err == nil || !strings.Contains(err.Error(), "no plain file") {
			t.Errorf("a pipe in a file's place: %v", err)
		}
	}
}

// A comment after a tab is no part of an entry's value or of a story file's status: nothing drifts, and the
// derive leaves the line as it is.
func TestSprintCommentAfterTab(t *testing.T) {
	const name = "story-3-1-a.md"
	x := newWorld(t)
	view := viewText(3, "in_progress", entry("story-3-1", "done\t# x", name))
	x.put(implView, view)
	x.put(planView, view)
	x.put(x.storyRel(3, name), storyText("done\t# y"))
	for _, verb := range [][]string{{SprintCheckVerb}, {SprintDeriveVerb, "--check"}, {SprintDeriveVerb}} {
		r, out, errOut := x.run(verb[0], verb[1:]...)
		if r.Exit != 0 || len(r.Findings) != 0 {
			t.Errorf("%v: exit %d findings %v\n%s%s", verb, r.Exit, r.Findings, out, errOut)
		}
	}
	x.both(view)
}
