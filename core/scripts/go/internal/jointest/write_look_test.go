package jointest

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/hooks"
	"ai-dlc/internal/state"
)

// The protect check refuses a context-mode call that runs any verb of the look reader, by the names the verbs are
// registered under, and there is no such verb beside the seven.
func TestWriteLookVerbs(t *testing.T) {
	look := []string{state.LookStoryVerb, state.LookRoundVerb, state.LookScriptVerb, state.LookGateVerb,
		state.LookTaskVerb, state.LookCitesVerb, state.LookRuleVerb}
	slices.Sort(look)
	first, _, _ := strings.Cut(state.LookStoryVerb, " ")
	var registered, others []string
	for _, name := range base.Names() {
		if word, _, _ := strings.Cut(name, " "); word == first {
			registered = append(registered, name)
		} else {
			others = append(others, name)
		}
	}
	if !slices.Equal(look, registered) {
		t.Errorf("the look verbs are %v, those registered %v", look, registered)
	}
	if len(others) == 0 {
		t.Fatal("no other verb is registered: nothing shows that a call can pass")
	}

	w, c := writeJoinWorld(t)
	run := func(verb string) string {
		got := writeJoinRun(t, w, c, "PreToolUse", map[string]any{"tool_name": hooks.WriteCtxPrefixes[0] + "ctx_execute",
			"tool_input": map[string]any{"language": "shell", "code": "ai-dlc " + verb + " x"}})
		spec, _ := got["hookSpecificOutput"].(map[string]any)
		if spec == nil || writeJoinStr(spec, "permissionDecision") != "deny" {
			return ""
		}
		return writeJoinStr(spec, "permissionDecisionReason")
	}
	for _, verb := range look {
		if !strings.Contains(run(verb), "protected reader") {
			t.Errorf("%s is let through", verb)
		}
	}
	for _, verb := range others {
		if why := run(verb); why != "" {
			t.Errorf("%s is no look verb and is refused: %s", verb, why)
		}
	}
}
