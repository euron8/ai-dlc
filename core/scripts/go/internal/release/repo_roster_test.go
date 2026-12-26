package release

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const repoTestReader = `"pre-reviewer": {"model": "m", "effort": "low", "disallowedTools": "Skill, Write, Edit, NotebookEdit"}`

func repoTemplate(roles string) string {
	return `{"aiDlcModels": {"m": "x"}, "aiDlcRoles": {` + roles + `}}`
}

func TestRepoRosterRule(t *testing.T) {
	made, _ := basetest.World(t)
	for _, c := range []struct {
		name, template string
		want           []string
	}{
		{"clean", repoTemplate(repoTestReader + `, "qa": {"model": "m", "effort": "max"}`), nil},
		{"neither model nor effort", repoTemplate(repoTestReader + `, "qa": {}`), nil},
		{"entry with no role file", repoTemplate(repoTestReader + `, "qa": {}, "guest": {}`), nil},
		{"role with no entry", repoTemplate(repoTestReader + `, "qa2": {}`), []string{"no entry for the role qa,"}},
		{"model with no key", repoTemplate(repoTestReader + `, "qa": {"model": "M"}`), []string{`aiDlcRoles.qa.model is "M"`}},
		{"model is no string", repoTemplate(repoTestReader + `, "qa": {"model": {"m": 1}}`), []string{"qa.model"}},
		{"model is a bare value", `{"aiDlcModels": {"true": "x", "m": "x"}, "aiDlcRoles": {` + repoTestReader + `, "qa": {"model": true}}}`, []string{"qa.model"}},
		{"unknown effort", repoTemplate(repoTestReader + `, "qa": {"effort": "Low"}`), []string{`qa.effort is "Low"`}},
		{"effort is no string", repoTemplate(repoTestReader + `, "qa": {"effort": ["low"]}`), []string{"qa.effort"}},
		{"effort with a wide space", repoTemplate(repoTestReader + `, "qa": {"effort": "low\u00a0"}`), []string{"qa.effort"}},
		{"effort with a tab", repoTemplate(repoTestReader + `, "qa": {"effort": "low\t"}`), []string{"qa.effort"}},
		{"reader may write", repoTemplate(strings.Replace(repoTestReader, "Write, ", "", 1) + `, "qa": {}`), []string{"does not name Write"}},
		{"reader may edit", repoTemplate(strings.Replace(repoTestReader, " Edit,", "", 1) + `, "qa": {}`), []string{"does not name Edit"}},
		{"reader may edit notebooks", repoTemplate(strings.Replace(repoTestReader, "NotebookEdit", "NotebookEdits", 1) + `, "qa": {}`), []string{"does not name NotebookEdit"}},
		{"no reader", repoTemplate(`"pre-reviewer": {}, "qa": {}`), []string{"Write", " Edit", "NotebookEdit"}},
		{"no roles", repoTemplate(""), []string{"error: 2 role files, 0 role entries"}},
		{"no models", `{"aiDlcModels": {}, "aiDlcRoles": {` + repoTestReader + `}}`, []string{"0 model keys"}},
		{"no JSON", "{", []string{"error: " + repoSettings + " cannot be read"}},
		{"key twice", repoTemplate(repoTestReader + `, "qa": {}, "qa": {}`), []string{"error: "}},
		{"no text", "{\xff}", []string{"error: "}},
		{"NUL", "{\x00}", []string{"error: "}},
	} {
		w := repoFolder(t, made)
		put(t, w, repoSettings, c.template)
		put(t, w, repoRolesDir+"/qa"+repoMD, "")
		put(t, w, repoRolesDir+"/pre-reviewer"+repoMD, "")
		put(t, w, repoRolesDir+"/appendix/part"+repoMD, "")
		put(t, w, repoRolesDir+"/note.txt", "")
		repoWants(t, c.name, repoPlaces(repoRosterRule(newRepoTree(w))), c.want...)
	}
	w := repoFolder(t, made)
	repoWants(t, "no template", repoPlaces(repoRosterRule(newRepoTree(w))), "error: "+repoSettings)
	put(t, w, repoSettings, repoTemplate(repoTestReader))
	repoWants(t, "no role file", repoPlaces(repoRosterRule(newRepoTree(w))), "error: no "+repoMD+" file in "+repoRolesDir)
	repoWants(t, "no role", repoPlaces(repoRosterJudge(repoTemplate(repoTestReader), nil, nil)), "error: 0 role files")
}

func repoManifest(all, machinery, rulebook string) string {
	list := func(key, items string) string {
		out := key + ":\n"
		for _, e := range strings.Fields(items) {
			out += "  - " + e + "\n"
		}
		return out
	}
	return "# m\n```yaml\n" + list("core_manifest", all) + "\n# note\n" + list("machinery", machinery) + list("rulebook", rulebook) +
		"consumer_machinery_home: scripts/own/ \n```\n"
}

const repoTestInstall = "set -e\n" + repoCopyLoop + "core-manifest.md a.yaml; do\n  [ -f x ] && \\\n    " + repoCopyLine + "\ndone\n"

