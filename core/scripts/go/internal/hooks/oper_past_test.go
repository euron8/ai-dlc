package hooks

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/seal"
	"ai-dlc/internal/steer"
)

// A stop that a later pass ran past is told by both checks under its own pass and with an exit of its own. The exit is walked as
// the text has it, each command typed as printed, up to a dispatch that is let go.
func TestPrintedPastStopCommands(t *testing.T) {
	const words = "for that pass change the approach"
	block := "ADVERSARIAL_" + "RESOLUTION"
	for _, c := range []struct {
		name, state string
		kind        string // of the stop's record
		says        string // what the stop is
		at          int    // the stop; the pass after it is the last
		passes      [][3]string
		rig         func(*testing.T) *operAckRig
	}{
		{"a hard block", round.ConvStateDivergent, "CHANGE_APPROACH", "`x-adversarial-p2.md` stopped the series: it stamps `verdict: DIVERGENT_HARD_BLOCK`, or it reports more CRITICALs than the pass before it", 2, [][3]string{{operOpenPass, "1", "0"}, {"DIVERGENT_HARD_BLOCK", "2", "0"}, {"DIVERGENT_HARD_BLOCK", "3", "0"}}, operConvergeRig},
		{"a rise", round.ConvStateDivergent, "CHANGE_APPROACH", "`x-adversarial-p2.md` stopped the series: it stamps `verdict: DIVERGENT_HARD_BLOCK`, or it reports more CRITICALs than the pass before it", 2, [][3]string{{operOpenPass, "1", "0"}, {operOpenPass, "2", "0"}, {"DIVERGENT_HARD_BLOCK", "3", "0"}}, operConvergeRig},
		{"a re-open", round.ConvStateReopened, "REOPEN_AFTER_MET", "`x-adversarial-p2.md` CLOSED this series with `EXIT_CONDITION_MET`, and `x-adversarial-p3.md` reviewed OTHER bytes", 2, [][3]string{{operOpenPass, "1", "0"}, {"EXIT_CONDITION_MET", "0", "0"}, {"DIVERGENT_HARD_BLOCK", "1", "0"}}, operConvergeRig},
		{"a cap", round.ConvStateCapped, "CHANGE_APPROACH", "`x-adversarial-p3.md` CAPPED the series: it is pass 3 or later and does not stamp `EXIT_CONDITION_MET`", 3, [][3]string{{operOpenPass, "0", "9"}, {operOpenPass, "0", "8"}, {operOpenPass, "0", "7"}, {operOpenPass, "0", "6"}}, operConvergeCapped},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := c.rig(t)
			for n, p := range c.passes {
				r.pass(n+1, p[0], p[1], p[2])
			}
			stop, last := "x-adversarial-p"+strconv.Itoa(c.at)+".md", r.planning("s7", "x-adversarial-p"+strconv.Itoa(c.at+1)+".md")
			at := func(n int) string { return r.planning("s7", "x-resolution-p"+strconv.Itoa(n)+".md") }
			resolve := func(n int, kind, after string) {
				t.Helper()
				if a := r.call("Write", "", operAckFile(at(n))); a.Deny != "" {
					t.Fatalf("the record of p%d is held: %s", n, a.Deny)
				}
				operAckPut(t, at(n), "<!-- "+block+" v1\nresolves: x-adversarial-p"+strconv.Itoa(n)+".md\nresolution: "+kind+
					"\nartifact_sha_before: "+strings.Repeat(strconv.Itoa(n), 64)+"\nartifact_sha_after: "+strings.Repeat(after, 64)+
					"\nartifact_bytes_before: 900\nartifact_bytes_after: 800\nscope_delta: the export path is gone\noperator_authorization: 2026-05-01T09:30:00Z | \""+words+
					"\"\noptions_presented: 3\nrecommended_option: B\n"+block+"_END -->\n")
			}
			r.say(operAckTyped, operAckRouted, `{"type":"user","timestamp":"2026-05-01T09:30:10Z","message":{"role":"user","content":"`+words+`"}}`)
			resolve(c.at+1, "CHANGE_APPROACH", "9")

			deny := r.call("Agent", "", nil).Deny
			said := lifeSeriesLive(r.w, lifeSeriesAsk(r.w, Payload{TranscriptPath: r.transcript}, operConvergePlanning(r.w), true))
			held := lifeSeriesReason(lifeStopSaid{Facts: lifeStopFacts{Series: said}})
			if said.State != c.state || lifeBase(said.Past) != lifeBase(last) || lifeBase(said.Pass) != stop {
				t.Errorf("the Stop check has %+v", said)
			}
			for who, text := range map[string]string{"the dispatch check": deny, "the Stop check": held} {
				if !strings.Contains(text, "HAS STOPPED ("+c.state) || !strings.Contains(text, c.says) || strings.ContainsAny(text, "~{") ||
					!strings.Contains(text, "NO NEW TIMED DECISION CAN") || !strings.Contains(text, c.kind) ||
					!strings.Contains(text, "No standing resolution record for `"+stop+"` is declared in `"+lifeBase(last)+"`, the pass right after it") || !strings.Contains(text, "It says `resolves: "+stop+"`") ||
					!strings.Contains(text, "Then edit `"+lifeBase(last)+"`, the pass that ran\n   right after `"+stop+"` and is ALREADY written: put `resolves_divergence:") {
					t.Errorf("%s: %s", who, text)
				}
				for _, not := range []string{record.DecProceedVerb, "DECISION PENDING", "NEXT PASS NUMBER"} {
					if strings.Contains(text, not) {
						t.Errorf("%s sends the lead to %q: %s", who, not, text)
					}
				}
			}
			if !strings.Contains(r.log(), "- "+c.state+" at "+stop+"; a later pass ran past it without a standing record\n") {
				t.Errorf("log %q", r.log())
			}
			confirm, clear := printedTicked(t, deny, shcmdProgram+" "+round.ConvergeStateVerb), printedTicked(t, held, shcmdProgram+" "+steer.VerbSessionClearPause)
			printedAnswers(t, r.w, confirm, 1, c.state)

			// The record is written while paused. The pass is edited only once the pause is cleared.
			r.pause(basetest.Start)
			resolve(c.at, c.kind, strconv.Itoa(c.at+1))
			if a := r.call("Edit", "", operAckFile(last)); a.Deny == "" {
				t.Error("an edit of a pass is let go while paused")
			}
			printedTaken(t, r.w, clear)
			if a := r.call("Edit", "", operAckFile(last)); a.Deny != "" {
				t.Fatalf("an edit of the pass is held: %s", a.Deny)
			}
			data, err := os.ReadFile(last)
			if err != nil {
				t.Fatal(err)
			}
			operAckPut(t, last, strings.Replace(string(data), "\nverdict: ", "\nresolves_divergence: "+lifeBase(at(c.at))+"\nverdict: ", 1))

			// Two releases, the newest by a kind no bytes can check: that stop is about the last pass, and is lifted as its text says.
			if a := r.call("Agent", "", nil); !strings.Contains(a.Deny, "("+round.ConvStateCeiling+")") || !strings.Contains(a.Deny, lifeBase(last)) {
				t.Errorf("released twice: %s", a.Deny)
			}
			resolve(c.at+1, "CUT_SCOPE", "9")
			operPastUnmade(t, r, at(c.at+1), lifeBase(last))
			operPastCut(t, r, at(c.at+1), "9")
			printedAnswers(t, r.w, confirm, 0, round.ConvStateResolved)
			if a := r.call("Agent", "", nil); a.Deny != "" {
				t.Errorf("resolved, and the dispatch is held: %s", a.Deny)
			}
		})
	}
}

