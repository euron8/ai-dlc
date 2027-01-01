package round

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The artifact of convMadeNew as pass 1, pass 2 and a true second cut have it.
var (
	convMadeOne   = strings.Repeat("a line of the plan\n", 30)
	convMadeTwo   = strings.Repeat("a line of the plan\n", 20)
	convMadeThree = strings.Repeat("a line of the plan\n", 10)
)

const convMadeArt = "docs/plan.md"

// madePass and madeRec write a pass and a record that name real bytes.
func (s *convScene) madePass(n int, verdict string, crit int, text string, more ...string) {
	s.t.Helper()
	s.pass(n, verdict, crit, 0, "", append([]string{"artifact: " + convMadeArt, "artifact_sha: " + convSha([]byte(text))}, more...)...)
}

func (s *convScene) madeRec(kind string, n int, from, to string, more ...string) {
	s.t.Helper()
	s.rec(kind, n, "a", "b", append([]string{"artifact: " + convMadeArt, "artifact_sha_before: " + convSha([]byte(from)), "artifact_sha_after: " + convSha([]byte(to)),
		"artifact_bytes_before: " + convItoa(len(from)), "artifact_bytes_after: " + convItoa(len(to))}, more...)...)
}

func (s *convScene) madeDisk(text string) {
	s.t.Helper()
	s.put(s.w.Root+"/"+convMadeArt, text)
}

func (s *convScene) madeKept(sha, text string) {
	s.t.Helper()
	p, ok := record.MergeSnapshotPath(s.dir, sha)
	if !ok {
		s.t.Fatal(sha)
	}
	s.put(p, text)
}