// repoManifestWorld is a tree the rules on the manifest are silent on.
func repoManifestWorld(t *testing.T, made base.World) base.World {
	w := repoFolder(t, made)
	put(t, w, repoManifestFile, repoManifest("SKILL.md core-manifest.md a.yaml steps/*.md", "core-manifest.md a.yaml", "SKILL.md steps/*.md"))
	put(t, w, repoSkillFile, "")
	put(t, w, repoSkillDir+"/a.yaml", "")
	put(t, w, repoSkillDir+"/note"+repoMD, "")
	put(t, w, repoSkillDir+"/note"+repoMD+repoNotShipped, "why")
	put(t, w, repoStepsDir+"/a"+repoMD, "")
	put(t, w, repoInstall, repoTestInstall)
	put(t, w, repoUninstall, "x\n")
	return w
}

func TestRepoManifestRules(t *testing.T) {
	made, _ := basetest.World(t)
	ok := "SKILL.md core-manifest.md a.yaml steps/*.md"
	mach, rule := "core-manifest.md a.yaml", "SKILL.md steps/*.md"
	manifest, flat, home := repoManifestRule, repoFlatRule, repoHomeRule
	loop := func(names string) string {
		return strings.Replace(repoTestInstall, "core-manifest.md a.yaml", names, 1)
	}
	for _, c := range []struct {
		name       string
		judge      func(*repoTree) ([]base.Finding, error)
		path, text string
		want       []string
	}{
		{"clean", manifest, "", "", nil},
		{"in neither", manifest, repoManifestFile, repoManifest(ok, "core-manifest.md", rule), []string{"I28: " + repoManifestFile + ":6: a.yaml is in neither"}},
		{"in both", manifest, repoManifestFile, repoManifest(ok, mach+" SKILL.md", rule), []string{"SKILL.md is in both"}},
		{"in no manifest", manifest, repoManifestFile, repoManifest(ok, mach+" b.yaml", rule+" c.md"), []string{"b.yaml is no entry", "c.md is no entry"}},
		{"names nothing", manifest, repoManifestFile, repoManifest(ok+" hooks/*.sh", mach+" hooks/*.sh", rule), []string{":8: hooks/*.sh names no file"}},
		{"names a hook", manifest, "core/hooks/a.sh", "", nil},
		{"no machinery", manifest, repoManifestFile, repoManifest(ok, "", rule), []string{"error: "}},
		{"no rulebook", manifest, repoManifestFile, repoManifest(ok, mach, ""), []string{"error: "}},
		{"no core_manifest", manifest, repoManifestFile, repoManifest("", mach, rule), []string{"error: "}},
		{"CRLF", manifest, repoManifestFile, strings.ReplaceAll(repoManifest(ok, mach, rule), "\n", "\r\n"), []string{"error: "}},
		{"a tab is a blank", manifest, repoManifestFile, strings.ReplaceAll(repoManifest(ok, mach, rule), "  - ", "\t-\t"), nil},
		{"a wide space is none", manifest, repoManifestFile, strings.Replace(repoManifest(ok, mach, rule), "  - a.yaml", "  -\u00a0a.yaml", 1), []string{"a.yaml is no entry"}},
		{"NUL", manifest, repoManifestFile, "\x00", []string{"error: "}},
		{"no text", flat, repoManifestFile, "\xff", []string{"error: "}},
		{"another manifest is first", manifest, ".claude/skills/ai-dlc/core-manifest" + repoMD, repoManifest(ok, mach, rule), []string{"error: the core set"}},

		{"flat clean", flat, "", "", nil},
		{"not copied", flat, repoInstall, loop("core-manifest.md"), []string{"I76: " + repoSkillDir + "/a.yaml:0: is not copied"}},
		{"not claimed", flat, repoManifestFile, repoManifest("core-manifest.md", mach, rule), []string{"a.yaml:0: ships"}},
		{"a new kind of file", flat, repoSkillDir + "/b.txt", "", []string{"b.txt:0: is not copied", "b.txt:0: ships"}},
		{"marked and copied", flat, repoInstall, loop("core-manifest.md a.yaml note.md"), []string{"the installer copies it"}},
		{"marked and claimed", flat, repoManifestFile, repoManifest(ok+" note.md", mach, rule), []string{"core_manifest claims it"}},
		{"no loop", flat, repoInstall, strings.Replace(repoTestInstall, repoCopyLoop, "# "+repoCopyLoop, 1), []string{"error: "}},
		{"two loops", flat, repoInstall, repoTestInstall + repoTestInstall, []string{"error: "}},
		{"two loops, one that copies", flat, repoInstall, repoCopyLoop + "a; do\ndone\n" + repoTestInstall, []string{"error: "}},
		{"a loop that does not copy", flat, repoInstall, strings.Replace(repoTestInstall, repoCopyLine, "# "+repoCopyLine, 1), []string{"error: "}},
		{"a copy after the loop", flat, repoInstall, strings.Replace(repoTestInstall, repoCopyLine, ":", 1) + repoCopyLine + "\n", []string{"error: "}},
		{"a loop over nothing", flat, repoInstall, loop(""), []string{"error: "}},
		{"install is no text", flat, repoInstall, "\xff", []string{"error: "}},

		{"home clean", home, repoInstall, "# never scripts/own/\ncp a \"$PROJECT_ROOT/scripts/own-two\" scripts/owned scripts/own.sh\n", nil},
		{"install names it", home, repoInstall, "x\ncp scripts/owned \"$PROJECT_ROOT/scripts/own/\"", []string{"I44: " + repoInstall + ":2: "}},
		{"uninstall names it", home, repoUninstall, "rm ${PROJECT_ROOT}/scripts/own", []string{"I44: " + repoUninstall + ":1: "}},
		{"claims a file of it", home, repoManifestFile, repoManifest(ok+" scripts/own/a", mach, rule), []string{"claims scripts/own/a"}},
		{"a pattern reaches it", home, repoManifestFile, repoManifest(ok+" scripts/*", mach, rule), []string{"claims scripts/*"}},
		{"beside it", home, repoManifestFile, repoManifest(ok+" scripts/own-two/*", mach, rule), nil},
		{"no home", home, repoManifestFile, strings.Replace(repoManifest(ok, mach, rule), "consumer_", "# consumer_", 1), []string{"error: "}},
		{"an empty home", home, repoManifestFile, strings.Replace(repoManifest(ok, mach, rule), "scripts/own/", "", 1), []string{"error: "}},
		{"two homes", home, repoManifestFile, repoManifest(ok, mach, rule) + "consumer_machinery_home: b\n", []string{"error: "}},
		{"uninstall is no text", home, repoUninstall, "\x00", []string{"error: "}},
	} {
		w := repoManifestWorld(t, made)
		if c.path != "" {
			put(t, w, c.path, c.text)
		}
		repoWants(t, c.name, repoPlaces(c.judge(newRepoTree(w))), c.want...)
	}
	repoWants(t, "no file at the root", repoPlaces(repoFlatJudge([]string{"SKILL" + repoMD, "a" + repoNotShipped}, nil, nil)), "error: ")
	repoWants(t, "two readings", repoPlaces(repoManifestJudge(repoManifest("a", "a", "b"), nil, []string{"x"})), "as 1 entries and as 0 patterns")
	repoWants(t, "no file of core", repoPlaces(repoManifestJudge(repoManifest("a", "a", "b"), []string{"a"}, nil)), "error: ")
}

