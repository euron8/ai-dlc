package round

import (
	"cmp"
	"fmt"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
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
	return convMadeOver(convSceneNew(t))
}

func convMadeOver(s *convScene) *convScene {
	s.t.Helper()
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

// The release that decides the ceiling is named in a note when the next pass has no sha to hold it against and was invoked before the
// release that asks for one. The note moves no answer. Where that cannot be told the release is named as not judged.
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
		s := convMadeOver(convNamedScene(t, convNamedAfter))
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
	s := convMadeOver(convNamedScene(t, ""))
	s.madeDisk(convMadeThree)
	s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
	s.bare(3, convVerdictNotMet, 1, "resolves_divergence: x-resolution-p2.md")
	if r := s.want("no such release", ConvStateContinue); !strings.Contains("\n"+r.Values[ConvValueUnjudged]+"\n", "\nI\t"+convWhyNoStamp+"\n") || strings.Contains(s.c.Stderr(), note) {
		t.Errorf("no such release: %+v %s", r, s.c.Stderr())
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
		if r := s.want(c.name+", past the ceiling", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "the record is refused as it is written, for it declares REOPEN_AFTER_MET and the artifact did not change: ") {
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
				} else if r := s.want(name+", not changed, past the ceiling and not declared", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "its artifact_sha_after names the bytes x-adversarial-p2.md itself reviewed") {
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
	if r := s.want("a cut for an earlier pass", ConvStateCeiling); !strings.Contains(fmt.Sprint(r.Findings), "its artifact_sha_after names the bytes x-adversarial-p1.md itself reviewed") {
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

// convFormSha is a story's sha256 as a pass or a record writes it: bare, or under a stem.
func convFormSha(stem, text string) string {
	if stem == "" {
		return convSha([]byte(text))
	}
	return stem + "@" + convSha([]byte(text))
}

// A kind that claims a change shows none where the record writes the reviewed bytes in another form. The record lifts nothing and is still
// counted as a release. Bytes that changed, and the same bytes in another file, are a change as before.
func TestConvStateFormsNoChange(t *testing.T) {
	basetest.Beside(t)
	two := " " + convFormSha("7-2-b", convFormTwo)
	for _, kind := range []string{"CHANGE_APPROACH", "RESTART_CYCLE", "REOPEN_AFTER_MET"} {
		for _, c := range []struct {
			name, before, after string
			link                bool // the pass's artifact is asked for by a link
			state               string
		}{
			{"changed, a bare sha and a list", convFormSha("", convFormWas), convFormSha("7-1-a", convFormOne), false, ConvStateResolved},
			{"a bare sha, then a list", convFormSha("", convFormWas), convFormSha("7-1-a", convFormWas), false, ConvStateDivergent},
			{"changed, a list and a bare sha", convFormSha("7-1-a", convFormWas), convFormSha("", convFormOne), false, ConvStateResolved},
			{"a list, then a bare sha", convFormSha("7-1-a", convFormWas), convFormSha("", convFormWas), false, ConvStateDivergent},
			{"by a link", convFormSha("", convFormWas), convFormSha("7-1-a", convFormWas), true, ConvStateDivergent},
			{"changed, by a link", convFormSha("", convFormWas), convFormSha("7-1-a", convFormOne), true, ConvStateResolved},
			{"the same bytes of another file", convFormSha("", convFormWas), convFormSha("7-3-c", convFormWas), false, ConvStateResolved},
			{"two stories, with their endings", convFormSha("7-1-a", convFormWas) + two, convFormSha("7-1-a.md", convFormWas) + " " + convFormSha("7-2-b.md", convFormTwo), false, ConvStateDivergent},
			{"two stories, the second changed", convFormSha("7-1-a", convFormWas) + two, convFormSha("7-1-a.md", convFormWas) + " " + convFormSha("7-2-b.md", convFormOne), false, ConvStateResolved},
		} {
			s, rel, at := convFormScene(t)
			s.approves(1)
			s.put(at("7-1-a.md"), convFormWas)
			s.put(at("7-2-b.md"), convFormTwo)
			s.put(at("7-3-c.md"), convFormWas)
			s.put(s.dir+"/old/x", "")
			art := "artifact: " + rel + "/7-1-a.md"
			if c.link {
				if err := os.Symlink(at("7-1-a.md"), s.w.Root+"/linked.md"); err != nil {
					t.Fatal(err)
				}
				art = "artifact: linked.md"
			}
			s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.before)
			s.rec(kind, 1, "a", "b", art, "archive: "+s.dir+"/old", "artifact_sha_before: "+c.before, "artifact_sha_after: "+c.after)
			name := kind + ", " + c.name
			s.want(name, c.state)
			said := "it declares " + kind + " and the artifact did not change: its artifact_sha_after names the bytes x-adversarial-p1.md reviewed, in another form"
			if strings.Contains(s.c.Stderr(), said) != (c.state == ConvStateDivergent) {
				t.Errorf("%s: %s", name, s.c.Stderr())
			}
			if g := s.gate(); g.core.Releases != 1 {
				t.Errorf("%s: %d releases", name, g.core.Releases)
			}
			if c.state == ConvStateDivergent {
				// The printed fix, followed once.
				s.put(at("7-1-a.md"), convFormOne)
				s.rec(kind, 1, "a", "b", art, "archive: "+s.dir+"/old", "artifact_sha_before: "+c.before, "artifact_sha_after: "+convFormSha("7-1-a", convFormOne))
				s.want(name+", the fix followed", ConvStateResolved)
			}
		}
	}
}

// The same for an earlier pass: the next pass and the record write the unchanged bytes in one form, the resolved pass in the other.
func TestConvStateFormsNoChangeEarlier(t *testing.T) {
	basetest.Beside(t)
	for _, stems := range [][2]string{{"", "7-1-a"}, {"7-1-a", ""}} {
		for _, now := range []string{convFormOne, convFormWas} {
			s, rel, at := convFormScene(t)
			s.approves(1)
			s.put(at("7-1-a.md"), now)
			art, before, after := "artifact: "+rel+"/7-1-a.md", convFormSha(stems[0], convFormWas), convFormSha(stems[1], now)
			s.pass(1, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+before)
			s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+after, "resolves_divergence: x-resolution-p1.md")
			s.rec("CHANGE_APPROACH", 1, "a", "b", art, "artifact_sha_before: "+before, "artifact_sha_after: "+after)
			name := fmt.Sprintf("p1 under %q, %d bytes now", stems[0], len(now))
			if now == convFormOne {
				s.want(name, ConvStateContinue)
				continue
			}
			r := s.want(name, ConvStateDivergent)
			if said := fmt.Sprint(r.Findings); r.Values[ConvValueWay] != ConvWayAside || !strings.Contains(said, "Fix: move x-adversarial-p2.md, which reviewed those bytes too, out of "+s.dir+"/ into a subdirectory; then change what is under review") {
				t.Errorf("%s: %q %s", name, r.Values[ConvValueWay], said)
			}
			if g := s.gate(); g.core.Releases != 1 {
				t.Errorf("%s: %d releases", name, g.core.Releases)
			}
			// The printed fix, followed once.
			if err := os.Remove(s.passAt(2)); err != nil {
				t.Fatal(err)
			}
			s.put(at("7-1-a.md"), convFormOne)
			s.rec("CHANGE_APPROACH", 1, "a", "b", art, "artifact_sha_before: "+before, "artifact_sha_after: "+convFormSha(stems[1], convFormOne))
			s.want(name+", the fix followed", ConvStateResolved)
		}
	}
}

// A revert that changes nothing is not sent back to a pass that reviewed the same bytes in another spelling; a pass that reviewed other
// bytes is still named. The same where the last pass names no sha and the record alone says which bytes it starts from. Where no pass is left
// to name, the fix is another kind, and followed it lifts the stop.
func TestConvStateFormsSameSpelling(t *testing.T) {
	basetest.Beside(t)
	was := convFormSha("", convFormWas)
	for _, stem := range []string{"", "7-1-a"} { // the form of p2 and of the record's after sha; p4 is bare
		for _, c := range []struct {
			third string // p3
			named string // the pass the fix goes back to
			first string // p1
		}{
			{base.UpperASCII(was), "x-adversarial-p1.md", convFormOne},
			{base.UpperASCII(was), "", convFormWas},
			{convFormSha("7-1-a.md", convFormWas), "x-adversarial-p1.md", convFormOne},
			{base.UpperASCII(convFormSha("", convFormTwo)), "x-adversarial-p3.md", convFormOne},
		} {
			for _, named := range []bool{true, false} { // the last pass names its sha
				s, rel, at := convFormScene(t)
				s.approves(4)
				s.put(at("7-1-a.md"), convFormWas)
				art := "artifact: " + rel + "/7-1-a.md"
				for n, sha := range []string{base.UpperASCII(convFormSha("", c.first)), convFormSha(stem, convFormWas), c.third} {
					s.pass(n+1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+sha)
				}
				last := []string{art}
				if named {
					last = append(last, "artifact_sha: "+was)
				}
				s.pass(4, convVerdictDivergent, 2, 0, "", last...)
				s.rec("REVERT_REPAIR", 4, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+convFormSha(stem, convFormWas))
				name := fmt.Sprintf("after under %q, p3 %.12s, p1 %d bytes, p4 names its sha %v", stem, c.third, len(c.first), named)
				fix := s.want(name, ConvStateUnfilled).Values[ConvValueFix]
				if !strings.Contains(fix, "reviewed the same bytes as x-adversarial-p4.md. Fix: ") || strings.Contains(fix, "go back to ") != (c.named != "") || !strings.Contains(fix, "go back to "+c.named+" instead") && c.named != "" {
					t.Errorf("%s: %s", name, fix)
				}
				if c.named != "" {
					continue
				}
				if !strings.Contains(fix, ". Fix: "+convMadeOther) {
					t.Errorf("%s, no pass left to name: %s", name, fix)
				}
				if kinds := ConvergeKinds(s.w, s.args()).Values[ConvValueKinds]; !strings.Contains(kinds, "CUT_SCOPE\tRUNNABLE") {
					t.Errorf("%s: the kinds: %q", name, kinds)
				}
				s.rec("CUT_SCOPE", 4, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
				s.want(name+", the fix followed", ConvStateResolved)
			}
		}
	}
}

// A revert may write the bytes of the earlier pass in the other form. It counts when it was made, and the same bytes of another file
// are no earlier pass's.
func TestConvStateFormsRevertBack(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, first, after string
		now                string // the story on disk
		state, says        string
	}{
		{"p1 a list, made", convFormSha("7-1-a", convFormOne), convFormSha("", convFormOne), convFormOne, ConvStateResolved, ""},
		{"p1 a list, not made", convFormSha("7-1-a", convFormOne), convFormSha("", convFormOne), convFormWas, ConvStateDivergent, "is the sha of no pass before x-adversarial-p2.md"},
		{"p1 a bare sha, made", convFormSha("", convFormOne), convFormSha("7-1-a", convFormOne), convFormOne, ConvStateResolved, ""},
		{"p1 a bare sha, not made", convFormSha("", convFormOne), convFormSha("7-1-a", convFormOne), convFormWas, ConvStateDivergent, "is the sha of no pass before x-adversarial-p2.md"},
		{"the same bytes of another file", convFormSha("7-2-b", convFormOne), convFormSha("", convFormOne), convFormOne, ConvStateDivergent, "is the sha of no pass before x-adversarial-p2.md"},
		{"other bytes", convFormSha("7-1-a", convFormTwo), convFormSha("", convFormOne), convFormOne, ConvStateDivergent, "is the sha of no pass before x-adversarial-p2.md"},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), c.now)
		s.put(at("7-2-b.md"), convFormOne)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+c.first)
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormWas))
		s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+convFormSha("7-1-a", convFormWas), "artifact_sha_after: "+c.after)
		if r := s.want(c.name, c.state); !strings.Contains(r.Values[ConvValueFix]+s.c.Stderr(), c.says) {
			t.Errorf("%s: %+v\n%s", c.name, r, s.c.Stderr())
		}
	}

	// A story that p2 added is still there, so the restore is not made, and the text answers: first the sha as p1 writes it, then the removal.
	s, rel, at := convFormScene(t)
	s.approves(2)
	s.put(at("7-1-a.md"), convFormOne)
	s.put(at("7-2-b.md"), convFormTwo)
	art, both := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas)+" "+convFormSha("7-2-b", convFormTwo)
	s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
	s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+both)
	s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+both, "artifact_sha_after: "+convFormSha("", convFormOne))
	s.want("a story added since", ConvStateDivergent)
	s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+both, "artifact_sha_after: "+convFormSha("7-1-a", convFormOne))
	if fix := s.want("a story added since, the sha as p1 writes it", ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "leaves out 7-2-b") || !strings.Contains(fix, ". Fix: "+convMadeRevert) {
		t.Errorf("a story added since: %s", fix)
	}
	if err := os.Remove(at("7-2-b.md")); err != nil {
		t.Fatal(err)
	}
	s.want("the added story removed", ConvStateResolved)

	// Two earlier passes reviewed that sha in two files: the one that the record names is meant.
	s, rel, at = convFormScene(t)
	s.approves(3)
	s.put(at("7-1-a.md"), convFormOne)
	s.put(at("7-2-b.md"), convFormOne)
	art = "artifact: " + rel + "/7-1-a.md"
	s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
	s.pass(2, convVerdictNotMet, 2, 0, "", "artifact: "+rel+"/7-2-b.md", "artifact_sha: "+convFormSha("", convFormOne))
	s.pass(3, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormWas))
	s.rec("REVERT_REPAIR", 3, "a", "b", art, "artifact_sha_before: "+convFormSha("7-1-a", convFormWas), "artifact_sha_after: "+convFormSha("", convFormOne))
	s.want("two files, and the record names the one of p1", ConvStateResolved)
}

