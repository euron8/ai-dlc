package round

import (
	"errors"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// convTwiceSchema puts the shipped schema of provenance blocks into a test project.
func convTwiceSchema(t *testing.T, w base.World) string {
	t.Helper()
	rel, _ := base.InLayout(w.Layout, "core/schemas/provenance-block.json")
	return convTestPut(t, w, rel, convSceneSchema(t, "provenance-block.json"))
}

// The last pass of a series gives no key two values. An earlier one that does is named, and refuses nothing.
func TestConvergeTwice(t *testing.T) {
	basetest.Beside(t)
	const met, not = "verdict: EXIT_CONDITION_MET", "verdict: EXIT_CONDITION_NOT_MET"
	const say = "`verdict` is given twice with different values"
	good := []string{"artifact: docs/a.md", met, "findings_critical: 0", "findings_major: 0"}
	for _, c := range []struct {
		name        string
		first, last []string // lines beside the good ones
		refused     bool
		noted       bool
		noSchema    bool
	}{
		{name: "once each"},
		{name: "the last, met and then not", last: []string{not}, refused: true},
		{name: "the last, the same twice", last: []string{met + " # again"}},
		{name: "the last, a note", last: []string{"note: a", "note: b"}},
		{name: "the first alone", first: []string{not}, noted: true},
		{name: "both", first: []string{not}, last: []string{not}, refused: true, noted: true},
		{name: "no schema", last: []string{not}, noSchema: true},
		{name: "no schema, nothing twice", noSchema: true},
		{name: "no schema, the first", first: []string{not}, noSchema: true},
	} {
		w, ctl := basetest.World(t, basetest.Installed())
		schema := convTwiceSchema(t, w)
		convTestPut(t, w, "docs/a.md", "a\n")
		if c.noSchema {
			if err := os.Remove(schema); err != nil {
				t.Fatal(err)
			}
		}
		for i, more := range [][]string{c.first, c.last} {
			n := string(rune('1' + i))
			lines := append(append([]string{"invoked_at: 2026-05-0" + n + "T00:00:00Z"}, good...), more...)
			convTestPut(t, w, convKTestSprint+"/x-adversarial-p"+n+".md", convTestPass(lines...))
		}
		res := Converge(w, []string{"--series", convKTestSprint + "/x-adversarial-p"})
		found := 0
		for _, f := range res.Findings {
			if f.Rule == "converge-a" && strings.Contains(f.Text, say) && strings.HasSuffix(f.Path, "x-adversarial-p2.md") {
				found++
			}
		}
		want := 0
		switch {
		case c.noSchema && c.last != nil:
			want = 2
		case c.refused:
			want = 1
		}
		if res.Exit != want || (found == 1) != c.refused {
			t.Errorf("%s: exit %d, want %d, %d finding(s)\n%s%s", c.name, res.Exit, want, found, ctl.Stdout(), ctl.Stderr())
		}
		if got := strings.Contains(ctl.Stdout(), "NOTE (A): x-adversarial-p1.md: "+say); got != c.noted {
			t.Errorf("%s: the first pass named: %v, want %v\n%s", c.name, got, c.noted, ctl.Stdout())
		}
		if got := strings.Contains(ctl.Stdout(), "NOTE (A): x-adversarial-p1.md gives a key twice, and which keys count cannot be told"); got != (c.noSchema && c.first != nil) {
			t.Errorf("%s: a note that nothing could be told: %v\n%s", c.name, got, ctl.Stdout())
		}
		// Whether another pass is permitted does not turn on it.
		if c.refused {
			if state := ConvergeState(w, []string{"--series", convKTestSprint + "/x-adversarial-p"}); state.Exit != 0 {
				t.Errorf("%s: another pass is not permitted: %+v\n%s", c.name, state, ctl.Stderr())
			}
		}
	}
}

// convKTestUnnamed asks arm K, in the project of TestConvKStories, about a pass that one adversary wrote: it names what it
// reviewed.
func convKTestUnnamed(s *convKScene) {
	s.t.Helper()
	s.put("docs/a.md", "a\n")
	const gone = "; K2 unreadable"
	for _, c := range []struct {
		name, want string
		lines      []string
	}{
		{"no line", "k!" + gone, nil},
		{"an empty line", "k!" + gone, []string{"artifact:"}},
		{"only a comment", "k!" + gone, []string{"artifact: # what this pass reviewed"}},
		{"the placeholder", "k!" + gone, []string{"artifact: <path of the artifact you reviewed> # what this pass reviewed."}},
		{"a file that is not there", "K2 unreadable", []string{"artifact: docs/b.md"}},
		{"shards", "", []string{"shard_tool_use_ids: 1=" + convKTestID}},
		{"ids that are none", "k!" + gone, []string{"shard_tool_use_ids: 1=none"}},
	} {
		s.want(c.name, c.want, s.pass("x-adversarial-p1.md", convKDay4, c.lines...))
	}
	s.want("an older series", "K legacy"+gone, s.pass("x-adversarial-p1.md", convKDay2))
	p1 := s.pass("x-adversarial-p1.md", convKDay4)
	s.want("the pass after names it", "K2 unreadable", p1, s.pass("x-adversarial-p2.md", convKDay5, "artifact: docs/b.md"))
}

// A pass that the merge wrote and a row of the write ledger attests: a line added after is refused as in any last pass,
// the merge's own bytes put back are not, and the pass after it clears it.
func TestConvergeTwiceLedger(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t, basetest.Installed())
	convTwiceSchema(t, w)
	convTestPut(t, w, "docs/a.md", "a\n")
	at := func(n string) string { return convKTestSprint + "/x-adversarial-p" + n + ".md" }
	text := func(n string, more ...string) string {
		return convTestPass(append([]string{"invoked_at: 2026-05-0" + n + "T00:00:00Z", "artifact: docs/a.md", "verdict: EXIT_CONDITION_MET",
			"findings_critical: 0", "findings_major: 0", "shard_tool_use_ids: 1=" + convKTestID + " cross=" + convKTestID}, more...)...)
	}
	merged, edited := text("1"), text("1", "verdict: EXIT_CONDITION_NOT_MET")
	path := convTestPut(t, w, at("1"), merged)
	if got, err := seal.Record(w, w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha([]byte(merged)), path); err != nil || got.Status != seal.RecordAppended {
		t.Fatalf("no row of the merge: %+v %v", got, err)
	}
	for _, c := range []struct {
		name, first, second string
		exit                int
		say                 string
	}{
		{"as the merge wrote it", merged, "", 0, "PASS: "},
		{"a line added", edited, "", 1, "converge-a: "},
		{"the pass after it", edited, text("2"), 0, "NOTE (A): x-adversarial-p1.md: `verdict` is given twice"},
		{"the merge's bytes again", merged, "", 0, "PASS: "},
	} {
		convTestPut(t, w, at("1"), c.first)
		if err := os.Remove(w.Root + "/" + at("2")); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if c.second != "" {
			convTestPut(t, w, at("2"), c.second)
		}
		before := len(ctl.Stdout())
		res := Converge(w, []string{"--series", convKTestSprint + "/x-adversarial-p"})
		out := ctl.Stdout()[before:]
		for _, f := range res.Findings {
			out += f.Rule + ": " + f.Text + "\n"
		}
		if res.Exit != c.exit || !strings.Contains(out, c.say) {
			t.Errorf("%s: exit %d, want %d saying %q\n%s%s", c.name, res.Exit, c.exit, c.say, out, ctl.Stderr())
		}
		want := seal.AttestAttested
		if c.first == edited {
			want = seal.AttestDiffers
		}
		if rows, err := seal.ProgramRow(w, w.Root+"/"+record.OutputName, mergeAdvOutProgram, []string{path}); err != nil || len(rows) != 1 || !rows[0].HasRow || rows[0].Status != want {
			t.Errorf("%s: the ledger says %+v (%v), want %v", c.name, rows, err, want)
		}
	}
}