// convMadeNew is a series at its ceiling: a true cut for p1, which p2 declares, and a hard block at p2 that waits for its record.
func convMadeNew(t *testing.T) *convScene {
	t.Helper()
	s := convSceneNew(t)
	s.approves(1, 2, 3)
	s.madePass(1, convVerdictDivergent, 2, convMadeOne)
	s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
	s.madePass(2, convVerdictDivergent, 2, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
	s.madeDisk(convMadeTwo)
	s.madeKept(convSha([]byte(convMadeTwo)), convMadeTwo)
	return s
}

// A cut recorded for the last pass counts as the newest release only when the artifact on disk is what the record says. After a next
// pass that declares nothing the same holds of the bytes that pass read; the hard block it ran past is then the stop.
func TestConvStateReleaseMade(t *testing.T) {
	basetest.Beside(t)
	grown := convMadeTwo + convMadeOne
	for _, c := range []struct {
		name       string
		kind       string
		disk, says string // what is on disk, and what the record says is
		more       []string
		last, past string // the state with p2 the last pass, and with a p3 that read the disk and declares nothing
		why        string // in the finding, while p2 is the last pass
	}{
		{"made", "CUT_SCOPE", convMadeThree, convMadeThree, nil, ConvStateResolved, ConvStateDivergent, ""},
		{"not made", "CUT_SCOPE", convMadeTwo, convMadeThree, nil, ConvStateCeiling, ConvStateCeiling, "and on disk it is " + convSha([]byte(convMadeTwo))},
		{"a made-up sha", "CUT_SCOPE", convMadeThree, convMadeThree, []string{"artifact_sha_after: " + convSceneSha("e")}, ConvStateCeiling, ConvStateCeiling, "artifact_sha_after says the artifact is " + convSceneSha("e")},
		{"no sha", "CUT_SCOPE", convMadeThree, convMadeThree, []string{"artifact_sha_after:"}, ConvStateCeiling, ConvStateCeiling, "names no sha256"},
		{"the same bytes, a lower count", "CUT_SCOPE", convMadeTwo, convMadeTwo, []string{"artifact_bytes_after: 5"}, ConvStateCeiling, ConvStateCeiling, "still holds the bytes x-adversarial-p2.md reviewed"},
		{"grown, a higher count before", "CUT_SCOPE", grown, grown, []string{"artifact_bytes_before: 99999"}, ConvStateCeiling, ConvStateCeiling, fmt.Sprintf("is %d bytes after the change and was %d bytes before it", len(grown), len(convMadeTwo))},
		{"unfilled", "CUT_SCOPE", convMadeTwo, convMadeTwo, []string{"artifact_sha_after: PENDING", "artifact_bytes_after: PENDING"}, ConvStateResolved, ConvStateUnfilled, ""},
		{"unfilled by another word", "CUT_SCOPE", convMadeTwo, convMadeThree, []string{"artifact_sha_after: PENDING soon"}, ConvStateUnfilled, ConvStateUnfilled, ""},
		{"a re-open's kind, made", "REOPEN_AFTER_MET", convMadeThree, convMadeThree, nil, ConvStateResolved, ConvStateDivergent, ""},
		{"a re-open's kind, not made", "REOPEN_AFTER_MET", convMadeTwo, convMadeThree, nil, ConvStateCeiling, ConvStateCeiling, "and on disk it is"},
		{"reverted", "REVERT_REPAIR", convMadeOne, convMadeOne, nil, ConvStateResolved, ConvStateDivergent, ""},
		{"a revert not made", "REVERT_REPAIR", convMadeTwo, convMadeOne, nil, ConvStateCeiling, ConvStateCeiling, "and on disk it is " + convSha([]byte(convMadeTwo)) + ". Fix: " + convMadeRevert},
		{"a revert unfilled", "REVERT_REPAIR", convMadeTwo, convMadeOne, []string{"artifact_sha_after: PENDING"}, ConvStateResolved, ConvStateUnfilled, ""},
	} {
		s := convMadeNew(t)
		s.madeDisk(c.disk)
		s.madeRec(c.kind, 2, convMadeTwo, c.says, c.more...)
		r := s.want(c.name, c.last)
		if said := fmt.Sprint(r.Findings); c.why != "" && (!strings.Contains(said, c.why) || r.Findings[0].Path != s.recAt(2) || !strings.Contains(said, "x-resolution-p2.md for x-adversarial-p2.md, declares "+c.kind) || !strings.Contains(said, ". Fix: ")) {
			t.Errorf("%s: %s", c.name, said)
		}
		if g := s.gate(); g.core.Releases != 2 || g.core.CeilingLive != (c.last == ConvStateCeiling) {
			t.Errorf("%s: the gate: %+v", c.name, g.core)
		}
		s.madePass(3, convVerdictNotMet, 1, c.disk)
		s.madeKept(convSha([]byte(c.disk)), c.disk)
		if r = s.want(c.name+", past it", c.past); c.past == ConvStateCeiling && (r.Values[ConvValueEarlier] != s.passAt(2) || r.Values[ConvValueRecord] != s.recAt(2) || !strings.Contains(fmt.Sprint(r.Findings), "record that for x-adversarial-p3.md")) {
			t.Errorf("%s, past it: %+v", c.name, r)
		}
	}
}

// A record counted though it is refused for how a line is written is the newest release and lifts nothing, whatever is on disk.
func TestConvStateReleaseRefused(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ kind, line, why string }{
		{"CUT_SCOPE", "scope_delta: \xff", "holds bytes that are not UTF-8 text. Fix: write the line again as plain text."},
		{"CUT_SCOPE", "scope_delta: \u00a0", "holds nothing but blanks. Fix: say there what changed."},
		{"CUT_SCOPE", "options_presented: 1 0", "needs two or more. Fix: put at least two worked-out options"},
		{"REVERT_REPAIR", "options_presented: 1 0", "needs two or more. Fix: put at least two worked-out options"},
		{"CUT_SCOPE", "", ""},
	} {
		for _, disk := range []string{convMadeTwo, convMadeThree} {
			s := convMadeNew(t)
			s.madePass(2, convVerdictNotMet, 1, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
			s.madeDisk(disk)
			after, state := convMadeThree, ConvStateCeiling
			if c.kind == "REVERT_REPAIR" {
				after = convMadeOne
			}
			more := []string{c.line}
			if c.line == "" {
				more = nil
				if disk == convMadeThree {
					state = ConvStateContinue
				}
			}
			s.madeRec(c.kind, 2, convMadeTwo, after, more...)
			r := s.want(c.kind+" "+c.line, state)
			if said := fmt.Sprint(r.Findings); c.why != "" && (!strings.Contains(said, c.why) || r.Findings[0].Path != s.recAt(2)) {
				t.Errorf("%s %q: %s", c.kind, c.line, said)
			}
			// Unfilled as well, it lifts nothing either.
			if c.kind == "CUT_SCOPE" && c.line != "" {
				s.madeRec(c.kind, 2, convMadeTwo, after, c.line, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
				s.want("unfilled, "+c.line, ConvStateCeiling)
			}
		}
	}
}

// The way out a re-open's kind is given lifts the stop, also where the record had no count before.
func TestConvStateReleaseReopen(t *testing.T) {
	basetest.Beside(t)
	s := convMadeNew(t)
	s.madeRec("REOPEN_AFTER_MET", 2, convMadeTwo, convMadeThree, "artifact_bytes_before:", "artifact_bytes_after:")
	if r := s.want("not made", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "Fix: resolve it again in that record as CUT_SCOPE, with artifact_bytes_before filled in and PENDING alone in both after fields") {
		t.Errorf("%+v", r.Findings)
	}
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeTwo, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
	s.want("as a cut to come", ConvStateResolved)
	s.madeDisk(convMadeThree)
	s.madeRec("REOPEN_AFTER_MET", 2, convMadeTwo, convMadeThree)
	s.want("filled in from disk", ConvStateResolved)
}

// A revert back to the bytes the resolved pass reviewed changes nothing, whatever is on disk. Its fix names the newest earlier pass
// that reviewed other bytes, and only another kind where there is none; each way out, followed as printed, lifts the stop.
func TestConvStateReleaseSameBytes(t *testing.T) {
	basetest.Beside(t)
	const why = "the earlier pass it goes back to reviewed the same bytes as x-adversarial-p"
	const other = "resolve it again in that record as a kind other than REVERT_REPAIR that `round converge-kinds` prints as RUNNABLE"
	pending := []string{"artifact_sha_after: PENDING", "artifact_bytes_after: PENDING"}
	for _, c := range []struct {
		ceiling, state string
	}{{"1", ConvStateUnfilled}, {"0", ConvStateCeiling}} {
		for others := 0; others <= 2; others++ {
			name := fmt.Sprintf("ceiling %s, %d passes with other bytes", c.ceiling, others)
			s, last, back := convSceneNew(t), 2, others > 0
			s.c.SetEnv(ConvReleaseCeilingEnv, c.ceiling)
			if back {
				// p2 reviewed other bytes, p3 names no sha, p4 and p5 reviewed the same; p1 is of the same bytes too, or of a third kind.
				last = 5
				s.madePass(1, convVerdictNotMet, 2, map[int]string{1: convMadeTwo, 2: convMadeThree}[others])
				s.madePass(2, convVerdictNotMet, 2, convMadeOne)
				s.pass(3, convVerdictNotMet, 2, 0, "")
			}
			s.madePass(last-1, convVerdictNotMet, 2, convMadeTwo)
			s.madePass(last, convVerdictDivergent, 2, convMadeTwo)
			s.approves(last)
			for _, disk := range []string{convMadeTwo, convMadeThree} {
				s.madeDisk(disk)
				s.madeRec("REVERT_REPAIR", last, convMadeTwo, convMadeTwo)
				r := s.want(name, c.state)
				said := r.Values[ConvValueFix] + fmt.Sprint(r.Findings)
				named := "go back to x-adversarial-p2.md instead, which reviewed other bytes, artifact_sha " + convSha([]byte(convMadeOne)) + ": " + convMadeRestore
				if !strings.Contains(said, why+convItoa(last)+".md. Fix: ") || !strings.Contains(said, other) || strings.Contains(said, "go back to ") != back || strings.Contains(said, named) != back {
					t.Errorf("%s: %s", name, said)
				}
			}
			s.madeDisk(convMadeTwo)
			if back {
				s.madeRec("REVERT_REPAIR", last, convMadeTwo, convMadeTwo, pending...)
				s.want(name+", the restore to come", ConvStateResolved)
				s.madeDisk(convMadeOne)
				s.madeRec("REVERT_REPAIR", last, convMadeTwo, convMadeOne)
				s.want(name+", restored", ConvStateResolved)
				s.madeDisk(convMadeTwo)
			}
			if k := ConvergeKinds(s.w, s.args()); !strings.Contains(k.Values[ConvValueKinds], "CUT_SCOPE\tRUNNABLE") {
				t.Errorf("%s: the kinds: %+v", name, k)
			}
			s.madeRec("CUT_SCOPE", last, convMadeTwo, convMadeTwo, pending...)
			s.want(name+", a cut to come", ConvStateResolved)
			s.madeDisk(convMadeThree)
			s.madeRec("CUT_SCOPE", last, convMadeTwo, convMadeThree)
			s.want(name+", cut", ConvStateResolved)
		}
	}
}

// The release that decides the ceiling is named in a note when the next pass has no sha to hold it against. The note moves no answer.
func TestConvStateReleaseNote(t *testing.T) {
	basetest.Beside(t)
	const note = "the release for x-adversarial-p2.md that decides the ceiling, was not compared with what x-adversarial-p3.md reviewed: that pass names no `artifact_sha`, and none is owed for it."
	for _, c := range []struct {
		name, ceiling, verdict string
		kind                   string
		more                   []string // lines of the record
		sha                    bool     // the next pass names its sha
		state                  string
		notes                  int
	}{
		{"no sha", "1", convVerdictNotMet, "CUT_SCOPE", nil, false, ConvStateContinue, 1},
		{"its sha named", "1", convVerdictNotMet, "CUT_SCOPE", nil, true, ConvStateContinue, 0},
		{"not over the ceiling", "2", convVerdictNotMet, "CUT_SCOPE", nil, false, ConvStateContinue, 0},
		{"closed", "1", convVerdictMet, "CUT_SCOPE", nil, false, ConvStateConverged, 0},
		{"still to come", "1", convVerdictNotMet, "CUT_SCOPE", []string{"artifact_sha_after: PENDING", "artifact_bytes_after: PENDING"}, false, ConvStateUnfilled, 0},
		{"a kind no bytes check", "1", convVerdictNotMet, "CHANGE_APPROACH", nil, false, ConvStateCeiling, 0},
		{"a record refused", "1", convVerdictNotMet, "CUT_SCOPE", []string{"scope_delta: \u00a0"}, false, ConvStateCeiling, 0},
	} {
		s := convMadeNew(t)
		s.c.SetEnv(ConvReleaseCeilingEnv, c.ceiling)
		var block []string
		if c.sha {
			block = []string{"artifact_sha: " + convSha([]byte(convMadeThree))}
		}
		s.madeDisk(convMadeThree)
		s.madeRec(c.kind, 2, convMadeTwo, convMadeThree, c.more...)
		s.pass(3, c.verdict, 0, 1, "", append(block, "artifact: "+convMadeArt, "resolves_divergence: x-resolution-p2.md")...)
		r := s.want(c.name, c.state)
		if got := strings.Count(s.c.Stderr(), note); got != c.notes {
			t.Errorf("%s: the note %d times, want %d: %s", c.name, got, c.notes, s.c.Stderr())
		}
		if c.state == ConvStateContinue && (len(r.Findings) != 0 || len(r.Values) != 2 || s.c.Stdout() != ConvStateContinue+"\t"+s.passAt(3)+"\n") {
			t.Errorf("%s: the answer is not the plain one: %q %+v", c.name, s.c.Stdout(), r)
		}
		if h := ConvHookState(s.w, s.args()); h.Exit != r.Exit || h.Values[ConvValueState] != c.state {
			t.Errorf("%s, the hook: %+v", c.name, h)
		}
	}
}

// Current behaviour, pinned: a next pass that names no artifact_sha is not compared.
func TestConvStateReleaseNoSha(t *testing.T) {
	basetest.Beside(t)
	s := convMadeNew(t)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
	s.madePass(3, convVerdictNotMet, 1, convMadeTwo)
	s.want("another sha", ConvStateCeiling)
	s.pass(3, convVerdictNotMet, 1, 0, "", "artifact: "+convMadeArt)
	s.want("no sha", ConvStateDivergent)
}

// A file of the requirements subject is gone when its manifest lists it and it is not there. One the manifest does not list cannot be
// looked for.
func TestConvStateReleaseSubject(t *testing.T) {
	basetest.Beside(t)
	const spec, prd = "# spec\n", "# prd\nwhat it asks for\n"
	pair := func(stem, text string) string { return stem + "@" + convSha([]byte(text)) }
	for _, c := range []struct {
		name         string
		listed, kept bool // the PRD in the manifest, and on disk
		state, why   string
	}{
		{"the PRD taken away", true, false, ConvStateResolved, ""},
		{"the PRD left out and there", true, true, ConvStateCeiling, "which x-adversarial-p1.md reviewed and which is still there"},
		{"its line lost", false, true, ConvStateCeiling, "Fix: put its line `file: PRD <path>` back into "},
		{"its line and the file lost", false, false, ConvStateCeiling, "lists no file for it"},
	} {
		s := convSceneNew(t)
		s.approves(1)
		s.c.SetEnv(ConvReleaseCeilingEnv, "0")
		s.put(s.w.Root+"/plan/SPEC.md", spec)
		list := "file: SPEC plan/SPEC.md\n"
		if c.listed {
			list += "file: PRD plan/PRD.md\n"
		}
		if c.kept {
			s.put(s.w.Root+"/plan/PRD.md", prd)
		}
		s.put(s.dir+"/"+convJ2Manifest, list)
		was := pair("SPEC", spec) + " " + pair("PRD", prd)
		s.pass(1, convVerdictDivergent, 2, 0, "", "artifact: "+s.dir+"/"+convJ2Manifest, "artifact_sha: "+was)
		s.rec("CUT_SCOPE", 1, "a", "b", "artifact_sha_before: "+was, "artifact_sha_after: "+pair("SPEC", spec),
			"artifact_bytes_before: "+convItoa(len(spec)+len(prd)), "artifact_bytes_after: "+convItoa(len(spec)))
		if r := s.want(c.name, c.state); !strings.Contains(fmt.Sprint(r.Findings), c.why) {
			t.Errorf("%s: %+v", c.name, r.Findings)
		}
	}
}

// What is on disk decides, never a snapshot; and of two records for one pass the one that was made is taken.
func TestConvStateReleaseDisk(t *testing.T) {
	basetest.Beside(t)
	s := convMadeNew(t)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
	s.madeKept(convSha([]byte(convMadeThree)), convMadeThree)
	s.want("a snapshot of the cut, and no cut", ConvStateCeiling)
	s.madeDisk(convMadeThree)
	s.want("the cut", ConvStateResolved)

	// Without the reviewed bytes the record's own count before is what the disk is held against.
	kept, _ := record.MergeSnapshotPath(s.dir, convSha([]byte(convMadeTwo)))
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}
	s.want("the reviewed bytes are gone", ConvStateResolved)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree, "artifact_bytes_before: 9", "artifact_bytes_after: 5")
	s.want("the reviewed bytes are gone, more on disk than the count before", ConvStateCeiling)

	// The record's own `artifact:` finds a file the pass does not name.
	s = convMadeNew(t)
	s.pass(2, convVerdictDivergent, 2, 0, "", "artifact: docs/gone.md", "artifact_sha: "+convSha([]byte(convMadeTwo)), "resolves_divergence: x-resolution-p1.md")
	s.madeDisk(convMadeThree)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
	s.want("found by the record", ConvStateResolved)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree, "artifact: docs/none.md")
	if r := s.want("found by neither", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "no readable file is found for the artifact. Fix: correct `artifact:` in the record") {
		t.Errorf("found by neither: %+v", r.Findings)
	}

	// Every record unmade: the newest is named, and an older one does not stand in for it, made or not.
	s = convMadeNew(t)
	s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeThree)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
	s.want("none made", ConvStateUnfilled) // p2 declares the first, whose after sha it did not read
	s.madePass(2, convVerdictDivergent, 2, convMadeTwo)
	if r := s.want("none made, none declared", ConvStateCeiling); r.Findings[len(r.Findings)-1].Path != s.recAt(2) {
		t.Errorf("none made: %+v", r.Findings)
	}

	s = convMadeNew(t)
	s.madeDisk(convMadeThree)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree, "artifact_sha_after: "+convSceneSha("e"))
	s.want("one record, not made", ConvStateCeiling)
	s.put(s.dir+"/x-resolution-p2b.md", convSceneRecord("CUT_SCOPE", 2, "a", "b", "artifact: "+convMadeArt, "artifact_sha_before: "+convSha([]byte(convMadeTwo)), "artifact_sha_after: "+convSha([]byte(convMadeThree)),
		"artifact_bytes_before: "+convItoa(len(convMadeTwo)), "artifact_bytes_after: "+convItoa(len(convMadeThree))))
	s.want("a second record, made", ConvStateResolved)
	// An after-state that a sound record beside it hides from the UNFILLED answer does not count as made.
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree, "artifact_sha_after: PENDING soon")
	s.madeDisk(convMadeTwo)
	s.want("one not filled in, one not made", ConvStateCeiling)
}

