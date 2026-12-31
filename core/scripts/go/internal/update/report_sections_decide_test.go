package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

func reportRan[R any](rows ...R) ClassifyAnswer[R] {
	return ClassifyAnswer[R]{State: ClassifyRan, Rows: rows}
}

// reportTestFacts is a pull in which every detector ran and none found anything.
func reportTestFacts() reportFacts {
	return reportFacts{Refs: ReportRefs{Dist: "/d", Base: "aaa", Theirs: "bbb"}, Project: "/p", Core: "c0", Version: "1.2.3",
		Files: reportRan[ClassifyFile](), Templates: reportRan[ClassifyTemplate](), Hooks: "check hook-registration: fine\n",
		Blockers: reportRan[ClassifyBlocker](), Drift: reportRan[ClassifyDrift](),
		Layers: reportRan[ClassifyLayer](), Hits: reportRan[ClassifyHit](), Predicates: reportRan[ClassifyPredicate](),
		Tests: reportRan[ClassifyFinding](), Contract: reportRan[ClassifyFinding](), Passages: reportRan[ClassifyFinding](),
		Names: reportRan[ClassifyFinding]()}
}

func reportTestSection(t *testing.T, text, title string) string {
	t.Helper()
	_, rest, ok := strings.Cut(text, "\n**"+title)
	if !ok {
		t.Fatalf("no section %q in\n%s", title, text)
	}
	_, rest, _ = strings.Cut(rest, "**\n")
	body, _, _ := strings.Cut(rest, "\n\n")
	return body
}

func TestReportRenderedClean(t *testing.T) {
	got := reportRendered(reportTestFacts())
	if len(got.Rows) != 0 || len(got.Refused) != 0 || strings.Count(got.Text, "\nnone\n") != 14 || strings.Contains(got.Text, "orientation") {
		t.Errorf("%d none, rows %v, refused %v\n%s", strings.Count(got.Text, "\nnone\n"), got.Rows, got.Refused, got.Text)
	}
	if !strings.HasPrefix(got.Text, "<!-- BEGIN GENERATED: reconcile-mechanical — rendered by ai-dlc-update report render; do not hand-edit -->\n\n"+
		"_base_ `aaa` → _theirs_ `bbb`.\n_theirs_ `core/` tree `c0`.\n_theirs_ `VERSION` `1.2.3`.\n\n**Per-file") {
		t.Errorf("head of\n%s", got.Text)
	}
	if region, ok := ReportRegionOf([]byte("x\n" + got.Text + "y\n")); !ok || region != got.Text {
		t.Error("the region is not read back as it was rendered")
	}
}