// With two later passes the one that declares the record is the pass right after the stop, not the last one: it is the file the full
// gate names (a rise is named itself), both texts send the lead to it, and once it carries the line neither the gate nor the state speaks of that stop.
func TestPrintedPastNextPass(t *testing.T) {
	const words = "for that pass change the approach"
	block := "ADVERSARIAL_" + "RESOLUTION"
	for _, c := range []struct {
		name, state, arm, kind string
		at, on, exit           int    // the stop, the pass that arm names, and what the state answers once it is lifted
		then                   string // the state then
		passes                 [][3]string
		rig                    func(*testing.T) *operAckRig
	}{
		{"a hard block", round.ConvStateDivergent, "f", "CHANGE_APPROACH", 2, 3, 0, "", [][3]string{{operOpenPass, "1", "0"}, {"DIVERGENT_HARD_BLOCK", "2", "0"}, {operOpenPass, "1", "0"}, {operOpenPass, "1", "0"}}, operConvergeRig},
		{"a rise", round.ConvStateDivergent, "c", "CHANGE_APPROACH", 2, 2, 0, "", [][3]string{{operOpenPass, "1", "0"}, {operOpenPass, "2", "0"}, {operOpenPass, "1", "0"}, {operOpenPass, "1", "0"}}, operConvergeRig},
		{"a re-open", round.ConvStateReopened, "j", "REOPEN_AFTER_MET", 1, 2, 0, "", [][3]string{{"EXIT_CONDITION_MET", "0", "0"}, {operOpenPass, "0", "1"}, {operOpenPass, "0", "1"}}, operConvergeRig},
		{"a cap, and the next one after it", round.ConvStateCapped, "m", "CHANGE_APPROACH", 3, 4, 1, round.ConvStateCapped, [][3]string{{operOpenPass, "0", "9"}, {operOpenPass, "0", "8"}, {operOpenPass, "0", "7"}, {operOpenPass, "0", "6"}, {operOpenPass, "0", "5"}}, operConvergeCapped},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := c.rig(t)
			for n, p := range c.passes {
				r.pass(n+1, p[0], p[1], p[2])
			}
			name := func(n int) string { return "x-adversarial-p" + strconv.Itoa(n) + ".md" }
			r.say(operAckTyped, operAckRouted, `{"type":"user","timestamp":"2026-05-01T09:30:10Z","message":{"role":"user","content":"`+words+`"}}`)
			deny := r.call("Agent", "", nil).Deny
			said := lifeSeriesLive(r.w, lifeSeriesAsk(r.w, Payload{TranscriptPath: r.transcript}, operConvergePlanning(r.w), true))
			held := lifeSeriesReason(lifeStopSaid{Facts: lifeStopFacts{Series: said}})
			for who, text := range map[string]string{"the dispatch check": deny, "the Stop check": held} {
				if !strings.Contains(text, "HAS STOPPED ("+c.state) || !strings.Contains(text, "Then edit `"+name(c.at+1)+"`, the pass that ran\n   right after `"+name(c.at)+"`") ||
					strings.Contains(text, name(len(c.passes))) {
					t.Errorf("%s: %s", who, text)
				}
			}
			confirm := printedTicked(t, deny, shcmdProgram+" "+round.ConvergeStateVerb)
			gate := func() (named string) {
				for _, f := range printedVerb(t, r.w, strings.Replace(confirm, "converge-state --series", "converge --transcript-dir "+filepath.Dir(r.transcript)+" --series", 1)).Findings {
					if f.Rule == "converge-"+c.arm && filepath.Base(f.Path) == name(c.on) {
						named = f.Text
					}
				}
				return named
			}
			if gate() == "" {
				t.Errorf("arm %s of the full gate does not name %s", c.arm, name(c.on))
			}
			record := "x-resolution-p" + strconv.Itoa(c.at) + ".md"
			operAckPut(t, r.planning("s7", record), "<!-- "+block+" v1\nresolves: "+name(c.at)+"\nresolution: "+c.kind+
				"\nartifact_sha_before: "+strings.Repeat(strconv.Itoa(c.at), 64)+"\nartifact_sha_after: "+strings.Repeat(strconv.Itoa(c.at+1), 64)+
				"\nartifact_bytes_before: 900\nartifact_bytes_after: 800\nscope_delta: the export path is gone\noperator_authorization: 2026-05-01T09:30:00Z | \""+words+
				"\"\noptions_presented: 3\nrecommended_option: B\n"+block+"_END -->\n")
			next := r.planning("s7", name(c.at+1))
			data, err := os.ReadFile(next)
			if err != nil {
				t.Fatal(err)
			}
			operAckPut(t, next, strings.Replace(string(data), "\nverdict: ", "\nresolves_divergence: "+record+"\nverdict: ", 1))
			if still := gate(); still != "" {
				t.Errorf("declared, and arm %s still says of %s: %s", c.arm, name(c.on), still)
			}
			printedAnswers(t, r.w, confirm, c.exit, c.then)
			if a := r.call("Agent", "", nil); (a.Deny != "") != (c.exit != 0) || c.exit != 0 && !strings.Contains(a.Deny, "Then edit `"+name(c.at+2)+"`") {
				t.Errorf("declared, and the dispatch says %q", a.Deny)
			}
		})
	}
}

