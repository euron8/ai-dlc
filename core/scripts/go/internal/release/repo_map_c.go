package release

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

const (
	repoContract  = repoSkillDir + "/layer-contract.yaml"
	repoExtReadme = repoSkillDir + "/extensions/README" + repoMD
	repoTemplates = repoSkillDir + "/templates"
	repoAnchors   = "templates/audit-anchors" + repoMD + ".template"
	repoRouteStep = repoStepsDir + "/route-fresh-start" + repoMD
)

// repoMapRulesC is the rules on the layer contract, the closed sets and the banned phrases.
func repoMapRulesC() []repoMapRule {
	return []repoMapRule{
		{IDs: []string{"I36", "I38", "I61", "I62"}, Judge: repoClauses},
		{IDs: []string{"I67", "I70", "I73", "I78"}, Judge: repoContractKeys},
		{IDs: []string{"I45"}, Judge: repoBand},
		{IDs: []string{"I51", "I16"}, Judge: repoAnchorsAgree},
		{IDs: []string{"I110"}, Judge: repoStatuses},
		{IDs: []string{"I96", "I100", "I102", "I119"}, Judge: repoPhrases},
		{IDs: []string{"I90"}, Judge: repoFixes},
		{IDs: []string{"I114"}, Judge: repoSkillKeys},
	}
}

// repoProse is the prose that is shipped: skills, roles, rules, and the templates of documents.
func repoProse(t *repoTree) ([]repoFile, error) {
	a, err := t.texts(repoMD, "core/skills", repoRolesDir, "core/rules")
	if err != nil {
		return nil, err
	}
	b, err := t.texts(repoMD+".template", "templates")
	return append(a, b...), err
}

// repoClauses holds each clause of the layer contract to the file that enforces it and the prose that states it.
func repoClauses(t *repoTree) ([]base.Finding, error) {
	l := repoSeamC6()
	text, err := t.text(repoContract)
	if err != nil {
		return nil, err
	}
	clauses, err := l.Clauses(text)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", repoContract, err)
	}
	if len(clauses) == 0 {
		return nil, fmt.Errorf("%s holds no clause", repoContract)
	}
	files := map[string]*string{}
	read := func(rel string) error {
		if _, ok := files[rel]; ok {
			return nil
		}
		there, err := t.has(rel)
		if err != nil {
			return err
		}
		files[rel] = nil
		if there {
			s, err := t.text(rel)
			if err != nil {
				return err
			}
			files[rel] = &s
		}
		return nil
	}
	for _, c := range clauses {
		for _, p := range []string{c.Enforcer, c.ProseHome} {
			if err := read(p); err != nil {
				return nil, err
			}
		}
	}
	pointers, err := repoPointers(text)
	if err != nil {
		return nil, err
	}
	for _, p := range pointers {
		if err := read(p); err != nil {
			return nil, err
		}
	}
	out := repoEnforcers(clauses, files, func(old string) bool {
		for _, r := range base.Replaced(old) {
			if r.Verb != "" {
				return true
			}
		}
		return false
	})
	return append(out, repoHomes(clauses, pointers, files)...), nil
}

// repoContractKeys holds the contract's own values to the example an author copies and the files install seeds.
func repoContractKeys(t *repoTree) ([]base.Finding, error) {
	l := repoSeamC6()
	var texts [3]string
	var err error
	for i, p := range []string{repoContract, repoExtReadme, repoInstall} {
		if texts[i], err = t.text(p); err != nil {
			return nil, err
		}
	}
	top, err := l.TopLevel(texts[0])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", repoContract, err)
	}
	templates := map[string]bool{}
	names, err := t.under(repoTemplates)
	if err != nil {
		return nil, err
	}
	for _, p := range names {
		templates[strings.TrimPrefix(p, repoTemplates+"/")] = true
	}
	return append(repoVersionExample(top, texts[1]), repoSeeds(top, texts[2], templates)...), nil
}

