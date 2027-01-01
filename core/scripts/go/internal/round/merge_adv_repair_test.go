package round

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	mergeAdvRepairTestOld = "this sentence stood before the repair was made"
	mergeAdvRepairTestNew = "this sentence is what the repair wrote here"
)

// mergeAdvRepairTestFiller is n lines of text no quote names.
func mergeAdvRepairTestFiller(n int) []string {
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, fmt.Sprintf("filler line number %d of the story", i))
	}
	return out
}

func mergeAdvRepairTestParse(findings ...string) MergeAdvParsed {
	return MergeAdvFindings([]byte("## Findings\n"+strings.Join(findings, "\n")+"\n"), "stories", "")
}

// Must-not 9: the class of a finding, each way it fails to be new text.
func TestMergeAdvRepairDecideQuotes(t *testing.T) {
	filler := mergeAdvRepairTestFiller(40)
	before := []mergeAdvRepairText{{"S1", append([]string{mergeAdvRepairTestOld}, filler...)}, {"S2", []string{"the second story has a line of its own here"}}}
	now := []mergeAdvRepairText{{"S1", append([]string{mergeAdvRepairTestOld, mergeAdvRepairTestNew, "twice over twice over twice", "ababababababababababababa"}, filler...)},
		{"S2", []string{"the second story has a line of its own here"}},
		{"S3", []string{"a story added by the repair, with new text", "the second story has a line of its own here"}}}
	for _, c := range []struct{ name, finding, row string }{
		{"new text", "### F-1 MAJOR x\nquote: S1: " + mergeAdvRepairTestNew, "?#F-1\tMAJOR\tNEW\tevery quote written by the repair"},
		{"text that was there", "### F-1 MAJOR x\nquote: S1: " + mergeAdvRepairTestOld, "?#F-1\tMAJOR\tOLD\t quote 1 predates the repair;"},
		{"one old among new", "### F-1 MAJOR x\nquote: S1: " + mergeAdvRepairTestNew + "\nquote: S1:" + mergeAdvRepairTestOld, "?#F-1\tMAJOR\tOLD\t quote 2 predates the repair;"},
		{"an unjoinable one after an old one", "### F-1 MAJOR x\nquote: S1: " + mergeAdvRepairTestOld + "\nquote: S1: short", "?#F-1\tMAJOR\tUNJ\tquote 2 is under 20 bytes"},
		{"no quote", "### F-1 MAJOR x", "?#F-1\tMAJOR\tUNJ\tno quote line"},
		{"no id", "### MAJOR x\nquote: S1: " + mergeAdvRepairTestNew, "?:3\tMAJOR\tUNJ\tno finding id"},
		{"no stem", "### F-1 MAJOR x\nquote: " + mergeAdvRepairTestNew, "?#F-1\tMAJOR\tUNJ\tquote 1 names no <stem>:"},
		{"a stem of no story", "### F-1 MAJOR x\nquote: S9: " + mergeAdvRepairTestNew, "?#F-1\tMAJOR\tUNJ\tquote 1 stem S9 is not in artifact_sha"},
		{"19 bytes", "### F-1 MAJOR x\nquote: S1: " + mergeAdvRepairTestNew[:19], "?#F-1\tMAJOR\tUNJ\tquote 1 is under 20 bytes"},
		{"20 bytes", "### F-1 MAJOR x\nquote: S1: " + mergeAdvRepairTestNew[4:24], "?#F-1\tMAJOR\tNEW\tevery quote written by the repair"},
		{"nowhere in the pass", "### F-1 MAJOR x\nquote: S1: this text is in no story at all", "?#F-1\tMAJOR\tUNJ\tquote 1 occurs 0 times in this pass"},
		{"twice, overlapping", "### F-1 MAJOR x\nquote: S1: abababababababababababa", "?#F-1\tMAJOR\tUNJ\tquote 1 occurs more than once in this pass"},
		{"an added story's new text", "### F-1 MAJOR x\nquote: S3: a story added by the repair, with new text", "?#F-1\tMAJOR\tNEW\tevery quote written by the repair"},
		{"an added story's carried text", "### F-1 MAJOR x\nquote: S3: the second story has a line of its own here", "?#F-1\tMAJOR\tOLD\t quote 1 predates the repair (in S2);"},
		{"a CRITICAL is classed too", "### F-1 CRITICAL x\nquote: S1: " + mergeAdvRepairTestNew, "?#F-1\tCRITICAL\tNEW\tevery quote written by the repair"},
	} {
		text := "## Shard: odd\n"
		p := MergeAdvFindings([]byte(text+"## Findings\n"+c.finding+"\n"), "stories", "")
		out := mergeAdvRepairDecide(mergeAdvRepairIn{Pass: p, Name: "x", Measure: mergeAdvRepairWords, Now: now, Before: before})
		if got := out.Rows[len(out.Rows)-1]; got != "F\t"+c.row || out.Over != "" {
			t.Errorf("%s:\n got %q (over %q)\nwant %q", c.name, got, out.Over, "F\t"+c.row)
		}
		introduced := strings.Contains(c.row, "MAJOR\tNEW")
		unjoined := strings.Contains(c.row, "\tUNJ\t")
		if (out.Introduced == 1) != introduced || (len(out.Keys) == 1) != introduced || (out.Unjoined == 1) != unjoined {
			t.Errorf("%s: %+v", c.name, out)
		}
	}
}