const operPastWords = "for that pass change the approach"

// operPastRecord is a sound record on the operator's words, for pass n of the series x- and up to the bytes of pass n+1; what more
// says of a field replaces it.
func operPastRecord(n int, kind string, more ...string) string {
	block := "ADVERSARIAL_" + "RESOLUTION"
	text := "<!-- " + block + " v1\nresolves: x-adversarial-p" + strconv.Itoa(n) + ".md\nresolution: " + kind +
		"\nartifact_sha_before: " + strings.Repeat(strconv.Itoa(n), 64) + "\nartifact_sha_after: " + strings.Repeat(strconv.Itoa(n+1), 64) +
		"\nartifact_bytes_before: 900\nartifact_bytes_after: 800\nscope_delta: the export path is gone\noperator_authorization: 2026-05-01T09:30:00Z | \"" + operPastWords +
		"\"\noptions_presented: 3\nrecommended_option: B\n" + block + "_END -->\n"
	return strings.NewReplacer(more...).Replace(text)
}

// operPastCut makes the cut a record names: the artifact is on disk with the sha the record says, in place of the one digit it had.
func operPastCut(t *testing.T, r *operAckRig, rec, digit string) {
	t.Helper()
	const left = "what is left of the plan\n"
	operAckPut(t, filepath.Join(r.w.Root, "docs", "plan.md"), left)
	operPastSwap(t, rec, "\nartifact_sha_after: "+strings.Repeat(digit, 64), "\nartifact: docs/plan.md\nartifact_sha_after: "+seal.Sha([]byte(left)))
}

// operPastUnmade holds what both checks say while the newest release is a cut for the last pass that is not on disk: it does not count,
// the command that names it and its fix, typed as printed, and that a cut to come is let go.
func operPastUnmade(t *testing.T, r *operAckRig, rec, pass string) {
	t.Helper()
	texts := operPastTexts(r)
	for who, text := range texts {
		for _, want := range []string{"(" + round.ConvStateCeiling, "or the change it records is NOT THERE", "A cut or a revert that was not made does not count", "which lets the cut or the restore be dispatched", pass} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q: %s", who, want, text)
			}
		}
		if strings.ContainsAny(text, "~{") {
			t.Errorf("%s: %s", who, text)
		}
	}
	confirm := printedTicked(t, texts["the dispatch check"], shcmdProgram+" "+round.ConvergeStateVerb)
	said := printedVerb(t, r.w, confirm).Findings
	if len(said) == 0 || said[len(said)-1].Rule != "converge-i" || said[len(said)-1].Path != rec || !strings.Contains(said[len(said)-1].Text, "Fix: correct `artifact:` in the record") {
		t.Errorf("the I line: %+v", said)
	}
	data, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range strings.Split(string(data), "\n") {
		if key, _, ok := strings.Cut(l, ":"); ok && (key == "artifact_sha_after" || key == "artifact_bytes_after") {
			l = key + ": PENDING"
		}
		lines = append(lines, l)
	}
	operAckPut(t, rec, strings.Join(lines, "\n"))
	if a := r.call("Agent", "", nil); a.Deny != "" {
		t.Errorf("a cut to come is held: %s", a.Deny)
	}
	operAckPut(t, rec, string(data))
}

