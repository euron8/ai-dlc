package round

import (
	"testing"

	"ai-dlc/internal/basetest"
)

// put makes the entry at path, in a tree that holds nothing else but the file "a", a regular file, a directory,
// a link or a submodule, and commits it.
func (r mergeReviewTestTree) put(kind, path, text string) mergeReviewFrozen {
	r.t.Helper()
	at := r.commit(map[string]string{"a": text})
	switch kind {
	case mergeReviewKindFile:
		return r.commit(map[string]string{path: text})
	case mergeReviewKindDir:
		return r.commit(map[string]string{path + "/inner": text})
	case mergeReviewKindLink:
		r.git("update-index", "--add", "--cacheinfo", "120000,"+r.git("hash-object", "-w", "a")+","+path)
	case mergeReviewKindModule:
		r.git("update-index", "--add", "--cacheinfo", "160000,"+at.Sha+","+path)
	default:
		return at
	}
	r.git("commit", "-q", "-m", "c")
	sha := r.git("rev-parse", "HEAD")
	return mergeReviewFrozen{Worktree: r.w.Root, Base: sha, Sha: sha}
}

var mergeReviewTestIrregular = []string{mergeReviewKindDir, mergeReviewKindLink, mergeReviewKindModule}

// Must-not 21, 27, 42: what the frozen sha holds in a file's place must be a regular file.
func TestMergeReviewAtIrregular(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.BetweenRuns)
	r := mergeReviewTestTree{t, w}
	role := mergeReviewPlaces(mergeReviewRoleDir + "qa.md")[0]
	wait := mergeReviewPlaces(mergeReviewWaitFile)[0]
	for _, kind := range mergeReviewTestIrregular {
		at := r.put(kind, role, "text\n")
		says := role + " at " + at.Sha + " is " + kind + ", not a regular file"
		a, s := mergeReviewAdvisorAt(w, at, "qa.md"), mergeReviewSeverityAt(w, at)
		if a.State != mergeReviewEraIrregular || s.State != mergeReviewEraIrregular {
			t.Errorf("%s: advisor %+v, severity %+v", kind, a, s)
		}
		_, gate := mergeReviewAdvisorGate(nil, "f", "01", a)
		for name, refusal := range map[string]*mergeReviewRefusal{"advisor": a.Refusal("lead"), "severity": s.Refusal("lead"), "advisor gate": gate} {
			mergeReviewTestRefused(t, kind+", "+name, refusal, says)
			if refusal != nil && refusal.Exit != 1 {
				t.Errorf("%s, %s: exit %d", kind, name, refusal.Exit)
			}
		}
		at = r.put(kind, wait, "text\n")
		e := mergeReviewEngineAt(w, at)
		if e.State != mergeReviewEraIrregular || e.At != wait {
			t.Errorf("%s: engine %+v", kind, e)
		}
		mergeReviewTestRefused(t, kind+", engine", e.Refusal("lead"), wait+" at "+at.Sha+" is "+kind)
	}

	at := r.put(mergeReviewKindFile, role, "text\n")
	a, s := mergeReviewAdvisorAt(w, at, "qa.md"), mergeReviewSeverityAt(w, at)
	if a.State != mergeReviewEraLegacy || s.State != mergeReviewEraLegacy || a.Refusal("lead") != nil || s.Refusal("lead") != nil {
		t.Errorf("a regular file with neither: advisor %+v, severity %+v", a, s)
	}
	if e := mergeReviewEngineAt(w, r.put(mergeReviewKindFile, wait, "text\n")); e.State != mergeReviewEngineAbsent || e.Refusal("lead") != nil {
		t.Errorf("a regular writer with no key line: %+v", e)
	}
	at = r.put(mergeReviewKindNone, "", "text\n")
	if e := mergeReviewEngineAt(w, at); e.State != mergeReviewEngineUnreadable || e.Refusal("lead") != nil {
		t.Errorf("no writer: %+v", e)
	}

	// Untracked at the sha: the worktree's own copy must be a regular file too.
	r.write(role+"/inner", "text\n")
	a = mergeReviewAdvisorAt(w, at, "qa.md")
	mergeReviewTestRefused(t, "a directory on disk", a.Refusal("lead"), role+" (on disk, untracked at "+at.Sha+") is not a regular file")
}