func TestRepoCorpusRule(t *testing.T) {
	basetest.Alone(t)
	made, _ := basetest.World(t)
	old := repoSeamC6
	t.Cleanup(func() { repoSeamC6 = old })
	w := repoManifestWorld(t, made)

	all := []string{"core/skills/ai-dlc-setup/SKILL" + repoMD, "core/skills/ai-dlc-update/SKILL" + repoMD, repoSkillFile, repoManifestFile, repoStepsDir + "/a" + repoMD}
	for _, d := range []string{repoSkillDir + "/rule-bodies", repoSkillDir + "/templates", repoSkillDir + "/extensions", repoSkillDir + "/overrides",
		repoRolesDir, repoRolesDir + "/appendix", "core/skills/ai-dlc-update", "core/skills/ai-dlc-update/reconcile/deep", "patterns"} {
		put(t, w, d+"/a"+repoMD, "")
		all = append(all, d+"/a"+repoMD)
	}
	update := "core/skills/ai-dlc-update/"
	put(t, w, update+"a.sh", "") // no rule file
	put(t, w, update+"kept"+repoMD, "")
	put(t, w, update+"kept"+repoMD+repoNotShipped, "why")
	var corpus []string
	var fails error
	for _, p := range all {
		put(t, w, p, "")
	}
	repoWants(t, "by the audit itself", repoPlaces(repoCorpusRule(newRepoTree(w))))
	none := repoManifestWorld(t, made)
	for _, p := range all {
		if !strings.HasPrefix(p, update) {
			put(t, none, p, "")
		}
	}
	repoWants(t, "no update skill", repoPlaces(repoCorpusRule(newRepoTree(none))), "error: no "+repoMD+" file under core/skills/ai-dlc-update")
	repoSeamC6 = func() repoLayer {
		return repoLayer{Corpus: func(base.World) ([]string, error) { return corpus, fails }}
	}
	repoWants(t, "empty audit", repoPlaces(repoCorpusRule(newRepoTree(w))), "error: ")
	corpus = all
	repoWants(t, "all read", repoPlaces(repoCorpusRule(newRepoTree(w))))
	for i, p := range all {
		corpus = append(append([]string{}, all[:i]...), all[i+1:]...)
		repoWants(t, "without "+p, repoPlaces(repoCorpusRule(newRepoTree(w))), "I23: "+p+":0: ")
	}
	fails = errors.New("unread")
	repoWants(t, "the audit fails", repoPlaces(repoCorpusRule(newRepoTree(w))), "error: unread")
	repoWants(t, "nothing ships", repoPlaces(repoCorpusJudge(nil, all)), "error: ")
}