// A record not filled in is answered UNFILLED where the last pass is a stop, a cap too, and counts as not made where nothing else
// speaks of it.
func TestConvStateReleaseUnfilled(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		n     int
		state string
	}{{2, ConvStateCeiling}, {3, ConvStateUnfilled}} {
		s := convSceneRuled(t)
		s.approves(1, 2, 3)
		s.madeDisk(convMadeTwo)
		for n := 1; n <= c.n; n++ {
			s.madePass(n, convVerdictNotMet, 1, convMadeTwo)
		}
		s.c.SetEnv(ConvReleaseCeilingEnv, "0")
		s.madeRec("CUT_SCOPE", c.n, convMadeTwo, convMadeThree, "artifact_sha_after: PENDING soon")
		if r := s.want(fmt.Sprintf("p%d", c.n), c.state); c.state == ConvStateCeiling && !strings.Contains(fmt.Sprint(r.Findings), "and the only unfilled value is the word PENDING alone") {
			t.Errorf("%+v", r.Findings)
		}
	}
}

// The files of a stories list are looked for where the sprint's stories lie, whatever `artifact:` names, and every one of them is held.
func TestConvStateReleaseStories(t *testing.T) {
	basetest.Beside(t)
	const one, two, less = "# one\nthe first story\n", "# two\nthe second story, with a part to cut\n", "# two\nthe second story\n"
	pair := func(stem, text string) string { return stem + "@" + convSha([]byte(text)) }
	was := pair("7-1-a", one) + " " + pair("7-2-b", two)
	for _, c := range []struct {
		name, first, second, after, state string // the two stories on disk, "" for one that is gone
	}{
		{"cut", one, less, pair("7-1-a", one) + " " + pair("7-2-b", less), ConvStateResolved},
		{"cut, the files named with their ending", one, less, pair("7-1-a.md", one) + " " + pair("7-2-b.md", less), ConvStateResolved},
		{"cut, a story named twice", one, less, pair("7-1-a", one) + " " + pair("7-1-a.md", one) + " " + pair("7-2-b", less), ConvStateResolved},
		{"nothing cut, the files named with their ending", one, two, pair("7-1-a.md", one) + " " + pair("7-2-b.md", two), ConvStateCeiling},
		{"the second not cut", one, two, pair("7-1-a", one) + " " + pair("7-2-b", less), ConvStateCeiling},
		{"the second left out", one, two, pair("7-1-a", one), ConvStateCeiling},
		{"the second taken away", one, "", pair("7-1-a", one), ConvStateResolved},
		{"no word of the list a sha", one, less, "7-1-a@x 7-2-b@y", ConvStateCeiling},
		{"a bare sha", one, less, convSha([]byte(one)), ConvStateCeiling},
	} {
		s := convSceneNew(t)
		s.approves(1)
		s.c.SetEnv(ConvReleaseCeilingEnv, "0")
		schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		s.put(s.w.Root+"/"+schema, convSceneSchema(t, "sprint-status.json"))
		place, err := record.StoriesDeclared(s.w)
		if err != nil {
			t.Fatal(err)
		}
		stories := place.Dir("7")
		for stem, text := range map[string]string{"7-1-a": c.first, "7-2-b": c.second} {
			if text != "" {
				s.put(s.w.Root+"/"+stories+"/"+stem+".md", text)
			}
		}
		s.pass(1, convVerdictDivergent, 2, 0, "", "artifact: "+stories+"/7-1-a.md", "artifact_sha: "+was)
		s.rec("CUT_SCOPE", 1, "a", "b", "artifact: "+stories+"/7-1-a.md", "artifact_sha_before: "+was, "artifact_sha_after: "+c.after,
			"artifact_bytes_before: "+convItoa(len(one)+len(two)), "artifact_bytes_after: "+convItoa(len(one)))
		s.want(c.name, c.state)
		// With a count before that is too high the byte counts show a fall, and only the files say that nothing was cut.
		if c.first == one && c.second == two {
			s.rec("CUT_SCOPE", 1, "a", "b", "artifact: "+stories+"/7-1-a.md", "artifact_sha_before: "+was, "artifact_sha_after: "+c.after,
				"artifact_bytes_before: 99999", "artifact_bytes_after: "+convItoa(len(one)))
			s.want(c.name+", a higher count before", ConvStateCeiling)
		}
	}
}

