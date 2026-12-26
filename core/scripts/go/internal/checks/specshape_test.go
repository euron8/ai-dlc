package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const specShapeGood = `# Spec

## Capabilities

- **CAP-1** Login
  - **intent:** Let a user sign in.
  - **success:**
    - WHEN a user submits valid credentials THE system SHALL open a session.
    - IF the password is wrong THE system SHALL refuse.
- **CAP-2a** Logout
  - **intent**: End the session.
  - **success (happy):** WHEN the user logs out THE system SHALL end it.

## Non-goals

- No single sign-on.
`

// specShapeWith replaces one piece of the good text; the piece must be there.
func specShapeWith(t *testing.T, old, new string) string {
	t.Helper()
	if !strings.Contains(specShapeGood, old) {
		t.Fatalf("the good text has no %q", old)
	}
	return strings.Replace(specShapeGood, old, new, 1)
}

func TestSpecShapeLint(t *testing.T) {
	const bullet = "    - IF the password is wrong THE system SHALL refuse.\n"
	const fence = "```\n"
	cases := []struct {
		name    string
		text    string
		refusal string
		finds   []string // each must be in one finding; none means clean
		blocks  int
		bullets int
	}{
		{"the good text", specShapeGood, "", nil, 2, 3},
		{"carriage returns", strings.ReplaceAll(specShapeGood, "\n", "\r\n"), "", nil, 2, 3},
		{"wide blanks in the headings", strings.Replace(specShapeWith(t, "## Capabilities", "##\u00a0Capabilities\u2003"), "## Non-goals", "##\u3000Non-goals", 1), "", nil, 2, 3},
		{"the other heading in capitals", specShapeWith(t, "## Non-goals", "## NON-GOALS"), "", nil, 2, 3},

		{"no intent", specShapeWith(t, "  - **intent:** Let a user sign in.\n", ""), "", []string{"x.md:5 S1 CAP-1 no non-empty intent"}, 2, 3},
		{"an empty intent", specShapeWith(t, "Let a user sign in.", "\u00a0"), "", []string{"S1 CAP-1 no non-empty intent"}, 2, 3},
		{"an intent on the lines below", specShapeWith(t, "**intent:** Let a user sign in.", "**intent:**\n    wrapped below"), "", nil, 2, 3},
		{"an intent as an item below", specShapeWith(t, "**intent:** Let a user sign in.", "**intent:**\n    - an item below"), "", nil, 2, 3},
		{"fields before the first block", specShapeWith(t, "- **CAP-1** Login\n", "  - **intent:** of no block\n  - **success:** none\n- **CAP-1** Login\n"), "", nil, 2, 3},
		{"no success bullet", specShapeWith(t, "  - **success (happy):** WHEN the user logs out THE system SHALL end it.\n", ""), "", []string{"x.md:10 S1 CAP-2a no success bullet"}, 2, 2},
		{"a success field with nothing under it", specShapeWith(t, "**success (happy):** WHEN the user logs out THE system SHALL end it.", "**success (happy):**"), "", []string{"S1 CAP-2a no success bullet"}, 2, 2},
		{"a label that is no success", specShapeWith(t, "**success (happy):**", "**successes:**"), "", []string{"S1 CAP-2a no success bullet"}, 2, 2},
		{"a label in capitals", specShapeWith(t, "**success (happy):**", "**SUCCESS  (Happy):**"), "", nil, 2, 3},
		{"a label with a long s", specShapeWith(t, "**success (happy):**", "**\u017fuccess:**"), "", []string{"S1 CAP-2a no success bullet"}, 2, 2},

		{"a bullet in small letters", specShapeWith(t, "IF the password is wrong THE system SHALL refuse.", "If the password is wrong the system shall refuse."), "", []string{"x.md:9 S2 CAP-1 success bullet is not"}, 2, 3},
		{"a bullet with no SHALL", specShapeWith(t, "SHALL refuse", "refuses"), "", []string{"x.md:9 S2 CAP-1"}, 2, 3},
		{"a bullet opening with a longer word", specShapeWith(t, "IF the password", "IFF the password"), "", []string{"S2 CAP-1"}, 2, 3},
		{"SHALL inside a longer word", specShapeWith(t, "SHALL refuse", "SHALLOW refuse"), "", []string{"S2 CAP-1"}, 2, 3},
		{"SHALL after a letter", specShapeWith(t, "SHALL refuse", "MARSHALL refuse"), "", []string{"S2 CAP-1 success bullet is not"}, 2, 3},
		{"SHALL after an underscore", specShapeWith(t, "SHALL refuse", "_SHALL refuse"), "", []string{"S2 CAP-1"}, 2, 3},
		{"SHALL before the opening word", specShapeWith(t, "IF the password is wrong THE system SHALL refuse.", "SHALL IF the password is wrong"), "", []string{"S2 CAP-1"}, 2, 3},
		{"a later SHALL that stands alone", specShapeWith(t, "SHALL refuse", "MARSHALL and SHALL refuse"), "", nil, 2, 3},
		{"SHALL at the end", specShapeWith(t, "SHALL refuse.", "SHALL"), "", nil, 2, 3},
		{"SHALL between dashes", specShapeWith(t, " SHALL refuse", "\u2014SHALL\u2014refuse"), "", nil, 2, 3},
		{"SHALL between curly quotes", specShapeWith(t, "SHALL refuse", "\u201cSHALL\u201d refuse"), "", nil, 2, 3},
		{"SHALL before an ellipsis", specShapeWith(t, "SHALL refuse", "SHALL\u2026 refuse"), "", nil, 2, 3},
		{"SHALL after a bullet sign and before an arrow", specShapeWith(t, "SHALL refuse", "\u2022SHALL\u2192 refuse"), "", nil, 2, 3},
		{"SHALL after a section sign", specShapeWith(t, "SHALL refuse", "\u00a7SHALL refuse"), "", nil, 2, 3},
		{"SHALL between wide blanks", specShapeWith(t, " SHALL refuse", "\u00a0SHALL\u2003refuse"), "", nil, 2, 3},
		{"the opening word before a dash", specShapeWith(t, "IF the password", "IF\u2014the password"), "", nil, 2, 3},
		{"the opening word before a letter outside ASCII", specShapeWith(t, "IF the password", "IF\u00e9 the password"), "", []string{"x.md:9 S2 CAP-1 success bullet has a character outside ASCII"}, 2, 3},
		{"SHALL before a letter outside ASCII", specShapeWith(t, "SHALL refuse", "SHALL\u00e9 refuse"), "", []string{"S2 CAP-1 success bullet has a character outside ASCII"}, 2, 3},
		{"SHALL after a letter outside ASCII", specShapeWith(t, "SHALL refuse", "\u00e9SHALL refuse"), "", []string{"S2 CAP-1 success bullet has a character outside ASCII"}, 2, 3},
		{"SHALL after a digit outside ASCII", specShapeWith(t, "SHALL refuse", "\u0663SHALL refuse"), "", []string{"character outside ASCII"}, 2, 3},
		{"one SHALL in doubt and one that stands alone", specShapeWith(t, "SHALL refuse", "\u00e9SHALL or SHALL refuse"), "", nil, 2, 3},
		{"backticks and a bold label before the opening word", specShapeWith(t, "IF the password", "**Wrong password:** `IF` the password"), "", nil, 2, 3},
		{"a bold label closed before its colon", specShapeWith(t, "IF the password", "**Wrong password**:\u00a0IF the password"), "", nil, 2, 3},
		{"a bold word that is no label", specShapeWith(t, "IF the password", "**Wrong password** IF the password"), "", []string{"S2 CAP-1"}, 2, 3},

		{"a bullet wrapped on the next line", specShapeWith(t, "THE system SHALL refuse.", "THE system\n      SHALL refuse."), "", nil, 2, 3},
		{"a deeper item joins the bullet above", specShapeWith(t, "THE system SHALL refuse.", "THE system\n      - SHALL refuse."), "", nil, 2, 3},
		{"an item at 5 spaces joins the bullet above", specShapeWith(t, bullet, bullet+"     - not a bullet of its own\n"), "", nil, 2, 3},
		{"a second bullet that is no requirement", specShapeWith(t, bullet, bullet+"    - not a requirement\n"), "", []string{"x.md:10 S2 CAP-1"}, 2, 4},
		{"a numbered bullet", specShapeWith(t, bullet, bullet+"    1) not a requirement\n"), "", []string{"x.md:10 S2 CAP-1"}, 2, 4},
		{"a 2-space item with no bold label ends the field", specShapeWith(t, bullet, bullet+"  - a note\n    - not under success any more\n"), "", nil, 2, 3},
		{"another field ends the field", specShapeWith(t, bullet, bullet+"  - **notes:** see below\n    - not under success any more\n"), "", nil, 2, 3},
		{"a bullet inside a fence is no bullet", specShapeWith(t, bullet, fence+bullet+fence), "", nil, 2, 2},

		{"an id defined twice", specShapeWith(t, "- **CAP-2a** Logout", "- **CAP-1** Logout"), "", []string{"x.md:10 S4 CAP-1 defined twice (first at line 5)"}, 2, 3},
		{"an id with other letters is no block", specShapeWith(t, "- **CAP-2a** Logout", "- **CAP-2A** Logout"), "", nil, 1, 3},
		{"a block whose bold does not close after the id", specShapeWith(t, "- **CAP-2a** Logout", "- **CAP-2a Logout**"), "", nil, 1, 3},
		{"a block inside a fence is no block", specShapeWith(t, "- **CAP-2a** Logout\n", fence+"- **CAP-2a** Logout\n"+fence), "", nil, 1, 3},

		{"no other heading", specShapeWith(t, "## Non-goals\n", ""), "", []string{"x.md:1 S3 - no '## Non-goals' section"}, 2, 3},
		{"the other heading at another level", specShapeWith(t, "## Non-goals", "### Non-goals"), "", []string{"S3 - no '## Non-goals' section"}, 2, 3},
		{"the other heading with no bullet", specShapeWith(t, "- No single sign-on.\n", "No single sign-on.\n"), "", []string{"x.md:14 S3 - '## Non-goals' holds no bullet"}, 2, 3},
		{"the other heading with an empty bullet", specShapeWith(t, "- No single sign-on.\n", "- \n"), "", []string{"S3 - '## Non-goals' holds no bullet"}, 2, 3},
		{"the other heading with its bullet in a fence", specShapeWith(t, "- No single sign-on.\n", fence+"- No single sign-on.\n"+fence), "", []string{"S3 - '## Non-goals' holds no bullet"}, 2, 3},
		{"the other heading with its bullet under a later heading", specShapeWith(t, "- No single sign-on.\n", "# Later\n- No single sign-on.\n"), "", []string{"S3 - '## Non-goals' holds no bullet"}, 2, 3},
		{"the other heading only inside a fence", specShapeWith(t, "## Non-goals\n", fence+"## Non-goals\n"+fence), "", []string{"S3 - no '## Non-goals' section"}, 2, 3},

		{"a fence never closed", specShapeGood + "\n" + fence + "text\n", "x.md: the code fence opened at line 18 is never closed", nil, 0, 0},
		{"a fence closed by a shorter run", specShapeGood + "````\ntext\n```\n", "the code fence opened at line 17 is never closed", nil, 0, 0},
		{"a fence closed by the other character", specShapeGood + "```\ntext\n~~~\n", "is never closed", nil, 0, 0},
		{"a fence closed by a run with text after it", specShapeGood + "```\ntext\n``` go\n", "is never closed", nil, 0, 0},
		{"a fence closed by a longer run", specShapeGood + "~~~ text\ntext\n```\n  ~~~~\u00a0\n", "", nil, 2, 3},
		{"two backticks open no fence", specShapeGood + "``\ntext\n", "", nil, 2, 3},
		{"no capabilities heading", specShapeWith(t, "## Capabilities", "## Features"), "x.md has no '## Capabilities' heading", nil, 0, 0},
		{"the capabilities heading in small letters", specShapeWith(t, "## Capabilities", "## capabilities"), "has no '## Capabilities' heading", nil, 0, 0},
		{"the capabilities heading with more words", specShapeWith(t, "## Capabilities", "## Capabilities of the system"), "has no '## Capabilities' heading", nil, 0, 0},
		{"the capabilities heading only inside a fence", specShapeWith(t, "## Capabilities\n", fence+"## Capabilities\n"+fence), "has no '## Capabilities' heading", nil, 0, 0},
		{"no block", "## Capabilities\n\ntext\n\n## Non-goals\n- none\n", "x.md has no '- **CAP-<n>**' block under '## Capabilities'", nil, 0, 0},
		{"blocks only under a later heading", "## Capabilities\n\n# Later\n- **CAP-1** x\n", "has no '- **CAP-<n>**' block", nil, 0, 0},
		{"an empty file", "", "has no '## Capabilities' heading", nil, 0, 0},
	}
	for _, c := range cases {
		rep := SpecShapeLint("x.md", c.text)
		if c.refusal != "" {
			if !strings.Contains(rep.Refusal, c.refusal) || rep.Findings != nil || rep.Blocks != 0 {
				t.Errorf("%s: refusal %q findings %q", c.name, rep.Refusal, rep.Findings)
			}
			continue
		}
		if rep.Refusal != "" || len(rep.Findings) != len(c.finds) || rep.Blocks != c.blocks || rep.Bullets != c.bullets {
			t.Errorf("%s: refusal %q, %d block(s), %d bullet(s), findings %q", c.name, rep.Refusal, rep.Blocks, rep.Bullets, rep.Findings)
			continue
		}
		for i, f := range c.finds {
			if !strings.Contains(rep.Findings[i], f) {
				t.Errorf("%s: finding %q, want %q in it", c.name, rep.Findings[i], f)
			}
		}
	}
}

