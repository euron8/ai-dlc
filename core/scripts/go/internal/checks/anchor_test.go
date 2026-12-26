package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	anchorOpen = "<!-- LOCKED_REQUIREMENTS — DO NOT MODIFY DURING VALIDATION -->\n"
	anchorShut = "<!-- END LOCKED_REQUIREMENTS -->\n"
)

// anchorRecord is the name of the record a story's full-text claim may cite.
func anchorRecord() string { return anchorRecords()[0] }

// anchorTree writes a record beside a `stories` directory under plan/, and returns the story's path from the
// root. The record holds two requirements under their own headings.
func anchorTree(t *testing.T, w base.World, story string) string {
	t.Helper()
	plan := filepath.Join(w.Root, "plan")
	mutatePut(t, filepath.Join(plan, anchorRecord()),
		"# Locked\n\n## LR-1\n- The system shall keep   every byte.\n\n## LR-2\n- The system shall refuse a summary.\n", 0o644)
	mutatePut(t, filepath.Join(plan, "stories", "s1.md"), story, 0o644)
	return "plan/stories/s1.md"
}

func anchorStory(lines ...string) string {
	return "# Story\n\n" + anchorOpen + strings.Join(lines, "\n") + "\n" + anchorShut + "\nbody\n"
}

func TestAnchorVerb(t *testing.T) {
	rec := anchorRecord()
	cases := []struct {
		name  string
		story string
		exit  int
		says  string // on standard output for exit 0, on standard error otherwise
	}{
		{"a claim that holds", anchorStory("full_text_source: "+rec+":LR-1", "- The system shall keep every byte."), 0,
			"1 block(s), 1 full_text_source claim(s) verified against '" + rec + "', 0 requires_context pointer(s) resolved)"},
		{"a bullet that is a summary", anchorStory("full_text_source: "+rec+":LR-1", "- The system keeps bytes."), 1,
			"block #1: requirement not byte-present at the cited anchor(s) '" + rec + ":LR-1'"},
		{"a bullet that stands under another anchor", anchorStory("full_text_source: "+rec+":LR-1", "- The system shall refuse a summary."), 1,
			"requirement not byte-present"},
		{"two claims, each bullet under one of them", anchorStory("full_text_source: "+rec+":LR-1", "full_text_source: "+rec+"#LR-2",
			"- The system shall keep every byte.", "- The system shall refuse a summary."), 0, "2 full_text_source claim(s)"},
		{"a bullet with a wide blank where the record has a space", anchorStory("full_text_source: "+rec+":LR-1", "- The system shall keep\u00a0every byte."), 0, "PASS"},
		{"a bullet in other letters", anchorStory("full_text_source: "+rec+":LR-1", "- the system shall keep every byte."), 1, "requirement not byte-present"},
		{"a line range", anchorStory("full_text_source: "+rec+":3-4", "- The system shall keep every byte."), 0, "PASS"},
		{"a line range past the end", anchorStory("full_text_source: "+rec+":3-400", "- The system shall keep every byte."), 1, "anchor '3-400' not found"},
		{"an anchor that is not there", anchorStory("full_text_source: "+rec+":LR-7", "- x"), 1, "anchor 'LR-7' not found in '" + rec + "' (dangling full_text_source citation)"},
		{"a claim with no anchor", anchorStory("full_text_source: "+rec, "- x"), 1, "is not in <artifact>:<anchor> form"},
		{"a claim on another artifact", anchorStory("full_text_source: prd.md:LR-1", "- x"), 1, "but the byte-verbatim source of record is"},
		{"a claim on a record that is not there", anchorStory("full_text_source: "+anchorRecords()[2]+":LR-1", "- x"), 1, "not found on disk (searched relative to the story file)"},
		{"a record named under a directory that is not there is found by its name above the story", anchorStory("full_text_source: elsewhere/"+rec+":LR-1", "- The system shall keep every byte."), 0, "PASS"},
		{"a pointer that resolves", anchorStory("requires_context: "+rec+"#LR-2", "- an abridged restatement"), 0,
			"0 full_text_source claim(s) verified against '" + rec + "', 1 requires_context pointer(s) resolved, requires_context bullets 0 byte-present / 1 not byte-present"},
		{"a pointer with no anchor", anchorStory("requires_context: "+rec, "- anything"), 0, "1 requires_context pointer(s) resolved)"},
		{"a pointer to an anchor that is not there", anchorStory("requires_context: "+rec+"#LR-7", "- x"), 1, "requires_context anchor 'LR-7' is absent from"},
		{"a pointer to a file that is not there", anchorStory("requires_context: absent.md#LR-1", "- x"), 1, "requires_context artifact 'absent.md' not found on disk"},
		{"a pointer whose bullets stand in the source, or are blank", anchorStory("requires_context: "+rec+"#LR-2", "- The system shall refuse a summary.", "- "), 0,
			"requires_context bullets 1 byte-present / 0 not byte-present"},
		{"a pointer whose lines cannot be read", anchorStory("requires_context: "+rec+"#\u0663-\u0665", "- x"), 1, "requires_context: a character outside ASCII in anchor"},
		{"a pointer whose sprint cannot be read", anchorStory("requires_context: "+rec+"#LR-S2\u0663-1", "- x"), 1, "requires_context: a character outside ASCII in anchor"},
		{"a claim whose sprint cannot be read", anchorStory("full_text_source: "+rec+":LR-S2\u0663-1", "- x"), 1, "full_text_source: a character outside ASCII in anchor"},
		{"bullets and no citation", anchorStory("- x", "- y"), 1, "block #1: 2 requirement bullet(s) but no parseable full_text_source: or requires_context: line"},
		{"a block that cites nothing and holds nothing", anchorStory("<!-- Source: user input -->"), 1, "EXAMINED NOTHING: 1 block(s), no resolvable citation"},
		{"no block", "# Story\n\nbody\n", 1, "EXAMINED NOTHING: 0 block(s), no resolvable citation"},
		{"an opener with no closer", "# Story\n" + anchorOpen + "- x\n", 1, "1 LOCKED_REQUIREMENTS opener(s) with no closing sentinel, at line(s) 2."},
		{"a line that cannot be told from an opener", "<!-- LOCKED_REQUIREMENTS\u00e9 -->\n- x\n" + anchorShut, 1, "line(s) 1 cannot be told"},
		{"an anchor that cannot be read", anchorStory("full_text_source: "+rec+":\u0663-\u0665", "- x"), 1, "leaves open which lines or which sprint"},
	}
	for _, c := range cases {
		w, ctl := basetest.World(t)
		story := anchorTree(t, w, c.story)
		res := Anchor(w, []string{story})
		out := ctl.Stdout()
		if c.exit != 0 {
			out = ctl.Stderr()
			if ctl.Stdout() != "" {
				t.Errorf("%s: a refusal printed on standard output: %q", c.name, ctl.Stdout())
			}
			if !strings.HasPrefix(out, "VALIDATE-LOCKED-ANCHOR: FAIL ("+story+")") {
				t.Errorf("%s: the first line: %q", c.name, out)
			}
		} else if !strings.HasPrefix(out, "VALIDATE-LOCKED-ANCHOR: PASS ("+story+", ") {
			t.Errorf("%s: the first line: %q\n%s", c.name, out, ctl.Stderr())
		}
		if res.Exit != c.exit || !strings.Contains(out, c.says) {
			t.Errorf("%s: exit %d, want %d and %q in:\n%s", c.name, res.Exit, c.exit, c.says, out)
		}
	}
}