func TestMergeReviewKindOf(t *testing.T) {
	for line, want := range map[string]string{
		"": mergeReviewKindNone, "100644 blob 1\tp": mergeReviewKindFile, "100755 blob 1\tp": mergeReviewKindFile,
		"040000 tree 1\tp": mergeReviewKindDir, "120000 blob 1\tp": mergeReviewKindLink,
		"160000 commit 1\tp": mergeReviewKindModule, "1 x": mergeReviewKindUnknown,
	} {
		if got := mergeReviewKindOf(line); got != want {
			t.Errorf("%q: %q, want %q", line, got, want)
		}
	}
}

// Must-not 21, 42: a heading that opens with no letter names no container, and is a refusal.
func TestMergeReviewContainerHeadings(t *testing.T) {
	head := []string{"## Verdict", "## Findings"}
	for _, c := range []struct {
		name, gate string
		headings   []string
		want, era  string
	}{
		{"all in emphasis marks", "qa", []string{"### **Critical**", "### **Important**", "### **Suggestions**"}, "cannot read the containers of qa.md's ## Findings template: 3 of its 3 '### ' heading(s) in R open with no letter", mergeReviewEraUnreadable},
		{"the same under code review", "code-review", []string{"### **Critical**"}, "cannot read the containers of code-reviewer.md's", mergeReviewEraUnreadable},
		{"one of three", "qa", []string{"### Critical", "### 2. Important", "### Suggestions"}, "1 of its 3", mergeReviewSeverityHeld},
		{"plain", "qa", []string{"### Critical", "### Important", "### Suggestions"}, "", mergeReviewSeverityHeld},
		{"no heading", "qa", nil, "", mergeReviewEraLegacy},
	} {
		role := mergeReviewTestLines(append(append([]string{}, head...), c.headings...)...)
		g, _ := mergeReviewGateOf(c.gate)
		l := mergeReviewLifts{Gate: g, RolePath: "R", Role: role}
		r := mergeReviewContainers(&l, "lead")
		mergeReviewTestRefused(t, c.name, r, c.want)
		if r != nil && r.Exit != 2 {
			t.Errorf("%s: exit %d", c.name, r.Exit)
		}
		if (l.Legacy != "") != (len(c.headings) == 0) {
			t.Errorf("%s: count-only line %q", c.name, l.Legacy)
		}
		if got := mergeReviewSeverityOf(role); got != c.era {
			t.Errorf("%s: era %s, want %s", c.name, got, c.era)
		}
	}
}

// Must-not 23: an id is named only as a whole token.
func TestMergeReviewWholeToken(t *testing.T) {
	for _, c := range []struct {
		id, line string
		named    bool
	}{
		{"A", "AA", false}, {"A", "AAA", false}, {"A", "AA A", true}, {"A", "A", true}, {"A", "(A)", true},
		{"AA", "AAA", false}, {"AC1", "AC1AC1", false}, {"AC1", "AC1AC1, AC1", true}, {"AC-1", "AC-1.AC-1", false},
	} {
		data := mergeReviewTestLines("## Findings", "#### F", c.line)
		if got := mergeReviewNamesAC(data, c.id); got != c.named {
			t.Errorf("%q in %q: %v", c.id, c.line, got)
		}
	}
}

// Must-not 41: the paths are those of the commit itself, whatever a replace ref names for it.
func TestMergeReviewTrackedReplaceRef(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
	r := mergeReviewTestTree{t, w}
	at := r.commit(map[string]string{"a/real.go": "1"})
	other := r.commit(map[string]string{"a/other.go": "1"})
	r.git("replace", at.Sha, other.Sha)
	if listed := r.git("ls-tree", "-r", "--name-only", at.Sha); listed != "a/other.go" {
		t.Fatalf("the replace ref is not in force: %q", listed)
	}
	for path, want := range map[string]string{"a/real.go": "", "a/other.go": "is neither tracked at the frozen sha " + at.Sha} {
		var known mergeReviewTracked
		mergeReviewTestRefused(t, path, known.Check(w, at, []mergeReviewFileEntry{{3, path}}, "f", "01"), want)
	}
}