// The earlier pass that a revert goes back to is found wherever it stands, and the order in which a list names its files decides nothing.
func TestConvStateFormsRevertBackWhere(t *testing.T) {
	basetest.Beside(t)
	a, b := convFormSha("7-1-a", convFormOne), convFormSha("7-2-b", convFormTwo)
	for _, c := range []struct {
		name, second, after string
		now                 string // the first story on disk
		state               string
	}{
		{"to p2 in the other form", a, convFormSha("", convFormOne), convFormOne, ConvStateResolved},
		{"to p2 in the other form, not made", a, convFormSha("", convFormOne), convFormWas, ConvStateDivergent},
		{"two stories, the bare one first", a + " " + b, "-@" + convFormSha("", convFormOne) + " " + b, convFormOne, ConvStateResolved},
		{"two stories, the bare one second", b + " " + a, "-@" + convFormSha("", convFormOne) + " " + b, convFormOne, ConvStateResolved},
		{"two stories, the bare one second, not made", b + " " + a, "-@" + convFormSha("", convFormOne) + " " + b, convFormWas, ConvStateDivergent},
	} {
		s, rel, at := convFormScene(t)
		s.approves(3)
		s.put(at("7-1-a.md"), c.now)
		s.put(at("7-2-b.md"), convFormTwo)
		art, was := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas)
		if strings.Contains(c.second, "7-2-b") {
			was += " " + b
		} else if err := os.Remove(at("7-2-b.md")); err != nil {
			t.Fatal(err)
		}
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", "# one\nother bytes\n"))
		s.pass(2, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+c.second)
		s.pass(3, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
		s.rec("REVERT_REPAIR", 3, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+c.after)
		s.want(c.name, c.state)
	}
}

// A revert for an earlier pass that the next one declares, its after sha in another form than p1 writes: back to the bytes the resolved pass
// itself reviewed nothing was restored, and it is refused. Back to other bytes that p1 reviewed it stands, where the values are known to be of
// one file: where p2 is bare and names no artifact its file is not known, and the revert is refused as it always was.
func TestConvStateFormsRevertEarlier(t *testing.T) {
	basetest.Beside(t)
	const refused = "is the sha of no pass before x-adversarial-p2.md"
	for _, c := range []struct{ first, stop, next string }{{"", "", "7-1-a"}, {"", "7-1-a", "7-1-a"}, {"7-1-a", "", ""}, {"7-1-a", "7-1-a", ""}} { // the stems
		for _, v := range []struct {
			names string // who names the artifact beside p1 and p3
			back  string // what p1 and p3 reviewed
		}{{"p2 and the record", convFormOne}, {"p2 and the record", convFormWas}, {"the record", convFormOne}, {"the record", convFormWas}, {"none", convFormWas}} {
			s, rel, at := convFormScene(t)
			s.approves(2)
			s.put(at("7-1-a.md"), v.back)
			art, before, after := "artifact: "+rel+"/7-1-a.md", convFormSha(c.stop, convFormWas), convFormSha(c.next, v.back)
			stop, rec := []string{"artifact_sha: " + before}, []string{"artifact_sha_before: " + before, "artifact_sha_after: " + after}
			if v.names == "p2 and the record" {
				stop = append(stop, art)
			}
			if v.names != "none" {
				rec = append(rec, art)
			}
			s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha(c.first, v.back))
			s.pass(2, convVerdictDivergent, 2, 0, "", stop...)
			s.pass(3, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+after, "resolves_divergence: x-resolution-p2.md")
			s.rec("REVERT_REPAIR", 2, "a", "b", rec...)
			name := fmt.Sprintf("stems %q %q %q, named by %s, back to %d bytes", c.first, c.stop, c.next, v.names, len(v.back))
			if v.back == convFormOne && (v.names == "p2 and the record" || c.stop != "") {
				s.want(name, ConvStateContinue)
				continue
			}
			if r := s.want(name, ConvStateDivergent); !strings.Contains(fmt.Sprint(r.Findings), refused) {
				t.Errorf("%s: %+v", name, r.Findings)
			}
			if v.names == "none" {
				if err := os.Remove(s.passAt(3)); err != nil {
					t.Fatal(err)
				}
				if s.want(name+", the last pass", ConvStateDivergent); !strings.Contains(s.c.Stderr(), refused) {
					t.Errorf("%s, the last pass: %s", name, s.c.Stderr())
				}
			}
		}
	}

	// What the revert starts from is told by p2 itself. Where it names no sha the record is refused as it always was, whatever it says itself.
	for _, c := range []struct{ stop, before, state string }{{convFormSha("", convFormWas), convFormSha("", convFormWas), ConvStateContinue},
		{"", convFormSha("", convFormWas), ConvStateDivergent}, {"", convSceneSha("a"), ConvStateDivergent}, {"", "", ConvStateDivergent}} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), convFormOne)
		art, after := "artifact: "+rel+"/7-1-a.md", convFormSha("", convFormOne)
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
		stop := []string{art}
		if c.stop != "" {
			stop = append(stop, "artifact_sha: "+c.stop)
		}
		s.pass(2, convVerdictDivergent, 2, 0, "", stop...)
		s.pass(3, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+after, "resolves_divergence: x-resolution-p2.md")
		s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: "+after)
		name := fmt.Sprintf("p2 names the sha %.9q, the record %.9q", c.stop, c.before)
		if r := s.want(name, c.state); c.stop == "" && !strings.Contains(fmt.Sprint(r.Findings), refused) {
			t.Errorf("%s: %+v", name, r.Findings)
		}
	}
}

// Where the stories directory cannot be known, no list is known by its files, and the text answers as it always did (BL-1622).
func TestConvBytesUnread(t *testing.T) {
	basetest.Beside(t)
	bare, listed := convFormSha("", convFormWas), convFormSha("7-1-a", convFormWas)
	for _, c := range []struct {
		name, kind, before, after string
		dir, closed               bool
		state                     string
		exit                      int
	}{
		{"a change in two forms", "CHANGE_APPROACH", bare, listed, false, false, ConvStateContinue, 0},
		{"a change in two forms, closed", "CHANGE_APPROACH", bare, listed, false, true, ConvStateConverged, 0},
		{"a change in one form", "CHANGE_APPROACH", bare, bare, false, false, ConvStateDivergent, 1},
		{"a change to another sha", "CHANGE_APPROACH", bare, convFormSha("7-1-a", convFormOne), false, false, ConvStateContinue, 0},
		{"a change in two forms, under a directory", "CHANGE_APPROACH", convFormSha("7-9-gone", convFormWas), convFormSha("7-9-gone.md", convFormWas), true, false, ConvStateContinue, 0},
		{"a revert in the other form", "REVERT_REPAIR", bare, convFormSha("7-1-a", convFormOne), false, false, ConvStateDivergent, 1},
		{"a revert as p1 writes it", "REVERT_REPAIR", bare, convFormSha("", convFormOne), false, false, ConvStateContinue, 0},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		if err := os.Remove(s.w.Root + "/" + schema); err != nil {
			t.Fatal(err)
		}
		s.put(at("7-1-a.md"), convFormOne)
		art := "artifact: " + rel + "/7-1-a.md"
		if c.dir {
			art = "artifact: " + rel
		}
		verdict, crit := convVerdictNotMet, 1
		if c.closed {
			verdict, crit = convVerdictMet, 0
		}
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("", convFormOne))
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.before)
		s.pass(3, verdict, crit, 0, "", art, "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p2.md")
		s.rec(c.kind, 2, "a", "b", art, "artifact_sha_before: "+c.before, "artifact_sha_after: "+c.after)
		if r := s.state(); r.Exit != c.exit || r.Values[ConvValueState] != c.state {
			t.Errorf("%s: state %q exit %d, want %q exit %d\n%s", c.name, r.Values[ConvValueState], r.Exit, c.state, c.exit, s.c.Stderr())
		}
	}
	// The kinds too, of the last pass and of the file on disk.
	for _, c := range []struct {
		first, last string
		runnable    bool
	}{{bare, listed, true}, {listed, bare, true}, {bare, bare, false}, {listed, convFormSha("", convFormOne), true}} {
		s, rel, at := convFormScene(t)
		schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		if err := os.Remove(s.w.Root + "/" + schema); err != nil {
			t.Fatal(err)
		}
		now := convFormWas
		if c.last == convFormSha("", convFormOne) {
			now = convFormOne
		}
		s.put(at("7-1-a.md"), now)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+c.first)
		s.pass(2, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+c.last)
		if kinds := ConvergeKinds(s.w, s.args()).Values[ConvValueKinds]; kinds == "" || strings.Contains(kinds, "REVERT_REPAIR\tRUNNABLE") != c.runnable {
			t.Errorf("the kinds, %.9s and %.9s: %q, want runnable %v", c.first, c.last, kinds, c.runnable)
		}
	}
}