// Every detector that did not run to its end says so in its sections, beside the rows it has, and never "none".
func TestReportRenderedRefusals(t *testing.T) {
	no := func(n string) []ClassifyRefusal {
		return []ClassifyRefusal{{Detector: n, Cause: "why", Text: "unread"}}
	}
	finding := ClassifyFinding{Status: "ROW", Path: "a b.md", Detail: "d"}
	for _, c := range []struct {
		name     string
		set      func(f *reportFacts, rows bool)
		sections []string
	}{
		{reportBuckets, func(f *reportFacts, rows bool) {
			f.Files = ClassifyAnswer[ClassifyFile]{State: ClassifyPartial, Refusals: no(reportBuckets)}
			if rows {
				f.Files.Rows = []ClassifyFile{{Core: "core/a b.md", Bucket: "ROW"}}
			}
		}, []string{"Per-file buckets", "Semantic worklist —", "Semantic worklist orientation", "Deletions", "Scripts relocation"}},
		{"templates", func(f *reportFacts, rows bool) {
			f.Templates = ClassifyAnswer[ClassifyTemplate]{Refusals: no("templates")}
			if rows {
				f.Templates.Rows = []ClassifyTemplate{{Bucket: "ROW", Project: "a b.md", Template: "t"}}
			}
		}, []string{"Template pre"}},
		{"core-drift", func(f *reportFacts, rows bool) {
			f.Drift = ClassifyAnswer[ClassifyDrift]{State: ClassifyRan, Refusals: no("core-drift")}
			if rows {
				f.Drift.Rows = []ClassifyDrift{{Status: "ROW", Core: "core/a b.md"}}
			}
		}, []string{"Unregistered core drift"}},
		{"layers", func(f *reportFacts, rows bool) {
			f.Layers = ClassifyAnswer[ClassifyLayer]{}
			if rows {
				f.Layers.Rows = []ClassifyLayer{{Status: "ROW", Entry: "a b.md"}}
			}
		}, []string{"Layer drift"}},
		{"collisions", func(f *reportFacts, rows bool) {
			f.Hits = ClassifyAnswer[ClassifyHit]{State: ClassifyPartial}
			if rows {
				f.Hits.Rows = []ClassifyHit{{Relabelled: "## ROW"}}
			}
		}, []string{"Catalog relabel"}},
		{"predicates", func(f *reportFacts, rows bool) {
			f.Predicates = ClassifyAnswer[ClassifyPredicate]{State: ClassifyPartial}
			if rows {
				f.Predicates.Rows = []ClassifyPredicate{{Status: "ROW"}}
			}
		}, []string{"Predicate"}},
		{reportLedger, func(f *reportFacts, rows bool) {
			f.LedgerErr = "unread"
			if rows {
				f.Ledger = []LedgerRow{{Status: LedgerInputUnresolved, Entry: "ROW"}}
			}
		}, []string{"Push-candidate ledger"}},
		{"retired-tests", func(f *reportFacts, rows bool) { f.Tests = reportTestFindings(rows, finding) }, []string{"Retired core fixtures"}},
		{"retired-contract", func(f *reportFacts, rows bool) { f.Contract = reportTestFindings(rows, finding) }, []string{"Retired contract"}},
		{"retired-passage", func(f *reportFacts, rows bool) { f.Passages = reportTestFindings(rows, finding) }, []string{"Retired core passages"}},
		{"retired-names", func(f *reportFacts, rows bool) { f.Names = reportTestFindings(rows, finding) }, []string{"Retired names"}},
	} {
		for _, rows := range []bool{false, true} {
			f := reportTestFacts()
			c.set(&f, rows)
			got := reportRendered(f)
			if !slices.Equal(got.Refused, []string{c.name}) {
				t.Errorf("%s: refused %v", c.name, got.Refused)
			}
			for i, title := range c.sections {
				body := reportTestSection(t, got.Text, title)
				lines := strings.Split(body, "\n")
				if last := lines[len(lines)-1]; !strings.HasPrefix(last, "DETECTOR-REFUSED  "+c.name+": ") || slices.Contains(lines, "none") {
					t.Errorf("%s, %s: %q", c.name, title, body)
				}
				if i == 0 && rows != strings.Contains(lines[0], "ROW") {
					t.Errorf("%s: with rows %v: %q", c.name, rows, body)
				}
			}
		}
	}
	f := reportTestFacts()
	f.Files = ClassifyAnswer[ClassifyFile]{State: ClassifyPartial, Refusals: no("buckets")}
	if got := reportRendered(f); !slices.Equal(got.Refused, []string{reportBuckets}) || strings.Count(got.Text, "\nnone\n") != 14-4 {
		t.Errorf("the file detector refused: %v\n%s", got.Refused, got.Text)
	}
	f = reportTestFacts()
	f.Blockers = ClassifyAnswer[ClassifyBlocker]{}
	if got := reportRendered(f); !slices.Equal(got.Refused, []string{"blockers"}) || !strings.HasPrefix(reportTestSection(t, got.Text, "Blocking-layer"), "DETECTOR-REFUSED ") {
		t.Errorf("a blocking list that was not made: %v\n%s", got.Refused, got.Text)
	}
	f = reportTestFacts()
	f.Blockers = ClassifyAnswer[ClassifyBlocker]{State: ClassifyPartial, Refusals: append(no("layers"), no("core-drift")...)}
	if got := reportRendered(f); !slices.Equal(got.Refused, []string{"layers", "core-drift"}) || strings.Count(got.Text, reportRefusal) != 2 {
		t.Errorf("a refusal the list names itself: %v\n%s", got.Refused, got.Text)
	}
	// What a detector notes beside its rows is said in its own section, which then is not "none".
	f = reportTestFacts()
	f.Drift.Notes, f.Layers.Notes, f.Hits.Notes = []string{"drift /d"}, []string{"layers"}, []string{"hits"}
	f.Files.Unjudged, f.Templates.Unjudged, f.Drift.Unjudged, f.Layers.Unjudged = []string{"U"}, []string{"U"}, []string{"U"}, []string{"U"}
	f.Hits.Unjudged, f.Predicates.Unjudged, f.Tests.Unjudged, f.Names.Unjudged = []string{"U"}, []string{"U"}, []string{"U"}, []string{"U"}
	f.Predicates.Notes = []string{"a place on this machine"}
	f.Predicates.Rows = []ClassifyPredicate{{"PREDICATE-STABLE", "s", "pop", "7 files", ""}}
	f.Refs.Dist = "/d"
	// Of the retired names' notes, the one that names the words let go is said; what was looked through is not.
	f.Names.Notes = []string{"0 replaced program(s) looked for; no use found", "1 plain word(s) left the rulebook with no program witness and are read as emphasis, not status: ABCD"}
	noted := reportRendered(f)
	const let = "NOTE  1 plain word(s) left the rulebook with no program witness and are read as emphasis, not status: ABCD\n"
	for title, want := range map[string]string{"Per-file buckets": "NOTE  U", "Template pre": "NOTE  U", "Unregistered core drift": "NOTE  U\nNOTE  drift <dist>",
		"Layer drift": "NOTE  U\nNOTE  layers", "Catalog relabel": "NOTE  U\nNOTE  hits", "Predicate": "NOTE  U\nPREDICATE-STABLE  s  pop", "Retired core fixtures": "NOTE  U", "Retired names": let + "NOTE  U"} {
		if s := reportTestSection(t, noted.Text, title); s != want {
			t.Errorf("%s: %q", title, s)
		}
	}
	f = reportTestFacts()
	f.Hooks, f.HooksUnread, f.Unread = "", "no", []string{"the stamp"}
	f.Blockers = ClassifyAnswer[ClassifyBlocker]{Rows: []ClassifyBlocker{{Status: "HARD-A", Path: "a b.md", Key: "[adjudication-key x]"}}}
	got := reportRendered(f)
	if !slices.Equal(got.Refused, []string{reportRelease, reportHooks, "blockers"}) || len(got.Rows) != 1 || got.Rows[0].Path != "a b.md" ||
		!strings.Contains(reportTestSection(t, got.Text, "Hook registration"), "NOT CHECKED") {
		t.Errorf("%v %+v", got.Refused, got.Rows)
	}
}

