package checks

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// A place under a gate's roots that cannot be looked at is an error, never a root with fewer files.
func TestAdjudErrorsExpand(t *testing.T) {
	a := newAdjudTree(t)
	a.put("d/sub/a.md", "x")
	open := a.w.FS
	for template, want := range map[string]int{"d/sub/**": 1, "d/*/a.md": 1, "d/sub/*": 1, "d/sub/a.md": 1} {
		for _, shut := range []bool{false, true} {
			a.w.FS = open
			if shut {
				a.w.FS = errorsFS{FS: open, shut: []string{a.w.Root + "/d/sub"}}
			}
			files := map[string]bool{}
			err := (&adjudSubject{w: a.w}).expand(template, files)
			if shut != (err != nil) || !shut && len(files) != want {
				t.Errorf("%s, shut %v: %v %v", template, shut, files, err)
			}
		}
	}
	// The last name alone cannot be looked at.
	a.w.FS = errorsFS{FS: open, shut: []string{a.w.Root + "/d/sub/a.md"}}
	for _, template := range []string{"d/sub/*", "d/sub/a.md"} {
		if err := (&adjudSubject{w: a.w}).expand(template, map[string]bool{}); err == nil {
			t.Errorf("%s: a file that cannot be looked at is left out", template)
		}
	}
	a.w.FS = open
	// A directory whose names cannot be listed.
	a.w.FS = errorsFS{FS: open, list: []string{a.w.Root + "/d/sub"}}
	for _, template := range []string{"d/sub/**", "d/sub/*", "d/sub/a.md"} {
		if err := (&adjudSubject{w: a.w}).expand(template, map[string]bool{}); err == nil {
			t.Errorf("%s: a directory that cannot be listed is passed over", template)
		}
	}
	a.w.FS = open
	for _, template := range []string{"none/**", "none/*", "d/sub/a.md/**", "d/sub/a.md/x"} {
		files := map[string]bool{}
		if err := (&adjudSubject{w: a.w}).expand(template, files); err != nil || len(files) != 0 {
			t.Errorf("%s: %v %v", template, files, err)
		}
	}
}

// What a derivation reads belongs to the subject: a word that names something not to be looked at stops it, and a
// word that is no path does not.
func TestAdjudErrorsOperands(t *testing.T) {
	a := newAdjudTree(t)
	a.put("notes/n.txt", "1\n")
	a.put("d.md", "```derived\n$ grep "+strings.Repeat("n", 300)+" notes/n.txt notes/n.txt/x notes/none.txt\n1\n```\n")
	open := a.w.FS
	got, err := (&adjudSubject{w: a.w}).operands(map[string]bool{"d.md": true})
	if err != nil || len(got) != 1 || !got["notes/n.txt"] {
		t.Errorf("the operands: %v %v", got, err)
	}
	a.w.FS = errorsFS{FS: open, shut: []string{a.w.Root + "/notes/n.txt"}}
	if got, err := (&adjudSubject{w: a.w}).operands(map[string]bool{"d.md": true}); err == nil {
		t.Errorf("an operand that cannot be looked at is left out: %v", got)
	}
}

// A link through a directory that may be entered but not listed cannot be resolved. It is judged by the name it
// was given, and its files are read as the system reads them: no error, and no file left out.
func TestAdjudErrorsOperandUnresolved(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("SKIP root: every directory can be listed")
	}
	a := newAdjudTree(t)
	a.put("priv/data/x", "x")
	adjudLinks(a, "l", "priv/data")
	if err := os.Chmod(a.w.Root+"/priv", 0o311); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(a.w.Root+"/priv", 0o755)
	if got, err := base.PhysicalPath(a.w.FS, a.w.Cwd, a.w.Root+"/l"); err == nil {
		t.Fatalf("the link resolves, to %s: the case is not made", got)
	}
	if got := adjudOperandsOf(a, "", "ls l"); got != "l/x" {
		t.Errorf("a directory: %q", got)
	}
	if got := adjudOperandsOf(a, "", "cat l/x"); got != "l/x" {
		t.Errorf("a file: %q", got)
	}
}

// The files that decide how a check is judged: one that is not there is none, one that cannot be looked at stops.
func TestAdjudErrorsSpec(t *testing.T) {
	a := newAdjudTree(t)
	a.armed(adjudNow)
	open := a.w.FS
	for _, rel := range []string{".claude/skills/ai-dlc/steps/gate-validation.md", "core/team-roles/gate-adjudicator.md", "VERSION", ".claude/.ai-dlc-version"} {
		a.put(rel[:strings.LastIndex(rel, "/")+1]+"beside.txt", "x")
		a.w.FS = errorsFS{FS: open, shut: []string{a.w.Root + "/" + rel}}
		a.want(a.run("subjects", "planning", adjudNow), 2, "CARRY-UNREADABLE: "+rel)
	}
	a.w.FS = open
	a.want(a.run("subjects", "planning", adjudNow), 0, "attested: yes")
	a.put("VERSION", "1\n")
	c, err := adjudOpen(a.w, "planning")
	if err != nil {
		t.Fatal(err)
	}
	if spec, err := c.subject("4", true).spec(); err != nil || !slices.Contains(spec, "VERSION") {
		t.Errorf("the files that are there: %v %v", spec, err)
	}
}

// Roots that cannot be read are not roots nobody declared; ones written wrong are said, and read as none.
func TestAdjudErrorsReadRoots(t *testing.T) {
	a := newAdjudTree(t)
	open := a.w.FS
	ext, ok := base.InLayout(a.w.Layout, "core/skills/ai-dlc/"+manifestRootsName)
	if !ok {
		t.Fatal("no place for the roots")
	}
	a.w.FS = errorsFS{FS: open, shut: []string{a.w.Root + "/" + ext}}
	a.want(a.run("read-roots", "planning"), 2, "READ-ROOTS-EXTENSION")
	a.armed(adjudNow)
	a.want(a.run("carry-plan", "planning", adjudNow), 2, "READ-ROOTS-EXTENSION")
	a.w.FS = open
	a.put("core/skills/ai-dlc/"+manifestRootsName, "[]")
	a.want(a.run("read-roots", "planning"), 0, "NONE: planning")
}