// Must-not 9: a repair that rewrote too much discounts nothing, by either measure, and at the ceiling exactly
// it still does.
func TestMergeAdvRepairCeilings(t *testing.T) {
	before := []mergeAdvRepairText{{"-", strings.Split(strings.TrimRight(strings.Repeat("abcde ", 100), " "), " ")}}
	change := func(n int) []mergeAdvRepairText {
		l := append([]string(nil), before[0].Lines...)
		for i := 0; i < n; i++ {
			l[i] = "vwxyz"
		}
		l[0] = "vwxyz"
		return []mergeAdvRepairText{{"-", l}}
	}
	p := mergeAdvRepairTestParse("### F-1 MAJOR x")
	for _, c := range []struct {
		measure string
		n       int
		over    string
	}{
		{mergeAdvRepairWords, 15, ""}, {mergeAdvRepairWords, 16, "-=16%"},
		{mergeAdvRepairLines, 25, ""}, {mergeAdvRepairLines, 26, "-=26%"},
	} {
		out := mergeAdvRepairDecide(mergeAdvRepairIn{Pass: p, Name: "x", Measure: c.measure, Now: change(c.n), Before: before})
		if out.Over != c.over {
			t.Errorf("%s %d: over %q, want %q", c.measure, c.n, out.Over, c.over)
		}
		if c.over != "" && (out.Unjoined != 1 || !strings.Contains(strings.Join(out.Rows, "\n"), fmt.Sprintf("\tUNJ\tthe %d%% rewrite ceiling", out.CeilingPct))) {
			t.Errorf("%s %d: %+v", c.measure, c.n, out)
		}
	}
	if got := mergeAdvRepairShare(1, 3); got != "33.3%" {
		t.Errorf("a third reads %s", got)
	}
}

// Must-not 9: a renamed story is held to the story it came from; a story of its own is held to nothing.
func TestMergeAdvRepairRenamed(t *testing.T) {
	old := mergeAdvRepairTestFiller(10)
	rewritten := append(append([]string(nil), old[:5]...), "entirely different words one", "entirely different words two", "entirely different words three", "entirely different words four", "entirely different words five")
	p := mergeAdvRepairTestParse("### F-1 MAJOR x")
	for _, c := range []struct {
		name  string
		lines []string
		rows  int
		over  bool
	}{
		{"renamed and rewritten", rewritten, 2, true},
		{"renamed alone", old, 2, false},
		{"another story", []string{"nothing shared with any other story at all"}, 1, false},
	} {
		for _, m := range []string{mergeAdvRepairWords, mergeAdvRepairLines} {
			out := mergeAdvRepairDecide(mergeAdvRepairIn{Pass: p, Name: "x", Measure: m,
				Now: []mergeAdvRepairText{{"NEW", c.lines}}, Before: []mergeAdvRepairText{{"OLD", old}}})
			if n := strings.Count(strings.Join(out.Rows, "\n"), "H\tNEW\t"); n != c.rows || (out.Over != "") != c.over {
				t.Errorf("%s by %s: %d rows, over %q", c.name, m, n, out.Over)
			}
		}
	}
}