// A revert filled in before its restore is held with a fix that says PENDING first; followed as printed, it lets the restore go, and
// the verification pass once the files are back.
func TestPrintedRevertBeforeRestore(t *testing.T) {
	r := operConvergeRig(t)
	r.pass(1, operOpenPass, "1", "0")
	r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
	r.say(operAckTyped, operAckRouted, `{"type":"user","timestamp":"2026-05-01T09:30:10Z","message":{"role":"user","content":"`+operPastWords+`"}}`)
	const first = "what the first pass reviewed\n"
	sha, art := seal.Sha([]byte(first)), filepath.Join(r.w.Root, "docs", "plan.md")
	operPastSwap(t, r.planning("s7", "x-adversarial-p1.md"), strings.Repeat("1", 64), sha)
	operAckPut(t, art, "what the second pass reviewed\n")
	rec := r.planning("s7", "x-resolution-p2.md")
	filled := operPastRecord(2, "REVERT_REPAIR", "\nartifact_sha_after: "+strings.Repeat("3", 64), "\nartifact: docs/plan.md\nartifact_sha_after: "+sha)
	operAckPut(t, rec, filled)
	deny := r.call("Agent", "", nil).Deny
	for _, want := range []string{"(" + round.ConvStateUnfilled + ")", "declares REVERT_REPAIR for x-adversarial-p2.md, which does not count", "Fix: write PENDING alone in both after fields and dispatch the restore", "which also removes a file only where the resolved pass reviewed it and the earlier pass did not", "If a file still differs once the restore and the commands the step runs after it are done, resolve it again in that record as a kind other than REVERT_REPAIR"} {
		if !strings.Contains(deny, want) {
			t.Errorf("the dispatch check does not say %q: %q", want, deny)
		}
	}
	operAckPut(t, rec, strings.NewReplacer("artifact_sha_after: "+sha, "artifact_sha_after: PENDING", "artifact_bytes_after: 800", "artifact_bytes_after: PENDING").Replace(filled))
	if a := r.call("Agent", "", nil); a.Deny != "" {
		t.Errorf("a restore to come is held: %s", a.Deny)
	}
	operAckPut(t, art, first)
	operAckPut(t, rec, filled)
	if a := r.call("Agent", "", nil); a.Deny != "" {
		t.Errorf("restored, and the dispatch is held: %s", a.Deny)
	}

	// A command of the step writes the restored file again. The last way out of the fix, followed as printed, ends in RESOLVED.
	const again, less = first + "what the step adds to it\n", "what is left\n"
	operAckPut(t, art, again)
	deny = r.call("Agent", "", nil).Deny
	if !strings.Contains(deny, "("+round.ConvStateUnfilled+")") || !strings.Contains(deny, "done, resolve it again in that record as a kind other than REVERT_REPAIR that `"+shcmdProgram+" "+round.ConvergeKindsVerb+" --series ") || !strings.Contains(deny, "as RUNNABLE, with PENDING alone in both after fields") {
		t.Fatalf("written again, and the dispatch check says %q", deny)
	}
	confirm := printedTicked(t, deny, shcmdProgram+" "+round.ConvergeStateVerb)
	printedAnswers(t, r.w, strings.Replace(confirm, round.ConvergeStateVerb, round.ConvergeKindsVerb, 1), 0, "KIND CUT_SCOPE RUNNABLE")
	cut := strings.Replace(filled, "resolution: REVERT_REPAIR", "resolution: CUT_SCOPE", 1)
	operAckPut(t, rec, strings.NewReplacer("artifact_sha_after: "+sha, "artifact_sha_after: PENDING", "artifact_bytes_after: 800", "artifact_bytes_after: PENDING").Replace(cut))
	printedAnswers(t, r.w, confirm, 0, round.ConvStateResolved)
	if a := r.call("Agent", "", nil); a.Deny != "" {
		t.Errorf("a cut to come is held: %s", a.Deny)
	}
	operAckPut(t, art, less)
	operAckPut(t, rec, strings.NewReplacer("artifact_sha_after: "+sha, "artifact_sha_after: "+seal.Sha([]byte(less)), "artifact_bytes_after: 800", "artifact_bytes_after: "+strconv.Itoa(len(less))).Replace(cut))
	printedAnswers(t, r.w, confirm, 0, round.ConvStateResolved)
	if a := r.call("Agent", "", nil); a.Deny != "" {
		t.Errorf("cut, and the dispatch is held: %s", a.Deny)
	}
}