func TestAnchorRecordsAndTheIndex(t *testing.T) {
	// The older record name is accepted and counted; another name is taken only when the caller names it.
	w, ctl := basetest.World(t)
	story := anchorTree(t, w, anchorStory("full_text_source: "+anchorLegacy()+":LR-1", "- old text"))
	mutatePut(t, filepath.Join(w.Root, "plan", anchorLegacy()), "## LR-1\n- old text\n", 0o644)
	if res := Anchor(w, []string{story}); res.Exit != 0 || !strings.Contains(ctl.Stdout(), ", 1 of them still at the legacy '"+anchorLegacy()+"'") {
		t.Errorf("the older record: exit %d %q %q", res.Exit, ctl.Stdout(), ctl.Stderr())
	}

	w, ctl = basetest.World(t)
	story = anchorTree(t, w, anchorStory("full_text_source: sor.md:LR-1", "- own text"))
	mutatePut(t, filepath.Join(w.Root, "plan", "sor.md"), "## LR-1\n- own text\n", 0o644)
	if res := Anchor(w, []string{story}); res.Exit != 1 {
		t.Errorf("a record nobody named: exit %d", res.Exit)
	}
	w2 := w
	var out, errOut strings.Builder
	w2.Stdout, w2.Stderr = &out, &errOut
	if res := Anchor(w2, []string{story, "--sor", "some/dir/sor.md"}); res.Exit != 0 || !strings.Contains(out.String(), "verified against 'sor.md'") {
		t.Errorf("a record the caller names: exit %d %q %q", res.Exit, out.String(), errOut.String())
	}
	// With the caller's record named, the usual one is no record.
	w, _ = basetest.World(t)
	story = anchorTree(t, w, anchorStory("full_text_source: "+anchorRecord()+":LR-1", "- The system shall keep every byte."))
	if res := Anchor(w, []string{story, "--sor", "sor.md"}); res.Exit != 1 {
		t.Errorf("the usual record under another named: exit %d", res.Exit)
	}

	// A record that calls itself an index is no record.
	for _, mark := range []string{"locked_requirements_fidelity: index", "This is a Condensed Index.", "indexing, not weakening"} {
		w, ctl := basetest.World(t)
		story := anchorTree(t, w, anchorStory("full_text_source: "+anchorRecord()+":LR-1", "- The system shall keep every byte."))
		p := filepath.Join(w.Root, "plan", anchorRecord())
		mutatePut(t, p, mutateRead(t, p)+"\n"+mark+"\n", 0o644)
		if res := Anchor(w, []string{story}); res.Exit != 1 || !strings.Contains(ctl.Stderr(), "self-declares as a condensed index") {
			t.Errorf("%q: exit %d %q", mark, res.Exit, ctl.Stderr())
		}
	}
}