func TestMergeAdvRepairPairs(t *testing.T) {
	sha := mergeAdvDeriveTestSha("x")
	for value, want := range map[string]string{
		mergeASCIIUpperTest(sha):             "[{- " + sha + "}]",
		"a=" + sha + "  b@" + "AB" + " =x c": "[{a " + sha + "} {b ab}]",
		"":                                   "[]",
		sha[1:]:                              "[]",
	} {
		if got := fmt.Sprint(mergeAdvRepairPairs(value)); got != want {
			t.Errorf("%q: %s, want %s", value, got, want)
		}
	}
}

func TestMergeAdvRepairNotes(t *testing.T) {
	pending := mergeAdvRepairOut{State: mergeAdvRepairPending, Why: "gone;", Unquoted: 2}
	if n := mergeAdvRepairNotes(pending, false); len(n) != 2 || n[0] != "NOTE: every MAJOR of this pass is unjoinable: gone;" {
		t.Error(n)
	}
	if n := mergeAdvRepairNotes(pending, true); len(n) != 1 {
		t.Error(n)
	}
	if n := mergeAdvRepairNotes(mergeAdvRepairOut{State: mergeAdvRepairFirst, Unquoted: 2}, false); len(n) != 0 {
		t.Error(n)
	}
	if n := mergeAdvRepairNotes(mergeAdvRepairOut{State: mergeAdvRepairDerived, Over: "S1=40%", CeilingPct: 15}, false); len(n) != 1 ||
		n[0] != "NOTE: every MAJOR of this pass counts blocking: the repair rewrote more than 15% of S1=40%" {
		t.Error(n)
	}
	unknown := mergeAdvRepairOut{State: mergeAdvRepairDerived, Unknown: true}
	if n := mergeAdvRepairNotes(unknown, false); len(n) != 1 || !strings.Contains(n[0], "(it has no `artifact:` value). Repair these MAJORs and run the next pass") {
		t.Error(n)
	}
	if n := mergeAdvRepairNotes(unknown, true); len(n) != 0 {
		t.Error(n)
	}
}

// Must-not 9, 16, on real files in both layouts: a first pass, a derived one, a pending one, and nothing
// written.
func TestMergeRepairIntroducedVerb(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, ctl := basetest.World(t, opts...)
		dir := w.Root + "/st/s1"
		filler := strings.Join(mergeAdvRepairTestFiller(40), "\n")
		old, now := filler+"\n", filler+"\n"+mergeAdvRepairTestNew+"\n"
		put := func(k int, text string) string {
			p := fmt.Sprintf("%s/doc-adversarial-p%d.md", dir, k)
			convTestWrite(t, w, p, mergeAdvDeriveTestPass([]string{"artifact_sha: " + mergeAdvDeriveTestSha(text), "repair_share_measure: words"}, nil,
				"### F-1 MAJOR x\nquote: "+mergeAdvRepairTestNew, "### F-2 MAJOR y"))
			return p
		}
		run := func(p string) (string, map[string]string, int) {
			at := len(ctl.Stdout())
			r := MergeRepairIntroduced(w, []string{p})
			return ctl.Stdout()[at:], r.Values, r.Exit
		}
		first, second := put(1, old), put(2, now)
		out, v, exit := run(first)
		if exit != 0 || v["state"] != "first" || v["r"] != "0" || !strings.HasPrefix(out, "REPAIR-INTRODUCED\t0\t0\t\nF\tdoc-adversarial-p1.md#F-1\tMAJOR\tFIRST\tno predecessor\n") {
			t.Errorf("first: %d %v\n%s", exit, v, out)
		}
		why := fmt.Sprintf("doc-adversarial-p2.md - snapshot %s absent; doc-adversarial-p1.md - snapshot %s absent;", mergeAdvDeriveTestSha(now), mergeAdvDeriveTestSha(old))
		out, v, exit = run(second)
		if exit != 0 || v["state"] != "pending" || v["why"] != why || !strings.HasPrefix(out, "PENDING\t"+why+"\n") || v["u"] != "2" {
			t.Errorf("pending: %d %v\n%s", exit, v, out)
		}
		if _, err := w.FS.Stat(dir + "/" + record.MergeSnapshotDir); err == nil {
			t.Error("the verb wrote a snapshot directory")
		}
		staged := map[string][]byte{mergeAdvDeriveTestSha(old): []byte(old), mergeAdvDeriveTestSha(now): []byte(now)}
		if notes := mergeAdvSnapPublish(w, dir, staged); len(notes) != 0 {
			t.Fatal(notes)
		}
		out, v, exit = run(second)
		if exit != 0 || v["state"] != "derived" || v["r"] != "1" || v["u"] != "1" || v["keys"] != "doc-adversarial-p2.md#F-1" ||
			!strings.HasPrefix(out, "REPAIR-INTRODUCED\t1\t1\tdoc-adversarial-p2.md#F-1\nH\t-\t") {
			t.Errorf("derived: %d %v\n%s", exit, v, out)
		}
		if out, _, exit = run(dir + "/none-adversarial-p1.md"); exit != 1 || out != "REFUSED: "+dir+"/none-adversarial-p1.md is not a pass file\n" {
			t.Errorf("no file: %d %q", exit, out)
		}
		if r := MergeRepairIntroduced(w, nil); r.Exit != 2 {
			t.Errorf("no argument: %d", r.Exit)
		}
	}
}