// The denial of a hard block that offers a restore says what to do when a command of the step writes the restored file again, also after
// that has happened. Two denials that offer no restore do not say it: that of a cut that was not made, and that of the same stop when a
// later pass ran past it, which does name the kind.
func TestPrintedRevertStill(t *testing.T) {
	const still = "If a file still differs once the restore and the commands the step runs after it are done, resolve it again in that record as a kind other than REVERT_REPAIR"
	r := operConvergeRig(t)
	r.pass(1, operOpenPass, "1", "0")
	r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
	r.say(operAckTyped, operAckRouted, `{"type":"user","timestamp":"2026-05-01T09:30:10Z","message":{"role":"user","content":"`+operPastWords+`"}}`)
	holds := func(name, offers string, want int) {
		t.Helper()
		deny := r.call("Agent", "", nil).Deny
		if !strings.Contains(deny, "HAS STOPPED ("+round.ConvStateDivergent+")") || !strings.Contains(deny, offers) || strings.Count(deny, still) != want {
			t.Errorf("%s: the sentence %d times, want %d: %s", name, strings.Count(deny, still), want, deny)
		}
	}
	const restore = "REVERT_REPAIR    put the artifact back to a state an earlier pass actually reviewed"
	holds("no record", restore, 1)
	printedAnswers(t, r.w, printedTicked(t, r.call("Agent", "", nil).Deny, shcmdProgram+" "+round.ConvergeKindsVerb), 0, "KIND CUT_SCOPE RUNNABLE")
	rec := r.planning("s7", "x-resolution-p2.md")
	operAckPut(t, rec, operPastRecord(2, "REVERT_REPAIR")) // filled from a disk that holds what no pass reviewed
	holds("restored and written again", restore, 1)
	operAckPut(t, filepath.Join(r.w.Root, "docs", "plan.md"), "what the second pass reviewed\n")
	operAckPut(t, rec, operPastRecord(2, "CUT_SCOPE", "\nscope_delta: ", "\nartifact: docs/plan.md\nscope_delta: "))
	if deny := r.call("Agent", "", nil).Deny; !strings.Contains(deny, "IS NOT FILLED IN ("+round.ConvStateUnfilled+")") || !strings.Contains(deny, "dispatch the cut the record authorizes") || strings.Contains(deny, still[:len("If a file still differs")]) {
		t.Errorf("a cut that was not made: %s", deny)
	}
	if err := os.Remove(rec); err != nil {
		t.Fatal(err)
	}
	r.pass(3, operOpenPass, "1", "0")
	holds("a later pass ran past it", "REVERT_REPAIR\n   where `x-adversarial-p3.md` reviewed bytes an earlier pass had reviewed", 0)
}

// Where the only fix of an unfilled record is another kind, both checks say whose choice that is, and that nothing is owed or escalated
// for filling the fields alone. A pass that cannot be judged as written is no record, and its text says neither.
func TestPrintedKindChosen(t *testing.T) {
	const chosen = "a changed kind is the operator's choice and is settled first: that same record then cites either a new timed decision, under a new id, that recommends that kind, or operator words that name it"
	r := operConvergeRig(t)
	r.pass(1, operOpenPass, "1", "0")
	r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
	r.say(operAckTyped, operAckRouted, `{"type":"user","timestamp":"2026-05-01T09:30:10Z","message":{"role":"user","content":"`+operPastWords+`"}}`)
	operPastSwap(t, r.planning("s7", "x-adversarial-p1.md"), strings.Repeat("1", 64), strings.Repeat("2", 64))
	rec := r.planning("s7", "x-resolution-p2.md")
	operAckPut(t, rec, operPastRecord(2, "REVERT_REPAIR", "\nartifact_sha_after: "+strings.Repeat("3", 64), "\nartifact_sha_after: "+strings.Repeat("2", 64)))
	texts := operPastTexts(r)
	for who, text := range texts {
		if strings.Count(text, chosen) != 2 || !strings.Contains(text, "reviewed the same bytes as x-adversarial-p2.md. Fix: resolve it again in that record as a kind other than REVERT_REPAIR") ||
			!strings.Contains(strings.ReplaceAll(text, "\n", " "), "NO OPERATOR DECISION IS OWED for filling the fields: ") || strings.Contains(text, "do not escalate this") || !strings.Contains(text, "a second record") {
			t.Errorf("%s: %s", who, text)
		}
		printedAnswers(t, r.w, printedTicked(t, text, shcmdProgram+" "+round.ConvergeKindsVerb), 0, "KIND CUT_SCOPE RUNNABLE")
	}
	if err := os.Remove(rec); err != nil {
		t.Fatal(err)
	}
	operPastSwap(t, r.planning("s7", "x-adversarial-p2.md"), "findings_major: 0", "findings_major: 010")
	for who, text := range operPastTexts(r) {
		if !strings.Contains(text, "CANNOT BE JUDGED AS WRITTEN") || strings.Contains(text, chosen) || strings.Contains(text, "NO OPERATOR DECISION") {
			t.Errorf("%s, a pass not judged: %s", who, text)
		}
	}
}

