package base

import (
	"reflect"
	"strings"
	"testing"
)

// auditID is a commit or blob id made of one digit.
func auditID(c string) string { return strings.Repeat(c, 40) }

func TestAuditSha(t *testing.T) {
	for in, want := range map[string]bool{
		auditID("a") + "\n":            true,
		strings.Repeat("0", 64) + "\n": true,
		"":                             false,
		"HEAD\n":                       false,
		auditID("a") + "\n" + auditID("b") + "\n": false,
	} {
		if _, ok := auditSha(in); ok != want {
			t.Errorf("%q: %v", in, ok)
		}
	}
}

func TestAuditTree(t *testing.T) {
	a, b := "100644 blob "+auditID("a")+"\tp/one\x00", "040000 tree "+auditID("b")+"\tq\x00"
	for _, c := range []struct {
		name, in string
		ok       bool
		held     int
	}{
		{"nothing", "", true, 0},
		{"two wanted", a + b, true, 2},
		{"one not wanted", a + "100644 blob " + auditID("c") + "\tother\x00", true, 1},
		{"cut short", a + strings.TrimSuffix(b, "\x00"), false, 0},
		{"no tab", a + "100644 blob " + auditID("c") + " p\x00", false, 0},
		{"no path", "100644 blob " + auditID("c") + "\t\x00", false, 0},
		{"no id", "100644 blob\tp/one\x00", false, 0},
		{"an unwanted entry that does not parse", a + "?\tother\x00", false, 0},
	} {
		held, ok := auditTree(c.in, []string{"p/one", "q"})
		if ok != c.ok || len(held) != c.held {
			t.Errorf("%s: %v %v", c.name, held, ok)
		}
	}
	held, _ := auditTree(a, []string{"p/one"})
	if held["p/one"] != (auditEntry{"100644", "blob", auditID("a")}) {
		t.Errorf("%v", held)
	}
}

func TestAuditDormant(t *testing.T) {
	blob, tree := auditEntry{"100644", "blob", auditID("a")}, auditEntry{"040000", "tree", auditID("b")}
	full := map[string]auditEntry{auditStamp: blob, auditOverrides: tree, auditExtensions: tree}
	if why := auditDormant(full); why != "" {
		t.Errorf("a layered project is dormant: %s", why)
	}
	for _, gone := range []string{auditStamp, auditOverrides, auditExtensions} {
		m := map[string]auditEntry{}
		for k, v := range full {
			if k != gone {
				m[k] = v
			}
		}
		if why := auditDormant(m); !strings.Contains(why, gone) {
			t.Errorf("without %s: %q", gone, why)
		}
	}
	full[auditOverrides] = blob
	if auditDormant(full) == "" {
		t.Error("a file where the layer directory should be reads as a layer")
	}
}