// Must-not 16: only bytes that hash to the notarized sha are staged, and a publish that fails is a note.
func TestMergeAdvSnap(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/st"
	convTestWrite(t, w, dir+"/a", "a text\n")
	convTestWrite(t, w, dir+"/b", "changed since\n")
	pairs := []mergeAdvDerivePair{{"a", mergeAdvDeriveTestSha("a text\n")}, {"b", mergeAdvDeriveTestSha("b text\n")}, {"c", mergeAdvDeriveTestSha("c")}, {"", ""}}
	staged, err := mergeAdvSnapStage(w, pairs, func(stem string) string {
		if stem == "" {
			return ""
		}
		return dir + "/" + stem
	})
	if err != nil || len(staged) != 1 || string(staged[pairs[0].Sha]) != "a text\n" {
		t.Fatalf("staged %q", staged)
	}
	if notes := mergeAdvSnapPublish(w, dir, nil); notes != nil {
		t.Error(notes)
	}
	if _, err := w.FS.Stat(dir + "/" + record.MergeSnapshotDir); err == nil {
		t.Error("nothing staged, and a directory was made")
	}
	if notes := mergeAdvSnapPublish(w, dir, staged); notes != nil {
		t.Error(notes)
	}
	if b, ok, err := record.MergeSnapshotRead(w, dir, pairs[0].Sha); !ok || err != nil || !record.MergeSnapshotIs(pairs[0].Sha, b) {
		t.Error("a published snapshot does not hash to its name")
	}
	notes := mergeAdvSnapPublish(w, dir+"/a", staged)
	if len(notes) == 0 || notes[len(notes)-1] != "NOTE: snapshot "+pairs[0].Sha+" was not written; the next pass of this series joins nothing" {
		t.Errorf("a failed publish: %q", notes)
	}
}

