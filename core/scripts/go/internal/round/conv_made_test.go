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
		// Current behaviour, pinned: a revert recorded for the last pass is not held against the disk.
		{"a revert not made", "REVERT_REPAIR", convMadeTwo, convMadeOne, nil, ConvStateResolved, ConvStateCeiling, ""},
		{"a revert unfilled", "REVERT_REPAIR", convMadeTwo, convMadeOne, []string{"artifact_sha_after: PENDING"}, ConvStateUnfilled, ConvStateUnfilled, ""},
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
		{"cut, the files named with their ending", one, less, pair("7-1-a.md", one) + " " + pair("7-2-b.md", less), ConvStateCeiling},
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
	}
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

	// Current behaviour, pinned: a revert recorded for the last pass is not held against the disk.
	s := convSceneNew(t)
	s.approves(2)
	s.madePass(1, convVerdictNotMet, 1, convMadeOne)
	s.madePass(2, convVerdictDivergent, 2, convMadeTwo)
	s.madeDisk(convMadeTwo)
	s.madeRec("REVERT_REPAIR", 2, convMadeTwo, convMadeOne)
	s.want("a revert not made", ConvStateResolved)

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