// A revert of stories asks for the removal of a story that the resolved pass reviewed and the earlier one did not, and of no other: a
// story that neither reviewed stays, folded or made since.
func TestConvStateRevertStories(t *testing.T) {
	basetest.Beside(t)
	const one, was, two = "# one\nthe first story\n", "# one\nthe first story, repaired\n", "# two\nthe second story\n"
	s := convSceneNew(t)
	s.approves(2)
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put(s.w.Root+"/"+schema, convSceneSchema(t, "sprint-status.json"))
	place, err := record.StoriesDeclared(s.w)
	if err != nil {
		t.Fatal(err)
	}
	stories := place.Dir("7")
	first, both := "7-1-a@"+convSha([]byte(one)), "7-1-a@"+convSha([]byte(was))+" 7-2-b@"+convSha([]byte(two))
	s.pass(1, convVerdictNotMet, 1, 0, "", "artifact: "+stories+"/7-1-a.md", "artifact_sha: "+first)
	s.pass(2, convVerdictDivergent, 2, 0, "", "artifact: "+stories+"/7-1-a.md", "artifact_sha: "+both)
	s.rec("REVERT_REPAIR", 2, "a", "b", "artifact: "+stories+"/7-1-a.md", "artifact_sha_before: "+both, "artifact_sha_after: "+first)
	at := func(name string) string { return s.w.Root + "/" + stories + "/" + name }
	s.put(at("7-1-a.md"), one)
	for _, name := range []string{"7-2-b.md", "7-3-folded.md", "7-4-since.md"} {
		s.put(at(name), two)
	}
	for _, c := range []struct{ ceiling, state string }{{"1", ConvStateUnfilled}, {"0", ConvStateCeiling}} {
		s.c.SetEnv(ConvReleaseCeilingEnv, c.ceiling)
		r := s.want("the second story is still there, ceiling "+c.ceiling, c.state)
		if said := r.Values[ConvValueFix] + fmt.Sprint(r.Findings); !strings.Contains(said, "leaves out 7-2-b, which x-adversarial-p2.md reviewed and which is still there") || strings.Contains(said, "7-3-folded") || strings.Contains(said, "7-4-since") {
			t.Errorf("ceiling %s: %s", c.ceiling, said)
		}
	}
	if err := os.Remove(at("7-2-b.md")); err != nil {
		t.Fatal(err)
	}
	s.want("the second story removed, two others there", ConvStateResolved)
	s.c.SetEnv(ConvReleaseCeilingEnv, "1")
	s.want("the same, below the ceiling", ConvStateResolved)
}

// convFormScene is a sprint with the schema that places its stories; at is where a story lies.
func convFormScene(t *testing.T) (s *convScene, rel string, at func(string) string) {
	t.Helper()
	s = convSceneNew(t)
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put(s.w.Root+"/"+schema, convSceneSchema(t, "sprint-status.json"))
	place, err := record.StoriesDeclared(s.w)
	if err != nil {
		t.Fatal(err)
	}
	rel = place.Dir("7")
	return s, rel, func(name string) string { return s.w.Root + "/" + rel + "/" + name }
}

const (
	convFormOne = "# one\nthe first story\n"
	convFormWas = "# one\nthe first story, repaired\n"
	convFormTwo = "# two\nthe second story\n"
)

// One file may be written as a bare sha in one pass and under its stem in another. A change is judged by the file: made, it stands, and
// the next pass may write either form; not made, it is refused.
func TestConvStateForms(t *testing.T) {
	basetest.Beside(t)
	form := func(listed bool, text string) string {
		if listed {
			return "7-1-a@" + convSha([]byte(text))
		}
		return convSha([]byte(text))
	}
	for _, kind := range []string{"REVERT_REPAIR", "CUT_SCOPE"} {
		for _, first := range []bool{false, true} { // the form of p1 and of the record's after sha; p2 has the other
			for _, link := range []bool{false, true} { // the bare sha's artifact is asked for by a link
				name := fmt.Sprintf("%s, p1 listed %v, by a link %v", kind, first, link)
				s, rel, at := convFormScene(t)
				s.approves(2)
				art := "artifact: " + rel + "/7-1-a.md"
				s.put(at("7-1-a.md"), convFormWas)
				if link {
					if err := os.Symlink(at("7-1-a.md"), s.w.Root+"/linked.md"); err != nil {
						t.Fatal(err)
					}
					art = "artifact: linked.md"
				}
				pass := func(n int, verdict string, sha string, more ...string) {
					s.pass(n, verdict, 2, 0, "", append([]string{art, "artifact_sha: " + sha}, more...)...)
				}
				pass(1, convVerdictNotMet, form(first, convFormOne))
				pass(2, convVerdictDivergent, form(!first, convFormWas))
				s.rec(kind, 2, "a", "b", art, "artifact_sha_before: "+form(!first, convFormWas), "artifact_sha_after: "+form(first, convFormOne),
					"artifact_bytes_before: "+convItoa(len(convFormWas)), "artifact_bytes_after: "+convItoa(len(convFormOne)))
				if r := s.want(name+", not made", ConvStateUnfilled); !strings.Contains(r.Values[ConvValueFix], "and on disk it is "+convSha([]byte(convFormWas))) {
					t.Errorf("%s: %s", name, r.Values[ConvValueFix])
				}
				s.put(at("7-1-a.md"), convFormOne)
				s.want(name+", made", ConvStateResolved)
				for _, third := range []bool{false, true} {
					declares := "resolves_divergence: x-resolution-p2.md"
					if kind == "REVERT_REPAIR" {
						// Not filled in yet, and the next pass read the reverted bytes: the sha to write is the one of p1, as p1 writes it.
						s.rec(kind, 2, "a", "b", art, "artifact_sha_before: "+form(!first, convFormWas), "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
						pass(3, convVerdictNotMet, form(third, convFormOne), declares)
						if fix := s.want(fmt.Sprintf("%s, p3 listed %v, to be filled in", name, third), ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "Fix: write artifact_sha_after: "+convShaKey(form(first, convFormOne))+"; ") || strings.Contains(fix, "did not read the reverted bytes") {
							t.Errorf("%s, to be filled in: %s", name, fix)
						}
						s.rec(kind, 2, "a", "b", art, "artifact_sha_before: "+form(!first, convFormWas), "artifact_sha_after: "+form(first, convFormOne))
					}
					pass(3, convVerdictNotMet, form(third, convFormOne), declares)
					s.want(fmt.Sprintf("%s, p3 listed %v", name, third), ConvStateContinue)
					pass(3, convVerdictNotMet, form(third, convFormOne))
					s.c.SetEnv(ConvReleaseCeilingEnv, "0")
					if r := s.want(fmt.Sprintf("%s, p3 listed %v, declaring nothing", name, third), ConvStateDivergent); convSceneArms(r.Findings) != "f" {
						t.Errorf("%s: %+v", name, r.Findings)
					}
					s.c.SetEnv(ConvReleaseCeilingEnv, "")
					// The next pass that read the unrepaired bytes, in either form, or others.
					pass(3, convVerdictNotMet, form(third, convFormWas), declares)
					if r := s.want(fmt.Sprintf("%s, p3 listed %v, unrepaired", name, third), ConvStateUnfilled); !strings.Contains(r.Values[ConvValueFix], "that pass read the unrepaired bytes") {
						t.Errorf("%s: %s", name, r.Values[ConvValueFix])
					}
					pass(3, convVerdictNotMet, form(third, convFormTwo), declares)
					s.want(fmt.Sprintf("%s, p3 listed %v, other bytes", name, third), ConvStateUnfilled)
				}
			}
		}
	}
}

// A next pass that read the unchanged bytes in the other form shows no change: a record still to be filled in is not told to take that
// pass's sha, and a filled one does not count as made past the ceiling.
func TestConvStateFormsUnchanged(t *testing.T) {
	basetest.Beside(t)
	was := convSha([]byte(convFormWas))
	for _, c := range []struct {
		name, before, next string
	}{{"the next pass writes a list", was, "7-1-a@" + was}, {"the next pass writes a bare sha", "7-1-a@" + was, was}} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		s.put(at("7-1-a.md"), convFormWas)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.before)
		s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.next, "resolves_divergence: x-resolution-p1.md")
		s.rec("CHANGE_APPROACH", 1, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
		if fix := s.want(c.name+", to be filled in", ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "that pass read the unrepaired bytes") || strings.Contains(fix, "write artifact_sha_after") {
			t.Errorf("%s: %s", c.name, fix)
		}
		s.rec("REOPEN_AFTER_MET", 1, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: "+c.next)
		s.c.SetEnv(ConvReleaseCeilingEnv, "0")
		if r := s.want(c.name+", past the ceiling", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "x-adversarial-p2.md reviewed the same bytes as x-adversarial-p1.md") {
			t.Errorf("%s: %+v", c.name, r.Findings)
		}
	}
}