// A record that rests on a pass without its artifact_sha holds a dispatch and a stop for the pass, in the same words: what is missing, who writes it, when the operator is asked and
// that the edit is held while paused. With the line put in the dispatch goes, and a record that waits to be filled in keeps its own text.
func TestOperAckOwes(t *testing.T) {
	r := operOwesRig(t)
	pass, rec := r.pass(1, "DIVERGENT_HARD_BLOCK", "2", "0"), r.planning("s7", "x-resolution-p1.md")
	line := "artifact_sha: " + strings.Repeat("1", 64) + "\n"
	operPastSwap(t, pass, line, "")
	operAckPut(t, rec, operPastRecord(1, "CUT_SCOPE"))
	operPastCut(t, r, rec, "2")
	texts := operPastTexts(r)
	for who, text := range texts {
		said := strings.Join(base.FieldsAwk(text), " ")
		for _, want := range []string{"A REVIEW PASS DOES NOT NAME THE BYTES IT REVIEWED (UNFILLED", "put into the block of " + pass + " the line `artifact_sha: ",
			"What is missing is the `artifact_sha:` line of the pass named above, not a field of the record. You write it into that pass; write no second record.",
			"Where none holds, put none in and ask the operator.", "While the pipeline is paused the lead's own edit of a pass is held as well"} {
			if !strings.Contains(said, want) {
				t.Errorf("%s: no %q in %s", who, want, text)
			}
		}
		if strings.Contains(said, "IS NOT FILLED IN") || strings.ContainsAny(text, "~{") {
			t.Errorf("%s: %s", who, text)
		}
		printedAnswers(t, r.w, printedTicked(t, text, shcmdProgram+" "+round.ConvergeStateVerb), 1, "UNFILLED")
		printedTaken(t, r.w, printedTicked(t, text, shcmdProgram+" "+steer.VerbSessionClearPause))
	}
	if !strings.Contains(r.log(), "- UNFILLED at x-adversarial-p1.md; a pass that a resolution record rests on names no artifact_sha\n") {
		t.Errorf("the row: %s", r.log())
	}
	operPastSwap(t, pass, "\ninvoked_at: ", "\n"+line+"invoked_at: ")
	if deny := r.call("Agent", "", nil).Deny; deny != "" {
		t.Errorf("named: %s", deny)
	}
	for who, text := range texts {
		if res := printedVerb(t, r.w, printedTicked(t, text, shcmdProgram+" "+round.ConvergeStateVerb)); strings.Contains(string(res.Printed), "UNFILLED") {
			t.Errorf("%s: confirmed as %s", who, res.Printed)
		}
	}
	operPastSwap(t, rec, "artifact_bytes_after: 800", "artifact_bytes_after: PENDING soon")
	for who, text := range operPastTexts(r) {
		if !strings.Contains(text, "A RESOLUTION RECORD IS NOT FILLED IN (UNFILLED") || strings.Contains(text, "What is missing is") {
			t.Errorf("%s, a record not filled in: %s", who, text)
		}
	}
}

// operOwesRig is a project that installed a release before every pass that asks a pass for its artifact_sha, and whose operator spoke.
func operOwesRig(t *testing.T) *operAckRig {
	t.Helper()
	w, c, _ := operOwesMade.Copy(t)
	r := operAckRigOver(t, w, c, operAckTyped).converge()
	r.say(operAckTyped, operAckRouted, `{"type":"user","timestamp":"2026-05-01T09:30:10Z","message":{"role":"user","content":"`+operPastWords+`"}}`)
	return r
}

// The same where the state is not UNFILLED: over the ceiling, and where a later pass ran past the stop. Both texts lead with the pass, ask the
// operator for nothing else, and with the line put in what is left of the stop is said.
func TestOperAckOwesOtherStops(t *testing.T) {
	for _, c := range []struct {
		name, state, ceiling string
		later, unmade        bool
		then                 string // what both texts say with the sha named; "" for a series that goes on
	}{
		{"over the ceiling", round.ConvStateCeiling, "0", false, false, ""},
		{"over the ceiling, and the cut not made", round.ConvStateCeiling, "0", false, true, "HAS STOPPED (" + round.ConvStateCeiling},
		{"a pass ran past the stop", round.ConvStateDivergent, "", true, false, "x-resolution-p1.md"},
	} {
		r := operOwesRig(t)
		r.c.SetEnv(round.ConvReleaseCeilingEnv, c.ceiling)
		pass, rec := r.pass(1, "DIVERGENT_HARD_BLOCK", "2", "0"), r.planning("s7", "x-resolution-p1.md")
		if c.later {
			r.pass(2, operOpenPass, "1", "0")
		}
		line := "artifact_sha: " + strings.Repeat("1", 64) + "\n"
		operPastSwap(t, pass, line, "")
		operAckPut(t, rec, operPastRecord(1, "CUT_SCOPE"))
		if !c.unmade {
			operPastCut(t, r, rec, "2")
		}
		for who, text := range operPastTexts(r) {
			if !strings.Contains(text, "A REVIEW PASS DOES NOT NAME THE BYTES IT REVIEWED ("+c.state) || !strings.Contains(text, "put into the block of "+pass+" the line `artifact_sha: ") ||
				!strings.Contains(text, operAckFill(operAckOwesWords, "`{CONFIRM}`", printedTickedWhole(t, text, round.ConvergeStateVerb), "`{CLEAR}`", printedTickedWhole(t, text, steer.VerbSessionClearPause))) ||
				strings.Contains(text, "TIMED decision") || strings.Contains(text, "artifact_sha_after") {
				t.Errorf("%s, %s: %s", c.name, who, text)
			}
		}
		operPastSwap(t, pass, "\ninvoked_at: ", "\n"+line+"invoked_at: ")
		for who, text := range operPastTexts(r) {
			if strings.Contains(text, "DOES NOT NAME THE BYTES") || c.then != "" && !strings.Contains(text, c.then) {
				t.Errorf("%s, named, %s: %s", c.name, who, text)
			}
		}
		if deny := r.call("Agent", "", nil).Deny; (deny == "") != (c.then == "") {
			t.Errorf("%s, named: %s", c.name, deny)
		}
	}
}

// printedTickedWhole is a command as a text prints it, its backticks with it.
func printedTickedWhole(t *testing.T, text, verb string) string {
	t.Helper()
	return "`" + printedTicked(t, text, shcmdProgram+" "+verb) + "`"
}

