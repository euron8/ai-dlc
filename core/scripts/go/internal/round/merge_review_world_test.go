package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// mergeReviewTestTree is a repository a test commits to.
type mergeReviewTestTree struct {
	t *testing.T
	w base.World
}

func (r mergeReviewTestTree) git(args ...string) string {
	r.t.Helper()
	args = append([]string{"-c", "user.name=t", "-c", "user.email=t@localhost", "-c", "commit.gpgsign=false"}, args...)
	out := mergeGitPlain(r.w, r.w.Root, args...)
	if out.Err != nil || out.Exit != 0 {
		r.t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

func (r mergeReviewTestTree) write(path, text string) {
	r.t.Helper()
	path = r.w.Root + "/" + path
	if err := r.w.FS.Mkdir(path[:strings.LastIndexByte(path, '/')], 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := r.w.FS.WriteFile(path, []byte(text), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// commit replaces everything tracked with the given files and returns the tree as a frozen one.
func (r mergeReviewTestTree) commit(files map[string]string) mergeReviewFrozen {
	r.t.Helper()
	r.git("rm", "-r", "-q", "--ignore-unmatch", ".")
	for p, text := range files {
		r.write(p, text)
	}
	r.git("add", "-A")
	r.git("commit", "-q", "--allow-empty", "-m", "c")
	sha := r.git("rev-parse", "HEAD")
	return mergeReviewFrozen{Worktree: r.w.Root, Base: sha, Sha: sha}
}

// Must-not 19, 27: what the marker writer at the frozen sha says, and the Go tree.
func TestMergeReviewEngineAt(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	r := mergeReviewTestTree{t, w}
	installed := mergeReviewPlaces(mergeReviewWaitFile)[0]
	goInstalled := mergeReviewPlaces(mergeReviewGoTree)[0]
	knows, old := "#!/bin/bash\n"+mergeReviewKeyWriter+"\n", "#!/bin/bash\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  mergeReviewEngine
	}{
		{"the shell writer knows the key", map[string]string{installed: knows}, mergeReviewEngine{State: "present", At: installed}},
		{"it does not", map[string]string{mergeReviewWaitFile: old}, mergeReviewEngine{State: "absent", At: mergeReviewWaitFile}},
		{"the installed place wins", map[string]string{installed: old, mergeReviewWaitFile: knows}, mergeReviewEngine{State: "absent", At: installed}},
		{"in neither place", map[string]string{"a": "b"}, mergeReviewEngine{State: "unreadable", At: ""}},
		{"the Go tree alone", map[string]string{mergeReviewGoTree + "/go.mod": "m"}, mergeReviewEngine{State: "present", At: mergeReviewGoTree}},
		{"the installed Go tree beside an old writer", map[string]string{goInstalled + "/go.mod": "m", installed: old}, mergeReviewEngine{State: "present", At: goInstalled}},
		{"a file in the Go tree's place", map[string]string{mergeReviewGoTree: "m"}, mergeReviewEngine{State: "unreadable", At: ""}},
	} {
		if got := mergeReviewEngineAt(w, r.commit(c.files)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
	at := r.commit(map[string]string{installed: old})
	at.Sha = strings.Repeat("1", 40)
	if got := mergeReviewEngineAt(w, at); got.State != mergeReviewEngineUnreadable {
		t.Errorf("no such commit: %+v", got)
	}
	at.Worktree += "/none"
	if got := mergeReviewEngineAt(w, at); got.State != mergeReviewEngineUnreadable {
		t.Errorf("no such worktree: %+v", got)
	}
}

// Must-not 21, 27: the qa role file at the frozen sha decides the count-only rule.
func TestMergeReviewSeverityAt(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	r := mergeReviewTestTree{t, w}
	installed, dist := mergeReviewPlaces(mergeReviewRoleDir + "qa.md")[0], mergeReviewRoleDir+"qa.md"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  mergeReviewSeverityEra
	}{
		{"containers", map[string]string{installed: "## Verdict\n## Findings\n### Critical\n"}, mergeReviewSeverityEra{State: "severity", Path: installed}},
		{"none", map[string]string{dist: "## Verdict\n## Findings\n"}, mergeReviewSeverityEra{State: "legacy", Path: dist}},
		{"no role file", map[string]string{"a": "b"}, mergeReviewSeverityEra{State: "unreadable", Path: ""}},
	} {
		if got := mergeReviewSeverityAt(w, r.commit(c.files)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Must-not 27, 41: the advisor line's era, tracked, on disk and unreadable; a replaced blob is not followed.
func TestMergeReviewAdvisorAt(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	r := mergeReviewTestTree{t, w}
	role := mergeReviewPlaces(mergeReviewRoleDir + "qa.md")[0]
	says := "one " + mergeReviewAdvisorSentinel + " line\n"

	at := r.commit(map[string]string{role: says})
	if e := mergeReviewAdvisorAt(w, at, "qa.md"); e.State != mergeReviewEraPresent || e.Why != "; "+role+" at "+at.Sha+" prescribes it" {
		t.Errorf("tracked, prescribed: %+v", e)
	}
	r.write("other", "nothing\n")
	r.git("replace", r.git("rev-parse", "HEAD:"+role), r.git("hash-object", "-w", "other"))
	if e := mergeReviewAdvisorAt(w, at, "qa.md"); e.State != mergeReviewEraPresent {
		t.Errorf("a replace ref changed the answer: %+v", e)
	}
	at = r.commit(map[string]string{role: "older\n"})
	r.write(role, says) // a later edit on disk does not count
	if e := mergeReviewAdvisorAt(w, at, "qa.md"); e.State != mergeReviewEraLegacy || e.Path != role+" at "+at.Sha {
		t.Errorf("tracked, not prescribed: %+v", e)
	}
	r.git("checkout", "-q", "--", ".")
	at = r.commit(map[string]string{"a": "b"})
	if e := mergeReviewAdvisorAt(w, at, "qa.md"); e.State != mergeReviewEraUnreadable || !strings.Contains(e.Why, "qa.md cannot be read at the frozen sha "+at.Sha) {
		t.Errorf("nowhere: %+v", e)
	}
	r.write(role, says)
	if e := mergeReviewAdvisorAt(w, at, "qa.md"); e.State != mergeReviewEraDisk || !strings.Contains(e.Why, "is untracked at "+at.Sha) {
		t.Errorf("on disk, prescribed: %+v", e)
	}
	r.write(role, "older\n")
	if e := mergeReviewAdvisorAt(w, at, "qa.md"); e.State != mergeReviewEraLegacy {
		t.Errorf("on disk, not prescribed: %+v", e)
	}
}

// Must-not 28, 41: a named file is tracked at the frozen sha or changed by the range.
func TestMergeReviewTracked(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	r := mergeReviewTestTree{t, w}
	first := r.commit(map[string]string{"a/gone.go": "1", "a/kept.go": "1"})
	at := r.commit(map[string]string{"a/kept.go": "1", "a/né.go": "2"})
	at.Base = first.Sha
	r.write("a/later.go", "3")
	r.git("add", "-A")
	r.git("commit", "-q", "-m", "after")
	for path, want := range map[string]string{
		"a/kept.go": "", "a/gone.go": "", "a/né.go": "",
		"a/later.go": "f:7 'Files:' entry 'a/later.go' is neither tracked at the frozen sha " + at.Sha,
		"kept.go":    "is neither tracked",
	} {
		var known mergeReviewTracked
		mergeReviewTestRefused(t, path, known.Check(w, at, []mergeReviewFileEntry{{7, path}}, "f", "01"), want)
	}
	var known mergeReviewTracked
	bad := at
	bad.Base = "nothing"
	r1 := known.Check(w, bad, []mergeReviewFileEntry{{7, "a/kept.go"}}, "f", "01")
	mergeReviewTestRefused(t, "no such base", r1, "cannot list the files tracked")
	if r1 != nil && (r1.Exit != 2 || r1.Owner != "lead") {
		t.Errorf("no such base: %+v", r1)
	}
	mergeReviewTestRefused(t, "no frozen sha", known.Check(w, mergeReviewFrozen{}, []mergeReviewFileEntry{{7, "x"}}, "f", "01"), "")
}

// Must-not 18, 42: the verdict of one review file, in both layouts.
func TestMergeReadVerdict(t *testing.T) {
	step := "text\n" + mergeReviewTestDirective + "\n"
	role := "## Verdict\nPASS | NEEDS_REWORK\n"
	for _, layout := range []struct {
		name  string
		opts  []basetest.Option
		place int
	}{{"installed", []basetest.Option{basetest.Installed()}, 0}, {"distribution", nil, 1}} {
		w, _ := basetest.World(t, layout.opts...)
		r := mergeReviewTestTree{t, w}
		stepPath, rolePath := mergeReviewPlaces(mergeReviewGateFile)[layout.place], mergeReviewPlaces(mergeReviewRoleDir + "qa.md")[layout.place]
		r.write(stepPath, step)
		r.write(rolePath, role)
		r.write("st/q.md", "")
		for _, c := range []struct {
			name, text, line string
			exit             int
		}{
			{"sound", "## Verdict\n\nPASS\n", "VERDICT: st/q.md verdict=PASS\n", 0},
			{"said twice", "Verdict: PASS\nDecision: PASS.\n", "VERDICT: st/q.md verdict=PASS\n", 0},
			{"no match", "PASS\n", "REFUSED: st/q.md matches Check 1's verdict pattern 0 time(s), so it carries no verdict to read [owner: serial]\n", 1},
			{"two values", "Verdict: PASS\nVerdict: NEEDS_REWORK\n", "REFUSED: st/q.md matches Check 1's verdict pattern 2 time(s) reading 2 different values (PASS NEEDS_REWORK); one review file carries one verdict [owner: serial]\n", 1},
			{"not the gate's", "Verdict: APPROVED\n", "REFUSED: Check 1 reads 'APPROVED' from st/q.md, which is not one of PASS NEEDS_REWORK (qa.md's ## Verdict set) [owner: serial]\n", 1},
		} {
			r.write("st/q.md", c.text)
			mergeReviewTestVerdict(t, layout.name+", "+c.name, w, "st/q.md", "qa", c.line, c.exit)
		}
		mergeReviewTestVerdict(t, "a directory", w, "st", "qa", "REFUSED: st is not a regular file; name the review file whose verdict is read [owner: serial]\n", 1)
		mergeReviewTestVerdict(t, "a missing file", w, "no/q.md", "qa", "REFUSED: no/q.md is not a regular file; name the review file whose verdict is read [owner: serial]\n", 1)
		mergeReviewTestVerdict(t, "no such gate", w, "st/q.md", "QA", "REFUSED: --gate 'QA' is not code-review or qa [owner: serial]\n", 2)
		mergeReviewTestVerdict(t, "no role file", w, "st/q.md", "code-review", "REFUSED: code-reviewer.md is not readable in either layout under "+w.Root+" [owner: serial]\n", 2)

		r.write("st/q.md", "Verdict: PASS\n")
		r.write(rolePath, "## Verdict\nPASS\n")
		mergeReviewTestVerdict(t, "no verdict set", w, "st/q.md", "qa", "REFUSED: qa.md's ## Verdict template declares '', not exactly PASS NEEDS_REWORK; the worst-of ranking orders only those two [owner: serial]\n", 2)
		r.write(rolePath, role)
		r.write(stepPath, step+step)
		mergeReviewTestVerdict(t, "two patterns", w, "st/q.md", "qa", "REFUSED: found 2 `grep -inE '<pattern>' <review-file>` directives in "+w.Root+"/"+stepPath+" (want exactly 1); Check 1's pattern is derived, never retyped [owner: serial]\n", 2)
		if err := w.FS.Remove(w.Root + "/" + stepPath); err != nil {
			t.Fatal(err)
		}
		mergeReviewTestVerdict(t, "no step file", w, "st/q.md", "qa", "REFUSED: gate-validation.md is not readable in either layout under "+w.Root+" [owner: serial]\n", 2)
	}
}

func mergeReviewTestVerdict(t *testing.T, name string, w base.World, path, gate, line string, exit int) {
	t.Helper()
	var out strings.Builder
	w.Stdout = &out
	res := MergeReadVerdict(w, path, gate)
	if out.String() != line || res.Exit != exit {
		t.Errorf("%s: exit %d, %q\nwant %d, %q", name, res.Exit, out.String(), exit, line)
	}
	if (res.Values["verdict"] != "") != (exit == 0) {
		t.Errorf("%s: values %v", name, res.Values)
	}
}

// Must-not 42: every rule of a gate, read together.
func TestMergeReviewLoad(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	r := mergeReviewTestTree{t, w}
	r.write(mergeReviewPlaces(mergeReviewGateFile)[0], mergeReviewTestDirective+"\n")
	role := mergeReviewPlaces(mergeReviewRoleDir + "qa.md")[0]
	r.write(role, "## Verdict\nPASS | NEEDS_REWORK\n## Findings\n### Critical\nClass: CODE | TEST\n### Important\n### Suggestions\n")
	l, bad := mergeReviewLoad(w, "qa", "lead")
	mergeReviewTestRefused(t, "sound", bad, "")
	if !l.Severity || l.Important != "Important" || len(l.Classes) != 2 || l.RolePath != w.Root+"/"+role || l.Legacy != "" {
		t.Errorf("%+v", l)
	}
	r.write(role, "## Verdict\nPASS | NEEDS_REWORK\n## Findings\n### Critical\n")
	_, bad = mergeReviewLoad(w, "qa", "lead")
	mergeReviewTestRefused(t, "one container", bad, "declares 1 severity container(s) ('Critical'), not exactly three")
}