// Where a cited artifact is looked for: the sprint's own directory first when the anchor names a sprint, then
// beside the story, then where the caller stands, then up from the story.
func TestAnchorWhereAnArtifactIsFound(t *testing.T) {
	rec := anchorRecord()
	w, ctl := basetest.World(t, basetest.In("elsewhere"))
	story := filepath.Join(w.Root, "plan", "s2", "stories", "s2-a.md")
	mutatePut(t, story, anchorStory("full_text_source: "+rec+":LR-S1-4", "- from sprint one"), 0o644)
	// The story's own sprint holds a record without the anchor; sprint one's holds it.
	mutatePut(t, filepath.Join(w.Root, "plan", "s2", rec), "## LR-S2-1\n- from sprint two\n", 0o644)
	mutatePut(t, filepath.Join(w.Root, "plan", "s1", rec), "## LR-S1-4\n- from sprint one\n", 0o644)
	if res := Anchor(w, []string{story}); res.Exit != 0 {
		t.Errorf("an anchor naming an earlier sprint: exit %d\n%s", res.Exit, ctl.Stderr())
	}

	// Beside the story before where the caller stands.
	w, ctl = basetest.World(t, basetest.In("elsewhere"))
	story = filepath.Join(w.Root, "plan", "stories", "a.md")
	mutatePut(t, story, anchorStory("full_text_source: "+rec+":LR-1", "- beside the story"), 0o644)
	mutatePut(t, filepath.Join(w.Root, "plan", "stories", rec), "## LR-1\n- beside the story\n", 0o644)
	mutatePut(t, filepath.Join(w.Cwd, rec), "## LR-1\n- where the caller stands\n", 0o644)
	if res := Anchor(w, []string{story}); res.Exit != 0 {
		t.Errorf("beside the story: exit %d\n%s", res.Exit, ctl.Stderr())
	}
	// Where the caller stands when nothing is beside the story.
	if err := os.Remove(filepath.Join(w.Root, "plan", "stories", rec)); err != nil {
		t.Fatal(err)
	}
	w2 := w
	var out, errOut strings.Builder
	w2.Stdout, w2.Stderr = &out, &errOut
	if res := Anchor(w2, []string{story}); res.Exit != 1 || !strings.Contains(errOut.String(), "requirement not byte-present") {
		t.Errorf("where the caller stands: exit %d %q", res.Exit, errOut.String())
	}
	// A story named from where the caller stands.
	w, ctl = basetest.World(t, basetest.In("plan/stories"))
	mutatePut(t, filepath.Join(w.Cwd, "a.md"), anchorStory("full_text_source: "+rec+":LR-1", "- up from the story"), 0o644)
	mutatePut(t, filepath.Join(w.Root, "plan", rec), "## LR-1\n- up from the story\n", 0o644)
	if res := Anchor(w, []string{"a.md"}); res.Exit != 0 || !strings.HasPrefix(ctl.Stdout(), "VALIDATE-LOCKED-ANCHOR: PASS (a.md, ") {
		t.Errorf("a story named from a subdirectory: exit %d %q %q", res.Exit, ctl.Stdout(), ctl.Stderr())
	}
	if _, err := os.Lstat(filepath.Join(w.Root, "a.md")); err == nil {
		t.Fatal("the root holds a story of the same name")
	}
}

