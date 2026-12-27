package release

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The declarations below are made up; none of their texts is one of the shipped files'.
const (
	repoTestOrigin = `{"prefixes": ["<one", "two:", "free"], "copy_scan_exempt": ["free"], "handback": {"frame": "[back]", "agent_message_from": "from=<"}}`
	repoTestPause  = `{"pause_branch_text": "p-branch", "prompt_pause_preamble": "p-prompt", "answer_pause_preamble": "p-answer",
"handoff_intent_pattern": "p-intent", "handoff_mention_exclusion_pattern": "p-mention"}`
)

func repoLiteralWorld(t *testing.T, made base.World) (w base.World, origin, pause string) {
	t.Helper()
	w = repoFolder(t, made)
	rel := func(p string, err error) string {
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimPrefix(p, w.Root+"/")
	}
	origin, pause = rel(record.StatefileOriginPath(w)), rel(record.HandoffRoutingPath(w))
	put(t, w, origin, repoTestOrigin)
	put(t, w, pause, repoTestPause)
	put(t, w, "scripts/a", "a")
	return w, origin, pause
}

func TestRepoLiteralRules(t *testing.T) {
	made, _ := basetest.World(t)
	origin, pause := repoOriginRule, repoPauseRule
	for _, c := range []struct {
		name       string
		judge      func(*repoTree) ([]base.Finding, error)
		path, text string
		want       []string
	}{
		{"the declaration names its own", origin, "", "", nil},
		{"prefix in prose", origin, "core/a.md", "x\r\na <one b\n", []string{`I91: core/a.md:2: writes "<one"`}},
		{"exempt prefix in prose", origin, "core/a.md", "a free b", nil},
		{"exempt beside one that is not", origin, "core/a.md", "free two:", []string{`"two:"`}},
		{"another letter case", origin, "core/a.md", "TWO: <One", nil},
		{"frame", origin, "scripts/b", "[back]", []string{"I91: scripts/b:1: "}},
		{"agent message", origin, repoGoDir + "/a_test.go", "from=<", []string{"a_test.go:1"}},
		{"twice in a file", origin, "core/a", "two:\ntwo:", []string{"core/a:1"}},
		{"two in a file", origin, "core/a", "<one\ntwo:", []string{"core/a:1", "core/a:2"}},
		{"bytes that are no text", origin, "core/a", "\x00\xff\ntwo:", []string{"core/a:2"}},
		{"cut by a wide space", origin, "core/a", "tw\u00a0o:", nil},
		{"cut by a tab", origin, "core/a", "tw\to:", nil},
		{"the transition script", origin, repoOriginTransition, "<one", nil},
		{"a script beside it", origin, strings.Replace(repoOriginTransition, "budget", "budgets", 1), "<one", []string{"budgets.sh:1"}},
		{"outside core and scripts", origin, "templates/a", "<one", nil},
		{"a pause text", origin, "core/a", "p-branch", nil},

		{"pause clean", pause, "", "", nil},
		{"branch", pause, "core/a", "p-branch", []string{"I94: core/a:1: "}},
		{"prompt", pause, "core/a", "p-prompt", []string{"I94: "}},
		{"answer", pause, "core/a", "p-answer", []string{"I94: "}},
		{"intent", pause, "core/a", "p-intent", []string{"I94: "}},
		{"mention", pause, "scripts/b", "p-mention", []string{"I94: "}},
		{"part of one", pause, "core/a", "p-mentio", nil},
		{"the transition script has no leave here", pause, repoOriginTransition, "p-branch", []string{"I94: "}},
	} {
		w, _, _ := repoLiteralWorld(t, made)
		if c.path != "" {
			put(t, w, c.path, c.text)
		}
		repoWants(t, c.name, repoPlaces(c.judge(newRepoTree(w))), c.want...)
	}
}

func TestRepoLiteralDeclarations(t *testing.T) {
	made, _ := basetest.World(t)
	swap := func(s, old, by string) string { return strings.Replace(s, old, by, 1) }
	for _, c := range []struct{ name, origin, pause string }{
		{"no JSON", "{", "{"},
		{"no text", "\xff", "\x00"},
		{"an empty first text", swap(repoTestOrigin, "[back]", ""), swap(repoTestPause, "p-branch", "")},
		{"an empty last text", swap(repoTestOrigin, "from=<", ""), swap(repoTestPause, "p-mention", "")},
		{"a text with a tab, a text with a line end", "{", swap(repoTestPause, "p-branch", `p-br\tanch`)},
		{"a text with a line end", "{", swap(repoTestPause, "p-mention", `p-men\ntion`)},
		{"an equal pair", swap(repoTestOrigin, "from=<", "[back]"), "{}"},
		{"no prefix", swap(repoTestOrigin, `"<one", "two:", "free"`, ""), "{}"},
	} {
		w, origin, pause := repoLiteralWorld(t, made)
		put(t, w, origin, c.origin)
		put(t, w, pause, c.pause)
		repoWants(t, c.name, repoPlaces(repoOriginRule(newRepoTree(w))), "error: ")
		repoWants(t, c.name, repoPlaces(repoPauseRule(newRepoTree(w))), "error: ")
	}
	w := repoFolder(t, made)
	repoWants(t, "no origin", repoPlaces(repoOriginRule(newRepoTree(w))), "error: ")
	repoWants(t, "no pause", repoPlaces(repoPauseRule(newRepoTree(w))), "error: ")
	repoWants(t, "no text to find", repoPlaces(repoLiteralsJudge("I91", "o", nil, []repoFile{{"a", "a"}})), "error: ")
	repoWants(t, "no file", repoPlaces(repoLiteralsJudge("I91", "o", []string{"a"}, nil)), "error: ")

	w, origin, _ := repoLiteralWorld(t, made)
	repoWants(t, "a declaration not read", repoPlaces(repoLiteralsRule(newRepoTree(w), "I91", origin+"x", nil, []string{"a"})), "error: the declaration")
}

// TestRepoMapRulesB: every rule of this part runs under the verb, each id once, and none hides another.
func TestRepoMapRulesB(t *testing.T) {
	ids := map[string]int{}
	for _, r := range repoMapRulesB() {
		for _, id := range r.IDs {
			ids[id]++
		}
	}
	for _, id := range []string{"I22", "I23", "I28", "I44", "I76", "I82", "I82b", "I91", "I94", "I99", "I102", "I136"} {
		if ids[id] != 1 {
			t.Errorf("%s stands %d times", id, ids[id])
		}
	}
	made, _ := basetest.World(t)
	w, _, _ := repoLiteralWorld(t, made)
	put(t, w, "core/a", "<one p-branch")
	if r := repoMapRun(w, repoMapRulesB()); r.Exit != 2 || len(r.Findings) != 2 {
		t.Errorf("%+v", r)
	}
}