// The operator's words are looked for where the caller says. A place that cannot be read covers nothing, and no
// other is read in its stead.
func TestAdjudErrorsCorpus(t *testing.T) {
	a := newAdjudTree(t)
	a.put(suppressLedger, "")
	a.put(suppressEsc, adjudEntry("S4 five", "SUPPRESSED (operator)", "5", `"`+adjudQuote+`" 2030-01-02T02:00:00Z`))
	path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, adjudFailed("5")))
	dir := a.operator("2030-01-02T02:00:05Z", adjudQuote)
	a.put("other/o.jsonl", "{}\n")
	a.put("bare/note.txt", "x\n")
	open := a.w.FS
	other := a.w.Root + "/other"
	for _, c := range []struct {
		name, dir string
		shut      []string // nothing of these can be read; one that ends in / cannot be listed
		reason    string   // "" when the entry covers
	}{
		{"the directory is not there", a.w.Root + "/none", nil, ""},
		{"the directory holds no transcript", a.w.Root + "/bare", nil, ""},
		{"a file for a directory", a.w.Root + "/bare/note.txt", nil, ""},
		{"none is named", "", nil, ""},
		{"the directory cannot be read", other, []string{other}, adjudVerifierError},
		{"its transcript cannot be read", other, []string{other + "/o.jsonl"}, adjudVerifierError},
		{"the transcript's own cannot be read", "", []string{dir}, adjudVerifierError},
		{"the transcript's own cannot be listed", "", []string{dir + "/"}, adjudVerifierError},
	} {
		a.w.FS = errorsFS{FS: open, shut: c.shut}
		if len(c.shut) > 0 && strings.HasSuffix(c.shut[0], "/") {
			a.w.FS = errorsFS{FS: open, list: []string{dir, c.shut[0]}}
		}
		args := []string{"planning", path, "--transcript", dir + "/s.jsonl"}
		if c.dir != "" {
			args = append(args, "--transcript-dir", c.dir)
		}
		r := a.run("verdict", args...)
		want, exit := "pass-suppressed", 0
		if c.reason != "" {
			want, exit = "blocked", 1
		}
		if r.Exit != exit || r.Values["outcome"] != want || r.Values["blocking_reason"] != c.reason {
			t.Errorf("%s: %+v\n%s", c.name, r, r.PrintedErr)
		}
	}
	if _, err := record.AdjudVerdictRead(a.w, path); err != nil {
		t.Error(err)
	}
}

// A directory whose only transcripts have names that open with a dot is no corpus, and the next place is asked. Beside a
// plain transcript they are read as any other, and so is one that --transcript names itself. A directory with a plain
// transcript name keeps the corpus where it stands.
func TestAdjudDotTranscripts(t *testing.T) {
	a := newAdjudTree(t)
	a.put(suppressLedger, "")
	a.put(suppressEsc, adjudEntry("S4 five", "SUPPRESSED (operator)", "5", `"`+adjudQuote+`" 2030-01-02T02:00:00Z`))
	path := a.verdict(adjudNow, adjudVerdictText(adjudNow, adjudSeries4, adjudFailed("5")))
	dir := a.operator("2030-01-02T02:00:05Z", adjudQuote)
	said, err := os.ReadFile(dir + "/s.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	a.put("dot/.x.jsonl", string(said))
	a.put("both/.x.jsonl", string(said))
	a.put("both/s.jsonl", "{}\n")
	a.put("odd/.x.jsonl", "{}\n")
	a.put("odd/d.jsonl/note.txt", "x\n")
	a.put("odd2/d.jsonl/note.txt", "x\n")
	a.put("odd3/.x.jsonl", string(said))
	a.put("odd3/d.jsonl/note.txt", "x\n")
	dot, both := a.w.Root+"/dot", a.w.Root+"/both"
	for _, c := range []struct {
		name   string
		args   []string
		reason string // "" when the entry covers
	}{
		{"only a dot name", []string{"--transcript-dir", dot}, adjudNoTranscripts},
		{"a dot name beside a plain one", []string{"--transcript-dir", both}, ""},
		{"beside the transcript named", []string{"--transcript", dot + "/none.jsonl"}, adjudNoTranscripts},
		{"the transcript named is the dot one", []string{"--transcript", dot + "/.x.jsonl"}, ""},
		{"another place is named too", []string{"--transcript-dir", dot, "--transcript", dir + "/s.jsonl"}, ""},
		{"a dot name without the words and a directory", []string{"--transcript-dir", a.w.Root + "/odd", "--transcript", dir + "/s.jsonl"}, adjudUnverifiedCite},
		{"only a directory with the name", []string{"--transcript-dir", a.w.Root + "/odd2", "--transcript", dir + "/s.jsonl"}, adjudUnverifiedCite},
		{"a dot name with the words and a directory", []string{"--transcript-dir", a.w.Root + "/odd3"}, ""},
	} {
		r := a.run("verdict", append([]string{"planning", path}, c.args...)...)
		want, exit := "pass-suppressed", 0
		if c.reason != "" {
			want, exit = "blocked", 1
		}
		if r.Exit != exit || r.Values["outcome"] != want || r.Values["blocking_reason"] != c.reason {
			t.Errorf("%s: %+v\n%s", c.name, r, r.PrintedErr)
		}
	}
}