func TestSpecShapeSentenceStatedTwice(t *testing.T) {
	const sent = "The session ends after thirty minutes with no request."
	twice := specShapeGood + "\n## Notes\n\n" + sent + "\n\nShort one. " + strings.Replace(sent, " ", "\u00a0 ", 2) + " And more.\n\n" + sent + "\n"
	rep := SpecShapeLint("x.md", twice)
	want := []string{
		"x.md:22 S5 CAP-2a WARN sentence also at line 20: " + sent,
		"x.md:24 S5 CAP-2a WARN sentence also at line 20: " + sent,
	}
	if rep.Findings != nil || strings.Join(rep.Warns, "\n") != strings.Join(want, "\n") {
		t.Errorf("warnings %q findings %q", rep.Warns, rep.Findings)
	}
	lines := SpecShapeLines("x.md", rep)
	if len(lines) != 3 || lines[0] != "OK: validate-spec-shape: x.md: 2 capability block(s), 3 success bullet(s), 2 WARN" {
		t.Errorf("printed %q", lines)
	}
	for name, text := range map[string]string{
		"seven words":                "One two three four five six seven.\n\nOne two three four five six seven.\n",
		"the same line wrapped":      "One two three four five six seven eight. One two three four five six seven eight.\n",
		"inside a fence":             sent + "\n\n```\n" + sent + "\n```\n",
		"other letters":              sent + "\n\n" + strings.Replace(sent, "The", "the", 1) + "\n",
		"no blank after the stop":    sent + "\n\n" + sent + "And it goes on for a while.\n",
		"a narrow blank is no blank": sent + "\n\n" + strings.Replace(sent, " ", "\u200b ", 1) + "\n",
	} {
		if rep := SpecShapeLint("x.md", specShapeGood+"\n## Notes\n\n"+text); rep.Warns != nil || rep.Findings != nil {
			t.Errorf("%s: %q %q", name, rep.Warns, rep.Findings)
		}
	}
	// A sentence in a bullet and the same one in running text are one sentence.
	if rep := SpecShapeLint("x.md", specShapeGood+"\n## Notes\n\n"+sent+"\n\n- "+sent+"\n"); len(rep.Warns) != 1 {
		t.Errorf("a bullet and a paragraph: %q", rep.Warns)
	}
	// Findings are printed before the verdict line, warnings after it.
	rep = SpecShapeLint("x.md", strings.Replace(twice, "SHALL refuse", "refuses", 1))
	lines = SpecShapeLines("x.md", rep)
	if len(lines) != 4 || !strings.Contains(lines[0], " S2 ") || lines[1] != "FAIL: validate-spec-shape: 1 finding(s) in x.md" || !strings.Contains(lines[3], " S5 ") {
		t.Errorf("printed %q", lines)
	}
}