// operPastTexts is what the dispatch check and the Stop check say of a series.
func operPastTexts(r *operAckRig) map[string]string {
	said := lifeSeriesLive(r.w, lifeSeriesAsk(r.w, Payload{TranscriptPath: r.transcript}, operConvergePlanning(r.w), true))
	return map[string]string{"the dispatch check": r.call("Agent", "", nil).Deny, "the Stop check": lifeSeriesReason(lifeStopSaid{Facts: lifeStopFacts{Series: said}})}
}

// operPastLine puts a line into the provenance block of a pass.
func operPastLine(t *testing.T, pass, line string) {
	t.Helper()
	operPastSwap(t, pass, "\nverdict: ", "\n"+line+"\nverdict: ")
}

func operPastSwap(t *testing.T, pass, was, now string) {
	t.Helper()
	data, err := os.ReadFile(pass)
	if err != nil {
		t.Fatal(err)
	}
	operAckPut(t, pass, strings.Replace(string(data), was, now, 1))
}

// What stands already of the record decides which exit both texts print. Each exit, done as printed, lets a dispatch go, or, where the
// later pass is set aside, leaves the stop of the last pass.
func TestPrintedPastWays(t *testing.T) {
	const p2, p3, rec = "x-adversarial-p2.md", "x-adversarial-p3.md", "x-resolution-p2.md"
	for _, c := range []struct {
		name    string
		make    func(t *testing.T, r *operAckRig)
		want    []string // in both texts
		without string   // in neither
		do      func(t *testing.T, r *operAckRig)
		then    string // the state then; "" for a dispatch that is let go
	}{
		{"the same bytes", func(t *testing.T, r *operAckRig) {
			data, err := os.ReadFile(r.planning("s7", p3))
			if err != nil {
				t.Fatal(err)
			}
			operAckPut(t, r.planning("s7", p3), strings.Replace(string(data), strings.Repeat("3", 64), strings.Repeat("2", 64), 1))
		}, []string{"`" + p3 + "` ran after `" + p2 + "` on the SAME bytes", "Then move `" + p3 + "`, and nothing else, into a subdirectory"}, "ASK THE OPERATOR", func(t *testing.T, r *operAckRig) {
			data, err := os.ReadFile(r.planning("s7", p3))
			if err != nil {
				t.Fatal(err)
			}
			operAckPut(t, r.planning("s7", "aside", p3), string(data))
			if err := os.Remove(r.planning("s7", p3)); err != nil {
				t.Fatal(err)
			}
		}, round.ConvStateDivergent},
		{"a record that stands", func(t *testing.T, r *operAckRig) {
			operAckPut(t, r.planning("s7", rec), operPastRecord(2, "CHANGE_APPROACH"))
		}, []string{"`" + rec + "`, the resolution record for `" + p2 + "`, is there, and nothing in it is refused so far", "put `resolves_divergence: " + rec + "`"}, "ASK THE OPERATOR", func(t *testing.T, r *operAckRig) {
			operPastLine(t, r.planning("s7", p3), "resolves_divergence: "+rec)
		}, ""},
		{"a record that does not stand", func(t *testing.T, r *operAckRig) {
			operAckPut(t, r.planning("s7", rec), operPastRecord(2, "CHANGE_APPROACH", "options_presented: 3", "options_presented: 1"))
		}, []string{"3. RECORD. Mend `" + rec + "`, the record for `" + p2 + "` that is there", "skip step 2", "put `resolves_divergence: " + rec + "`"}, "ending `-resolution-p", func(t *testing.T, r *operAckRig) {
			operAckPut(t, r.planning("s7", rec), operPastRecord(2, "CHANGE_APPROACH"))
			operPastLine(t, r.planning("s7", p3), "resolves_divergence: "+rec)
		}, ""},
		{"a pass that names a record that is not there", func(t *testing.T, r *operAckRig) {
			operPastLine(t, r.planning("s7", p3), "resolves_divergence: x-resolution-p2-one.md")
		}, []string{"3. RECORD. Write the resolution record as `x-resolution-p2-one.md`", "LEAVE `" + p3 + "` AS IT IS"}, "Then edit", func(t *testing.T, r *operAckRig) {
			operAckPut(t, r.planning("s7", "x-resolution-p2-one.md"), operPastRecord(2, "CHANGE_APPROACH"))
		}, ""},
		{"a pass that declares none", func(t *testing.T, r *operAckRig) {
			operPastLine(t, r.planning("s7", p3), "resolves_divergence: none")
		}, []string{"3. RECORD. Write the resolution record beside the passes", "as the only line of that key, in place of one that is there"}, "`none`", func(t *testing.T, r *operAckRig) {
			operAckPut(t, r.planning("s7", rec), operPastRecord(2, "CHANGE_APPROACH"))
			operPastSwap(t, r.planning("s7", p3), "resolves_divergence: none", "resolves_divergence: "+rec)
		}, ""},
		{"a pass that names a file that is not there, beside a record that stands", func(t *testing.T, r *operAckRig) {
			operAckPut(t, r.planning("s7", rec), operPastRecord(2, "CHANGE_APPROACH"))
			operPastLine(t, r.planning("s7", p3), "resolves_divergence: x-resolution-p2b.md")
		}, []string{"`" + rec + "`, the resolution record for `" + p2 + "`, is there", "put `resolves_divergence: " + rec + "`", "in place of one that is there"}, "ASK THE OPERATOR", func(t *testing.T, r *operAckRig) {
			operPastSwap(t, r.planning("s7", p3), "x-resolution-p2b.md", rec)
		}, ""},
		{"a pass that names the record of another pass", func(t *testing.T, r *operAckRig) {
			operAckPut(t, r.planning("s7", "x-resolution-p1.md"), operPastRecord(1, "CHANGE_APPROACH", "options_presented: 3", "options_presented: 1"))
			operPastLine(t, r.planning("s7", p3), "resolves_divergence: x-resolution-p1.md")
		}, []string{"Leave `x-resolution-p1.md` alone", "its `resolves_divergence:` names `x-resolution-p1.md`. Put the\n   new record's file name there"}, "LEAVE `", func(t *testing.T, r *operAckRig) {
			operAckPut(t, r.planning("s7", rec), operPastRecord(2, "CHANGE_APPROACH"))
			operPastSwap(t, r.planning("s7", p3), "x-resolution-p1.md", rec)
		}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := operConvergeRig(t)
			r.pass(1, operOpenPass, "1", "0")
			r.pass(2, "DIVERGENT_HARD_BLOCK", "2", "0")
			r.pass(3, operOpenPass, "1", "0")
			r.say(operAckTyped, operAckRouted, `{"type":"user","timestamp":"2026-05-01T09:30:10Z","message":{"role":"user","content":"`+operPastWords+`"}}`)
			c.make(t, r)
			texts := operPastTexts(r)
			for who, text := range texts {
				for _, want := range append(c.want, "HAS STOPPED (DIVERGENT") {
					if !strings.Contains(text, want) {
						t.Errorf("%s does not say %q: %s", who, want, text)
					}
				}
				if strings.Contains(text, c.without) || strings.ContainsAny(text, "~{") {
					t.Errorf("%s: %s", who, text)
				}
			}
			printedTaken(t, r.w, printedTicked(t, texts["the dispatch check"], shcmdProgram+" "+steer.VerbSessionClearPause))
			c.do(t, r)
			deny := r.call("Agent", "", nil).Deny
			if (deny != "") != (c.then != "") || !strings.Contains(deny, c.then) || c.then != "" && !strings.Contains(deny, "NEXT PASS NUMBER") {
				t.Errorf("done as printed, and the dispatch says %q", deny)
			}
		})
	}
}