// A bare after sha is of the file that the record's own artifact: names. Where the pass that declares the record read another file the record does
// not stand.
func TestConvBytesDeclarer(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, kind, first, stop, after, art string // art: the artifact: of p3
		state                               string
		art1                                string // the artifact: of p1, "" for the first story
	}{
		{"a revert, the same story", "REVERT_REPAIR", convFormSha("7-1-a", convFormOne), convFormSha("7-1-a", convFormWas), convFormSha("", convFormOne), "7-1-a.md", ConvStateContinue, ""},
		{"a revert that leaves the story added since where it is", "REVERT_REPAIR", convFormSha("7-1-a", convFormOne), convFormSha("7-1-a", convFormWas) + " " + convFormSha("7-3-c", convFormOne), convFormSha("", convFormOne), "7-1-a.md", ConvStateDivergent, ""},
		{"a revert as p1 writes it that leaves the story added since where it is", "REVERT_REPAIR", convFormSha("7-1-a", convFormOne), convFormSha("7-1-a", convFormOne) + " " + convFormSha("7-3-c", convFormOne), convFormSha("7-1-a", convFormOne), "7-1-a.md", ConvStateContinue, ""},
		{"a revert of another story", "REVERT_REPAIR", convFormSha("7-1-a", convFormOne), convFormSha("7-3-c", convFormOne), convFormSha("", convFormOne), "7-1-a.md", ConvStateDivergent, ""},
		{"a revert, another story", "REVERT_REPAIR", convFormSha("7-1-a", convFormOne), convFormSha("7-1-a", convFormWas), convFormSha("", convFormOne), "7-3-c.md", ConvStateDivergent, ""},
		{"no change, the same story", "CHANGE_APPROACH", convFormSha("7-1-a", convFormOne), convFormSha("7-1-a", convFormWas), convFormSha("", convFormWas), "7-1-a.md", ConvStateDivergent, ""},
		{"no change, and p3 read another story", "CHANGE_APPROACH", convFormSha("7-1-a", convFormOne), convFormSha("7-1-a", convFormWas), convFormSha("", convFormWas), "7-3-c.md", ConvStateDivergent, ""},
		{"a change, and p3 read another story", "CHANGE_APPROACH", convFormSha("7-1-a", convFormOne), convFormSha("7-1-a", convFormWas), convFormSha("", convFormOne), "7-3-c.md", ConvStateDivergent, ""},
		{"a change, and p3 read it", "CHANGE_APPROACH", convFormSha("7-1-a", convFormOne), convFormSha("7-1-a", convFormWas), convFormSha("", convFormOne), "7-1-a.md", ConvStateContinue, ""},
		{"a revert to a sha that p1 reviewed for another story", "REVERT_REPAIR", convFormSha("", convFormOne), convFormSha("7-1-a", convFormWas), convFormSha("", convFormOne), "7-1-a.md", ConvStateDivergent, "7-3-c.md"},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), convFormWas)
		s.put(at("7-3-c.md"), convFormOne)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictNotMet, 2, 0, "", "artifact: "+rel+"/"+cmp.Or(c.art1, "7-1-a.md"), "artifact_sha: "+c.first)
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+c.stop)
		s.pass(3, convVerdictNotMet, 1, 0, "", "artifact: "+rel+"/"+c.art, "artifact_sha: "+c.after, "resolves_divergence: x-resolution-p2.md")
		s.rec(c.kind, 2, "a", "b", art, "artifact_sha_before: "+c.stop, "artifact_sha_after: "+c.after)
		r := s.want(c.name, c.state)
		if c.art1 == "" {
			continue
		}
		// The refusal names both files, and its fix, followed once, lifts the stop: the later pass read what the record says.
		said := fmt.Sprint(r.Findings)
		for _, want := range []string{"its `artifact:` line and artifact_sha_after name ", "/7-1-a.md, and the passes before x-adversarial-p2.md that hold that sha reviewed it of ", "/" + c.art1 + ". ", "Fix: resolve it again in that record as another kind"} {
			if !strings.Contains(said, want) {
				t.Errorf("%s: no %q in %s", c.name, want, said)
			}
		}
		s.rec("CHANGE_APPROACH", 2, "a", "b", art, "artifact_sha_before: "+c.stop, "artifact_sha_after: "+c.after)
		s.want(c.name+", the fix followed", ConvStateContinue)
	}
}

// A record that is not known through is judged by the text, in a converged series and in an open one: one with a field still to be filled in, and
// one of a file that cannot be looked for.
func TestConvBytesConverged(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name           string
		schema, closed bool
		more           []string
		state          string
		exit, gate     int
	}{
		{"the count to come", true, true, []string{"artifact_bytes_after: PENDING"}, ConvStateConverged, 0, 0},
		{"the count to come, the series open", true, false, []string{"artifact_bytes_after: PENDING"}, ConvStateContinue, 0, 1},
		{"no schema", false, true, nil, ConvStateConverged, 0, 0},
		{"no schema, the series open", false, false, nil, ConvStateContinue, 0, 1},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		if !c.schema {
			schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
			if err := os.Remove(s.w.Root + "/" + schema); err != nil {
				t.Fatal(err)
			}
		}
		s.put(at("7-1-a.md"), convFormOne)
		art, bare := "artifact: "+rel+"/7-1-a.md", convFormSha("", convFormOne)
		// No pass is a stop, so the record that p2 left behind is asked for by nobody but the count of the releases.
		s.pass(1, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
		s.pass(2, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+convFormSha("", convFormWas))
		verdict, crit := convVerdictNotMet, 1
		if c.closed {
			verdict, crit = convVerdictMet, 0
		}
		s.put(s.dir+"/x-repair-p2.md", "disposition: fixed\nedit: as it was\nderivation: read from the story\n")
		s.pass(3, verdict, crit, 0, "", art, "artifact_sha: "+bare)
		s.rec("REVERT_REPAIR", 2, "a", "b", append([]string{art, "artifact_sha_before: " + convFormSha("", convFormWas), "artifact_sha_after: " + bare}, c.more...)...)
		if r := s.state(); r.Values[ConvValueState] != c.state || r.Exit != c.exit {
			t.Errorf("%s: state %q exit %d, want %q exit %d\n%+v\n%s", c.name, r.Values[ConvValueState], r.Exit, c.state, c.exit, r.Findings, s.c.Stderr())
		}
		if g := Converge(s.w, s.args()); g.Exit != c.gate {
			t.Errorf("%s, the gate: exit %d, arms %q, want %d %+v", c.name, g.Exit, convSceneArms(g.Findings), c.gate, g.Findings)
		}
	}
}

// A file that cannot be looked for changes no answer.
func TestConvBytesUnreadUnneeded(t *testing.T) {
	basetest.Beside(t)
	bare, listed := convFormSha("", convFormWas), convFormSha("7-1-a", convFormWas)
	scene := func() (*convScene, string, func(string) string) {
		s, rel, at := convFormScene(t)
		schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
		if err := os.Remove(s.w.Root + "/" + schema); err != nil {
			t.Fatal(err)
		}
		return s, "artifact: " + rel + "/7-1-a.md", at
	}
	// A revert that was made: p1 tells the file, p2 in the other form could not be compared.
	s, art, at := scene()
	s.approves(3)
	s.put(at("7-1-a.md"), convFormOne)
	s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("", convFormOne))
	s.pass(2, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
	s.pass(3, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+bare)
	s.rec("REVERT_REPAIR", 3, "a", "b", art, "artifact_sha_before: "+bare, "artifact_sha_after: "+convFormSha("", convFormOne))
	s.want("a revert made", ConvStateResolved)

	// The kinds: p2 reviewed other bytes, whatever p1 did.
	for _, second := range []struct {
		text string
		want string
	}{{convFormOne, "REVERT_REPAIR\tRUNNABLE"}, {convFormWas, "REVERT_REPAIR\tRUNNABLE"}} {
		s, art, at = scene()
		s.put(at("7-1-a.md"), convFormWas)
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+listed)
		s.pass(2, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("", second.text))
		s.pass(3, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+bare)
		if kinds := ConvergeKinds(s.w, s.args()).Values[ConvValueKinds]; !strings.Contains(kinds, second.want) {
			t.Errorf("the kinds, p2 of %d bytes: %q, want %q", len(second.text), kinds, second.want)
		}
	}

	// A change that its authorization does not carry is refused, and one that it carries is taken.
	for _, c := range []struct {
		approved bool
		state    string
		exit     int
	}{{false, ConvStateDivergent, 1}, {true, ConvStateResolved, 0}} {
		s, art, at = scene()
		if s.approves(1); c.approved {
			s.approves(2)
		}
		s.put(at("7-1-a.md"), convFormWas)
		s.pass(1, convVerdictNotMet, 2, 0, "a")
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+bare)
		s.rec("CHANGE_APPROACH", 2, "a", "b", art, "artifact_sha_before: "+bare, "artifact_sha_after: "+listed)
		if r := s.state(); r.Values[ConvValueState] != c.state || r.Exit != c.exit {
			t.Errorf("a change, approved %v: state %q exit %d, want %q exit %d\n%s", c.approved, r.Values[ConvValueState], r.Exit, c.state, c.exit, s.c.Stderr())
		}
	}

	// The stop stands whatever the later pass read, so its way out goes by the text.
	s, art, at = scene()
	s.put(at("7-1-a.md"), convFormWas)
	s.pass(1, convVerdictNotMet, 2, 0, "a")
	s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+bare)
	s.pass(3, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+listed)
	if r := s.want("a later pass in the other form", ConvStateDivergent); r.Values[ConvValueWay] != ConvWayWrite {
		t.Errorf("a later pass in the other form: way %q", r.Values[ConvValueWay])
	}
}

// One sha that two files of the same bytes share, in a revert that names one of them. Where the pass it goes back to lists the sha under that
// file's stem the record stands, for the last pass and for an earlier one. Where that pass is bare the text takes the other file: the record is
// refused for the last pass and where the next pass lists the story, in whichever form the record gives the sha, and stands where the next
// pass is bare too, for the texts are then equal (BL-1622, item 13).
func TestConvRevertSharedSha(t *testing.T) {
	basetest.Beside(t)
	bare, listed := convFormSha("", convFormOne), convFormSha("7-1-a", convFormOne)
	for _, c := range []struct {
		name, second, after, fourth string // what p2 reviewed of the first story, the record's after sha, and p4, "" for none
		state                       string
	}{
		{"p2 lists it, the last pass", listed, bare, "", ConvStateResolved},
		{"p2 lists it, p4 lists it", listed, bare, listed, ConvStateContinue},
		{"p2 is bare, the last pass", bare, bare, "", ConvStateUnfilled},
		{"p2 is bare, p4 lists it", bare, bare, listed, ConvStateUnfilled},
		{"p2 is bare, p4 is bare", bare, bare, bare, ConvStateContinue},
		{"the record lists it, p2 is bare, the last pass", bare, listed, "", ConvStateDivergent},
		{"the record lists it, p2 is bare, p4 lists it", bare, listed, listed, ConvStateDivergent},
		{"the record lists it, p2 is bare, p4 is bare", bare, listed, bare, ConvStateContinue},
	} {
		s, rel, at := convFormScene(t)
		s.approves(3)
		s.put(at("7-1-a.md"), convFormOne)
		s.put(at("7-3-c.md"), convFormOne)
		art, stop := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas)
		s.pass(1, convVerdictNotMet, 2, 0, "", "artifact: "+rel+"/7-3-c.md", "artifact_sha: "+bare)
		s.pass(2, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+c.second)
		s.pass(3, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+stop)
		if c.fourth != "" {
			s.pass(4, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.fourth, "resolves_divergence: x-resolution-p3.md")
		}
		s.rec("REVERT_REPAIR", 3, "a", "b", art, "artifact_sha_before: "+stop, "artifact_sha_after: "+c.after)
		r := s.want(c.name, c.state)
		if said := fmt.Sprint(r.Findings) + s.c.Stderr(); c.state == ConvStateDivergent && !strings.Contains(said, "artifact_sha_after="+convShaKey(listed)+" is the sha of no pass before x-adversarial-p3.md") {
			t.Errorf("%s: the refusal is not about the sha that the record gives: %s", c.name, said)
		}
	}
}