func TestSpecShapeBlockSentence(t *testing.T) {
	if !strings.HasPrefix(SpecShapeBlockSentence, "A capability block opens at") {
		t.Errorf("the sentence opens %q", SpecShapeBlockSentence)
	}
	for s, want := range map[string]bool{"a.md": true, "a-b_c.1.md": true, ".md": false, "a.MD": false, "a/b.md": false, "a b.md": false, "a.mdx": false, "\u00e9.md": false, "": false} {
		if SpecShapeStepName(s) != want {
			t.Errorf("step name %q", s)
		}
	}
}

func TestCoverageOpeningStepsOf(t *testing.T) {
	table := strings.Join([]string{
		"# Routes",
		"| Variant | Pipeline Sequence | First Step | Notes |",
		"|---|---|---|---|",
		"| full | carry-over-evaluation → discovery → requirements → architecture | `carry-over-evaluation.md` | x |",
		"| quick | triage →\tresearch → requirements → stories | see `notes` then `triage.md` and `other.md` | |",
		"| again | triage → research → spike → discovery | `triage.md` | |",
		"| direct | discovery → requirements | `discovery.md` | |",
		"| none | stories → implementation | `stories.md` | |",
		"| wide | triage →\u00a0discovery | `wide.md` | |",
		"| capital | triage → Discovery | `capital.md` | |",
		"| short | triage → discovery | `short.md`",
		"| nofile | triage → discovery | short.md | |",
		"| halftick | triage → discovery | shorter.md` | |",
		"| ending | triage → discovery | `ending.mdx` | |",
		"| bare | triage → discovery | `.md` | |",
		" | indented | triage → discovery | `indented.md` | |",
		"| last | first → requirements | `last.md` | |",
	}, "\n")
	want := "carry-over-evaluation.md triage.md research.md spike.md last.md"
	for _, text := range []string{table, table + "\n", strings.ReplaceAll(table, "\n", "\n\n")} {
		if got := strings.Join(CoverageOpeningStepsOf(text), " "); got != want {
			t.Errorf("steps %q, want %q", got, want)
		}
	}
	if got := CoverageOpeningStepsOf(""); got != nil {
		t.Errorf("an empty table: %q", got)
	}
	if got := CoverageOpeningStepsOf("| a | b | c |\n"); got != nil {
		t.Errorf("a table with no route: %q", got)
	}
}