// The directories searched above a story are those its path names, not those above the place a link leads to.
func TestAnchorStoryBehindALink(t *testing.T) {
	rec := anchorRecord()
	w, ctl := basetest.World(t)
	story := anchorStory("full_text_source: "+rec+":LR-1", "- The system shall keep every byte.")
	anchorTree(t, w, story)
	mutatePut(t, filepath.Join(w.Root, "docs", "other.md"), "x\n", 0o644)
	if err := os.Symlink(filepath.Join("..", "plan", "stories"), filepath.Join(w.Root, "docs", "link")); err != nil {
		t.Fatal(err)
	}
	away := filepath.Join(t.TempDir(), "project")
	if err := os.Symlink(w.Root, away); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"docs", "plan"} {
		mutatePut(t, filepath.Join(w.Root, dir, "twin", "s1.md"), story, 0o644)
	}
	for _, c := range []struct {
		name, story string
		exit        int
		says        string
	}{
		{"by its own place", "plan/stories/s1.md", 0, ""},
		{"by its own place, with doubled slashes and dots", "./plan//stories/./s1.md", 0, ""},
		{"by its own place, with a step up", "docs/../plan/stories/s1.md", 0, ""},
		{"by its own place, with more dots than directories are searched", "plan/stories/./././././././s1.md", 0, ""},
		{"through the link", "docs/link/s1.md", 1, "not found on disk"},
		{"through the link, absolute", w.Root + "/docs/link/s1.md", 1, "not found on disk"},
		{"through the link and a step up", "docs/link/../stories/s1.md", 2, "passes through a link and holds '..'"},
		{"through the link and a step up to a directory of the same name", "docs/link/../twin/s1.md", 2, "is not where it leads"},
		{"through a linked project and a step up below the link", away + "/docs/../plan/stories/s1.md", 0, ""},
	} {
		if res := Anchor(w, []string{c.story}); res.Exit != c.exit || !strings.Contains(ctl.Stderr(), c.says) {
			t.Errorf("%s: exit %d, want %d and %q\n%s", c.name, res.Exit, c.exit, c.says, ctl.Stderr())
		}
	}
	// With the record above the link's name, the story is judged by that record.
	mutatePut(t, filepath.Join(w.Root, "docs", rec), "## LR-1\n- The system shall keep every byte.\n", 0o644)
	if res := Anchor(w, []string{"docs/link/s1.md"}); res.Exit != 0 {
		t.Errorf("a record above the link: exit %d\n%s", res.Exit, ctl.Stderr())
	}
}

