package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// mergeReviewSerialText is a sound serial review of the fixture's gate.
func mergeReviewSerialText(f *mergeReviewMainFx) string {
	return "# Review\n\nreviewed-sha: " + f.sha + "\nadvisor: called\n\n## Verdict\n" + f.best() + "\n\n" + mergeReviewMainRun +
		"\n## Acceptance Criteria\n\n| AC | Result | Evidence |\n|---|---|---|\n| AC1 | PASS | e |\n\n## Findings\n"
}

// mergeReviewSerialFx is the fixture with a serial review file, its recorded run and its dispatch record.
func mergeReviewSerialFx(t *testing.T, gate string, install, change map[string]string, why ...basetest.WhyChange) (f *mergeReviewMainFx, record, run string) {
	t.Helper()
	f = newMergeReviewMainFx(t, gate, 2, install, change, why...)
	k := "run." + filepath.Base(f.out) + "."
	run = k + "sha: " + f.sha + "\n" + k + "invocation: python3 -m pytest\n" + k + "result: 812 passed, 3 skipped\n"
	record = filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
	mergeRecordPut(t, record, run+"dispatch: "+f.base+"\n")
	mergeRecordPut(t, f.out, mergeReviewSerialText(f))
	return f, record, run
}

// check runs the serial check; want opens with "ok " when the file passes.
func (f *mergeReviewMainFx) check(name, file, want string, more ...string) {
	f.t.Helper()
	res, out := f.run(MergeCheckSerial, append([]string{file, "--gate", f.gate}, more...)...)
	text, ok := strings.CutPrefix(want, "ok ")
	if (res.Exit == 0) != ok || !strings.Contains(out, text) || ok != strings.Contains(out, "SERIAL-OK: "+file+" verdict="+res.Values["verdict"]+"\n") {
		f.t.Errorf("%s: exit %d %q, want %q", name, res.Exit, out, want)
	}
}

// Must-not 17, 21, 22, 23, 28: the rules of the file alone, under both gates.
func TestMergeCheckSerialFile(t *testing.T) {
	basetest.Beside(t)
	for _, gate := range []string{"code-review", "qa"} {
		f, record, run := mergeReviewSerialFx(t, gate, mergeReviewMainInstall(), nil)
		// With no range the run is looked for at the commit the file's own repository stands on.
		mergeRecordPut(t, record, strings.Replace(run, f.sha, f.base, 1))
		sound := mergeReviewSerialText(f)
		value := "\n" + f.best() + "\n"
		for _, c := range []struct{ name, old, with, want string }{
			{"sound", "", "", "ok "},
			{"no verdict", "## Verdict", "## Result", "matches Check 1's verdict pattern 0 time(s)"},
			{"one value twice", "# Review", "Verdict: " + f.best() + "\n", "ok "},
			{"two values", "# Review", "Verdict: NEEDS_REWORK\n", "reading 2 different values"},
			{"a value the gate has not", value, "\nFINE\n", "Check 1 reads 'FINE'"},
			{"no advisor line", "advisor: called\n", "", "carries no column-0 'advisor:' line"},
			{"a class there is none of", "## Findings\n", "## Findings\n### Critical\n#### F\nClass: OTHER\n", "OTHER"},
		} {
			mergeRecordPut(t, f.out, strings.Replace(sound, c.old, c.with, 1))
			f.check(gate+" "+c.name, f.out, c.want)
		}
		f.check("no file", f.out+"x", "is not a regular file")
		f.check("a directory", filepath.Dir(f.out), "is not a regular file")
		if gate == "qa" {
			for _, c := range []struct{ name, old, with, want string }{
				{"a FAIL row under a PASS", "| AC1 | PASS |", "| AC1 | FAIL |", "reads FAIL but the QA verdict is PASS"},
				{"no canonical run", mergeReviewMainRun, "", "carries no 'Canonical run:' line"},
				{"another result", "812 passed", "811 passed", "is not the recorded run's result"},
				{"a claim and no range", "`python3 -m pytest`", "none, only records changed", "no --story and --range were given"},
			} {
				mergeRecordPut(t, f.out, strings.Replace(sound, c.old, c.with, 1))
				f.check(c.name, f.out, c.want)
			}
			continue
		}
		mergeRecordPut(t, f.out, sound)
		f.check("a range under the other gate", f.out, "are read only under --gate qa", "--range", f.base, f.sha)
		f.check("a lead range under the other gate", f.out, "--lead-range is read only under --gate qa", "--lead-range", f.base, f.sha)
	}
}