// specShapeRoute writes a route table where this tree's layout keeps it.
func specShapeRoute(t *testing.T, w base.World) string {
	t.Helper()
	rel, err := CoverageRoutePath(w)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(w.Root, filepath.FromSlash(rel))
	mutatePut(t, p, "| Variant | Pipeline Sequence | First Step | Notes |\n|---|---|---|---|\n| full | carry-over-evaluation → research → discovery → requirements | `carry-over-evaluation.md` | |\n", 0o644)
	return p
}

func TestSpecShapeVerbs(t *testing.T) {
	// The file form, named from where the caller stands.
	w, ctl := basetest.World(t, basetest.In("work"))
	mutatePut(t, filepath.Join(w.Cwd, "spec", specShapeName), specShapeGood, 0o644)
	name := "spec/" + specShapeName
	if res := SpecShapeFile(w, []string{name}); res.Exit != 0 || ctl.Stdout() != "OK: validate-spec-shape: "+name+": 2 capability block(s), 3 success bullet(s), 0 WARN\n" {
		t.Errorf("the file form: exit %d %q %q", res.Exit, ctl.Stdout(), ctl.Stderr())
	}
	if _, err := os.Lstat(filepath.Join(w.Root, "spec")); err == nil {
		t.Fatal("the root holds a directory of the same name")
	}
	w, ctl = basetest.World(t)
	mutatePut(t, filepath.Join(w.Root, "s.md"), strings.Replace(specShapeGood, "SHALL refuse", "refuses", 1), 0o644)
	if res := SpecShapeFile(w, []string{"s.md"}); res.Exit != 1 || !strings.Contains(ctl.Stdout(), "s.md:9 S2 CAP-1 ") || !strings.Contains(ctl.Stdout(), "\nFAIL: validate-spec-shape: 1 finding(s) in s.md\n") {
		t.Errorf("a finding: exit %d %q", res.Exit, ctl.Stdout())
	}
	for _, c := range []struct {
		name string
		text string
		args []string
		says string
	}{
		{"no argument", specShapeGood, nil, "usage: check spec-shape file"},
		{"two arguments", specShapeGood, []string{"s.md", "s.md"}, "usage: check spec-shape file"},
		{"an empty name", specShapeGood, []string{""}, "usage: check spec-shape file"},
		{"an option", specShapeGood, []string{"--sprint"}, "usage: check spec-shape file"},
		{"a file that is not there", specShapeGood, []string{"none.md"}, "cannot read none.md"},
		{"a directory", specShapeGood, []string{"."}, "cannot read ."},
		{"text that is not UTF-8", specShapeGood + "\xff\n", []string{"s.md"}, "is not UTF-8 text"},
		{"text with a NUL byte", specShapeGood + "\x00\n", []string{"s.md"}, "holds a NUL byte"},
		{"a fence never closed", specShapeGood + "```\n", []string{"s.md"}, "is never closed"},
		{"no capabilities heading", "# Spec\n", []string{"s.md"}, "has no '## Capabilities' heading"},
	} {
		w, ctl := basetest.World(t)
		mutatePut(t, filepath.Join(w.Root, "s.md"), c.text, 0o644)
		if res := SpecShapeFile(w, c.args); res.Exit != 2 || !strings.Contains(ctl.Stderr(), c.says) || ctl.Stdout() != "" {
			t.Errorf("%s: exit %d %q %q", c.name, res.Exit, ctl.Stderr(), ctl.Stdout())
		}
	}
	if os.Getuid() != 0 {
		w, _ := basetest.World(t)
		mutatePut(t, filepath.Join(w.Root, "s.md"), specShapeGood, 0o644)
		os.Chmod(filepath.Join(w.Root, "s.md"), 0o000)
		if res := SpecShapeFile(w, []string{"s.md"}); res.Exit != 2 {
			t.Errorf("an unreadable file: exit %d", res.Exit)
		}
	}
}

