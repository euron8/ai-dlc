package release

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

const (
	renderInvariantPath  = repoDocs + "invariant-index" + repoMD
	renderVocabularyPath = repoDocs + "vocabulary-index" + repoMD
	renderPathFile       = "core/skills/ai-dlc-update/SKILL" + repoMD
	renderDigestFile     = repoSkillDir + "/postcompact-digest" + repoMD

	renderRuleInvariants = "INVARIANT-INDEX"
	renderRuleVocabulary = "VOCABULARY-INDEX"
	renderRulePaths      = "PATH-MAPPING"
	renderRuleDigest     = "POSTCOMPACT-DIGEST"
	repoRulePlaced       = "I12"
)

func (d RenderDoc) without(problems ...string) RenderDoc {
	for _, p := range problems {
		d.Findings = append(d.Findings, repoFind(d.Rule, d.Path, 0, "%s", p))
	}
	return d
}

// RenderInvariantIndex is the invariant index as the rule table gives it.
func RenderInvariantIndex(base.World) (RenderDoc, error) {
	d := RenderDoc{Rule: renderRuleInvariants, Path: renderInvariantPath, Verb: RenderVerbInvariants}
	text, problems := renderInvariantText(RepoRules())
	d.Text = text
	return d.without(problems...), nil
}

// RenderVocabularyIndex is the vocabulary index: every row of the vocabulary table with the members its owner
// holds now, then every enum of the schemas.
func RenderVocabularyIndex(w base.World) (RenderDoc, error) {
	return renderVocabularyFrom(w, repoVocabularies())
}

func renderVocabularyFrom(w base.World, table []repoVocabulary) (RenderDoc, error) {
	d := RenderDoc{Rule: renderRuleVocabulary, Path: renderVocabularyPath, Verb: RenderVerbVocabulary}
	t := newRepoTree(w)
	var rows []renderVocabRow
	for _, v := range table {
		row := renderVocabRow{V: v}
		for _, p := range append([]string{v.Owner}, v.Readers...) {
			if p == "" {
				continue
			}
			there, err := t.has(p)
			if err != nil {
				return d, err
			}
			if !there {
				d = d.without(fmt.Sprintf("the vocabulary %q names %s, which is not there", v.Name, p))
			}
		}
		switch {
		case v.Extract != nil:
			if there, _ := t.has(v.Owner); there {
				text, err := t.text(v.Owner)
				if err != nil {
					return d, err
				}
				row.Members = v.Extract(text)
			}
		case v.Set != nil:
			row.Members = v.Set()
		}
		rows = append(rows, row)
	}
	var enums []renderEnum
	names, err := w.FS.ReadDir(repoAt(w, "core/schemas"))
	if err != nil {
		return d, fmt.Errorf("core/schemas cannot be listed: %w", err)
	}
	for _, n := range names {
		if !strings.HasSuffix(n, ".json") {
			continue
		}
		text, err := t.text("core/schemas/" + n)
		if err != nil {
			return d, err
		}
		doc, err := renderJSON(text)
		if err != nil {
			d = d.without(fmt.Sprintf("the schema %s cannot be rendered: %v", n, err))
			continue
		}
		e, err := renderEnums(n, doc)
		if err != nil {
			d = d.without(fmt.Sprintf("the schema %s cannot be rendered: %v", n, err))
		}
		enums = append(enums, e...)
	}
	text, problems := renderVocabularyText(rows, enums, RepoRules())
	d.Text = text
	return d.without(problems...), nil
}

// RenderPathMapping is the update skill with its path table rendered from the install table, one row for
// each directory that stands under core/.
func RenderPathMapping(w base.World) (RenderDoc, error) {
	d := RenderDoc{Rule: renderRulePaths, Path: renderPathFile, Verb: RenderVerbPaths}
	names, err := w.FS.ReadDir(repoAt(w, "core"))
	if err != nil {
		return d, fmt.Errorf("core cannot be listed: %w", err)
	}
	var dirs []string
	for _, n := range names {
		in, err := w.FS.Lstat(repoAt(w, "core/"+n))
		if err != nil {
			return d, fmt.Errorf("%s cannot be read: %w", base.ShownName("core/"+n), err)
		}
		if in.IsDir {
			dirs = append(dirs, n)
		}
	}
	region, unplaced := renderPathRegion(dirs)
	for _, n := range unplaced {
		d.Findings = append(d.Findings, repoFind(repoRulePlaced, "core/"+n, 0,
			"the directory has no row in the install table, so nothing says where a consumer has it"))
	}
	return renderRegion(w, d, renderPathHeading, renderPathEnd, region, true)
}

// RenderDigest is the post-compact digest with its generated region selected from the skill file.
func RenderDigest(w base.World) (RenderDoc, error) {
	d := RenderDoc{Rule: renderRuleDigest, Path: renderDigestFile, Verb: RenderVerbDigest}
	cut, err := renderCutOf(w.Env(renderDigestCutEnv))
	if err != nil {
		return d, err
	}
	skill, err := newRepoTree(w).text(repoSkillFile)
	if err != nil {
		return d, err
	}
	region, problem := renderDigestRegion(skill, cut)
	if problem != "" {
		d = d.without(repoSkillFile + ": " + problem)
	}
	return renderRegion(w, d, renderDigestHeading, renderDigestEnd, region, false)
}

// renderRegion puts a region into its file's present text. The file must be there: the rest of it is its own.
func renderRegion(w base.World, d RenderDoc, heading, end, region string, legacy bool) (RenderDoc, error) {
	if len(d.Findings) > 0 {
		return d, nil
	}
	have, err := newRepoTree(w).text(d.Path)
	if base.NothingThere(err) {
		return d.without("the file that holds the rendered part is not there"), nil
	}
	if err != nil {
		return d, err
	}
	text, problem := renderInto(have, heading, end, region, legacy)
	if problem != "" {
		return d.without(problem), nil
	}
	d.Text = text
	return d, nil
}
