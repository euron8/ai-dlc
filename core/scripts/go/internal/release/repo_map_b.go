package release

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// repoMapRulesB is the rules on paths, settings, the manifest and the schema literals.
func repoMapRulesB() []repoMapRule {
	return []repoMapRule{
		{[]string{"I82", "I82b", "I99", "I102"}, repoPathRules},
		{[]string{"I22"}, repoRosterRule},
		{[]string{"I28"}, repoManifestRule},
		{[]string{"I76"}, repoFlatRule},
		{[]string{"I44"}, repoHomeRule},
		{[]string{"I23"}, repoCorpusRule},
		{[]string{"I136"}, repoStateVarRule},
		{[]string{"I91"}, repoOriginRule},
		{[]string{"I94"}, repoPauseRule},
	}
}

// repoFlat is the files that stand in each of the directories itself and whose name ends in suffix. A
// directory that has none is an error.
func repoFlat(t *repoTree, suffix string, dirs ...string) (out []string, err error) {
	for _, d := range dirs {
		l, err := t.under(d)
		if err != nil {
			return nil, err
		}
		n := len(out)
		for _, p := range l {
			if strings.HasSuffix(p, suffix) && !strings.Contains(p[len(d)+1:], "/") {
				out = append(out, p)
			}
		}
		if len(out) == n {
			return nil, fmt.Errorf("no %s file in %s", suffix, d)
		}
	}
	return out, nil
}

// repoBytes is every file below each of the directories, its bytes as they are. None below one is an error.
func repoBytes(t *repoTree, dirs ...string) (out []repoFile, err error) {
	for _, d := range dirs {
		l, err := t.under(d)
		if err != nil {
			return nil, err
		}
		if len(l) == 0 {
			return nil, fmt.Errorf("no file under %s", d)
		}
		for _, p := range l {
			b, err := t.data(p)
			if err != nil {
				return nil, err
			}
			out = append(out, repoFile{p, string(b)})
		}
	}
	return out, nil
}

// repoPathRules reads the step files, the files of the skill root but the grammar itself, and the role files.
func repoPathRules(t *repoTree) ([]base.Finding, error) {
	grammar, err := t.text(repoGrammarFile)
	if err != nil {
		return nil, err
	}
	out := repoArchiveJudge(grammar)
	at := repoAt(t.w, repoGrammarFile)
	areas, err := base.ArtifactAreas(t.w, t.w.Root, at)
	if err != nil {
		return out, err
	}
	roots, err := base.ArtifactScanRoots(t.w, t.w.Root, at)
	if err != nil {
		return out, err
	}
	names, err := repoFlat(t, repoMD, repoSkillDir, repoStepsDir, repoRolesDir, repoRolesDir+"/appendix")
	if err != nil {
		return out, err
	}
	var files []repoFile
	for _, p := range names {
		if p == repoGrammarFile {
			continue
		}
		s, err := t.text(p)
		if err != nil {
			return out, err
		}
		files = append(files, repoFile{p, s})
	}
	uses := repoPathUses(files, roots)
	if len(uses) == 0 {
		return out, fmt.Errorf("no artifact path was read from %d files of prose", len(files))
	}
	return append(out, repoPathsJudge(uses, grammar, areas, roots)...), nil
}

func repoRosterRule(t *repoTree) ([]base.Finding, error) {
	template, err := t.text(repoSettings)
	if err != nil {
		return nil, err
	}
	files, err := repoFlat(t, repoMD, repoRolesDir)
	if err != nil {
		return nil, err
	}
	var roles []string
	for _, p := range files {
		roles = append(roles, strings.TrimSuffix(p[len(repoRolesDir)+1:], repoMD))
	}
	return repoRosterJudge(template, roles, record.EffortLevels())
}

// repoManifestRead is the manifest's text and the pattern of each of its core_manifest entries.
func repoManifestRead(t *repoTree) (text string, globs []string, err error) {
	if text, err = t.text(repoManifestFile); err != nil {
		return "", nil, err
	}
	globs, from, err := base.CoreGlobs(t.w)
	if err == nil && from != repoManifestFile {
		err = fmt.Errorf("the core set was read from %s, not from %s", from, repoManifestFile)
	}
	return text, globs, err
}