// A revert in the other form that no later pass declares counts where the next pass read the text back, and where that pass read other bytes the
// text refuses it: it is no release, so it takes no series over the ceiling, alone or as a draft beside the record that is declared.
func TestConvRevertUndeclared(t *testing.T) {
	basetest.Beside(t)
	const other, before = "# one\nthe first story, written anew\n", "is the sha of no pass before x-adversarial-p2.md"
	for _, c := range []struct {
		name, third, ceiling, state string // third is what p3 reviewed, "" where it names no sha
		draft                       bool   // the revert is a draft, and p3 declares a record of a change
		releases                    int
	}{
		{"p3 read other bytes", other, "", ConvStateDivergent, false, 0},
		{"p3 read other bytes, past the ceiling", other, "0", ConvStateDivergent, false, 0},
		{"p3 read the text back", convFormOne, "", ConvStateDivergent, false, 1},
		{"p3 names no sha", "", "", ConvStateDivergent, false, 0},
		{"p3 names no sha, past the ceiling", "", "0", ConvStateDivergent, false, 0},
		{"a draft", other, "", ConvStateContinue, true, 1},
		{"a draft, at the ceiling", other, "1", ConvStateContinue, true, 1},
		{"a draft, the record past the ceiling", other, "0", ConvStateCeiling, true, 1},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		if c.ceiling != "" {
			s.c.SetEnv(ConvReleaseCeilingEnv, c.ceiling)
		}
		s.put(at("7-1-a.md"), c.third)
		art, was, now := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas), convFormSha("7-1-a", c.third)
		third, revert := []string{art}, s.recAt(2)
		if c.third != "" {
			third = append(third, "artifact_sha: "+now)
		}
		if c.draft {
			revert = s.dir + "/x-resolution-p2-draft.md"
			third = append(third, "resolves_divergence: x-resolution-p2.md")
			s.rec("CHANGE_APPROACH", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+now)
		}
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
		s.pass(3, convVerdictNotMet, 1, 0, "", third...)
		s.put(revert, convSceneRecord("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+convFormSha("", convFormOne)))
		r, g := s.want(c.name, c.state), s.gate()
		if g.core.Releases != c.releases {
			t.Errorf("%s: %d releases, want %d", c.name, g.core.Releases, c.releases)
		}
		a, err := g.convRecordValid(revert, 1)
		if refused := strings.Contains(a.Why, before); err != nil || a.OK != (c.third == convFormOne) || refused == a.OK {
			t.Errorf("%s: the revert is answered ok=%v %q %v", c.name, a.OK, a.Why, err)
		}
		if said := fmt.Sprint(r.Values, r.Findings); strings.Contains(said, "reviewed "+convShaKey(now)) {
			t.Errorf("%s: %s", c.name, said)
		}
	}
}

// The revert is asked about in the earlier pass's form, and where it does not stand so nothing of that question is left: with no transcript to
// read, a record refused for its sha was never held against one, and one that stands is named as not verified.
func TestConvRevertAttemptLeavesNothing(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, disk, state string
		named             bool
	}{
		{"not made", convFormWas, ConvStateDivergent, false},
		{"made", convFormOne, ConvStateResolved, true},
	} {
		s, rel, at := convFormScene(t)
		s.put(at("7-1-a.md"), c.disk)
		art, was := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas)
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
		s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+convFormSha("", convFormOne))
		want := map[string]string{ConvValueState: c.state, ConvValuePass: s.passAt(2)}
		if c.named {
			want[ConvValueUnverifiable] = s.recAt(2) + "\t" + convNoCorpus
		}
		r := s.want(c.name, c.state)
		if fmt.Sprint(r.Values) != fmt.Sprint(want) {
			t.Errorf("%s: %q, want %q", c.name, r.Values, want)
		}
		if said := s.c.Stderr(); strings.Contains(said, "NOT VERIFIED") != c.named {
			t.Errorf("%s: %s", c.name, said)
		}
	}
}

// A record reached through `..` after a link has two readings, which a run notes when it looks for the record's project. A revert refused for its
// sha is never looked up, so the attempt in the other form leaves no note of it; one in the earlier pass's own form is, and does.
func TestConvRevertAttemptReading(t *testing.T) {
	basetest.Beside(t)
	s, rel, at := convFormScene(t)
	s.approves(2)
	s.put(at("7-1-a.md"), convFormWas)
	art, was := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas)
	s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
	s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
	// As text the directory is records, and the system opens far/records.
	s.put(s.w.Root+"/records/keep", "")
	s.put(s.w.Root+"/far/in/keep", "")
	if err := os.Symlink(s.w.Root+"/far/in", s.w.Root+"/link"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, after string
		two         bool
	}{
		{"the other form", convFormSha("", convFormOne), false},
		{"the earlier pass's form", convFormSha("7-1-a", convFormOne), true},
	} {
		s.put(s.w.Root+"/far/records/x-resolution-p2.md", convSceneRecord("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+c.after))
		r := s.gate()
		r.reading, r.two = convReadOne, false
		a, err := r.convRecordValid(s.w.Root+"/link/../records/x-resolution-p2.md", 1)
		if r.two != c.two || (err != nil) != c.two || a.OK || !c.two && !strings.Contains(a.Why, "is the sha of no pass before x-adversarial-p2.md") {
			t.Errorf("%s: two readings noted %v, %+v, %v", c.name, r.two, a, err)
		}
	}
}

// A next pass that gives the sha of another file shows nothing of the one that the revert names, though the two hold the same bytes.
func TestConvRevertUndeclaredElsewhere(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, read string // the story that p3 reviewed
		releases   int
	}{
		{"p3 read another story of the same bytes", "7-3-c", 0},
		{"p3 read the story itself", "7-1-a", 1},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.put(at("7-1-a.md"), convFormOne)
		s.put(at("7-3-c.md"), convFormOne)
		art, bare, was := "artifact: "+rel+"/7-1-a.md", convFormSha("", convFormOne), convFormSha("7-1-a", convFormWas)
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+bare)
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
		s.pass(3, convVerdictNotMet, 1, 0, "", "artifact: "+rel+"/"+c.read+".md", "artifact_sha: "+bare)
		s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+convFormSha("7-1-a", convFormOne))
		s.want(c.name, ConvStateDivergent)
		g := s.gate()
		a, err := g.convRecordValid(s.recAt(2), 1)
		if refused := strings.Contains(a.Why, "is the sha of no pass before x-adversarial-p2.md"); err != nil || g.core.Releases != c.releases || a.OK != (c.releases == 1) || refused == a.OK {
			t.Errorf("%s: %d releases, want %d; the revert is answered ok=%v %q %v", c.name, g.core.Releases, c.releases, a.OK, a.Why, err)
		}
	}
}

// A series over the ceiling on a record that no bytes can check goes on where a draft for the same pass, with a file name that sorts before that
// record's, is a restore that was made, whichever form the draft gives the sha in. Where the text is not back, or the name sorts after, the stop
// stands.
func TestConvRevertDraftCeiling(t *testing.T) {
	basetest.Beside(t)
	const other = "# one\nthe first story, written anew\n"
	for _, c := range []struct{ name, draft, after, third, state string }{
		{"the earlier pass's form", "p2-draft", convFormSha("7-1-a", convFormOne), convFormOne, ConvStateContinue},
		{"the other form", "p2-draft", convFormSha("", convFormOne), convFormOne, ConvStateContinue},
		{"the earlier pass's form, the text not back", "p2-draft", convFormSha("7-1-a", convFormOne), other, ConvStateCeiling},
		{"the other form, the text not back", "p2-draft", convFormSha("", convFormOne), other, ConvStateCeiling},
		{"the earlier pass's form, a later name", "p2b", convFormSha("7-1-a", convFormOne), convFormOne, ConvStateCeiling},
		{"the other form, a later name", "p2b", convFormSha("", convFormOne), convFormOne, ConvStateCeiling},
	} {
		s, rel, at := convFormScene(t)
		s.approves(2)
		s.c.SetEnv(ConvReleaseCeilingEnv, "0")
		s.put(at("7-1-a.md"), c.third)
		art, was, now := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas), convFormSha("7-1-a", c.third)
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
		s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
		s.pass(3, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+now, "resolves_divergence: x-resolution-p2.md")
		s.rec("CHANGE_APPROACH", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+now)
		s.put(s.dir+"/x-resolution-"+c.draft+".md", convSceneRecord("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+c.after))
		s.want(c.name, c.state)
	}
}

// A sha that two earlier passes give, each of another file: what the next pass read is held against the oldest pass of that text, so a record that
// no pass declares is not taken on the earlier pass's form. Where a later pass writes the record's own form for its own file the text stays.
func TestConvRevertSharedShaUndeclared(t *testing.T) {
	basetest.Beside(t)
	bare, listed := convFormSha("", convFormOne), convFormSha("7-1-a", convFormOne)
	for _, c := range []struct {
		name, third, after, fifth string // p3 after p1 over 7-3-c and p2 over 7-1-a, both bare; the record's sha; p5, "" for none
		state                     string
		releases                  int
	}{
		{"p5 lists it", "", listed, listed, ConvStateDivergent, 0},
		{"p2 as the record writes it, p3 lists it", listed, bare, "", ConvStateUnfilled, 1},
	} {
		s, rel, at := convFormScene(t)
		s.approves(4)
		s.put(at("7-1-a.md"), convFormOne)
		s.put(at("7-3-c.md"), convFormOne)
		art, stop := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas)
		s.pass(1, convVerdictNotMet, 2, 0, "", "artifact: "+rel+"/7-3-c.md", "artifact_sha: "+bare)
		s.pass(2, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+bare)
		s.pass(3, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+cmp.Or(c.third, stop))
		s.pass(4, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+stop)
		if c.fifth != "" {
			s.pass(5, convVerdictNotMet, 1, 0, "", art, "artifact_sha: "+c.fifth)
		}
		s.rec("REVERT_REPAIR", 4, "a", "b", art, "artifact_sha_before: "+stop, "artifact_sha_after: "+c.after)
		r := s.want(c.name, c.state)
		if got := s.gate().core.Releases; got != c.releases {
			t.Errorf("%s: %d releases, want %d: %v", c.name, got, c.releases, r.Values)
		}
	}
}

// A revert for the last pass that leaves out a story the resolved pass reviewed is answered by what is on disk, not as a record of no change.
func TestConvRevertLeavesUntouched(t *testing.T) {
	basetest.Beside(t)
	s, rel, at := convFormScene(t)
	s.approves(2)
	s.put(at("7-1-a.md"), convFormOne)
	s.put(at("7-2-b.md"), convFormTwo)
	art, one := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormOne)
	s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+one)
	s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+one+" "+convFormSha("7-2-b", convFormTwo))
	s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+one+" "+convFormSha("7-2-b", convFormTwo), "artifact_sha_after: "+one)
	if fix := s.want("the added story is there", ConvStateUnfilled).Values[ConvValueFix]; !strings.Contains(fix, "leaves out 7-2-b") {
		t.Errorf("the fix: %s", fix)
	}
	if err := os.Remove(at("7-2-b.md")); err != nil {
		t.Fatal(err)
	}
	s.want("the added story removed", ConvStateResolved)
}