// The resolved pass and the next one write one form and the record's after sha the other: bytes that did not change are refused whatever
// the kind, and a change that was made is taken.
func TestConvStateFormsAfterAlone(t *testing.T) {
	basetest.Beside(t)
	bare := func(text string) string { return convSha([]byte(text)) }
	stem := func(text string) string { return "7-1-a@" + bare(text) }
	ending := func(text string) string { return "7-1-a.md@" + bare(text) }
	for _, c := range []struct {
		name          string
		passes, after func(string) string
	}{{"a list, after a bare sha", stem, bare}, {"a bare sha, after a list", bare, stem}, {"a list, after with its ending", stem, ending}, {"a list with its ending, after without", ending, stem}} {
		for _, kind := range []string{"CHANGE_APPROACH", "CUT_SCOPE", "REVERT_REPAIR"} {
			for _, now := range []string{convFormWas, convFormOne} {
				s, rel, at := convFormScene(t)
				s.approves(2)
				s.put(at("7-1-a.md"), now)
				art := "artifact: " + rel + "/7-1-a.md"
				s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+c.after(now)) // what a revert goes back to
				s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.passes(convFormWas))
				s.pass(3, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.passes(now), "resolves_divergence: x-resolution-p2.md")
				s.rec(kind, 2, "a", "b", art, "artifact_sha_before: "+c.passes(convFormWas), "artifact_sha_after: "+c.after(now))
				name := c.name + ", " + kind
				if now == convFormOne {
					s.want(name+", changed", ConvStateContinue)
				} else if fix := s.want(name+", not changed", ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "that pass read the unrepaired bytes") {
					t.Errorf("%s, not changed: %s", name, fix)
				}
				if kind == "CHANGE_APPROACH" {
					continue // past the ceiling it stops whatever changed
				}
				s.pass(3, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.passes(now))
				s.c.SetEnv(ConvReleaseCeilingEnv, "0")
				if now == convFormOne {
					s.want(name+", changed, past the ceiling and not declared", ConvStateDivergent)
				} else if r := s.want(name+", not changed, past the ceiling and not declared", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "x-adversarial-p3.md reviewed the same bytes as x-adversarial-p2.md") {
					t.Errorf("%s, not changed, past the ceiling: %+v", name, r.Findings)
				}
			}
		}
	}
}

// A list that says more than a bare sha is not that sha in another form: one with a sha that is cut short, one of two files that hold
// the same bytes, and one that gives a file two shas.
func TestConvStateFormsMore(t *testing.T) {
	basetest.Beside(t)
	one, was := convSha([]byte(convFormOne)), convSha([]byte(convFormWas))
	for _, c := range []struct{ name, more, closing string }{ // what the list says beside the story, and the state after a closing pass
		{"nothing more", "", ConvStateConverged},
		{"a sha cut short", " 7-2-b@" + one[:12], ConvStateReopened},
		{"two files of the same bytes", " 7-2-b@" + one, ConvStateReopened},
		{"a second sha for the story", " 7-1-a.md@" + was, ConvStateReopened},
	} {
		for _, first := range []bool{false, true} {
			name := fmt.Sprintf("%s, p1 listed %v", c.name, first)
			s, rel, at := convFormScene(t)
			s.approves(2)
			s.put(at("7-1-a.md"), convFormOne)
			s.put(at("7-2-b.md"), convFormOne)
			art, shas := "artifact: "+rel+"/7-1-a.md", []string{one, "7-1-a@" + one + c.more}
			if first {
				shas[0], shas[1] = shas[1], shas[0]
			}
			s.pass(1, convVerdictMet, 0, 0, "", art, "artifact_sha: "+shas[0])
			s.pass(2, convVerdictMet, 0, 0, "", art, "artifact_sha: "+shas[1])
			s.want(name+", after a closing pass", c.closing)
			// The same two forms as the record's after sha and what the next pass read.
			s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+was)
			s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
			s.pass(3, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+shas[1], "resolves_divergence: x-resolution-p2.md")
			s.rec("CHANGE_APPROACH", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+shas[0])
			state := ConvStateUnfilled
			if c.more == "" {
				state = ConvStateContinue
			}
			s.want(name+", as the after-state", state)
		}
	}

	// The last pass gives the story two shas, and the record claims the one that is on disk: nothing changed. Another one is a change.
	for _, c := range []struct{ now, state string }{{convFormOne, ConvStateUnfilled}, {convFormWas, ConvStateUnfilled}, {"# one\n", ConvStateResolved}} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		s.put(at("7-1-a.md"), c.now)
		art := "artifact: " + rel + "/7-1-a.md"
		both := "7-1-a@" + was + " 7-1-a.md@" + one
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+both)
		s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+both, "artifact_sha_after: 7-1-a@"+convSha([]byte(c.now)))
		s.want(fmt.Sprintf("two shas for the story, %d bytes now", len(c.now)), c.state)
	}
}

// A pass after a closing one re-opens the series when it reviewed other bytes, in whichever form the two write them. Where the two forms
// cannot be matched by a file it is a re-open.
func TestConvStateFormsReopen(t *testing.T) {
	basetest.Beside(t)
	for _, first := range []bool{false, true} {
		for _, c := range []struct {
			name, text, art string
			state           string
		}{
			{"the same bytes", convFormOne, "7-1-a.md", ConvStateConverged},
			{"other bytes", convFormWas, "7-1-a.md", ConvStateReopened},
			{"the same bytes, of another file", convFormOne, "7-2-b.md", ConvStateReopened},
			{"the same bytes, of a file that is nowhere", convFormOne, "7-9-gone.md", ConvStateReopened},
		} {
			s, rel, at := convFormScene(t)
			s.put(at("7-1-a.md"), c.text)
			s.put(at("7-2-b.md"), c.text)
			bare, listed := "artifact_sha: "+convSha([]byte(convFormOne)), "artifact_sha: 7-1-a@"+convSha([]byte(c.text))
			if first {
				bare, listed = "artifact_sha: "+convSha([]byte(c.text)), "artifact_sha: 7-1-a@"+convSha([]byte(convFormOne))
			}
			art := "artifact: " + rel + "/" + c.art
			shas := []string{bare, listed}
			if first {
				shas = []string{listed, bare}
			}
			s.pass(1, convVerdictMet, 0, 0, "", art, shas[0])
			s.pass(2, convVerdictMet, 0, 0, "", art, shas[1])
			s.want(fmt.Sprintf("%s, p1 listed %v", c.name, first), c.state)
		}
	}
}

