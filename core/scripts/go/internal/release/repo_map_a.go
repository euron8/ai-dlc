package release

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/shard"
)

// repoMapRulesA is the rules on rule bodies, roles, verdicts and dispatches.
func repoMapRulesA() []repoMapRule {
	return []repoMapRule{
		{[]string{"I89"}, repoJudgeProcedures},
		{[]string{"I130"}, repoJudgePointers},
		{[]string{"I131", "I80", "I19"}, repoJudgeIntensities},
		{[]string{"I79"}, func(t *repoTree) ([]base.Finding, error) { return repoJudgeCarriers(t, repoStamps) }},
		{[]string{"I108", "I121", "I122", "I123", "I124"}, repoJudgePassages},
		{[]string{"I112"}, repoJudgeVerdicts},
		{[]string{"I129"}, repoJudgeClasses},
		{[]string{"I11"}, repoJudgeScope},
		{[]string{"I32"}, repoJudgePins},
	}
}

// each reads the named files as text, in the order named.
func (t *repoTree) each(rels ...string) ([]string, error) {
	var out []string
	for _, r := range rels {
		s, err := t.text(r)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func repoJudgeProcedures(t *repoTree) ([]base.Finding, error) {
	procedures, err := t.text(repoProcFile)
	if err != nil {
		return nil, err
	}
	files, err := t.texts(repoMD, repoSkillDir, repoRolesDir)
	if err != nil {
		return nil, err
	}
	return repoProcedures(procedures, repoWithout(files, repoProcFile))
}

func repoWithout(files []repoFile, path string) (out []repoFile) {
	for _, f := range files {
		if f.Path != path {
			out = append(out, f)
		}
	}
	return out
}

func repoJudgePointers(t *repoTree) ([]base.Finding, error) {
	skill, err := t.text(repoSkillFile)
	if err != nil {
		return nil, err
	}
	bodies, err := t.texts(repoMD, repoBodiesDir)
	return repoBodyPointers(skill, bodies), err
}

func repoJudgeIntensities(t *repoTree) ([]base.Finding, error) {
	in, err := t.each(repoSkillFile, repoRule8File)
	if err != nil {
		return nil, err
	}
	var others []repoFile
	for _, d := range []string{repoStepsDir, repoBodiesDir} {
		files, err := t.texts(repoMD, d)
		if err != nil {
			return nil, err
		}
		others = append(others, repoWithout(files, repoRule8File)...)
	}
	return repoIntensities(in[0], in[1], others), nil
}

func repoJudgeCarriers(t *repoTree, record map[string]repoStamp) ([]base.Finding, error) {
	cut := repoSeamC5()
	in, err := t.each(repoSkillFile, repoMapFile)
	if err != nil {
		return nil, err
	}
	rules, err := repoRulesBelow(in[0], cut.Window*cut.Divisor)
	if err != nil {
		return nil, err
	}
	ours, err := t.under("core")
	if err != nil {
		return nil, err
	}
	installed := map[string]string{}
	for _, p := range ours {
		if to, ok := base.MapToInstalled(p); ok {
			installed[to] = p
		}
	}
	files, out := repoCarriers(rules, in[1], installed)
	var stamped []repoStamped
	for _, f := range files {
		if !strings.HasPrefix(f.Path, "core/rules/") {
			continue
		}
		carrier, err := t.data(f.Path)
		if err != nil {
			return out, err
		}
		own := repoBodiesDir + "/rule-" + f.Rule.Number + repoMD
		there, err := t.has(own)
		body := ""
		if err == nil && there {
			body, err = t.text(own)
		}
		if err != nil {
			return out, err
		}
		stamped = append(stamped, repoStamped{f, repoStampOf(f.Rule, body, carrier)})
	}
	return append(out, repoStampFindings(stamped, record)...), nil
}

func repoJudgePassages(t *repoTree) ([]base.Finding, error) {
	all, err := t.texts(repoMD, repoRolesDir)
	if err != nil {
		return nil, err
	}
	var roles []repoFile
	for _, f := range all {
		if repoIsRole(f.Path) {
			roles = append(roles, f)
		}
	}
	var out []base.Finding
	for _, p := range repoPassages() {
		out = append(out, repoCarriedAlike(p, roles)...)
	}
	paths := []string{"CLAUDE" + repoMD}
	for _, d := range []string{"core", "scripts", "templates", "patterns", ".claude/rules"} {
		l, err := t.under(d)
		if err != nil {
			return out, err
		}
		paths = append(paths, l...)
	}
	for _, path := range paths {

		data, err := t.data(path)
		if err != nil {
			return out, err
		}
		for _, p := range repoPassages() {
			out = append(out, repoCopied(p, path, data)...)
		}
	}
	return out, nil
}

func repoJudgeVerdicts(t *repoTree) ([]base.Finding, error) {
	in, err := t.each(repoGateFile, repoReviewerFile, repoQAFile)
	if err != nil {
		return nil, err
	}
	schemas, err := t.texts(".json", "core/schemas")
	if err != nil {
		return nil, err
	}
	var members []string
	for _, f := range schemas {
		doc, err := renderJSON(f.Text)
		if err != nil {
			return nil, err
		}
		enums, err := renderEnums(f.Path, doc)
		if err != nil {
			return nil, err
		}
		for _, e := range enums {
			members = append(members, e.Members...)
		}
	}
	return repoVerdictJoin(in[0], in[1], in[2], members), nil
}

func repoJudgeClasses(t *repoTree) ([]base.Finding, error) {
	in, err := t.each(repoReviewerFile, repoQAFile)
	if err != nil {
		return nil, err
	}
	return repoClassJoin(in[0], in[1], base.FieldsAwk(shard.PartRouteClasses)), nil
}

func repoJudgeScope(t *repoTree) ([]base.Finding, error) {
	in, err := t.each(repoGateFile, repoSkillFile)
	if err != nil {
		return nil, err
	}
	steps, err := t.texts(repoMD, repoStepsDir)
	if err != nil {
		return nil, err
	}
	return repoCycleScope(in[0], steps, renderIntensities(in[1]))
}

func repoJudgePins(t *repoTree) ([]base.Finding, error) {
	in, err := t.each(repoGateFile, repoProvSchema)
	if err != nil {
		return nil, err
	}
	renamed, err := repoRenamed(in[1])
	if err != nil {
		return nil, err
	}
	steps, err := t.texts(repoMD, repoStepsDir)
	if err != nil {
		return nil, err
	}
	return repoSkillPins(in[0], steps, renamed)
}