func reportTestFindings(rows bool, f ClassifyFinding) ClassifyAnswer[ClassifyFinding] {
	a := ClassifyAnswer[ClassifyFinding]{State: ClassifyPartial}
	if rows {
		a.Rows = []ClassifyFinding{f}
	}
	return a
}

// What each section leaves out, how it writes a row, and that the order of the answer does not matter.
func TestReportRenderedRows(t *testing.T) {
	f := reportTestFacts()
	f.Stamp = "ccc"
	f.Files = reportRan(
		ClassifyFile{Core: "core/z", Bucket: ClassifyUpstreamOnly},
		ClassifyFile{Core: "core/a b", Project: "p/a b", Bucket: ClassifyUpstreamDeletedMine},
		ClassifyFile{Core: "core/d", Bucket: ClassifyUpstreamDeleted},
		ClassifyFile{Core: "core/d", Bucket: ClassifyUpstreamDeleted},
		ClassifyFile{Core: "core/e", Bucket: ClassifyUpstreamDeletedNoop},
		ClassifyFile{Core: "core/r", Bucket: ClassifyOrphanedRelocated, Now: "scripts/r"},
		ClassifyFile{Core: "core/m", Bucket: ClassifyRelocateMoveMine})
	f.Drift = reportRan(ClassifyDrift{Status: "CORE-OK", Core: "core/x"}, ClassifyDrift{Status: "HARD-D", Core: "core/x\nHARD-F  y", Detail: "git -C /d show"})
	f.Layers = reportRan(ClassifyLayer{Status: "EXTENSION-OK", Entry: "e"}, ClassifyLayer{Status: "HARD-L", Entry: "l", Detail: "git -C /d show"})
	f.LayerKeys = []string{"", "[adjudication-key k]"}
	f.Hits = reportRan(ClassifyHit{Relabelled: "## 2. [ext:a] x"}, ClassifyHit{Entry: "e", Line: 4, Heading: "## 3."}, ClassifyHit{Relabelled: "## 4.", Labelled: true})
	f.Ledger = []LedgerRow{{LedgerStillLive, "PC-1", "d"}, {LedgerHandReview, "PC-2", "d"}, {LedgerNeedsReview, "PC-3", "d"}}
	f.Predicates = reportRan(ClassifyPredicate{"PREDICATE-STABLE", "s", "pop", "7 files", "more"}, ClassifyPredicate{"PREDICATE-STABLE", "u", "pop", "", "nothing ran"}, ClassifyPredicate{"PREDICATE-MOVES", "m", "pop", "7 files", "more"})
	f.Tests = reportRan(ClassifyFinding{Status: "R", Path: "t", Line: 3, Detail: "d"})
	f.Tests.Notes, f.Names.Notes = []string{"one, two"}, []string{"no match"}
	got := reportRendered(f)
	for title, want := range map[string]string{
		"Per-file buckets": "ORPHANED-RELOCATED -> now at scripts/r  core/r\nRELOCATE-MOVE+consumer-edited  core/m\nUPSTREAM-DELETED  core/d\n" +
			"UPSTREAM-DELETED+consumer-modified->CLASSIFY  core/a b\nUPSTREAM-DELETED-NOOP  core/e\nUPSTREAM-ONLY  core/z",
		"Semantic worklist —":     "core/a b",
		"Deletions":               "ORPHANED-RELOCATED -> now at scripts/r  core/r\nUPSTREAM-DELETED  core/d",
		"Scripts relocation":      "RELOCATE-MOVE+consumer-edited  core/m",
		"Unregistered core drift": `HARD-D  "x\nHARD-F  y"`,
		"Layer drift":             "HARD-L  l [adjudication-key k]",
		"Catalog relabel":         "  ## 2. [ext:a] x\nNOTE  e:4  ## 3.  uses a number core uses, and no label can be written for it: the entry has no id a label can hold, or is of a kind that takes none",
		"Push-candidate ledger":   "HAND-REVIEW  PC-2\nNEEDS-REVIEW  PC-3  d",
		"Predicate":               "PREDICATE-MOVES  m  pop  7 files  more\nPREDICATE-STABLE  s  pop  records of closed sprints are set aside as historical\nPREDICATE-STABLE  u  pop",
		"Retired core fixtures":   "NOTE  one, two\nR  t:3  d",
		"Retired names":           "none",
	} {
		if body := reportTestSection(t, got.Text, title); body != want {
			t.Errorf("%s:\n%s\nwant\n%s", title, body, want)
		}
	}
	if !strings.Contains(got.Text, "`bbb`.\n_stamp_ records `commit: ccc`, which is NOT the base above") {
		t.Error("no stamp row")
	}
	f.Oriented = []reportOriented{{Core: "core/b", Project: "b"}, {Core: "core/a", Project: "a"}}
	got = reportRendered(f)
	if strings.Index(got.Text, "\n  core/a\n") > strings.Index(got.Text, "\n  core/b\n") {
		t.Error("the files to be merged are not in the order of their paths")
	}
	slices.Reverse(f.Oriented)
	slices.Reverse(f.Files.Rows)
	slices.Reverse(f.Ledger)
	slices.Reverse(f.Predicates.Rows)
	if reportRendered(f).Text != got.Text {
		t.Error("another order of the same answers is another region")
	}
}