// A file that is there and whose path cannot be resolved matches nothing: the text decides, and the two forms differ.
func TestConvStateFormsUnresolved(t *testing.T) {
	basetest.Beside(t)
	s, rel, at := convFormScene(t)
	s.put(at("7-1-a.md"), convFormOne)
	art, one := "artifact: "+rel+"/7-1-a.md", convSha([]byte(convFormOne))
	s.pass(1, convVerdictMet, 0, 0, "", art, "artifact_sha: "+one)
	s.pass(2, convVerdictMet, 0, 0, "", art, "artifact_sha: 7-1-a@"+one)
	s.want("resolved", ConvStateConverged)
	look := "lstat " + at("7-1-a.md")
	seen := map[string]bool{}
	s.w.FS = convUnreadFS{s.w.FS, look, seen}
	s.want("not resolved", ConvStateReopened)
	if !seen[look] {
		t.Errorf("the file was not looked at: %v", seen)
	}
}

// The same for the last pass: a file that opens and whose path cannot be resolved is read, and the stems decide. A change that was made
// stands in one form, one that was not made is refused, and the other form is not matched.
func TestConvStateFormsUnresolvedLast(t *testing.T) {
	basetest.Beside(t)
	one, was := convSha([]byte(convFormOne)), convSha([]byte(convFormWas))
	for _, kind := range []string{"CUT_SCOPE", "REVERT_REPAIR"} {
		for _, c := range []struct{ name, now, reviewed, state string }{
			{"made", convFormOne, was, ConvStateResolved},
			{"not made", convFormWas, was, ConvStateUnfilled},
			{"made, the pass in the other form", convFormOne, "7-1-a@" + was, ConvStateUnfilled},
		} {
			s, rel, at := convFormScene(t)
			s.approves(2)
			s.put(at("7-1-a.md"), c.now)
			art := "artifact: " + rel + "/7-1-a.md"
			s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+one)
			s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.reviewed)
			s.rec(kind, 2, "a", "b", art, "artifact_sha_before: "+c.reviewed, "artifact_sha_after: "+one)
			look, seen := "lstat "+at("7-1-a.md"), map[string]bool{}
			s.w.FS = convUnreadFS{s.w.FS, look, seen}
			fix := s.want(kind+", "+c.name, c.state).Values[ConvValueFix]
			if !seen[look] {
				t.Errorf("%s, %s: the file was not looked at", kind, c.name)
			}
			if kind == "REVERT_REPAIR" && c.reviewed != was && (!strings.Contains(fix, "Fix: remove no file") || strings.Contains(fix, "which also removes a file")) {
				t.Errorf("%s, %s: %s", kind, c.name, fix)
			}
		}
	}
}

// A sha in capital letters is that sha.
func TestConvStateFormsCapitals(t *testing.T) {
	basetest.Beside(t)
	one, was := convSha([]byte(convFormOne)), convSha([]byte(convFormWas))
	for _, c := range []struct{ next, state string }{{base.UpperASCII(one), ConvStateConverged}, {base.UpperASCII(was), ConvStateReopened}} {
		s, rel, at := convFormScene(t)
		s.put(at("7-1-a.md"), convFormOne)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictMet, 0, 0, "", art, "artifact_sha: "+one)
		s.pass(2, convVerdictMet, 0, 0, "", art, "artifact_sha: "+c.next)
		s.want(c.next, c.state)
	}
}

// Changes that only the text showed. Each record says that something changed, and the files say that nothing did, or cannot say it.
func TestConvStateFormsStricter(t *testing.T) {
	basetest.Beside(t)
	one, was := convSha([]byte(convFormOne)), convSha([]byte(convFormWas))
	for _, c := range []struct{ name, reviewed, after string }{
		{"the record names the story twice", "7-1-a@" + one, "7-1-a@" + one + " 7-1-a.md@" + one},
		{"the pass gives the story two shas", "7-1-a@" + one + " 7-1-a@" + was, "7-1-a@" + one},
	} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		s.put(at("7-1-a.md"), convFormOne)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.reviewed)
		s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+c.reviewed, "artifact_sha_after: "+c.after)
		if fix := s.want(c.name, ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "still holds the bytes x-adversarial-p1.md reviewed") {
			t.Errorf("%s: %s", c.name, fix)
		}
	}

	// Past the ceiling, a cut for an earlier pass whose next pass read the same bytes in the other form, where neither is on disk.
	s, rel, at := convFormScene(t)
	s.approves(1)
	s.c.SetEnv(ConvReleaseCeilingEnv, "0")
	s.put(at("7-1-a.md"), convFormOne)
	art := "artifact: " + rel + "/7-1-a.md"
	s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
	s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: 7-1-a@"+was, "resolves_divergence: x-resolution-p1.md")
	s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: 7-1-a@"+was)
	if r := s.want("a cut for an earlier pass", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "x-adversarial-p2.md reviewed the same bytes as x-adversarial-p1.md") {
		t.Errorf("a cut for an earlier pass: %+v", r.Findings)
	}
}

// A pass that names one story twice reviewed its bytes once: a story that grew is no cut, and one that shrank is.
func TestConvStateFormsTwice(t *testing.T) {
	basetest.Beside(t)
	was := convSha([]byte(convFormWas))
	for _, c := range []struct{ name, now, state string }{{"grew", convFormWas + "and a line\n", ConvStateUnfilled}, {"shrank", convFormOne, ConvStateResolved}} {
		s, rel, at := convFormScene(t)
		s.approves(1)
		s.madeKept(was, convFormWas)
		s.put(at("7-1-a.md"), c.now)
		art, both := "artifact: "+rel+"/7-1-a.md", "7-1-a@"+was+" 7-1-a.md@"+was
		s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+both)
		s.rec("CUT_SCOPE", 1, "a", "b", art, "artifact_sha_before: "+both, "artifact_sha_after: 7-1-a@"+convSha([]byte(c.now)))
		fix := s.want(c.name, c.state).Values[ConvValueFix]
		if want := fmt.Sprintf("is %d bytes after the change and was %d bytes before it", len(c.now), len(convFormWas)); c.state == ConvStateUnfilled && !strings.Contains(fix, want) {
			t.Errorf("%s: %s", c.name, fix)
		}
	}
}