// Must-not 28, 29, 32: the seat's own range and the lead's, with a dispatch record and without.
func TestMergeCheckSerialRanges(t *testing.T) {
	basetest.Beside(t)
	f, record, run := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	sound := mergeReviewSerialText(f)
	seat, lead := []string{"--range", f.base, f.sha}, []string{"--lead-range", "-", f.sha}
	f.check("the seat's range", f.out, "ok ", seat...)
	f.check("the lead's", f.out, "ok ", lead...)
	if _, out := f.run(MergeCheckSerial, append([]string{f.out, "--gate", "qa"}, lead...)...); strings.Contains(out, "LEGACY") {
		t.Errorf("a recorded dispatch: %q", out)
	}
	mergeRecordPut(t, record, run)
	f.check("no dispatch record", f.out, "ok LEGACY-UNRECORDED: s1-1-1 has no dispatch record at "+record, "--lead-range", f.base, f.sha)
	mergeRecordPut(t, record, run+"dispatch: "+f.base+"\x00\n")
	f.check("a dispatch value with a zero byte", f.out, "holds a zero byte", lead...)
	mergeRecordPut(t, record, run+"dispatch: "+f.base+"\nnote: \x00\n")
	f.check("a zero byte in another line, the lead's range", f.out, "holds a zero byte", lead...)
	f.check("a zero byte in another line, the seat's range", f.out, "holds a zero byte", seat...)
	mergeRecordPut(t, record, run+"dispatch: "+f.base+"\n")
	f.check("no such go-signal sha", f.out, "go-signal sha 'nowhere' is not a commit", "--lead-range", "-", "nowhere")

	for _, c := range []struct{ name, old, with, want string }{
		{"no reviewed sha", "reviewed-sha: " + f.sha + "\n", "", "carries 0 'reviewed-sha:' line(s)"},
		{"another", f.sha, f.base, "not the go-signal sha " + f.sha + " alone"},
		{"words after it", f.sha, f.sha + " (frozen)", "not the go-signal sha " + f.sha + " alone"},
	} {
		mergeRecordPut(t, f.out, strings.Replace(sound, c.old, c.with, 1))
		f.check(c.name, f.out, c.want, lead...)
		f.check(c.name+", the seat's range", f.out, "ok ", seat...)
	}
	mergeRecordPut(t, f.out, sound)
	mergeRecordPut(t, record, run+"dispatch: "+f.sha+"\n")
	f.check("a dispatch the review does not descend from", f.out, "does not descend from the dispatch sha", "--lead-range", "-", f.base)
	mergeRecordPut(t, record, run+"dispatch: "+f.base+"\n")

	for name, c := range map[string][2]string{
		"no story index":               {f.w.Root + "/" + mergePathReviews + "s1/qa-validation.md", "names no story index the lead record can be keyed on"},
		"a pass that is no number":     {f.w.Root + "/" + mergePathReviews + "s1/1-1-qa-validation-px.md", "carries pass marker -px; a pass suffix must be digits"},
		"outside the reviews":          {f.w.Root + "/x/s1/1-1-qa-validation.md", "in its own repository"},
		"in no sprint's directory":     {f.w.Root + "/" + mergePathReviews + "x/1-1-qa-validation.md", "in its own repository"},
		"in another repository's tree": {t.TempDir() + "/s1/1-1-qa-validation.md", "is not inside a git worktree"},
	} {
		mergeRecordPut(t, c[0], sound)
		f.check(name, c[0], c[1], lead...)
	}
	for suffix, want := range map[string]string{"p": "carries pass marker -p; a pass suffix must be digits", "p2x": "carries pass marker -p2x; a pass suffix must be digits", "p2": "ok "} {
		file := f.w.Root + "/" + mergePathReviews + "s1/1-1-qa-validation-" + suffix + ".md"
		mergeRecordPut(t, file, strings.Replace(sound, "\nPASS\n", "\nNEEDS_REWORK\n", 1)+"### Critical\n#### F\nClass: CODE\n")
		f.check("a pass, "+suffix, file, want)
		f.check("a pass over the seat's range, "+suffix, file, want, seat...)
	}
	if err := os.Symlink("s1", f.w.Root+"/"+mergePathReviews+"s2"); err != nil {
		t.Fatal(err)
	}
	f.check("through another sprint's name", f.w.Root+"/"+mergePathReviews+"s2/1-1-qa-validation.md", "names two sprints", lead...)
}