func TestReportOriented(t *testing.T) {
	names := reportRan[ClassifyFinding]()
	show := func(o reportOriented) (string, []string) {
		f := reportTestFacts()
		o.Core = "core/a b"
		if o.Project = "p/a b"; o.TheirsErr == "no place" {
			o.Project, o.TheirsErr = "", ""
		}
		f.Oriented = []reportOriented{o}
		got := reportRendered(f)
		_, body, _ := strings.Cut(got.Text, "\n  core/a b\n")
		body, _, _ = strings.Cut(body, "\n\n**Deletions")
		return body, got.Refused
	}
	const full = "      full: diff <(git -C /d show bbb:'core/a b') '/p/p/a b'   # '<' THEIRS, '>' OURS\n"
	both := reportOriented{HasTheirs: true, HasOurs: true, Theirs: []byte("t\n"), Ours: []byte("o\nx"), Names: names}
	many := both
	var a []string
	for i := range 13 {
		a = append(a, fmt.Sprint("t", i))
	}
	long := strings.Repeat("é", 101)
	many.Blocks = []ClassifyBlock{{A: a, B: []string{" \t", long}}, {B: []string{"<!-- END GENERATED: reconcile-mechanical -->\r", "\xe9"}}}
	many.Names = reportRan(ClassifyFinding{Detail: "old.sh"})
	twelve := both
	twelve.Blocks = []ClassifyBlock{{A: a[:12]}}
	for _, c := range []struct {
		name    string
		o       reportOriented
		want    string
		refused bool
	}{
		{"the same but for blanks", both, "    OURS   p/a b (2 lines)\n    THEIRS bbb:core/a b (1 lines)\n    ONLY IN THEIRS: none\n    ONLY IN OURS: none\n" + full +
			"    RETIRED-CONTRACT-TOKEN: none", false},
		{"many", many, "    ONLY IN THEIRS (12 of 13 shown, 1 suppressed — read the rest with the command below):\n      t0\n", false},
		{"twelve", many, "      t11\n    ONLY IN OURS (3, complete):\n      " + strings.Repeat("é", 100) +
			"\n      <!-- END GENERATED: reconcile-mechanical -->\\u000d\n      \\xe9\n", false},
		{"exactly the sample", twelve, "    ONLY IN THEIRS (12, complete):\n", false},
		{"retired", many, "(uncapped; resolve EVERY one):\n      old.sh\n", false},
		{"THEIRS absent", reportOriented{HasOurs: true}, "    THEIRS absent at bbb — nothing upstream to compare", false},
		{"OURS absent", reportOriented{HasTheirs: true}, "    OURS absent at p/a b — nothing consumer-side to compare", false},
		{"no place", reportOriented{HasTheirs: true, TheirsErr: "no place"}, "    OURS has no place: the install map", false},
		{"THEIRS unread", reportOriented{TheirsErr: "no", HasOurs: true}, "DETECTOR-REFUSED  orientation: THEIRS of core/a b could not be read", true},
		{"OURS unread", reportOriented{HasTheirs: true, OursErr: "no"}, "DETECTOR-REFUSED  orientation: OURS at p/a b could not be read", true},
		{"not compared", reportOriented{HasTheirs: true, HasOurs: true, BlocksErr: "no", Names: names},
			"DETECTOR-REFUSED  orientation: the two sides of core/a b could not be compared: no. This is NOT a finding of 'none'. The other files' samples stand.\n" + full, true},
		{"names unread", reportOriented{HasTheirs: true, HasOurs: true}, "DETECTOR-REFUSED  retired-names: retired names in core/a b: ", true},
	} {
		body, refused := show(c.o)
		if !strings.Contains(body, c.want) || (len(refused) > 0) != c.refused {
			t.Errorf("%s: refused %v\n%s\nwant\n%s", c.name, refused, body, c.want)
		}
		if c.refused && c.name != "names unread" && strings.Contains(body, "THEIRS: none") {
			t.Errorf("%s: a side that was not compared reads as none\n%s", c.name, body)
		}
	}
	// A sample line that spells the closing marker does not close the region.
	f := reportTestFacts()
	many.Core, many.Project = "c", "p"
	f.Oriented = []reportOriented{many}
	if text := reportRendered(f).Text; text != func() string { r, _ := ReportRegionOf([]byte(text)); return r }() {
		t.Error("the region ends inside a sample")
	}
}