func TestAuditHasManifest(t *testing.T) {
	blob := auditEntry{"100644", "blob", auditID("a")}
	beside, _ := coreFixtureList(auditManifests[1])
	for p, want := range map[string]bool{auditManifests[0]: true, auditManifests[1]: true, beside: false, auditStamp: false} {
		if got := auditHasManifest(map[string]auditEntry{p: blob}); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
}

func TestAuditClassify(t *testing.T) {
	globs := []string{".claude/hooks/*"}
	for _, c := range []struct{ name, in, touched, quoted string }{
		{"nothing", "", "", ""},
		{"not core", "src/a\ndocs/b\n", "", ""},
		{"core", "src/a\n.claude/hooks/b\n", ".claude/hooks/b", ""},
		{"twice", ".claude/hooks/b\n.claude/hooks/b\n", ".claude/hooks/b", ""},
		{"raw non-ASCII is not quoted", ".claude/hooks/\u00e9\n", ".claude/hooks/\u00e9", ""},
		{"quoted core", `".claude/hooks/a\tb"` + "\n", "", `".claude/hooks/a\tb"`},
		{"quoted core, by a quoted letter", `"\056claude/hooks/a\"b"` + "\n", "", `"\056claude/hooks/a\"b"`},
		{"quoted, not core", `"src/a\tb"` + "\n", "", ""},
		{"quoted and unreadable", `"src/a\q"` + "\n", "", `"src/a\q"`},
	} {
		touched, quoted := auditClassify(c.in, globs)
		if strings.Join(touched, "|") != c.touched || strings.Join(quoted, "|") != c.quoted {
			t.Errorf("%s: touched %q quoted %q", c.name, touched, quoted)
		}
	}
}

func TestAuditWalk(t *testing.T) {
	a, b := auditID("a"), auditID("b")
	got, ok := auditWalk("\x01" + a + " one: two  three\n\np/x\np/y\n\x01" + b + " \n")
	want := []auditCommit{{a, "one: two  three", []string{"p/x", "p/y"}}, {b, "", nil}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("%v %v", got, ok)
	}
	if got, ok := auditWalk(""); !ok || got != nil {
		t.Errorf("an empty walk: %v %v", got, ok)
	}
	for _, bad := range []string{"p/x\n", "\x01short subject\n", "warning\n\x01" + a + " s\n"} {
		if _, ok := auditWalk(bad); ok {
			t.Errorf("%q parses", bad)
		}
	}
}

func TestAuditIsReconcile(t *testing.T) {
	for s, want := range map[string]bool{
		"chore(ai-dlc-update): 1.2.3":       true,
		"chore(ai-dlc-update):":             true,
		"chore(ai-dlc-update) 1.2.3":        false,
		"chore(ai-dlc-updates): 1.2.3":      false,
		"fix: chore(ai-dlc-update): 1.2.3":  false,
		" chore(ai-dlc-update): 1.2.3":      false,
		"Chore(ai-dlc-update): 1.2.3":       false,
		"Merge pull request (chore) update": false,
		"":                                  false,
	} {
		if got := auditIsReconcile(s); got != want {
			t.Errorf("%q: %v", s, got)
		}
	}
}

func TestAuditOffenders(t *testing.T) {
	a, b, c, h := auditID("a"), auditID("b"), auditID("c"), auditID("f")
	off := func(id, p, s string) auditOffender { return auditOffender{id, p, s} }
	for _, x := range []struct {
		name    string
		commits []auditCommit
		touched []string
		want    []auditOffender
	}{
		{"a reconcile", []auditCommit{{a, "chore(ai-dlc-update): x", []string{"p"}}}, []string{"p"}, nil},
		{"near a reconcile", []auditCommit{{a, "chore(ai-dlc-update) x", []string{"p"}}}, []string{"p"},
			[]auditOffender{off(a, "p", "chore(ai-dlc-update) x")}},
		{"no commit lists it: the head answers for it", []auditCommit{{a, "s", []string{"q", "p/x"}}}, []string{"p"},
			[]auditOffender{off(h, "p", auditUnlisted)}},
		{"an empty walk", nil, []string{"p"}, []auditOffender{off(h, "p", auditUnlisted)}},
		{"listed by a reconcile only: quiet", []auditCommit{{a, "s", []string{"q"}}, {b, "chore(ai-dlc-update): x", []string{"p"}}}, []string{"p"}, nil},
		{"one listed, one not", []auditCommit{{a, "s", []string{"q"}}}, []string{"q", "p"},
			[]auditOffender{off(a, "q", "s"), off(h, "p", auditUnlisted)}},
		{"a merge that lists it", []auditCommit{{a, "Merge", []string{"p"}}, {b, "chore(ai-dlc-update): x", []string{"p"}}}, []string{"p"},
			[]auditOffender{off(a, "p", "Merge")}},
		{"a merge that lists nothing", []auditCommit{{a, "Merge", nil}, {b, "chore(ai-dlc-update): x", []string{"p"}}}, []string{"p"}, nil},
		{"one pair once", []auditCommit{{a, "s", []string{"p", "p"}}, {a, "s", []string{"p"}}}, []string{"p"},
			[]auditOffender{off(a, "p", "s")}},
		{"path order, then walk order", []auditCommit{{a, "s", []string{"p", "q"}}, {b, "t", []string{"q"}}, {c, "u", []string{"p"}}}, []string{"q", "p"},
			[]auditOffender{off(a, "q", "s"), off(b, "q", "t"), off(a, "p", "s"), off(c, "p", "u")}},
	} {
		if got := auditOffenders(x.commits, x.touched, h); !reflect.DeepEqual(got, x.want) {
			t.Errorf("%s: %v, want %v", x.name, got, x.want)
		}
	}
}

func TestAuditReconciles(t *testing.T) {
	a, b, c := auditID("a"), auditID("b"), auditID("c")
	all := []auditCommit{{a, "chore(ai-dlc-update): 1", nil}, {b, "chore(ai-dlc-update): 2", nil}, {c, "other", nil}}
	if got := auditReconciles(all, []auditCommit{{b, "", nil}}); !reflect.DeepEqual(got, []string{a}) {
		t.Errorf("%v: one inside the range, or no reconcile, may vouch", got)
	}
	if got := auditReconciles(all, nil); !reflect.DeepEqual(got, []string{a, b}) {
		t.Errorf("%v", got)
	}
}

func TestAuditContent(t *testing.T) {
	const p = "p"
	tc, rc := auditID("a"), auditID("b")
	stamp, other := auditEntry{"100644", "blob", auditID("1")}, auditEntry{"100644", "blob", auditID("2")}
	file, exec := auditEntry{"100644", "blob", auditID("3")}, auditEntry{"100755", "blob", auditID("3")}
	edit := auditEntry{"100644", "blob", auditID("4")}
	held := func(s, f auditEntry) auditHeld {
		m := map[string]auditEntry{}
		if s.ID != "" {
			m[auditStamp] = s
		}
		if f.ID != "" {
			m[p] = f
		}
		return auditHeld{At: m, OK: true}
	}
	none := auditEntry{}
	for _, c := range []struct {
		name      string
		commit    auditHeld
		reconcile auditHeld
		acquitted bool
		unvouched bool
	}{
		{"same mode and content", held(stamp, file), held(stamp, file), true, false},
		{"content differs", held(stamp, edit), held(stamp, file), false, false},
		{"mode differs", held(stamp, exec), held(stamp, file), false, false},
		{"stamp differs", held(stamp, file), held(other, file), false, true},
		{"the commit has no stamp", held(none, file), held(stamp, file), false, false},
		{"neither has a stamp", held(none, file), held(none, file), false, false},
		{"the reconcile has no stamp", held(stamp, file), held(none, file), false, true},
		{"deleted at both", held(stamp, none), held(stamp, none), true, false},
		{"deleted at the commit only", held(stamp, none), held(stamp, file), false, false},
		{"deleted at the reconcile only", held(stamp, file), held(stamp, none), false, false},
		{"the commit's listing failed", auditHeld{}, held(stamp, none), false, false},
		{"the reconcile's listing failed", held(stamp, none), auditHeld{}, false, true},
		{"the commit's listing failed part way", auditHeld{At: held(stamp, file).At}, held(stamp, file), false, false},
	} {
		commits, reconciles := map[string]auditHeld{tc: c.commit}, map[string]auditHeld{rc: c.reconcile}
		left, acquitted, unvouched := auditContent([]auditOffender{{tc, p, "s"}}, commits, reconciles, []string{rc})
		if (len(acquitted) == 1) != c.acquitted || (len(left) == 0) != c.acquitted || (len(unvouched) == 1) != c.unvouched {
			t.Errorf("%s: left %v acquitted %v unvouched %v", c.name, left, acquitted, unvouched)
		}
		// The first pass over the stamps must keep exactly the reconciles that could acquit.
		if kept := len(auditSameStamp(commits, reconciles, []string{rc})) == 1; kept != auditEligible(c.commit, c.reconcile) {
			t.Errorf("%s: kept %v", c.name, kept)
		}
	}
	// A reconcile that is known but not in the order (it was in the range) vouches for nothing.
	if left, _, unvouched := auditContent([]auditOffender{{tc, p, "s"}}, map[string]auditHeld{tc: held(stamp, file)},
		map[string]auditHeld{rc: held(stamp, file)}, nil); len(left) != 1 || len(unvouched) != 1 {
		t.Errorf("no eligible reconcile: left %v unvouched %v", left, unvouched)
	}
	// Two paths of one commit are judged each on its own, and a later reconcile may acquit.
	r2 := auditID("c")
	mixed := map[string]auditEntry{auditStamp: stamp, "p": file, "q": edit}
	left, acquitted, _ := auditContent([]auditOffender{{tc, "p", "s"}, {tc, "q", "s"}}, map[string]auditHeld{tc: {mixed, true}},
		map[string]auditHeld{rc: held(stamp, edit), r2: held(stamp, file)}, []string{rc, r2})
	if len(left) != 1 || left[0].Path != "q" || len(acquitted) != 1 || acquitted[0].Reconcile != r2 {
		t.Errorf("mixed: left %v acquitted %v", left, acquitted)
	}
}

func TestAuditInChain(t *testing.T) {
	for p, want := range map[string]bool{
		"scripts/ai-dlc/timed-decision.sh":               true,
		"scripts/ai-dlc/validate-steering-budget.sh":     true,
		"core/scripts/validate-escalation-resolution.sh": true,
		"scripts/ai-dlc/core-paths.sh":                   true,
		"core/hooks/ai-dlc-core-guard.sh":                true,
		".claude/hooks/ai-dlc-core-guard.sh":             true,
		".claude/hooks/lib/x":                            true,
		"scripts/ai-dlc/go/internal/base/core_audit.go":  true,
		"core/scripts/go/launch":                         true,
		"scripts/ai-dlc/verdict.sh":                      false,
		"scripts/ai-dlc/gone.txt":                        false,
		"tools/not-core-paths.sh":                        false,
		"scripts/ai-dlc/core-paths.sh/x":                 false,
		".claude/skills/ai-dlc/hooks/x":                  false,
		"src/.claude/hooks/x":                            false,
		".claude/skills/ai-dlc/steps/retro.md":           false,
	} {
		if got := auditInChain(p); got != want {
			t.Errorf("%s: %v", p, got)
		}
	}
}

func TestAuditReply(t *testing.T) {
	for _, c := range []struct {
		exit   int
		status string
		want   auditAnswer
	}{{0, "", auditYes}, {0, "SKIP", auditUnknown}, {1, "", auditNo}, {2, "", auditUnknown}, {3, "", auditUnknown}} {
		if got := auditReply(c.exit, c.status); got != c.want {
			t.Errorf("%d %q: %v", c.exit, c.status, got)
		}
	}
}

func TestAuditDecide(t *testing.T) {
	for _, c := range []struct {
		name string
		in   auditFacts
		want auditVerdict
	}{
		{"nothing left", auditFacts{}, auditPassContent},
		{"cited", auditFacts{Offenders: 1, Citation: auditYes}, auditPassCited},
		{"cited, paths left", auditFacts{Offenders: 2, Citation: auditYes, Left: 2}, auditPassCited},
		{"citation unknown", auditFacts{Offenders: 1}, auditCannotSay},
		{"citation unknown, all cleared", auditFacts{Offenders: 1, Cleared: 1}, auditCannotSay},
		{"none cleared, none left", auditFacts{Offenders: 1, Citation: auditNo}, auditFail},
		{"one left", auditFacts{Offenders: 1, Citation: auditNo, Left: 1}, auditFail},
		{"one cleared, one left", auditFacts{Offenders: 2, Citation: auditNo, Cleared: 1, Left: 1}, auditFail},
		{"all cleared", auditFacts{Offenders: 2, Citation: auditNo, Cleared: 2}, auditPassTimed},
		{"cleared, then no answer", auditFacts{Offenders: 2, Citation: auditNo, Cleared: 1, Unasked: true}, auditCannotSay},
		{"left, then no answer", auditFacts{Offenders: 2, Citation: auditNo, Left: 1, Unasked: true}, auditCannotSay},
	} {
		if got := auditDecide(c.in); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