// The projects in which a pass may owe its artifact_sha, by when the release that asks for it was installed: before every pass of a scene,
// at the hour of pass 2, after pass 3, and never, with an older release there. Each history also holds the plan as convMadeOne, and the two
// files of a requirements subject.
const (
	convNamedSpec  = record.OutputName + "/specs/s7/spec-x/SPEC.md"
	convNamedPrd   = record.OutputName + "/planning-artifacts/prd.md"
	convNamedStart = "2026-04-01T00:00:00Z"
	convNamedAtTwo = "2026-05-01T02:00:00Z"
	convNamedAfter = "2026-05-01T04:00:00Z" // after pass 3

	convNamedCapped = "capped" // convNamedStart, and the rule that caps a series at pass 3
)

var convNamedHistories = func() map[string]*basetest.Prepared {
	made := map[string]*basetest.Prepared{}
	for _, at := range []string{convNamedStart, convNamedAtTwo, convNamedAfter, "", convNamedCapped} {
		made[at] = basetest.Prepare(func(m *basetest.Making) error {
			at := at
			if at == convNamedCapped {
				at = convNamedStart
				if err := convPreparedCommit(m.World, at, convEraRulebook, "rule: "+ConvEraToken+" caps.\n", "the rule"); err != nil {
					return err
				}
			}
			for path, text := range map[string]string{convMadeArt: convMadeOne, convNamedSpec: "# spec\n", convNamedPrd: "# prd\n"} {
				if err := convPreparedCommit(m.World, convKDay1, path, text, "the plan"); err != nil {
					return err
				}
			}
			if err := convPreparedCommit(m.World, convKDay1, convKVersionFile, "version: 0.1000.0\n", "install"); err != nil || at == "" {
				return err
			}
			return convPreparedCommit(m.World, at, convKVersionFile, "version: "+convKNamedRelease+"\n", "install")
		}, basetest.Installed())
	}
	return made
}()

func convNamedScene(t *testing.T, installed string) *convScene {
	t.Helper()
	w, c, _ := convNamedHistories[installed].Copy(t)
	s := convSceneOver(t, w, c)
	s.approves(1, 2, 3)
	return s
}

// bare writes a pass that names no artifact_sha.
func (s *convScene) bare(n int, verdict string, crit int, more ...string) {
	s.t.Helper()
	s.pass(n, verdict, crit, 0, "", append([]string{"artifact: " + convMadeArt}, more...)...)
}

// bareAt is a hard block at pass n, invoked at a time, that names no artifact_sha.
func (s *convScene) bareAt(n int, at string, more ...string) {
	s.t.Helper()
	s.put(s.passAt(n), string(convCoreBlock(append([]string{"verdict: " + convVerdictDivergent, "findings_critical: 2", "findings_major: 0", "invoked_at: " + at, "artifact: " + convMadeArt}, more...)...)))
}

// asks runs the three verbs, holds the state to state and the gate's arms to arms, and gives all that they answered and printed. Each verb by
// itself names a pass that owes its sha, and one that cannot be dated, or none does; the kinds verb beside its rows, not in them. The gate is asked without the arms that are its alone.
func (s *convScene) asks(name, state, arms string) string {
	s.t.Helper()
	var all []string
	for _, verb := range []func() string{
		func() string { r := s.want(name, state); return fmt.Sprint(r.Values, r.Findings) },
		func() string {
			g := s.gate()
			if got := convSceneArms(g.findings); got != arms {
				s.t.Errorf("%s: the gate's arms %q, want %q\n%+v", name, got, arms, g.findings)
			}
			return fmt.Sprint(g.unjudged, g.findings)
		},
		func() string {
			k := ConvergeKinds(s.w, s.args())
			if rows := k.Values[ConvValueKinds]; k.Exit != 0 || !strings.Contains(rows, "CUT_SCOPE\tRUNNABLE") || strings.Contains(rows, convNamedAny) {
				s.t.Errorf("%s: the kinds: %+v", name, k)
			}
			return fmt.Sprint(k.Values, k.Findings)
		},
	} {
		before, beforeErr := len(s.c.Stdout()), len(s.c.Stderr())
		said := verb()
		all = append(all, said+s.c.Stdout()[before:]+s.c.Stderr()[beforeErr:])
	}
	for i, said := range all {
		if strings.Contains(said, convNamedAny) != strings.Contains(all[0], convNamedAny) || strings.Contains(said, "NOT JUDGED") != strings.Contains(all[0], "NOT JUDGED") {
			s.t.Errorf("%s: verb %d of state, gate and kinds does not say what the state verb says: %s", name, i, said)
		}
	}
	return strings.Join(all, "\n")
}

// convNamedSays is how the finding opens for pass n.
func convNamedSays(n int) string {
	return fmt.Sprintf("x-adversarial-p%d.md names no `artifact_sha`, and it was invoked (", n)
}

const convNamedAny = "names no `artifact_sha`, and it was invoked ("