func TestReportSteady(t *testing.T) {
	if got := reportSteady("a /p/x /tmp/b/y /p", "/p", "/tmp/b"); got != "a <project>/x <release>/y <project>" {
		t.Errorf("%q", got)
	}
}

func TestReportHookSaid(t *testing.T) {
	for _, c := range []struct {
		out          base.Out
		said, unread string
	}{
		{base.Out{Stdout: []byte("OK /p/x\n")}, "OK <project>/x\n", ""},
		{base.Out{Exit: 1, Stdout: []byte("FAIL\n"), Stderr: []byte("noise")}, "FAIL\n", ""},
		{base.Out{Stdout: []byte("EXAMINED NOTHING: this is not a pass\n")}, "EXAMINED NOTHING: this is not a pass\n", ""},
		{base.Out{Exit: 2, Stderr: []byte("/p/s is unreadable")}, "", "the check could not judge (exit 2): <project>/s is unreadable"},
		{base.Out{}, "", "the check said nothing (exit 0)"},
		{base.Out{Exit: 1, Stdout: []byte(" \n")}, "", "the check said nothing (exit 1)"},
		{base.Out{Err: errors.New("no"), Stdout: []byte("OK\n")}, "OK\n", "the check could not be run"},
	} {
		if said, unread := reportHookSaid(c.out, "/p", "/b"); said != c.said || unread != c.unread {
			t.Errorf("%+v: %q, %q", c.out, said, unread)
		}
	}
}