// What the fix of a revert offers to remove: a file the earlier pass is known not to have reviewed, and nothing where that is not known.
func TestConvStateFormsRemoval(t *testing.T) {
	basetest.Beside(t)
	one, two := convSha([]byte(convFormOne)), convSha([]byte(convFormTwo))
	const removes = "which also removes a file only where"
	for _, c := range []struct {
		name, first string // p1's artifact, "" for none
		still, way  string // what the reason says, and what the fix says
		removal     bool
	}{
		{"known by the artifact of p1", "7-1-a.md", "leaves out 7-2-b, which x-adversarial-p2.md reviewed and which is still there", convMadeRevert, true},
		{"p1 names no artifact", "", "leaves out 7-2-b, which x-adversarial-p2.md reviewed and which is still there", convMadeKeep, false},
		{"p1 names a file that is gone", "7-9-gone.md", "leaves out 7-2-b, which x-adversarial-p2.md reviewed and which is still there", convMadeKeep, false},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), convFormOne)
		s.put(at("7-2-b.md"), convFormTwo)
		var art []string
		if c.first != "" {
			art = []string{"artifact: " + rel + "/" + c.first}
		}
		both := "7-1-a@" + convSha([]byte(convFormWas)) + " 7-2-b@" + two
		s.pass(1, convVerdictNotMet, 1, 0, "", append(art, "artifact_sha: "+one)...)
		s.pass(2, convVerdictDivergent, 2, 0, "", "artifact: "+rel+"/7-1-a.md", "artifact_sha: "+both)
		s.rec("REVERT_REPAIR", 2, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: "+both, "artifact_sha_after: "+one)
		fix := s.want(c.name, ConvStateUnfilled).Values[ConvValueFix]
		if !strings.Contains(fix, c.still) || !strings.Contains(fix, ". Fix: "+c.way) || strings.Contains(fix, removes) != c.removal || strings.Contains(fix, "remove no file") == c.removal {
			t.Errorf("%s: %s", c.name, fix)
		}
		// The way out that removes nothing, followed.
		s.rec("CUT_SCOPE", 2, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: "+both, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
		s.want(c.name+", another kind", ConvStateResolved)
	}

	// Two earlier passes that reviewed that sha in two files: refused, and nothing is removed.
	s, rel, at := convFormScene(t)
	s.approves(3)
	s.put(at("7-1-a.md"), convFormOne)
	s.put(at("7-2-b.md"), convFormOne)
	s.pass(1, convVerdictNotMet, 2, 0, "", "artifact: "+rel+"/7-1-a.md", "artifact_sha: "+one)
	s.pass(2, convVerdictNotMet, 2, 0, "", "artifact: "+rel+"/7-2-b.md", "artifact_sha: "+one)
	s.pass(3, convVerdictDivergent, 2, 0, "", "artifact: "+rel+"/7-1-a.md", "artifact_sha: 7-1-a@"+two)
	s.rec("REVERT_REPAIR", 3, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: 7-1-a@"+two, "artifact_sha_after: "+one)
	if fix := s.want("two files", ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "name two files, ") || !strings.Contains(fix, ". Fix: remove no file, and resolve it again") || strings.Contains(fix, removes) {
		t.Errorf("two files: %s", fix)
	}
	// The path of one of them cannot be resolved, so which of the two is meant is not known.
	both := "7-1-a@" + two + " 7-2-b@" + two
	s.pass(3, convVerdictDivergent, 2, 0, "", "artifact: "+rel+"/7-1-a.md", "artifact_sha: "+both)
	s.rec("REVERT_REPAIR", 3, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: "+both, "artifact_sha_after: "+one)
	disk := s.w.FS
	s.w.FS = convUnreadFS{disk, "lstat " + at("7-2-b.md"), map[string]bool{}}
	if fix := s.want("two files, one not resolved", ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "leaves out 7-2-b") || !strings.Contains(fix, ". Fix: "+convMadeKeep) {
		t.Errorf("two files, one not resolved: %s", fix)
	}
	s.w.FS = disk
	s.pass(3, convVerdictDivergent, 2, 0, "", "artifact: "+rel+"/7-1-a.md", "artifact_sha: 7-1-a@"+two)
	s.rec("REVERT_REPAIR", 3, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: 7-1-a@"+two, "artifact_sha_after: "+one)
	if err := os.Remove(at("7-2-b.md")); err != nil {
		t.Fatal(err)
	}
	s.want("one of them is gone", ConvStateResolved)

	// The same bytes in two forms are the same bytes, and the pass that holds them is not offered as another.
	s, rel, at = convFormScene(t)
	s.approves(2)
	s.put(at("7-1-a.md"), convFormOne)
	s.pass(1, convVerdictNotMet, 2, 0, "", "artifact: "+rel+"/7-1-a.md", "artifact_sha: "+one)
	s.pass(2, convVerdictDivergent, 2, 0, "", "artifact: "+rel+"/7-1-a.md", "artifact_sha: 7-1-a@"+one)
	s.rec("REVERT_REPAIR", 2, "a", "b", "artifact: "+rel+"/7-1-a.md", "artifact_sha_before: 7-1-a@"+one, "artifact_sha_after: "+one)
	if fix := s.want("the same bytes in two forms", ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "reviewed the same bytes as x-adversarial-p2.md. Fix: "+convMadeOther) {
		t.Errorf("the same bytes in two forms: %s", fix)
	}
}

// A revert that says nowhere which bytes it starts from is refused, filled in or to come, with where that sha is found; with it, the
// answers are those of any revert.
func TestConvStateRevertNoBefore(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(2)
	s.madePass(1, convVerdictNotMet, 1, convMadeOne)
	s.pass(2, convVerdictDivergent, 2, 0, "", "artifact: "+convMadeArt)
	s.madeDisk(convMadeTwo)
	pending := []string{"artifact_sha_after: PENDING", "artifact_bytes_after: PENDING"}
	for _, more := range [][]string{nil, pending} {
		s.madeRec("REVERT_REPAIR", 2, convMadeTwo, convMadeOne, append([]string{"artifact_sha_before:"}, more...)...)
		fix := s.want("no sha before", ConvStateUnfilled).Values[ConvValueFix]
		for _, want := range []string{"Fix: write artifact_sha_before, ", "take it from the artifact on disk (`shasum -a 256 <file>`)", "from the commit that held those bytes (`git show <commit>:<file> | shasum -a 256`)", convMadeOther} {
			if !strings.Contains(fix, want) {
				t.Errorf("no %q in %s", want, fix)
			}
		}
	}
	s.madeRec("REVERT_REPAIR", 2, convMadeTwo, convMadeOne, pending...)
	s.want("filled, the restore to come", ConvStateResolved)
	s.madeRec("REVERT_REPAIR", 2, convMadeTwo, convMadeOne)
	if r := s.want("filled, not made", ConvStateUnfilled); !strings.Contains(r.Values[ConvValueFix], "and on disk it is") {
		t.Errorf("filled, not made: %+v", r.Values)
	}
	s.madeDisk(convMadeOne)
	s.want("filled, made", ConvStateResolved)
}

// An artifact that cannot be read shows no change, on the first look: the stop reaches the hook, which refuses on nothing less.
func TestConvStateReleaseUnread(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("every file can be read")
	}
	s := convMadeNew(t)
	s.madeDisk(convMadeThree)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
	s.want("read", ConvStateResolved)
	art := s.w.Root + "/" + convMadeArt
	if err := os.Chmod(art, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(art, 0o644) })
	if r := ConvHookState(s.w, s.args()); r.Exit != 1 || r.Values[ConvValueState] != ConvStateCeiling || !strings.Contains(fmt.Sprint(r.Findings), "Fix: correct `artifact:` in the record") {
		t.Errorf("the hook: %+v", r)
	}
	// A record that cannot be read ends the first look; the second takes the artifact as not there.
	shut := s.dir + "/y-resolution-p1.md"
	s.put(shut, "a record\n")
	if err := os.Chmod(shut, 0); err != nil {
		t.Fatal(err)
	}
	const again = "the series is judged once more"
	if strings.Contains(s.c.Stderr(), again) {
		t.Fatal("the first look was not enough")
	}
	if r := ConvHookState(s.w, s.args()); r.Exit != 1 || r.Values[ConvValueState] != ConvStateCeiling || !strings.Contains(s.c.Stderr(), again) {
		t.Errorf("the second look: %+v\n%s", r, s.c.Stderr())
	}
}

// Reviewed bytes that a failing git cannot give back show no fall.
func TestConvStateReleaseHistory(t *testing.T) {
	basetest.Beside(t)
	s := convMadeNew(t)
	s.madeDisk(convMadeThree)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
	kept, _ := record.MergeSnapshotPath(s.dir, convSha([]byte(convMadeTwo)))
	if err := os.Remove(kept); err != nil {
		t.Fatal(err)
	}
	s.want("a git that answers", ConvStateResolved)
	s.w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
	s.madeDisk(convMadeTwo + convMadeThree)
	if r := s.want("a git that fails, and no cut", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "and on disk it is") {
		t.Errorf("a git that fails, and no cut: %+v", r.Findings)
	}
	s.madeDisk(convMadeThree)
	if r := s.want("a git that fails", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "the bytes x-adversarial-p2.md reviewed cannot be read") || !strings.Contains(fmt.Sprint(r.Findings), "Fix: mend what is named") {
		t.Errorf("a git that fails: %+v", r.Findings)
	}
}

// Below the ceiling a cut recorded for the last pass resolves its stop only when it was made, whichever arm the stop is of. One that was not
// made is answered UNFILLED with the way out, and without a record the stop has its own name.
func TestConvStateReleaseStopMade(t *testing.T) {
	basetest.Beside(t)
	const wayOut = "write PENDING alone in both after fields and dispatch the cut the record authorizes, or make the cut"
	pass := func(s *convScene, n, crit, major int) {
		s.pass(n, convVerdictNotMet, crit, major, "", "artifact: "+convMadeArt, "artifact_sha: "+convSha([]byte(convMadeTwo)))
	}
	hard := func(t *testing.T) (*convScene, int) {
		s := convSceneNew(t)
		s.madePass(1, convVerdictDivergent, 2, convMadeTwo)
		return s, 1
	}
	unfilled := func(name string, s *convScene, says ...string) {
		t.Helper()
		r := s.want(name, ConvStateUnfilled)
		for _, want := range says {
			if fix := r.Values[ConvValueFix]; !strings.Contains(fix, want) {
				t.Errorf("%s: no %q in the fix %q", name, want, fix)
			}
		}
	}
	for _, c := range []struct {
		name, bare, made string // the stop, its state with no record, and with a cut that was made
		scene            func(t *testing.T) (s *convScene, last int)
	}{
		{"a hard block", ConvStateDivergent, ConvStateResolved, hard},
		{"a rise", ConvStateDivergent, ConvStateResolved, func(t *testing.T) (*convScene, int) {
			s := convSceneNew(t)
			pass(s, 1, 2, 0)
			pass(s, 2, 3, 0)
			return s, 2
		}},
		{"a rise at a pass that closes the series", ConvStateDivergent, ConvStateConverged, func(t *testing.T) (*convScene, int) {
			s := convSceneNew(t)
			pass(s, 1, 2, 0)
			s.madePass(2, convVerdictMet, 3, convMadeTwo)
			return s, 2
		}},
		{"a stall", ConvStateStalled, ConvStateResolved, func(t *testing.T) (*convScene, int) {
			s := convSceneNew(t)
			for n, major := range []int{4, 4, 5} {
				pass(s, n+1, 0, major)
			}
			return s, 3
		}},
		{"a cap", ConvStateCapped, ConvStateResolved, func(t *testing.T) (*convScene, int) {
			s := convSceneRuled(t)
			for n := 1; n <= 3; n++ {
				pass(s, n, 1, 0)
			}
			return s, 3
		}},
	} {
		s, last := c.scene(t)
		s.approves(last)
		s.madeDisk(convMadeTwo)
		s.madeKept(convSha([]byte(convMadeTwo)), convMadeTwo)
		s.want(c.name+", no record", c.bare)
		s.madeRec("CUT_SCOPE", last, convMadeTwo, convMadeThree)
		unfilled(c.name+", not made", s, s.recAt(last)+" declares CUT_SCOPE for "+convBase(s.passAt(last))+", which does not count: ", "and on disk it is "+convSha([]byte(convMadeTwo)), wayOut)
		if g := s.gate(); g.core.Releases != 1 || g.core.Resolved || g.core.CeilingLive {
			t.Errorf("%s, not made, the gate: releases %d, resolved %v, ceiling %v", c.name, g.core.Releases, g.core.Resolved, g.core.CeilingLive)
		}
		if r := ConvHookState(s.w, s.args()); r.Exit != 1 || r.Values[ConvValueState] != ConvStateUnfilled || !strings.Contains(r.Values[ConvValueFix], wayOut) {
			t.Errorf("%s, not made, the hook: %+v", c.name, r)
		}
		s.madeDisk(convMadeThree)
		s.want(c.name+", made", c.made)
	}

	// What stands in the after fields, and the kinds that are not held against the disk.
	for _, c := range []struct {
		name, kind, state string
		more              []string
	}{
		{"both to come", "CUT_SCOPE", ConvStateResolved, []string{"artifact_sha_after: PENDING", "artifact_bytes_after: PENDING"}},
		{"the sha to come, a count", "CUT_SCOPE", ConvStateResolved, []string{"artifact_sha_after: PENDING"}},
		{"a sha, the count to come", "CUT_SCOPE", ConvStateUnfilled, []string{"artifact_bytes_after: PENDING"}},
		{"another approach", "CHANGE_APPROACH", ConvStateResolved, nil},
	} {
		s, last := hard(t)
		s.approves(last)
		s.madeDisk(convMadeTwo)
		s.madeRec(c.kind, last, convMadeTwo, convMadeThree, c.more...)
		if r := s.want(c.name, c.state); c.state == ConvStateUnfilled && !strings.Contains(r.Values[ConvValueFix], wayOut) {
			t.Errorf("%s: %+v", c.name, r.Values)
		}
	}

	// A revert is held the same way, and its fix names the restore.
	s := convSceneNew(t)
	s.approves(2)
	s.madePass(1, convVerdictNotMet, 1, convMadeOne)
	s.madePass(2, convVerdictDivergent, 2, convMadeTwo)
	s.madeDisk(convMadeTwo)
	s.madeRec("REVERT_REPAIR", 2, convMadeTwo, convMadeOne)
	unfilled("a revert not made", s, s.recAt(2)+" declares REVERT_REPAIR for x-adversarial-p2.md, which does not count: ", convMadeRevert)
	// The artifact is no story, and the fix holds for it: both ways out, and nothing a stories series alone has.
	if fix := s.state().Values[ConvValueFix]; !strings.Contains(fix, "If a file still differs once the restore and the commands the step runs after it are done, "+convMadeOther) || strings.Contains(fix, "story") || strings.Contains(fix, "stories") || strings.Contains(fix, "--letters") {
		t.Errorf("a revert not made, the fix: %s", fix)
	}
	s.madeRec("REVERT_REPAIR", 2, convMadeTwo, convMadeOne, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
	s.want("a revert to come", ConvStateResolved)
	s.madeDisk(convMadeOne)
	s.madeRec("REVERT_REPAIR", 2, convMadeTwo, convMadeOne)
	s.want("a revert made", ConvStateResolved)
	s.madePass(2, convVerdictMet, 2, convMadeTwo)
	s.madeDisk(convMadeTwo)
	unfilled("a rise at a pass that closes the series, its revert not made", s, convMadeRestore)
	s.madeDisk(convMadeOne)
	s.want("the same, made", ConvStateConverged)

	// Of two records beside the last pass the one that was made resolves it, though it is read second.
	s, _ = hard(t)
	s.approves(1)
	s.c.SetEnv(ConvReleaseCeilingEnv, "5")
	s.madeDisk(convMadeThree)
	s.madeRec("CUT_SCOPE", 1, convMadeTwo, convMadeOne, "artifact_bytes_after: 5")
	unfilled("one record, not made", s, wayOut)
	s.put(s.dir+"/x-resolution-p1b.md", convSceneRecord("CUT_SCOPE", 1, "a", "b", "artifact: "+convMadeArt, "artifact_sha_before: "+convSha([]byte(convMadeTwo)), "artifact_sha_after: "+convSha([]byte(convMadeThree)),
		"artifact_bytes_before: "+convItoa(len(convMadeTwo)), "artifact_bytes_after: "+convItoa(len(convMadeThree))))
	s.want("a second record, made", ConvStateResolved)

	// Over the ceiling the answer stays CEILING, and the gate names the stall beside it.
	s = convSceneNew(t)
	s.approves(1, 3)
	for n, major := range []int{4, 4, 5} {
		pass(s, n+1, 0, major)
	}
	s.madeDisk(convMadeTwo)
	s.madeRec("CUT_SCOPE", 1, convMadeTwo, convMadeThree)
	s.madeRec("CUT_SCOPE", 3, convMadeTwo, convMadeThree)
	s.want("a stall over the ceiling", ConvStateCeiling)
	if g := s.gate(); convSceneArms(g.findings) != "e i" {
		t.Errorf("a stall over the ceiling, the gate: %+v", g.findings)
	}
	s.madeDisk(convMadeThree)
	s.want("a stall over the ceiling, the cut made", ConvStateResolved)

	// A reviewed file that is gone, where the stories directory cannot be known: the way out is that directory, below the ceiling and over it.
	const one, two = "one\n", "two, with a part to cut\n"
	s = convSceneNew(t)
	s.approves(1)
	s.put(s.w.Root+"/st/one.md", one)
	list := "one=" + convSha([]byte(one)) + " two=" + convSha([]byte(two))
	s.pass(1, convVerdictDivergent, 2, 0, "", "artifact: st", "artifact_sha: "+list)
	s.rec("CUT_SCOPE", 1, "b", "c", "artifact_sha_before: "+list, "artifact_sha_after: one="+convSha([]byte(one)),
		"artifact_bytes_before: "+convItoa(len(one)+len(two)), "artifact_bytes_after: "+convItoa(len(one)))
	const place = "Fix: make the stories directory named by `sprint-status.json` resolvable and readable, restoring that schema if it is missing."
	unfilled("no stories directory", s, "two, which artifact_sha_after leaves out, cannot be looked for", place)
	s.c.SetEnv(ConvReleaseCeilingEnv, "0")
	if r := s.want("no stories directory, over the ceiling", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), place) {
		t.Errorf("no stories directory, over the ceiling: %+v", r.Findings)
	}
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put(s.w.Root+"/"+schema, convSceneSchema(t, "sprint-status.json"))
	s.want("the schema put back, over the ceiling", ConvStateResolved)
	s.c.SetEnv(ConvReleaseCeilingEnv, "1")
	s.want("the schema put back", ConvStateResolved)
}