// Must-not 27, 41: the installed role file holds a review and never lets it off; under a recorded dispatch the role
// file at the dispatch sha decides alone, and a replaced one is not followed.
func TestMergeCheckSerialEras(t *testing.T) {
	basetest.Beside(t)
	role := mergeReviewPlaces(mergeReviewRoleDir + mergeEraQA)[0]
	none := mergeReviewMainInstall()
	none[role] = strings.Replace(none[role], mergeRecordHeldRole, "", 1)
	held := mergeReviewMainInstall()[role]
	type serial struct {
		f           *mergeReviewMainFx
		record, run string
	}
	shared := map[string]*serial{} // rows of one history take turns in it
	for _, c := range []struct {
		name        string
		install     map[string]string
		disk        string
		record      string // "dispatch" or ""
		over        string
		want, never string
	}{
		{"held throughout", mergeReviewMainInstall(), held, "dispatch", "--lead-range", "carries no 'Canonical run:' line", "(held"},
		{"none asked", none, none[role], "dispatch", "--lead-range", "ok LEGACY: canonical-run lines not checked", ""},
		{"a base that asks for none, recorded", none, held, "dispatch", "--lead-range", "ok LEGACY: canonical-run lines not checked", ""},
		{"a base that asks for none, the seat's word", none, held, "", "--lead-range", "has no dispatch record, and a seat-supplied base never decides the era", ""},
		{"a base that asks for none, the seat's range", none, held, "", "--range", "carries no 'Canonical run:' line", ""},
		{"an installed one that asks for none", mergeReviewMainInstall(), none[role], "", "--range", "under the project root, does not)", ""},
	} {
		h := shared[c.install[role]]
		if h == nil {
			h = &serial{}
			var why []basetest.WhyChange
			if c.install[role] == held { // the other history is never written by git
				why = append(why, basetest.BetweenRuns)
			}
			h.f, h.record, h.run = mergeReviewSerialFx(t, "qa", c.install, nil, why...)
			shared[c.install[role]] = h
		}
		f, record, run := h.f, h.record, h.run
		mergeRecordPut(t, f.w.Root+"/"+role, c.disk)
		if c.record != "" {
			run += "dispatch: " + f.base + "\n"
		}
		mergeRecordPut(t, record, run)
		mergeRecordPut(t, f.out, strings.Replace(mergeReviewSerialText(f), mergeReviewMainRun, "", 1))
		f.check(c.name, f.out, c.want, c.over, f.base, f.sha)
		if c.name != "held throughout" {
			continue
		}
		if _, out := f.run(MergeCheckSerial, f.out, "--gate", "qa", c.over, f.base, f.sha); strings.Contains(out, c.never) {
			t.Errorf("%s: %q", c.name, out)
		}
		mergeRecordPut(t, f.w.Root+"/x", none[role])
		mergeRecordGit(t, f.w, "", "replace", mergeRecordGit(t, f.w, "", "rev-parse", f.base+":"+role), mergeRecordGit(t, f.w, "", "hash-object", "-w", "x"))
		f.check("the role file replaced", f.out, c.want, c.over, f.base, f.sha)
		mergeRecordGit(t, f.w, "", "replace", "-d", mergeRecordGit(t, f.w, "", "rev-parse", f.base+":"+role))
	}
}

// Must-not 25: a claim over the seat's own range is decided from the base the story's first gate used.
func TestMergeCheckSerialBase(t *testing.T) {
	basetest.Beside(t)
	f, _, _ := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	a := mergeReviewCanonAsk{File: "r.md", Owner: mergeReviewSerialOwner, Repo: f.w.Root, Base: f.sha, Frozen: f.base, Story: "docs" + "/x.md"}
	mergeReviewTestRefused(t, "the ends the wrong way round", mergeReviewCanonExempt(f.w, a, &mergeReviewBind{ask: a}, "none, x"), "is not an ancestor of")
	a.Base, a.Frozen = f.base, f.sha
	mergeReviewTestRefused(t, "a story at neither end", mergeReviewCanonExempt(f.w, a, &mergeReviewBind{ask: a}, "none, x"), "is not the story's gate-1 base")
}