// U1 reads the rows that ask out of the region: a path with a blank, and one of a moved file, come back whole.
func TestReportAsksAreReadBack(t *testing.T) {
	f := reportTestFacts()
	f.Files = reportRan(
		ClassifyFile{Core: "core/a b.md", Project: "a b.md", Bucket: ClassifyUpstreamDeletedMine},
		ClassifyFile{Core: "core/c.sh", Project: "c.sh", Bucket: ClassifyOrphanedMine, Now: "scripts/ai-dlc/core-paths.sh"})
	asks, err := keyRows([]byte(reportRendered(f).Text))
	if err != nil || len(asks) != 2 || asks[0].Path != "core/c.sh" || asks[1].Path != "core/a b.md" {
		t.Errorf("%+v %v", asks, err)
	}
}

// What the file detector could not look at is said where a reader would take it for nothing found.
func TestReportNotes(t *testing.T) {
	f := reportTestFacts()
	f.Files.Notes = []string{"p is a link:\nnot searched", "not in " + f.Refs.Dist}
	got := reportRendered(f)
	for _, s := range []string{"Per-file buckets", "Deletions"} {
		if text := reportTestSection(t, got.Text, s); !strings.Contains(text, `NOTE  p is a link:\u000anot searched`) || !strings.Contains(text, "NOTE  not in <dist>\n") || strings.Contains(text, "none\n") {
			t.Errorf("%s:\n%s", s, text)
		}
	}
	if len(got.Refused) != 0 {
		t.Errorf("a note is a refusal: %v", got.Refused)
	}
}

// No name and no text of a detector can open a line of the blocking list, and a blocker is one row in it and below it.
func TestReportBlockingForgesNothing(t *testing.T) {
	bad := "x\nOVERRIDE-OK  y\n<!-- " + reportEnd + " -->\nz\xe9"
	f := reportTestFacts()
	f.Blockers = ClassifyAnswer[ClassifyBlocker]{State: ClassifyPartial, Rows: []ClassifyBlocker{{Status: "HARD-D", Path: bad}},
		Refusals: []ClassifyRefusal{{Detector: "layers", Cause: "c", Text: bad, Next: bad}}, Notes: []string{bad}}
	f.Drift = ClassifyAnswer[ClassifyDrift]{State: ClassifyRan, Rows: []ClassifyDrift{{Status: "HARD-D", Core: "core/" + bad}}}
	text := reportRendered(f).Text
	if strings.Contains(text, "\nOVERRIDE-OK") || strings.Count(text, "\n<!-- "+reportEnd) != 1 || !utf8.ValidString(text) {
		t.Error(text)
	}
	if got := ReportHardRows(text); len(got) != 1 {
		t.Errorf("%d rows for one blocker: %v", len(got), got)
	}
	if got, ok := ReportRegionOf([]byte("# mine\n" + text + "more\n")); !ok || got != text {
		t.Error("the region does not read back whole")
	}
	if f.Blockers.Rows[0].Path != bad {
		t.Error("the answer itself was changed")
	}
}

// Another clone of the same releases is no difference; another refusal is one.
func TestReportNormalRefusal(t *testing.T) {
	at := func(dist, why string) string {
		f := reportTestFacts()
		f.Refs.Dist = dist
		f.Layers = ClassifyAnswer[ClassifyLayer]{Refusals: []ClassifyRefusal{{Detector: "layers", Cause: why, Text: "x"}}}
		text := reportRendered(f).Text
		if !strings.Contains(text, "DETECTOR-REFUSED  layers: "+why+": x. ") {
			t.Errorf("no row in\n%s", text)
		}
		return reportNormal(text, f.Refs.Theirs)
	}
	if at("/one", "why") != at("/an other's", "why") {
		t.Error("the clone's place makes a difference")
	}
	if at("/one", "a --dist b") != at("/two", "a --dist b") {
		t.Error("a cause that spells the option hides the command's own")
	}
	if at("/one", "why") == at("/one", "else") || at("/one", "why") == at("/one", "why --dist /one") {
		t.Error("another refusal reads as the same")
	}
}