// A record rests on a pass that names no artifact_sha: each place that passed over the comparison says so now, names that pass, and
// gives the fix. Beside each stands the same series with the sha named.
func TestConvNamed(t *testing.T) {
	basetest.Beside(t)
	madeUp := "artifact_sha_before: " + convSceneSha("e")
	for _, c := range []struct {
		name        string
		installed   string
		scene       func(s *convScene)
		state, arms string
		names       int // the pass the finding names, 0 for no finding
		releases    int
	}{
		{"the last pass, a made-up before sha", convNamedStart, func(s *convScene) {
			s.bare(1, convVerdictDivergent, 2)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo, madeUp)
		}, ConvStateUnfilled, "f", 1, 1},
		{"its sha named, a made-up before sha", convNamedStart, func(s *convScene) {
			s.madePass(1, convVerdictDivergent, 2, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo, madeUp)
		}, ConvStateDivergent, "", 0, 0},
		{"its sha named, a true record", convNamedStart, func(s *convScene) {
			s.madePass(1, convVerdictDivergent, 2, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
		}, ConvStateResolved, "", 0, 1},
		{"the last pass, a true before sha and no cut", convNamedStart, func(s *convScene) {
			s.bare(1, convVerdictDivergent, 2)
			s.madeRec("CUT_SCOPE", 1, convMadeTwo, convMadeTwo, "artifact_bytes_after: 300")
		}, ConvStateUnfilled, "f", 1, 1},
		{"the same before the release: the state is that one too", "", func(s *convScene) {
			s.bare(1, convVerdictDivergent, 2)
			s.madeRec("CUT_SCOPE", 1, convMadeTwo, convMadeTwo, "artifact_bytes_after: 300")
		}, ConvStateUnfilled, "", 0, 1},
		{"an earlier pass, a made-up before sha", convNamedStart, func(s *convScene) {
			s.bare(1, convVerdictDivergent, 2)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo, madeUp)
			s.madePass(2, convVerdictMet, 0, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
		}, ConvStateUnfilled, "f", 1, 1},
		{"its sha named, an earlier pass, a made-up before sha", convNamedStart, func(s *convScene) {
			s.madePass(1, convVerdictDivergent, 2, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo, madeUp)
			s.madePass(2, convVerdictMet, 0, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
		}, ConvStateDivergent, "f", 0, 0},
		{"its sha named, an earlier pass, a true record", convNamedStart, func(s *convScene) {
			s.madePass(1, convVerdictDivergent, 2, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.madePass(2, convVerdictMet, 0, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
		}, ConvStateConverged, "", 0, 1},
		{"the next pass, which declares the record", convNamedStart, func(s *convScene) {
			s.madePass(1, convVerdictDivergent, 2, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.bare(2, convVerdictNotMet, 1, "resolves_divergence: x-resolution-p1.md")
		}, ConvStateUnfilled, "f", 2, 1},
		{"the next pass, which declares the record and is met", convNamedStart, func(s *convScene) {
			s.madePass(1, convVerdictDivergent, 2, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.bare(2, convVerdictMet, 0, "resolves_divergence: x-resolution-p1.md")
		}, ConvStateUnfilled, "f", 2, 1},
		{"the next pass names its sha and declares the record", convNamedStart, func(s *convScene) {
			s.madePass(1, convVerdictDivergent, 2, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.madePass(2, convVerdictNotMet, 1, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
		}, ConvStateContinue, "", 0, 1},
		{"the middle pass of three, invoked when the release was installed", convNamedAtTwo, func(s *convScene) {
			s.madePass(1, convVerdictNotMet, 1, convMadeOne)
			s.bareAt(2, convNamedAtTwo)
			s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
			s.madePass(3, convVerdictMet, 0, convMadeThree, "resolves_divergence: x-resolution-p2.md")
		}, ConvStateUnfilled, "f", 2, 1},
		{"the middle pass of three, invoked a second before", convNamedAtTwo, func(s *convScene) {
			s.madePass(1, convVerdictNotMet, 1, convMadeOne)
			s.bareAt(2, "2026-05-01T01:59:59Z")
			s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
			s.madePass(3, convVerdictMet, 0, convMadeThree, "resolves_divergence: x-resolution-p2.md")
		}, ConvStateConverged, "", 0, 1},
		{"a pass of before the release, a true record", convNamedAtTwo, func(s *convScene) {
			s.bare(1, convVerdictDivergent, 2)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.madePass(2, convVerdictMet, 0, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
		}, ConvStateConverged, "", 0, 1},
		{"a pass of before the release, the last one", convNamedAtTwo, func(s *convScene) {
			s.bare(1, convVerdictDivergent, 2)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
		}, ConvStateResolved, "", 0, 1},
		{"one of before the release and one that owes it", convNamedAtTwo, func(s *convScene) {
			s.bare(1, convVerdictDivergent, 2)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.bare(2, convVerdictNotMet, 1, "resolves_divergence: x-resolution-p1.md")
		}, ConvStateUnfilled, "f", 2, 1},
		{"no stop, one record, and the series met", convNamedStart, func(s *convScene) {
			s.bare(1, convVerdictNotMet, 1)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.madePass(2, convVerdictMet, 0, convMadeTwo)
		}, ConvStateConverged, "", 0, 1},
		{"no record waits", convNamedStart, func(s *convScene) {
			s.bare(1, convVerdictNotMet, 1)
			s.bare(2, convVerdictNotMet, 1)
		}, ConvStateContinue, "", 0, 0},
		{"no record waits, and the series met", convNamedStart, func(s *convScene) {
			s.bare(1, convVerdictNotMet, 1)
			s.bare(2, convVerdictMet, 0)
		}, ConvStateConverged, "", 0, 0},
	} {
		s := convNamedScene(t, c.installed)
		s.madeDisk(convMadeTwo)
		c.scene(s)
		said := s.asks(c.name, c.state, c.arms)
		if g := s.gate(); g.core.Releases != c.releases {
			t.Errorf("%s: %d releases, want %d", c.name, g.core.Releases, c.releases)
		}
		if c.names == 0 {
			if strings.Contains(said, convNamedAny) || c.installed != "" && strings.Contains(said, "NOT JUDGED") {
				t.Errorf("%s: %s", c.name, said)
			}
			continue
		}
		if !strings.Contains(said, convNamedSays(c.names)) || strings.Count(said, convNamedAny) != strings.Count(said, convNamedSays(c.names)) || !strings.Contains(said, "put into the block of "+s.passAt(c.names)) {
			t.Errorf("%s: pass %d is not the one named: %s", c.name, c.names, said)
		}
	}
}

// Past the ceiling the newest release waits on the pass after it, declared or not; and a record refused for the pass it resolves is still a
// release, so that a missing sha lifts no ceiling.
func TestConvNamedCeiling(t *testing.T) {
	basetest.Beside(t)
	first := func(s *convScene) {
		s.madePass(1, convVerdictDivergent, 2, convMadeOne)
		s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
		s.madePass(2, convVerdictNotMet, 1, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
		s.madeRec("CUT_SCOPE", 2, convMadeTwo, convMadeThree)
	}
	for _, c := range []struct {
		name      string
		installed string
		third     func(s *convScene)
		state     string
		names     int
	}{
		// `_gate-procedures.md`: a next pass that names no sha stops the series; one invoked before this was asked for is not compared.
		{"the next pass names none", convNamedStart, func(s *convScene) { s.bare(3, convVerdictNotMet, 1) }, ConvStateCeiling, 3},
		{"the next pass names none and was invoked before", convNamedAfter, func(s *convScene) { s.bare(3, convVerdictNotMet, 1) }, ConvStateContinue, 0},
		{"the next pass read the cut", convNamedStart, func(s *convScene) { s.madePass(3, convVerdictNotMet, 1, convMadeThree) }, ConvStateContinue, 0},
		{"the next pass read no cut", convNamedStart, func(s *convScene) { s.madePass(3, convVerdictNotMet, 1, convMadeTwo) }, ConvStateCeiling, 0},
		{"the next pass names none and is met", convNamedStart, func(s *convScene) { s.bare(3, convVerdictMet, 0) }, ConvStateConverged, 0},
	} {
		s := convNamedScene(t, c.installed)
		first(s)
		s.madeDisk(convMadeThree)
		s.madeKept(convSha([]byte(convMadeTwo)), convMadeTwo)
		c.third(s)
		arms := map[bool]string{true: "i"}[c.state == ConvStateCeiling]
		if said := s.asks(c.name, c.state, arms); strings.Contains(said, convNamedSays(3)) != (c.names == 3) || strings.Count(said, convNamedAny) != strings.Count(said, convNamedSays(3)) {
			t.Errorf("%s: %s", c.name, said)
		}
	}
	// p1 is no stop, and its record counts beside the one for p2, whose kind no bytes can check.
	for _, named := range []bool{true, false} {
		s := convNamedScene(t, convNamedStart)
		if named {
			s.madePass(1, convVerdictNotMet, 1, convMadeOne)
		} else {
			s.bare(1, convVerdictNotMet, 1)
		}
		s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
		s.madePass(2, convVerdictDivergent, 2, convMadeTwo)
		s.madeRec("CHANGE_APPROACH", 2, convMadeTwo, convMadeThree)
		s.madeDisk(convMadeThree)
		s.want(fmt.Sprintf("two releases, the first pass names its sha: %v", named), ConvStateCeiling)
		if g := s.gate(); g.core.Releases != 2 {
			t.Errorf("named %v: %d releases, want 2", named, g.core.Releases)
		}
	}
}

// A record that is refused for another reason keeps that reason and its text, and is a release only where it was one; the pass is told of once
// that is mended. A cut that is not shown by its quoted span for the missing sha alone has no other reason, and is still no release.
func TestConvNamedRefusedElse(t *testing.T) {
	basetest.Beside(t)
	const quoted = "scope_delta: gone is \"a line of the plan a line of the plan\""
	for _, c := range []struct {
		name        string
		more        []string
		state, says string // with p1 that owes its sha; says "" for what the pass owes
		releases    int    // the one for p2 among them
	}{
		{"nothing else", nil, ConvStateCeiling, "", 2},
		{"no scope_delta", []string{"scope_delta:"}, ConvStateResolved, "it declares CUT_SCOPE with no `scope_delta:`", 1},
		{"a blank scope_delta", []string{"scope_delta: \u00a0"}, ConvStateCeiling, "its `scope_delta:` holds nothing but blanks", 2},
		{"no options", []string{"options_presented:"}, ConvStateResolved, "a choice needs two or more", 1},
		{"words nobody said", []string{"operator_authorization: 2026-05-01T01:30:00Z | \"cut the whole of the import path\""}, ConvStateResolved, "which no operator message", 1},
		{"a cut that no count shows", []string{"artifact_bytes_after: 900", "artifact_bytes_before: 900", quoted}, ConvStateResolved, "", 1},
		{"such a cut and no options", []string{"artifact_bytes_after: 900", "artifact_bytes_before: 900", quoted, "options_presented:"}, ConvStateResolved, "a choice needs two or more", 1},
		{"a cut that quotes nothing", []string{"artifact_bytes_after: 900", "artifact_bytes_before: 900"}, ConvStateResolved, "scope_delta quotes no span", 1},
	} {
		s := convNamedScene(t, convNamedStart)
		s.bare(1, convVerdictNotMet, 1)
		s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo, c.more...)
		s.madePass(2, convVerdictDivergent, 2, convMadeTwo)
		s.madeRec("CHANGE_APPROACH", 2, convMadeTwo, convMadeThree)
		s.madeDisk(convMadeThree)
		s.want(c.name, c.state)
		g := s.gate()
		if g.core.Releases != c.releases {
			t.Errorf("%s: %d releases, want %d", c.name, g.core.Releases, c.releases)
		}
		a, err := g.convRecordValid(s.recAt(1), 0)
		if err != nil || a.OK || a.Unnamed != (c.says == "") || !strings.Contains(a.Why, convOr(c.says, convNamedSays(1))) {
			t.Errorf("%s: %+v %v", c.name, a, err)
		}
	}
}

// Two arms that stop the same last pass ask about the same record, and the gate says of it once what the pass owes: in the finding of the
// ceiling where there is one, else in one of its own.
func TestConvNamedSaidOnce(t *testing.T) {
	basetest.Beside(t)
	// Near it: two findings on one last pass that are not the same. It ran past a hard block with no record declared, and owes its own sha.
	s := convNamedScene(t, convNamedStart)
	s.madePass(1, convVerdictDivergent, 2, convMadeOne)
	s.bare(2, convVerdictDivergent, 2)
	s.madeRec("CUT_SCOPE", 2, convMadeOne, convMadeTwo)
	s.madeDisk(convMadeTwo)
	found := s.gate().findings
	if said := fmt.Sprint(found); convSceneArms(found) != "f f" || !strings.Contains(said, "this pass ran after it without declaring `resolves_divergence:`") || strings.Count(said, convNamedSays(2)) != 1 {
		t.Errorf("two findings on one pass: %+v", found)
	}
	// Two records for one last pass: the reason and the cure are the same, one line in that pass, so the second finding, which would open with
	// its own record's path, is dropped. A note names each record, and each counts.
	for ceiling, arms := range map[string]string{"2": "f", "0": "i"} {
		s := convNamedScene(t, convNamedStart)
		s.c.SetEnv(ConvReleaseCeilingEnv, ceiling)
		s.bare(1, convVerdictDivergent, 2)
		s.madeDisk(convMadeTwo)
		s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
		draft := s.dir + "/x-resolution-p1-draft.md"
		s.put(draft, convNamedRead(s, s.recAt(1)))
		before := len(s.c.Stdout())
		g := s.gate()
		said := s.c.Stdout()[before:]
		if got := convSceneArms(g.findings); got != arms || g.core.Releases != 2 || strings.Count(fmt.Sprint(g.findings), convNamedSays(1)) != 1 {
			t.Errorf("two records, ceiling %s: %q, want %q, %d releases: %+v", ceiling, got, arms, g.core.Releases, g.findings)
		}
		for _, rec := range []string{s.recAt(1), draft} {
			if strings.Count(said, "NOTE (RESOLUTION): "+rec+": "+convNamedSays(1)) != 1 {
				t.Errorf("two records, ceiling %s: no one note of %s: %s", ceiling, rec, said)
			}
		}
	}
	for _, c := range []struct {
		name, ceiling string
		crit, major   [3]int
		state, arms   string
	}{
		{"the cap alone", "1", [3]int{1, 1, 1}, [3]int{}, ConvStateUnfilled, "f"},
		{"a rise and the cap", "1", [3]int{1, 1, 2}, [3]int{}, ConvStateUnfilled, "c f"},
		{"a stall and the cap", "1", [3]int{}, [3]int{5, 5, 5}, ConvStateUnfilled, "e f"},
		{"a stall and the cap, over the ceiling", "0", [3]int{}, [3]int{5, 5, 5}, ConvStateCeiling, "e i"},
	} {
		s := convNamedScene(t, convNamedCapped)
		s.c.SetEnv(ConvReleaseCeilingEnv, c.ceiling)
		for n := 1; n <= 3; n++ {
			s.pass(n, convVerdictNotMet, c.crit[n-1], c.major[n-1], "", "artifact: "+convMadeArt)
		}
		s.madeRec("CUT_SCOPE", 3, convMadeOne, convMadeTwo)
		s.madeDisk(convMadeTwo)
		s.asks(c.name, c.state, c.arms)
		if n := strings.Count(fmt.Sprint(s.gate().findings), convNamedSays(3)); n != 1 {
			t.Errorf("%s: the gate finds it %d times", c.name, n)
		}
	}
}

// A stop that waits on the sha of a pass says so beside the state, whatever the state is, with the fix for that pass. Where something else is to be
// done first, or the sha is named, it does not.
func TestConvNamedOwes(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, ceiling string
		scene         func(s *convScene, named bool)
		state, then   string // with the sha owed, and with it named
		pass          int    // the pass that owes it
		owes          bool
		installed     string // "" for convNamedStart
	}{
		{"over the ceiling, the last pass", "0", func(s *convScene, named bool) {
			s.passNamed(1, convVerdictDivergent, 2, convMadeOne, named)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
		}, ConvStateCeiling, ConvStateResolved, 1, true, ""},
		{"over the ceiling, the pass after the newest release", "0", func(s *convScene, named bool) {
			s.madePass(1, convVerdictNotMet, 1, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.passNamed(2, convVerdictNotMet, 1, convMadeTwo, named)
		}, ConvStateCeiling, ConvStateContinue, 2, true, ""},
		{"over the ceiling, by a kind that no bytes can check", "0", func(s *convScene, named bool) {
			s.passNamed(1, convVerdictDivergent, 2, convMadeOne, named)
			s.madeRec("CHANGE_APPROACH", 1, convMadeOne, convMadeTwo)
		}, ConvStateCeiling, ConvStateCeiling, 1, false, ""},
		{"a hard block run past, its record not declared", "", func(s *convScene, named bool) {
			s.passNamed(1, convVerdictDivergent, 2, convMadeOne, named)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.madePass(2, convVerdictNotMet, 1, convMadeTwo)
		}, ConvStateDivergent, ConvStateDivergent, 1, true, ""},
		{"a hard block run past, with no record", "", func(s *convScene, named bool) {
			s.passNamed(1, convVerdictDivergent, 2, convMadeOne, named)
			s.madePass(2, convVerdictNotMet, 1, convMadeTwo)
		}, ConvStateDivergent, ConvStateDivergent, 1, false, ""},
		{"a capped pass run past, its record not declared", "", func(s *convScene, named bool) {
			s.madePass(1, convVerdictNotMet, 1, convMadeOne)
			s.madePass(2, convVerdictNotMet, 1, convMadeOne)
			s.passNamed(3, convVerdictNotMet, 1, convMadeOne, named)
			s.madeRec("CUT_SCOPE", 3, convMadeOne, convMadeTwo)
			s.madePass(4, convVerdictNotMet, 1, convMadeTwo)
		}, ConvStateCapped, ConvStateCapped, 3, true, convNamedCapped},
		{"the last pass, below the ceiling", "", func(s *convScene, named bool) {
			s.passNamed(1, convVerdictDivergent, 2, convMadeOne, named)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
		}, ConvStateUnfilled, ConvStateResolved, 1, true, ""},
	} {
		for _, named := range []bool{false, true} {
			s := convNamedScene(t, convOr(c.installed, convNamedStart))
			s.c.SetEnv(ConvReleaseCeilingEnv, c.ceiling)
			s.madeDisk(convMadeTwo)
			s.madeKept(convSha([]byte(convMadeOne)), convMadeOne)
			c.scene(s, named)
			state, owes := c.state, c.owes
			if named {
				state, owes = c.then, false
			}
			v := s.want(fmt.Sprintf("%s, named %v", c.name, named), state).Values
			fix := v[ConvValueFix]
			if (v[ConvValueOwes] == "artifact_sha") != owes || owes != strings.Contains(fix, convNamedSays(c.pass)) || owes != strings.Contains(fix, "put into the block of "+s.passAt(c.pass)) {
				t.Errorf("%s, named %v: %q", c.name, named, v)
			}
		}
	}
}

// passNamed is a pass over a text that names its artifact_sha, or does not.
func (s *convScene) passNamed(n int, verdict string, crit int, text string, named bool) {
	s.t.Helper()
	if named {
		s.madePass(n, verdict, crit, text)
		return
	}
	s.bare(n, verdict, crit)
}

// A pass that cannot be dated is no finding and is named as not judged; the answer is the one of before.
func TestConvNamedUndated(t *testing.T) {
	basetest.Beside(t)
	rest := func(s *convScene) {
		s.madeDisk(convMadeTwo)
		s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
	}
	for _, c := range []struct {
		name, word string
		scene      func() *convScene
	}{
		{"no time to the second", convWhyUndated, func() *convScene {
			s := convNamedScene(t, convNamedStart)
			s.bareAt(1, "2026-05-01T01:00Z")
			return s
		}},
		{"no such release", convWhyNoStamp, func() *convScene {
			s := convNamedScene(t, "")
			s.bare(1, convVerdictDivergent, 2)
			return s
		}},
		{"no project above", convWhyNoStamp, func() *convScene {
			s := convSceneNew(t)
			s.approves(1)
			s.bare(1, convVerdictDivergent, 2)
			return s
		}},
		{"no commit", convWhyNoHistory, func() *convScene {
			s := convSceneNew(t, basetest.Installed())
			s.approves(1)
			s.put(s.w.Root+"/"+convKVersionFile, "version: "+convKNamedRelease+"\n")
			s.bare(1, convVerdictDivergent, 2)
			return s
		}},
	} {
		s := c.scene()
		rest(s)
		if said := s.asks(c.name, ConvStateResolved, ""); !strings.Contains(said, "F\t"+c.word) || strings.Contains(said, convNamedAny) || !strings.Contains(said, "x-adversarial-p1.md names no artifact_sha, and whether it owes one cannot be told: ") {
			t.Errorf("%s: %s", c.name, said)
		}
	}
}

// An install history that git cannot read ends each verb, as each says that it could not run, for no pass may be taken for an older one unseen. A stop that stands for another
// reason is still the state.
func TestConvNamedUnreadHistory(t *testing.T) {
	basetest.Beside(t)
	const says = " names no artifact_sha, and whether it owes one cannot be told: the install history"
	broken := func(base.Cmd) base.Out { return base.Out{Exit: 128} }
	for _, c := range []struct {
		name  string
		scene func(s *convScene)
	}{
		{"the pass the record resolves", func(s *convScene) {
			s.bare(1, convVerdictDivergent, 2)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
		}},
		{"the pass that declares it", func(s *convScene) {
			s.madePass(1, convVerdictDivergent, 2, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.bare(2, convVerdictNotMet, 1, "resolves_divergence: x-resolution-p1.md")
		}},
		{"the pass after the newest release", func(s *convScene) {
			s.c.SetEnv(ConvReleaseCeilingEnv, "0")
			s.madePass(1, convVerdictNotMet, 1, convMadeOne)
			s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
			s.bare(2, convVerdictNotMet, 1)
		}},
	} {
		s := convNamedScene(t, convNamedStart)
		s.madeDisk(convMadeTwo)
		c.scene(s)
		s.w.Run = broken
		for verb, run := range map[string]func(base.World, []string) base.Result{ConvergeVerb: Converge, ConvergeStateVerb: ConvergeState, ConvergeKindsVerb: ConvergeKinds} {
			before, beforeErr := len(s.c.Stdout()), len(s.c.Stderr())
			r := run(s.w, s.args())
			if said := fmt.Sprint(r) + s.c.Stdout()[before:] + s.c.Stderr()[beforeErr:]; r.Exit != map[string]int{ConvergeVerb: 2, ConvergeStateVerb: 2}[verb] || !strings.Contains(said, says) || verb == ConvergeKindsVerb && strings.Count(r.Values[ConvValueKinds], "\tREFUSED\tSERIES\t") != len(convKinds) {
				t.Errorf("%s, %s: exit %d: %s", c.name, verb, r.Exit, said)
			}
		}
	}
	s := convNamedScene(t, convNamedStart)
	s.madeDisk(convMadeTwo)
	s.bare(1, convVerdictDivergent, 2)
	s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
	s.bare(2, convVerdictNotMet, 1)
	s.w.Run = broken
	s.want("a hard block that was run past", ConvStateDivergent)
	if !strings.Contains(s.c.Stderr(), says) || !strings.Contains(s.c.Stderr(), "the series is judged once more") {
		t.Errorf("the second look was not the one that answered: %s", s.c.Stderr())
	}
}

// named puts a printed line into the block of pass n, and unnamed takes it out again.
func (s *convScene) named(n int, line string) {
	s.t.Helper()
	text := convNamedRead(s, s.passAt(n))
	s.put(s.passAt(n), strings.Replace(text, "artifact: ", line+"\nartifact: ", 1))
}

func (s *convScene) unnamed(n int, line string) {
	s.t.Helper()
	s.put(s.passAt(n), strings.Replace(convNamedRead(s, s.passAt(n)), line+"\n", "", 1))
}

func convNamedRead(s *convScene, path string) string {
	s.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		s.t.Fatal(err)
	}
	return string(data)
}

// convNamedBetween is the text between two others, "" when they are not both there.
func convNamedBetween(text, from, to string) string {
	_, text, ok := strings.Cut(text, from)
	if text, _, there := strings.Cut(text, to); ok && there {
		return text
	}
	return ""
}

// typed runs a printed command line in a directory and gives what it prints.
func (s *convScene) typed(dir, line string) string {
	s.t.Helper()
	out := s.w.Run(base.Cmd{Dir: dir, Argv: []string{"bash", "-c", line}})
	if out.Err != nil || out.Exit != 0 {
		s.t.Fatalf("%s: %v %d %s", line, out.Err, out.Exit, out.Stderr)
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

// marked types the mark that the fix prints for pass n.
func (s *convScene) marked(fix string, n int) {
	s.t.Helper()
	words := base.FieldsAwk(strings.NewReplacer("<step>", "convergence", "<n>", "0").Replace(convNamedBetween(fix, "`"+WaitCommand(WaitMarkVerb)+" ", "`")))
	if len(words) != 5 || words[0] != s.passAt(n) {
		s.t.Fatalf("no mark of pass %d in %s", n, fix)
	}
	if r := base.Call(s.w, WaitMarkVerb, words...); r.Exit != 0 {
		s.t.Errorf("the mark: %+v %s %s", r, r.Printed, r.PrintedErr)
	}
}

// The fix is followed as it is printed, each of its commands typed: the line of the map record, the sha of the file on disk and the sha
// that a commit holds. The pass is marked again, and the series goes on to its end.
func TestConvNamedFixIsFollowed(t *testing.T) {
	basetest.Beside(t)
	s := convNamedScene(t, convNamedStart)
	plan := s.w.Root + "/" + convMadeArt
	if _, err := shard.PartDir(s.w, plan, "1", "7", false); err != nil {
		t.Fatal(err)
	}
	s.bare(1, convVerdictDivergent, 2)
	s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
	fix := s.want("opened by the verb", ConvStateUnfilled).Values[ConvValueFix]
	// The gate refuses a cut still to come by itself, and that stands first.
	if a, err := s.gate().convRecordValid(s.recAt(1), 0); err != nil || a.Unnamed || !a.After || !strings.Contains(a.Why, "artifact_sha_after still reads PENDING") {
		t.Errorf("at the gate: %+v %v", a, err)
	}
	line := convNamedBetween(fix, "the line `", "`")
	if line != "artifact_sha: "+convSha([]byte(convMadeOne)) {
		t.Fatalf("the line is %q in %s", line, fix)
	}
	for _, command := range []string{convShaOnDisk, convShaInCommit} {
		if !strings.Contains(fix, "`"+command+"`") {
			t.Errorf("no `%s` in %s", command, fix)
		}
		if got := s.typed(s.w.Root, strings.NewReplacer("<file>", convMadeArt, "<commit>", "HEAD").Replace(command)); "artifact_sha: "+got != line {
			t.Errorf("%s prints %q", command, got)
		}
	}
	s.named(1, line)
	s.marked(fix, 1)
	s.want("named, the cut to come", ConvStateResolved)
	s.madeDisk(convMadeTwo)
	s.madeRec("CUT_SCOPE", 1, convMadeOne, convMadeTwo)
	if said := s.asks("named, and cut", ConvStateResolved, ""); strings.Contains(said, convNamedAny) {
		t.Error(said)
	}
	s.madePass(2, convVerdictMet, 0, convMadeTwo, "resolves_divergence: x-resolution-p1.md")
	if said := s.asks("the next pass", ConvStateConverged, ""); strings.Contains(said, convNamedAny) {
		t.Error(said)
	}

	// With no map record, or one that cannot be read, the other two sources are left.
	s.unnamed(1, line)
	at := s.dir + "/shards/plan-p1/" + record.PartMapName
	for _, c := range []struct {
		name   string
		broken func()
	}{{"malformed", func() { s.put(at, "map\tv1\n") }}, {"not there", func() {
		if err := os.Remove(at); err != nil {
			t.Fatal(err)
		}
	}}} {
		c.broken()
		fix := s.want(c.name, ConvStateUnfilled).Values[ConvValueFix]
		if !strings.Contains(fix, "`artifact_sha: <sha256>`") || !strings.Contains(fix, convShaOnDisk) || !strings.Contains(fix, convShaInCommit) || strings.Contains(fix, "/shards/") {
			t.Errorf("%s: %s", c.name, fix)
		}
	}
}

// The artifact was written between the opening of the pass and its review, so the map record names other bytes than were reviewed. The
// value is printed with that condition, the other sources each with its own, and no repair record is named: the map's value, put in all
// the same, agrees with the map, so arm K2 says nothing of it.
func TestConvNamedMapCondition(t *testing.T) {
	basetest.Beside(t)
	s := convNamedScene(t, convNamedStart)
	if _, err := shard.PartDir(s.w, s.w.Root+"/"+convMadeArt, "1", "7", false); err != nil {
		t.Fatal(err)
	}
	s.madeDisk(convMadeTwo) // what the pass reviewed
	s.bare(1, convVerdictDivergent, 2)
	s.madeRec("CUT_SCOPE", 1, convMadeTwo, convMadeThree, "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING")
	fix := s.want("as written", ConvStateUnfilled).Values[ConvValueFix]
	opened, reviewed := "artifact_sha: "+convSha([]byte(convMadeOne)), "artifact_sha: "+convSha([]byte(convMadeTwo))
	for _, want := range []string{
		"the line `" + opened + "`, the sha that ", "/shards/plan-p1/" + record.PartMapName + " names, only if nothing wrote the artifact between the opening of that pass and its review; else ",
		"`" + convShaOnDisk + "` prints, only if nothing has written the file since that pass ran; else ",
		"`" + convShaInCommit + "` prints for the commit that holds the bytes it reviewed",
		"A value put in whose condition does not hold is taken out again", "put no value in and ask the operator, who alone may choose RESTART_CYCLE", "the hard block and the count of releases go with them",
	} {
		if !strings.Contains(fix, want) {
			t.Errorf("no %q in %s", want, fix)
		}
	}
	for _, never := range []string{"repair record", "subdirectory", "aside"} {
		if strings.Contains(fix, never) {
			t.Errorf("%q is in %s", never, fix)
		}
	}
	for _, c := range []struct{ line, unjudged string }{{opened, ""}, {reviewed, "K2\t" + convWhyBytesMoved}} {
		s.named(1, c.line)
		r := convTestOpen(t, s.w, convModeFull, s.args()...)
		if res := r.convArmK2(); res != nil {
			t.Fatalf("%+v", res)
		}
		got := ""
		for _, u := range r.unjudged {
			if strings.HasPrefix(u, "K2") {
				got = u
			}
		}
		if got != c.unjudged || len(r.findings) != 0 {
			t.Errorf("%s: arm K2 says %q %+v, want %q", c.line, got, r.findings, c.unjudged)
		}
		if c.line == opened {
			s.want("the map's value, which the pass did not review", ConvStateDivergent)
		} else {
			s.want("the value on disk", ConvStateResolved)
		}
		s.unnamed(1, c.line)
		if again := s.want("taken out again", ConvStateUnfilled).Values[ConvValueFix]; again != fix {
			t.Errorf("taken out again: %s", again)
		}
	}
}

// A pass over the requirements subject, one part: the printed line gives a pair for each stem, stands as it is in the schema's pattern and
// in every arm, and a value in another form is refused by one of them.
func TestConvNamedSubject(t *testing.T) {
	basetest.Beside(t)
	s := convNamedScene(t, convNamedStart)
	s.put(s.w.Root+"/.claude/"+"schemas/provenance-block.json", convSceneSchema(t, "provenance-block.json"))
	spec, prd := "# spec\nthe kernel\n", "# prd\n" // one of the two changed: one part
	s.put(s.w.Root+"/"+convNamedSpec, spec)
	manifest := s.dir + "/" + convKManifestName
	s.put(manifest, string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "7", Trunk: "main", Base: s.typed(s.w.Root, "git rev-parse HEAD"),
		Files: []record.PartSubjectFile{{Stem: "SPEC", Path: convNamedSpec}, {Stem: "prd", Path: convNamedPrd}}})))
	dir, err := shard.PartDir(s.w, manifest, "1", "", false)
	if err != nil {
		t.Fatal(err)
	}
	// Over a subject of several parts arm K3 refuses a pass written by hand, whatever sha it names.
	if rec, err := record.PartMapRead(s.w, dir); err != nil || rec.Answer != record.PartMapSerial || len(rec.Files) != 2 {
		t.Fatalf("the subject is not one part: %+v %v", rec, err)
	}
	pass := s.dir + "/requirements-adversarial-p1.md"
	block := func(line string) {
		lines := []string{"skill: ai-dlc-adversary-review", "tool_use_id: toolu_abcdef01", "mode: subagent", "lead_role: architecture",
			"verdict: " + convVerdictDivergent, "findings_critical: 2", "findings_major: 0", "findings_minor: 0", "invoked_at: 2026-05-01T01:00:00Z"}
		if line != "" {
			lines = append(lines, line)
		}
		s.put(pass, string(convCoreBlock(append(lines, "artifact: "+record.OutputName+"/planning-artifacts/s7/"+convKManifestName)...)))
	}
	want := "artifact_sha: SPEC@" + convSha([]byte(spec)) + " prd@" + convSha([]byte(prd))
	s.put(s.dir+"/requirements-resolution-p1.md", convSceneRecord("CUT_SCOPE", 1, "a", "b", "resolves: requirements-adversarial-p1.md", "artifact: "+record.OutputName+"/planning-artifacts/s7/"+convKManifestName,
		"artifact_sha_before: "+strings.TrimPrefix(want, "artifact_sha: "), "artifact_sha_after: PENDING", "artifact_bytes_after: PENDING"))
	args := []string{"--series", s.dir + "/requirements-adversarial-", "--transcript-dir", s.talk}
	block("")
	r := ConvergeState(s.w, args)
	line := convNamedBetween(r.Values[ConvValueFix], "the line `", "`")
	if r.Values[ConvValueState] != ConvStateUnfilled || line != want {
		t.Fatalf("%+v: the line is %q, want %q", r, line, want)
	}
	spec1, prd1 := convSha([]byte(spec)), convSha([]byte(prd))
	for _, c := range []struct {
		line           string
		check          int
		state, unjudge string
	}{
		{line, 0, ConvStateResolved, ""},
		{strings.ReplaceAll(line, "@", "="), 0, ConvStateResolved, ""},
		{"artifact_sha: SPEC@" + spec1, 1, ConvStateDivergent, "K3\t" + convWhyBytesMoved},
		{"artifact_sha: " + spec1, 0, ConvStateDivergent, "K3\t" + convWhyBytesMoved},
		{"artifact_sha: SPEC@" + spec1 + " prd@" + convSceneSha("d"), 0, ConvStateDivergent, "K3\t" + convWhyBytesMoved},
		{"artifact_sha: 1-1-export@" + prd1, 1, ConvStateDivergent, "K3\t" + convWhyBytesMoved},
	} {
		block(c.line)
		if p := base.Call(s.w, prov.CheckVerb, pass); p.Exit != c.check {
			t.Errorf("%s: the block's check is exit %d, want %d: %+v", c.line, p.Exit, c.check, p)
		}
		if r := ConvergeState(s.w, args); r.Values[ConvValueState] != c.state {
			t.Errorf("%s: %+v, want %s", c.line, r, c.state)
		}
		g := convTestOpen(t, s.w, convModeFull, args...)
		if res := g.convArmK3(); res != nil {
			t.Fatalf("%+v", res)
		}
		got := ""
		for _, u := range g.unjudged {
			if strings.HasPrefix(u, "K3") {
				got = u
			}
		}
		if got != c.unjudge || len(g.findings) != 0 {
			t.Errorf("%s: arm K3 says %q %+v, want %q", c.line, got, g.findings, c.unjudge)
		}
	}
}

// What a map record's files make as an artifact_sha: no stem of a document, and no pair alone.
func TestConvShaOf(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	doc := record.PartMapRecord{Kind: record.PartMapDocument, Files: []record.PartMapFile{{Path: "/d", SHA256: a}}}
	stem := record.PartMapRecord{Kind: record.PartMapDocument, Files: []record.PartMapFile{{Stem: "d", Path: "/d", SHA256: a}}}
	two := record.PartMapRecord{Kind: record.PartMapSubject, Files: []record.PartMapFile{{Stem: "SPEC", SHA256: a}, {Stem: "prd", SHA256: b}}}
	one := record.PartMapRecord{Kind: record.PartMapSubject, Files: two.Files[:1]}
	bad := record.PartMapRecord{Kind: record.PartMapSubject, Files: []record.PartMapFile{{Stem: "SPEC", SHA256: a}, {Stem: "prd", SHA256: "b"}}}
	for _, c := range []struct {
		name    string
		rec     record.PartMapRecord
		subject bool
		want    string
	}{
		{"a document", doc, false, a}, {"a document with a stem", stem, false, a}, {"a subject", two, true, "SPEC@" + a + " prd@" + b},
		{"a subject of one file", one, true, ""}, {"a subject with no sha", bad, true, ""}, {"a document for a subject", doc, true, ""},
		{"a subject for a document", two, false, ""}, {"no file", record.PartMapRecord{Kind: record.PartMapDocument}, false, ""},
	} {
		if got := convShaOf(c.rec, c.subject); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A revert is asked about once more in the earlier pass's form. Where that attempt does not stand, for the pass it resolves owes its sha or for
// the restore was not made, the answer, what is printed and what the run has learned are those of no attempt. The places of files that the
// attempt looked up stay, and each is what a fresh run finds for the same question.
func TestConvNamedAttemptLeavesNothing(t *testing.T) {
	basetest.Beside(t)
	looked := 0
	for _, c := range []struct {
		name    string
		unnamed bool
		scene   func() (s *convScene, as string)
	}{
		{"the pass owes its sha", true, func() (*convScene, string) {
			s := convNamedScene(t, convNamedStart)
			s.madePass(1, convVerdictNotMet, 1, convMadeOne)
			s.bare(2, convVerdictDivergent, 2)
			s.madeDisk(convMadeOne)
			s.madeRec("REVERT_REPAIR", 2, convMadeTwo, convMadeOne)
			return s, "plan@" + convSha([]byte(convMadeOne))
		}},
		{"the restore was not made", false, func() (*convScene, string) {
			s, rel, at := convFormScene(t)
			s.approves(2)
			s.put(at("7-1-a.md"), convFormWas)
			art, was, one := "artifact: "+rel+"/7-1-a.md", convFormSha("7-1-a", convFormWas), convFormSha("7-1-a", convFormOne)
			s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+one)
			s.pass(2, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+was)
			s.rec("REVERT_REPAIR", 2, "a", "b", art, "artifact_sha_before: "+was, "artifact_sha_after: "+convFormSha("", convFormOne))
			return s, one
		}},
	} {
		s, as := c.scene()
		r, rec := s.gate(), s.recAt(2)
		was, err := r.convRecordAsk(rec, 1)
		if err != nil || was.OK || was.Unnamed != c.unnamed || c.unnamed && !strings.Contains(was.Why, convNamedSays(2)) {
			t.Fatalf("%s: %+v %v", c.name, was, err)
		}
		// Both maps are emptied, so that what stands in them afterwards is the attempt's.
		r.core.real, r.core.placed = map[string]string{}, map[convFileKey]string{}
		learned := func() string {
			core := r.core
			core.real, core.placed = nil, nil
			return fmt.Sprintf("%+v", core)
		}
		core, out, said := learned(), s.c.Stdout(), s.c.Stderr()
		a, ok := r.convAskAs(rec, r.core.files[rec], as, 1, was)
		if ok || fmt.Sprintf("%+v", a) != fmt.Sprintf("%+v", was) {
			t.Errorf("%s: the attempt answers %v %+v, want %+v", c.name, ok, a, was)
		}
		if learned() != core || s.c.Stdout() != out || s.c.Stderr() != said {
			t.Errorf("%s: the attempt left something behind", c.name)
		}
		fresh := convTestOpen(t, s.w, convModeFull, s.args()...)
		for at, real := range r.core.real {
			if got := fresh.convMadeReal(at); got != real {
				t.Errorf("%s: %s is kept as %q, and a fresh run finds %q", c.name, at, real, got)
			}
		}
		for key, at := range r.core.placed {
			if got, _ := fresh.convFileOf(convPass{File: key.Dir + "/" + convBase(s.passAt(1))}, key.Artifact, key.Stem); got != at {
				t.Errorf("%s: %+v is kept as %q, and a fresh run finds %q", c.name, key, at, got)
			}
		}
		looked += len(r.core.real) + len(r.core.placed)
	}
	if looked == 0 {
		t.Error("no attempt looked up a place, so nothing was compared")
	}
}