func repoManifestRule(t *repoTree) ([]base.Finding, error) {
	text, globs, err := repoManifestRead(t)
	if err != nil {
		return nil, err
	}
	files, err := t.under("core")
	if err != nil {
		return nil, err
	}
	var installed []string
	for _, p := range files {
		if to, ok := base.MapToInstalled(p); ok {
			installed = append(installed, to)
		}
	}
	return repoManifestJudge(text, globs, installed)
}

func repoFlatRule(t *repoTree) ([]base.Finding, error) {
	text, err := t.text(repoManifestFile)
	if err != nil {
		return nil, err
	}
	install, err := t.text(repoInstall)
	if err != nil {
		return nil, err
	}
	copied, err := repoCopiedNames(install)
	if err != nil {
		return nil, err
	}
	files, err := repoFlat(t, "", repoSkillDir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range files {
		names = append(names, p[len(repoSkillDir)+1:])
	}
	return repoFlatJudge(names, copied, repoManifestList(text, "core_manifest"))
}

func repoHomeRule(t *repoTree) ([]base.Finding, error) {
	text, globs, err := repoManifestRead(t)
	if err != nil {
		return nil, err
	}
	var scripts []repoFile
	for _, p := range []string{repoInstall, repoUninstall} {
		s, err := t.text(p)
		if err != nil {
			return nil, err
		}
		scripts = append(scripts, repoFile{p, s})
	}
	return repoHomeJudge(text, globs, scripts)
}

// repoCorpusRule holds the rule-file audit to the rule files that ship: those of the three skills, the roles
// and the patterns, but one that a marker beside it declares not shipped. The update skill's are in and below it.
func repoCorpusRule(t *repoTree) ([]base.Finding, error) {
	corpus, err := repoSeamC6().Corpus(t.w)
	if err != nil {
		return nil, err
	}
	files, err := repoFlat(t, repoMD, repoSkillDir, repoStepsDir, repoSkillDir+"/rule-bodies", repoSkillDir+"/templates",
		repoSkillDir+"/extensions", repoSkillDir+"/overrides", repoRolesDir, repoRolesDir+"/appendix", "patterns")
	if err != nil {
		return nil, err
	}
	update, err := t.texts(repoMD, "core/skills/ai-dlc-update")
	if err != nil {
		return nil, err
	}
	for _, f := range update {
		files = append(files, f.Path)
	}
	shipped := []string{"core/skills/ai-dlc-setup/SKILL" + repoMD}
	for _, p := range files {
		marked, err := t.has(p + repoNotShipped)
		if err != nil {
			return nil, err
		}
		if !marked {
			shipped = append(shipped, p)
		}
	}
	return repoCorpusJudge(shipped, corpus)
}

func repoStateVarRule(t *repoTree) ([]base.Finding, error) {
	files, err := repoBytes(t, "core", "templates")
	if err != nil {
		return nil, err
	}
	return repoStateVarJudge(files), nil
}

func repoOriginRule(t *repoTree) ([]base.Finding, error) {
	o, err := record.StatefileOriginRead(t.w)
	if err != nil {
		return nil, fmt.Errorf("the harness-origin declaration cannot be read: %w", err)
	}
	literals, err := repoOriginLiterals(o)
	if err != nil {
		return nil, err
	}
	owner, err := record.StatefileOriginPath(t.w)
	return repoLiteralsRule(t, "I91", owner, err, literals, repoOriginTransition)
}

func repoPauseRule(t *repoTree) ([]base.Finding, error) {
	r, err := record.HandoffRoutingRead(t.w)
	if err != nil {
		return nil, fmt.Errorf("the pause-routing declaration cannot be read: %w", err)
	}
	literals, err := repoPauseLiterals(r)
	if err != nil {
		return nil, err
	}
	owner, err := record.HandoffRoutingPath(t.w)
	return repoLiteralsRule(t, "I94", owner, err, literals)
}

// repoLiteralsRule scans core and scripts. owner is the declaration as record names it, and err what came of
// asking for it.
func repoLiteralsRule(t *repoTree, rule, owner string, err error, literals []string, but ...string) ([]base.Finding, error) {
	if err != nil {
		return nil, err
	}
	files, err := repoBytes(t, "core", "scripts")
	if err != nil {
		return nil, err
	}
	own := strings.TrimPrefix(owner, t.w.Root+"/")
	if !slices.ContainsFunc(files, func(f repoFile) bool { return f.Path == own }) {
		return nil, fmt.Errorf("the declaration %s is not among the files that were read", own)
	}
	return repoLiteralsJudge(rule, own, literals, files, but...)
}