// Past the ceiling the newest release may be for a pass that a later one ran past. Both texts name that record, that pass and the last
// one, and either way out lets a dispatch go.
func TestPrintedPastCeiling(t *testing.T) {
	r := operConvergeRig(t)
	r.c.SetEnv(round.ConvReleaseCeilingEnv, "0")
	r.pass(1, "DIVERGENT_HARD_BLOCK", "1", "0")
	r.pass(2, operOpenPass, "1", "0")
	r.pass(3, operOpenPass, "1", "0")
	r.say(operAckTyped, operAckRouted, `{"type":"user","timestamp":"2026-05-01T09:30:10Z","message":{"role":"user","content":"`+operPastWords+`"}}`)
	one := r.planning("s7", "x-resolution-p1.md")
	operAckPut(t, one, operPastRecord(1, "CHANGE_APPROACH"))
	operPastLine(t, r.planning("s7", "x-adversarial-p2.md"), "resolves_divergence: x-resolution-p1.md")
	texts := operPastTexts(r)
	for who, text := range texts {
		for _, want := range []string{"HAS STOPPED (CEILING", "Its newest release is `x-resolution-p1.md`, for `x-adversarial-p1.md`", "`x-adversarial-p2.md` ran after `x-adversarial-p1.md`",
			"`x-adversarial-p3.md` is the last pass", "write in `x-resolution-p1.md` the kind", "as `artifact_sha_after` the `artifact_sha` of `x-adversarial-p2.md`", "the change it records is not what `x-adversarial-p2.md` read", "It says `resolves: x-adversarial-p3.md`"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s does not say %q: %s", who, want, text)
			}
		}
		if strings.ContainsAny(text, "~{") {
			t.Errorf("%s: %s", who, text)
		}
		printedProceed(t, text)
	}
	if !strings.Contains(r.log(), "- CEILING at x-adversarial-p1.md; released more often than the ceiling allows") {
		t.Errorf("log %q", r.log())
	}
	confirm := printedTicked(t, texts["the Stop check"], shcmdProgram+" "+round.ConvergeStateVerb)
	printedAnswers(t, r.w, confirm, 1, round.ConvStateCeiling)
	operAckPut(t, one, operPastRecord(1, "CUT_SCOPE"))
	printedAnswers(t, r.w, confirm, 0, round.ConvStateContinue)
	operAckPut(t, one, operPastRecord(1, "CHANGE_APPROACH"))
	three := r.planning("s7", "x-resolution-p3.md")
	operAckPut(t, three, operPastRecord(3, "CUT_SCOPE"))
	operPastUnmade(t, r, three, "x-adversarial-p3.md")
	operPastCut(t, r, three, "4")
	printedAnswers(t, r.w, confirm, 0, round.ConvStateContinue)
	if a := r.call("Agent", "", nil); a.Deny != "" {
		t.Errorf("cut after the last pass, and the dispatch is held: %s", a.Deny)
	}
}