// Must-not: a story is held to the bare sha of the pass before at the wrong share, twice, or in place of a story that
// was renamed from the same text; a document is held twice.
func TestMergeAdvRepairBare(t *testing.T) {
	old := strings.Split(strings.TrimRight(strings.Repeat("abcde ", 100), " "), " ")
	for i := range old {
		old[i] = fmt.Sprintf("abc%02d", i)
	}
	changed := func(n int, word string) []string {
		l := append([]string(nil), old...)
		for i := 0; i < n; i++ {
			l[i] = word
		}
		return l
	}
	p := mergeAdvRepairTestParse("### F-1 MAJOR x")
	sorted := mergeAdvRepairText{"A0", changed(60, "vwxyz")}
	for _, c := range []struct {
		name, word  string
		now         []mergeAdvRepairText
		words       string // what is over the ceiling, by words
		lines       string
		held, heldL string
		rows        int // the rows of the last story of now
		unknown     bool
	}{
		{"rewritten", "S1", []mergeAdvRepairText{{"S0", []string{"another"}}, {"S1", changed(90, "vwxyz")}}, "S1=90%", "S1=90%", "S1=90%", "S1=90%", 2, false},
		{"at the ceiling of words", "S1", []mergeAdvRepairText{{"S1", changed(15, "vwxyz")}}, "", "", "", "", 2, false},
		{"over that of words alone", "S1", []mergeAdvRepairText{{"S1", changed(16, "vwxyz")}}, "S1=16%", "", "", "", 2, false},
		{"no story has the name", "S9", []mergeAdvRepairText{{"S1", changed(90, "vwxyz")}}, "", "", "", "", 1, true},
		// This row turned round: it held that the name does not fit. On a disk that ignores case the pass before writes
		// such a name for the file it did review, and its MAJORs were then taken off.
		{"the name in another case", "s1", []mergeAdvRepairText{{"S1", changed(90, "vwxyz")}}, "S1=90%", "S1=90%", "S1=90%", "S1=90%", 2, false},
		{"a name that differs in more than case", "s1b", []mergeAdvRepairText{{"S1", changed(90, "vwxyz")}}, "", "", "", "", 1, true},
		{"a letter outside ASCII that folds to it", "\u017f1", []mergeAdvRepairText{{"S1", changed(90, "vwxyz")}}, "", "", "", "", 1, true},
		{"two stories, one named exactly", "S1", []mergeAdvRepairText{{"s1", changed(85, "vwxyz")}, {"S1", changed(90, "vwxyz")}}, "S1=90%", "S1=90%", "S1=90%", "S1=90%", 2, false},
		{"two stories, neither named exactly", "sA", []mergeAdvRepairText{{"SA", changed(85, "vwxyz")}, {"Sa", changed(90, "vwxyz")}}, "SA=85% Sa=90%", "SA=85% Sa=90%", "SA=85% Sa=90%", "SA=85% Sa=90%", 2, false},
		{"no name", "", []mergeAdvRepairText{{"", changed(90, "vwxyz")}}, "", "", "", "", 1, true},
		{"a story before it takes the text", "S1", []mergeAdvRepairText{sorted, {"S1", changed(90, "vwxyz")}}, "A0=60% S1=90%", "A0=60% S1=90%", "S1=90%", "S1=90%", 2, false},
		{"that story alone", "S9", []mergeAdvRepairText{sorted, {"S1", changed(0, "")}}, "A0=60%", "A0=60%", "", "", 1, false},
		{"a document", "arch", []mergeAdvRepairText{{"-", changed(90, "vwxyz")}}, "-=90%", "-=90%", "", "", 1, false},
		{"a document named by its own sign", "-", []mergeAdvRepairText{{"-", changed(90, "vwxyz")}}, "-=90%", "-=90%", "", "", 1, false},
	} {
		for _, m := range []string{mergeAdvRepairWords, mergeAdvRepairLines} {
			over, held := c.words, c.held
			if m == mergeAdvRepairLines {
				over, held = c.lines, c.heldL
			}
			in := mergeAdvRepairIn{Pass: p, Name: "x", Measure: m, Now: c.now, Before: []mergeAdvRepairText{{"-", old}}, Bare: mergeAdvRepairBare{Artifact: c.word + ".md"}}
			out := mergeAdvRepairDecide(in)
			last := "H\t" + c.now[len(c.now)-1].Stem + "\t"
			if n := strings.Count("\n"+strings.Join(out.Rows, "\n"), "\n"+last); out.Over != over || out.Held != held || n != c.rows || out.Unknown != c.unknown || (out.Old != nil) != (held != "" || c.unknown) {
				t.Errorf("%s by %s: over %q, want %q; held %q, want %q; %d rows, want %d; unknown %v", c.name, m, out.Over, over, out.Held, held, n, c.rows, out.Unknown)
			}
			in.Bare.Off = true
			if was := mergeAdvRepairDecide(in); out.Old != nil && (out.Old.Over != was.Over || fmt.Sprint(out.Old.Keys) != fmt.Sprint(was.Keys) || out.Old.Introduced != was.Introduced) {
				t.Errorf("%s by %s: the answer without the rule is %+v, want %+v", c.name, m, *out.Old, was)
			}
		}
	}
	for artifact, want := range map[string]string{"a/b/story-1.md": "story-1", "story-1.md": "story-1", " a/story-1.md\tand more": "story-1", "a/stories/": "", "a/stories": "stories",
		"a/my story.md": "my", "": "", "a/story-1.md.md": "story-1.md", "a/S1.MD": "S1", "md": "md"} {
		got, file := mergeAdvRepairWord(artifact)
		if md := strings.Contains(base.LowerASCII(convFirstWord(strings.Trim(artifact, " "))), ".md"); got != want || file != md {
			t.Errorf("%q gives %q and %v, want %q", artifact, got, file, want)
		}
	}
}