func TestSpecShapeSprintVerb(t *testing.T) {
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}, {basetest.In("deep")}} {
		// No directory for the sprint.
		w, ctl := basetest.World(t, layout...)
		specShapeRoute(t, w)
		for _, step := range []string{"carry-over-evaluation.md", "research.md"} {
			res := SpecShapeSprint(w, []string{"7", step})
			if res.Exit != 0 || res.Status != "SKIP" || res.Reason != "not-yet-authored" || !strings.Contains(ctl.Stdout(), "NOT-YET-AUTHORED: "+w.Root+"/") {
				t.Errorf("%s: exit %d %q %q %q", step, res.Exit, res.Status, res.Reason, ctl.Stdout())
			}
		}
		for _, step := range []string{"discovery.md", "requirements.md", "research", "Research.md", "carry-over-evaluation.mdx.md"} {
			w2 := w
			var out, errOut strings.Builder
			w2.Stdout, w2.Stderr = &out, &errOut
			want := 1
			if !SpecShapeStepName(step) {
				want = 2
			}
			if res := SpecShapeSprint(w2, []string{"7", step}); res.Exit != want || res.Status != "" || out.String() != "" {
				t.Errorf("%s: exit %d %q %q", step, res.Exit, res.Status, errOut.String())
			}
		}

		// A directory with one specification, with none, with two.
		dir := filepath.Join(w.Root, filepath.FromSlash(specShapeDir("7")))
		mutatePut(t, filepath.Join(dir, "login", specShapeName), specShapeGood, 0o644)
		mutatePut(t, filepath.Join(dir, ".hidden", specShapeName), specShapeGood, 0o644)
		mutatePut(t, filepath.Join(dir, "notes", "other.md"), "x\n", 0o644)
		mutatePut(t, filepath.Join(dir, specShapeName), "not in a directory of its own\n", 0o644)
		w2 := w
		var out, errOut strings.Builder
		w2.Stdout, w2.Stderr = &out, &errOut
		if res := SpecShapeSprint(w2, []string{"7", "discovery.md"}); res.Exit != 0 || res.Status != "" ||
			out.String() != "OK: validate-spec-shape: "+w.Root+"/"+specShapeDir("7")+"/login/"+specShapeName+": 2 capability block(s), 3 success bullet(s), 0 WARN\n" {
			t.Errorf("one specification: exit %d %q %q", res.Exit, out.String(), errOut.String())
		}
		// The sprint is read as written: another sprint's directory is not this one's.
		for _, sprint := range []string{"07", "70", "8"} {
			if res := SpecShapeSprint(w2, []string{sprint, "discovery.md"}); res.Exit != 1 {
				t.Errorf("sprint %s: exit %d", sprint, res.Exit)
			}
		}
		mutatePut(t, filepath.Join(dir, "logout", specShapeName), specShapeGood, 0o644)
		out.Reset()
		errOut.Reset()
		if res := SpecShapeSprint(w2, []string{"7", "discovery.md"}); res.Exit != 2 || !strings.Contains(errOut.String(), "holds 2 */") || out.String() != "" {
			t.Errorf("two specifications: exit %d %q", res.Exit, errOut.String())
		}
		if err := os.RemoveAll(filepath.Join(dir, "login")); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(dir, "logout")); err != nil {
			t.Fatal(err)
		}
		errOut.Reset()
		for _, step := range []string{"discovery.md", "carry-over-evaluation.md"} {
			if res := SpecShapeSprint(w2, []string{"7", step}); res.Exit != 1 || res.Status != "" || !strings.Contains(errOut.String(), "holds no */") {
				t.Errorf("no specification at %s: exit %d %q", step, res.Exit, errOut.String())
			}
		}
	}

	// Could not run.
	for _, c := range []struct {
		name string
		args []string
		says string
	}{
		{"no argument", nil, "usage: check spec-shape sprint"},
		{"one argument", []string{"7"}, "usage: check spec-shape sprint"},
		{"three arguments", []string{"7", "a.md", "b.md"}, "usage: check spec-shape sprint"},
		{"a sprint with a letter", []string{"7a", "a.md"}, "must be digits"},
		{"an empty sprint", []string{"", "a.md"}, "must be digits"},
		{"a sprint in other digits", []string{"\u0667", "a.md"}, "must be digits"},
		{"a signed sprint", []string{"+7", "a.md"}, "must be digits"},
		{"a step with a directory", []string{"7", "steps/a.md"}, "must be a step file basename"},
		{"a step with no name", []string{"7", ".md"}, "must be a step file basename"},
		{"no route table", []string{"7", "carry-over-evaluation.md"}, "cannot be classified"},
	} {
		w, ctl := basetest.World(t)
		if rel, _ := CoverageRoutePath(w); rel != "" {
			os.Remove(filepath.Join(w.Root, filepath.FromSlash(rel)))
		}
		if res := SpecShapeSprint(w, c.args); res.Exit != 2 || res.Status != "" || !strings.Contains(ctl.Stderr(), c.says) || ctl.Stdout() != "" {
			t.Errorf("%s: exit %d %q", c.name, res.Exit, ctl.Stderr())
		}
	}
	// A route table that names no opening step, and one that is a directory.
	w, ctl := basetest.World(t)
	p := specShapeRoute(t, w)
	mutatePut(t, p, "| a | discovery → requirements | `discovery.md` | |\n", 0o644)
	if res := SpecShapeSprint(w, []string{"7", "discovery.md"}); res.Exit != 2 || !strings.Contains(ctl.Stderr(), "yields no opening planning step") {
		t.Errorf("a table with no opening step: exit %d %q", res.Exit, ctl.Stderr())
	}
	w, _ = basetest.World(t)
	rel, _ := CoverageRoutePath(w)
	os.Remove(filepath.Join(w.Root, filepath.FromSlash(rel)))
	if err := os.MkdirAll(filepath.Join(w.Root, filepath.FromSlash(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
	if res := SpecShapeSprint(w, []string{"7", "carry-over-evaluation.md"}); res.Exit != 2 {
		t.Errorf("a table that is a directory: exit %d", res.Exit)
	}
	// What cannot be looked at or listed is not "not written yet", at an opening step or any other.
	for _, c := range []struct{ shut, says string }{
		{filepath.Dir(specShapeDir("7")), "could not be looked at"}, {specShapeDir("7"), "could not be listed"}, {specShapeDir("7") + "/login", "could not be looked at"},
	} {
		if os.Getuid() == 0 {
			break
		}
		w, ctl := basetest.World(t)
		specShapeRoute(t, w)
		mutatePut(t, filepath.Join(w.Root, filepath.FromSlash(specShapeDir("7")), "login", specShapeName), specShapeGood, 0o644)
		closedDir(t, filepath.Join(w.Root, filepath.FromSlash(c.shut)))
		for _, step := range []string{"carry-over-evaluation.md", "discovery.md"} {
			if res := SpecShapeSprint(w, []string{"7", step}); res.Exit != 2 || res.Status != "" || !strings.Contains(ctl.Stderr(), c.says) || ctl.Stdout() != "" {
				t.Errorf("%s closed at %s: exit %d %q %q", c.shut, step, res.Exit, res.Status, ctl.Stderr())
			}
		}
	}
	// The sprint's directory is a plain file: nothing is there.
	w, _ = basetest.World(t)
	specShapeRoute(t, w)
	mutatePut(t, filepath.Join(w.Root, filepath.FromSlash(specShapeDir("7"))), "a file\n", 0o644)
	if res := SpecShapeSprint(w, []string{"7", "discovery.md"}); res.Exit != 1 {
		t.Errorf("a plain file where the directory belongs: exit %d", res.Exit)
	}
}