func TestAnchorCouldNotRun(t *testing.T) {
	rec := anchorRecord()
	good := anchorStory("full_text_source: "+rec+":LR-1", "- The system shall keep every byte.")
	for _, c := range []struct {
		name string
		args func(story string) []string
		says string
	}{
		{"no argument", func(string) []string { return nil }, "usage: check locked-anchor"},
		{"an empty story", func(string) []string { return []string{""} }, "usage: check locked-anchor"},
		{"a story that is not there", func(string) []string { return []string{"plan/stories/none.md"} }, "story file not found"},
		{"a directory", func(string) []string { return []string{"plan/stories"} }, "story file not found"},
		{"an unknown argument", func(s string) []string { return []string{s, "--other"} }, "unknown argument: --other"},
		{"the listing form is no argument", func(s string) []string { return []string{s, "--emit-blocks"} }, "unknown argument"},
		{"a second story", func(s string) []string { return []string{s, s} }, "unknown argument"},
		{"--sor with no value", func(s string) []string { return []string{s, "--sor"} }, "--sor needs a value"},
		{"--sor with an empty value", func(s string) []string { return []string{s, "--sor", ""} }, "--sor needs a value"},
	} {
		w, ctl := basetest.World(t)
		story := anchorTree(t, w, good)
		if res := Anchor(w, c.args(story)); res.Exit != 2 || !strings.Contains(ctl.Stderr(), c.says) || ctl.Stdout() != "" {
			t.Errorf("%s: exit %d %q", c.name, res.Exit, ctl.Stderr())
		}
	}
	// A story or a cited record that is not text.
	w, ctl := basetest.World(t)
	story := anchorTree(t, w, good+"\xff\n")
	if res := Anchor(w, []string{story}); res.Exit != 2 {
		t.Errorf("a story that is not text: exit %d %q", res.Exit, ctl.Stderr())
	}
	w, ctl = basetest.World(t)
	story = anchorTree(t, w, good)
	mutatePut(t, filepath.Join(w.Root, "plan", rec), "## LR-1\n- The system shall keep every byte.\n\xff\n", 0o644)
	if res := Anchor(w, []string{story}); res.Exit != 2 {
		t.Errorf("a record that is not text: exit %d %q", res.Exit, ctl.Stderr())
	}
	// A pointer's source that is not text, and a place that cannot be looked at, for a claim and a pointer.
	w, ctl = basetest.World(t)
	story = anchorTree(t, w, anchorStory("requires_context: odd.md#LR-1", "- x"))
	mutatePut(t, filepath.Join(w.Root, "plan", "odd.md"), "## LR-1\n\xff\n", 0o644)
	if res := Anchor(w, []string{story}); res.Exit != 2 || !strings.Contains(ctl.Stderr(), "could not be read") {
		t.Errorf("a pointer's source that is not text: exit %d %q", res.Exit, ctl.Stderr())
	}
	for _, key := range []string{"full_text_source", "requires_context"} {
		w, ctl := basetest.World(t)
		story := anchorTree(t, w, anchorStory(key+": "+rec+"#LR-1", "- The system shall keep every byte."))
		if err := os.Symlink(rec, filepath.Join(w.Root, "plan", "stories", rec)); err != nil {
			t.Fatal(err)
		}
		if res := Anchor(w, []string{story}); res.Exit != 2 || !strings.Contains(ctl.Stderr(), "could not be looked for") {
			t.Errorf("%s: a place that cannot be looked at: exit %d %q", key, res.Exit, ctl.Stderr())
		}
	}
	if os.Getuid() != 0 {
		w, _ := basetest.World(t)
		story := anchorTree(t, w, good)
		os.Chmod(filepath.Join(w.Root, story), 0o000)
		if res := Anchor(w, []string{story}); res.Exit != 2 {
			t.Errorf("an unreadable story: exit %d", res.Exit)
		}
	}
}

func TestAnchorBlocks(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("plan"))
	mutatePut(t, filepath.Join(w.Cwd, "s.md"), "x\n"+anchorOpen+"- a\n- b\n"+anchorShut+"mid\n<!-- LOCKED_REQUIREMENTS_BEGIN -->\n- c\n<!-- END S3 LOCKED requirements -->\n", 0o644)
	bodies, err := AnchorBlocks(w, "s.md")
	if err != nil || len(bodies) != 2 || bodies[0] != "- a\n- b" || bodies[1] != "- c" {
		t.Errorf("bodies %q %v", bodies, err)
	}
	mutatePut(t, filepath.Join(w.Cwd, "none.md"), "no block\n", 0o644)
	if bodies, err := AnchorBlocks(w, "none.md"); err != nil || len(bodies) != 0 {
		t.Errorf("a file with no block: %q %v", bodies, err)
	}
	for name, text := range map[string]string{
		"dangling.md": anchorOpen + "- a\n",
		"doubt.md":    "<!-- LOCKED_REQUIREMENTS\u00e9 -->\n" + anchorShut,
		"bytes.md":    anchorOpen + "- a\xff\n" + anchorShut,
	} {
		mutatePut(t, filepath.Join(w.Cwd, name), text, 0o644)
		if bodies, err := AnchorBlocks(w, name); err == nil || bodies != nil {
			t.Errorf("%s: %q %v", name, bodies, err)
		}
	}
	if _, err := AnchorBlocks(w, "absent.md"); err == nil {
		t.Errorf("a file that is not there listed")
	}
	if _, err := AnchorBlocks(w, "."); err == nil {
		t.Errorf("a directory listed")
	}
}