// repoBand holds core's own check ids and rule numbers below the band kept for a consumer.
func repoBand(t *repoTree) ([]base.Finding, error) {
	l := repoSeamC6()
	var out []base.Finding
	for _, c := range []struct {
		path string
		ids  func(string) []repoID
	}{{repoGateFile, repoCheckIDs}, {repoSkillFile, repoRuleIDs}} {
		text, err := t.text(c.path)
		if err != nil {
			return out, err
		}
		ids := c.ids(text)
		if len(ids) == 0 {
			return out, fmt.Errorf("%s has no heading that takes an id", c.path)
		}
		out = append(out, repoInBand(c.path, ids, l.BandFloor, l.BandAlphaPrefix)...)
	}
	return out, nil
}

// repoAnchorsAgree holds the retro step's commit subject and the shipped anchors file to the anchors schema.
func repoAnchorsAgree(t *repoTree) ([]base.Finding, error) {
	licensed, problems, err := repoSeamC4(t.w)
	if err != nil {
		return nil, err
	}
	const retro = repoStepsDir + "/retro" + repoMD
	text, err := t.text(retro)
	if err != nil {
		return nil, err
	}
	out := repoBackfill(retro, text, licensed)
	bad, err := problems(repoAnchors)
	for _, p := range bad {
		out = append(out, repoFind("I16", repoAnchors, 0, "the shipped file does not pass the rule its copies are held to: %s", p))
	}
	return out, err
}

func repoStatuses(t *repoTree) ([]base.Finding, error) {
	files, err := t.texts(repoMD, repoSkillDir)
	if err != nil {
		return nil, err
	}
	var set []string
	for _, v := range repoVocabularies() {
		if v.ID == "I110" {
			set = v.Set()
		}
	}
	step, err := t.text(repoRouteStep)
	if err != nil {
		return nil, err
	}
	return repoTaught(files, repoColumns(step), set)
}

// repoPhrases holds the shipped prose to every banned phrase, every other file beside it to the count of passes,
// and every other document under core/ to the bare push and, outside the tests, to the dated archive.
func repoPhrases(t *repoTree) ([]base.Finding, error) {
	prose, err := repoProse(t)
	if err != nil {
		return nil, err
	}
	beside, err := t.texts("", "core/skills", repoRolesDir, "templates")
	if err != nil {
		return nil, err
	}
	all, err := t.under("core")
	if err != nil {
		return nil, err
	}
	var docs, notTests []repoFile
	for _, p := range all {
		if strings.HasSuffix(p, repoMD) {
			s, err := t.text(p)
			if err != nil {
				return nil, err
			}
			docs = append(docs, repoFile{Path: p, Text: s})
			if !strings.HasPrefix(p, "core/fixtures/") {
				notTests = append(notTests, repoFile{Path: p, Text: s})
			}
		}
	}
	var out []base.Finding
	whole := map[string]bool{}
	for _, f := range prose {
		whole[f.Path] = true
		out = append(out, repoBanned(f)...)
	}
	for _, part := range []struct {
		id    string
		files []repoFile
	}{{"I96", beside}, {"I100", docs}, {"I102", notTests}} {
		for _, f := range part.files {
			if whole[f.Path] {
				continue
			}
			for _, b := range repoBanned(f) {
				if b.Rule == part.id {
					out = append(out, b)
				}
			}
		}
	}
	return out, nil
}

func repoFixes(t *repoTree) ([]base.Finding, error) {
	files, err := t.texts(repoMD, repoStepsDir)
	if err != nil {
		return nil, err
	}
	skill, err := t.text(repoSkillFile)
	if err != nil {
		return nil, err
	}
	names, err := t.under(repoRolesDir)
	if err != nil {
		return nil, err
	}
	var roles []string
	for _, p := range names {
		if r, ok := strings.CutSuffix(strings.TrimPrefix(p, repoRolesDir+"/"), repoMD); ok && !strings.Contains(r, "/") {
			roles = append(roles, r)
		}
	}
	if len(roles) == 0 {
		return nil, fmt.Errorf("no role file under %s", repoRolesDir)
	}
	var out []base.Finding
	for _, f := range append(files, repoFile{Path: repoSkillFile, Text: skill}) {
		out = append(out, repoBareFixes(f, roles)...)
	}
	return out, nil
}

func repoSkillKeys(t *repoTree) ([]base.Finding, error) {
	files, err := t.texts("/SKILL"+repoMD, "core/skills")
	if err != nil {
		return nil, err
	}
	var out []base.Finding
	for _, f := range files {
		out = append(out, repoSessionKeys(f)...)
	}
	return out, nil
}
