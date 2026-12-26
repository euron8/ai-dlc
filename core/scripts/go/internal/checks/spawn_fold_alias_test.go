package checks

import (
	"strings"
	"testing"
)

// The story's stamp may cite the one-shot's skill under the name it was renamed from or to, in either
// direction, and no other spelling of such a name.
func TestSpawnFoldStampAlias(t *testing.T) {
	const now, old = "bmad-review", "bmad-review-adversarial-general"
	full := spawnFoldArgs("--variant", "full")
	run := func(oneShot string, stamps ...string) (exit int, rule string) {
		t.Helper()
		f := spawnFoldGood()
		f[spawnFoldOne] = "# One\n\n" + spawnFoldBody(oneShot, "toolu_fold_one", spawnFoldTale)
		f[spawnFoldTale] = "# Story\n\n" + strings.Join(stamps, "\n")
		got, _ := spawnFoldRun(t, f, full)
		if len(got.Findings) > 0 {
			rule = got.Findings[0].Rule
		}
		return got.Exit, rule
	}
	stamp := func(skill, id string) string { return spawnFoldBody(skill, id, spawnFoldTale) }
	const id = "toolu_fold_one"
	for label, c := range map[string]struct {
		oneShot string
		stamps  []string
		ok      bool
	}{
		"the same name":                                       {now, []string{stamp(now, id)}, true},
		"the old name on the story":                           {now, []string{stamp(old, id)}, true},
		"the old name on the one-shot":                        {old, []string{stamp(now, id)}, true},
		"the old name, beside another skill":                  {now, []string{stamp("bmad-create-story", "toolu_other"), stamp(old, id)}, true},
		"the old name with another id":                        {now, []string{stamp(old, "toolu_other")}, false},
		"an own-name stamp that moved, and the old":           {now, []string{stamp(now, "toolu_other"), stamp(old, id)}, false},
		"a name cut short":                                    {now, []string{stamp("bmad-review-adversarial", id)}, false},
		"a name run on":                                       {now, []string{stamp(old+"-2", id)}, false},
		"another letter case":                                 {now, []string{stamp("BMAD-review-adversarial-general", id)}, false},
		"a skill with no other name":                          {"bmad-create-story", []string{stamp(old, id)}, false},
		"a block naming its skill twice, beside the old name": {now, []string{strings.Replace(stamp("x", "toolu_stale"), "skill: x", "skill: x\nskill: "+now, 1), stamp(old, id)}, false},
		"a block giving its id twice, beside the old name":    {now, []string{strings.Replace(stamp(now, "toolu_stale"), "tool_use_id: toolu_stale", "tool_use_id: toolu_stale\ntool_use_id: "+id, 1), stamp(old, id)}, false},
		"a block giving the same id twice":                    {now, []string{strings.Replace(stamp(now, id), "tool_use_id: "+id, "tool_use_id: "+id+"\ntool_use_id: "+id, 1)}, true},
		"a block giving the id and then another":              {now, []string{strings.Replace(stamp(now, id), "tool_use_id: "+id, "tool_use_id: "+id+"\ntool_use_id: toolu_stale", 1)}, false},
		"a block naming an unrelated skill twice":             {now, []string{strings.Replace(stamp("x", "toolu_stale"), "skill: x", "skill: x\nskill: y", 1), stamp(now, id)}, false},
	} {
		exit, rule := run(c.oneShot, c.stamps...)
		if c.ok && exit != 0 {
			t.Errorf("%s: exit %d, finding %q; want a pass", label, exit, rule)
		}
		if !c.ok && (exit != 1 || rule != SpawnRuleFoldStamp) {
			t.Errorf("%s: exit %d, finding %q; want finding %s", label, exit, rule, SpawnRuleFoldStamp)
		}
	}
}