// The provenance blocks of the last pass are alike. Those of an earlier one that differ are named, and refuse nothing.
func TestConvergeTwoBlocks(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t, basetest.Installed())
	schema := convTwiceSchema(t, w)
	convTestPut(t, w, "docs/a.md", "a\n")
	at := func(n string) string { return convKTestSprint + "/x-adversarial-p" + n + ".md" }
	const met, not = "EXIT_CONDITION_MET", "EXIT_CONDITION_NOT_MET"
	const mention = "The block opens with " + mergeAdvBlockOpen + ", as ever.\nIts lines tell the verdict.\n"
	block := func(n, verdict string, more ...string) string {
		return convTestPass(append([]string{"invoked_at: 2026-05-0" + n + "T00:00:00Z", "artifact: docs/a.md", "verdict: " + verdict,
			"findings_critical: 0", "findings_major: 0"}, more...)...)
	}
	good1, good2 := block("1", met), block("2", met)
	const differ = "the provenance blocks of the file differ in `verdict`, and"
	const refuse, noted, passed = "converge-a: in the last pass " + differ, "NOTE (A): x-adversarial-p1.md: " + differ, "PASS: "
	const blind = "x-adversarial-p2.md holds provenance blocks that differ, and which keys count cannot be told"
	for _, c := range []struct {
		name, first, last string
		exit              int
		say               string
		noSchema          bool
	}{
		{"one block each", good1, good2, 0, passed, false},
		{"alike", good1, good2 + good2, 0, passed, false},
		{"alike but for a comment", good1, good2 + block("2", met+" # again"), 0, passed, false},
		// an earlier release's stamp wrote the id it was given into the last of two equal blocks alone
		{"alike in all but the id", good1, block("2", met, "tool_use_id: toolu_placeholder") + block("2", met, "tool_use_id: "+convKTestID), 1,
			"converge-a: in the last pass the provenance blocks of the file differ in `tool_use_id`, and", false},
		// convergence reads the quoted block, which met its exit condition, where the pass did not
		{"a quoted block above", good1, "```\n" + good2 + "```\n" + block("2", not), 1, refuse, false},
		// the stamp reads the quoted block, a whole one, where the pass met its exit condition
		{"a quoted block below", good1, good2 + "```\n" + block("2", not) + "```\n", 1, refuse, false},
		// no whole block, so the stamp does not see it; a reader of lines does
		{"an opening quoted below, a key under it", good1, good2 + mention + "verdict: " + not + "\n", 1, "converge-a: in the last pass the provenance blocks of the file differ in ", false},
		{"a mention above", good1, mention + good2, 0, passed, false},
		{"a mention below", good1, good2 + mention, 0, passed, false},
		{"what to do", good1, good2 + block("2", not), 1, "Fix: write the next pass, with one provenance block.", false},
		{"the pass after it", good1 + block("1", not), good2, 0, noted, false},
		{"both", good1 + block("1", not), good2 + block("2", not), 1, noted, false},
		{"twice in one of them, told once", good1, good2 + block("2", met, "verdict: "+not), 1, "converge-a: in the last pass `verdict` is given twice", false},
		{"no schema, a mention", good1, good2 + mention, 0, passed, true},
		{"no schema", good1, good2 + block("2", not), 2, blind, true},
		{"no schema, alike but for a comment", good1, good2 + block("2", met+" # again"), 2, blind, true},
		{"no schema, the first", good1 + block("1", not), good2, 0, "NOTE (A): x-adversarial-p1.md holds provenance blocks that differ, and which keys count cannot be told", true},
	} {
		if c.noSchema {
			if err := os.Remove(schema); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
		}
		convTestPut(t, w, at("1"), c.first)
		convTestPut(t, w, at("2"), c.last)
		wasOut, wasErr := len(ctl.Stdout()), len(ctl.Stderr())
		res := Converge(w, []string{"--series", convKTestSprint + "/x-adversarial-p"})
		out, found := ctl.Stdout()[wasOut:]+ctl.Stderr()[wasErr:], 0
		for _, f := range res.Findings {
			out += f.Rule + ": " + f.Text + "\n"
			if f.Rule == "converge-a" && strings.HasSuffix(f.Path, "x-adversarial-p2.md") {
				found++
			}
		}
		want := 0
		if c.exit == 1 {
			want = 1
		}
		if res.Exit != c.exit || found != want || !strings.Contains(out, c.say) {
			t.Errorf("%s: exit %d, want %d saying %q, %d finding(s) of arm A\n%s", c.name, res.Exit, c.exit, c.say, found, out)
		}
		// The way out stays open: another pass is permitted.
		if c.exit == 1 {
			if state := ConvergeState(w, []string{"--series", convKTestSprint + "/x-adversarial-p"}); state.Exit != 0 {
				t.Errorf("%s: another pass is not permitted: %+v\n%s", c.name, state, ctl.Stderr()[wasErr:])
			}
		}
	}
}
