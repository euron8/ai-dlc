package release

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

const (
	repoManifestFile = repoSkillDir + "/core-manifest" + repoMD
	repoReadOnlyRole = "pre-reviewer"
	repoNotShipped   = ".not-shipped"
	repoCopyLoop     = "for doc in "
	repoCopyLine     = `cp "$SCRIPT_DIR/../` + repoSkillDir + `/$doc" "$PROJECT_ROOT/.claude/skills/ai-dlc/"`
)

// repoRosterJudge holds the settings template to the role files: roles is their names.
func repoRosterJudge(template string, roles, efforts []string) (out []base.Finding, err error) {
	doc, err := renderJSON(template)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", repoSettings, err)
	}
	entries, _ := doc.get("aiDlcRoles")
	models, _ := doc.get("aiDlcModels")
	if len(roles) == 0 || len(entries.Keys) == 0 || len(models.Keys) == 0 {
		return nil, fmt.Errorf("%d role files, %d role entries and %d model keys were read; none of them may be 0", len(roles), len(entries.Keys), len(models.Keys))
	}
	find := func(format string, a ...any) { out = append(out, repoFind("I22", repoSettings, 0, format, a...)) }
	for _, r := range roles {
		if !slices.Contains(entries.Keys, r) {
			find("aiDlcRoles has no entry for the role %s, so it is started with no model and no effort", r)
		}
	}
	for i, r := range entries.Keys {
		e := entries.Vals[i]
		if m, has := e.get("model"); has && (m.Kind != 's' || !slices.Contains(models.Keys, m.Text)) {
			find("aiDlcRoles.%s.model is %q, which is no key of aiDlcModels", r, m.Text)
		}
		if f, has := e.get("effort"); has && !slices.Contains(efforts, f.Text) {
			find("aiDlcRoles.%s.effort is %q, which is none of %s", r, f.Text, strings.Join(efforts, ", "))
		}
	}
	reader, _ := entries.get(repoReadOnlyRole)
	kept, _ := reader.get("disallowedTools")
	for _, tool := range []string{"Write", "Edit", "NotebookEdit"} {
		if !slices.Contains(strings.Split(kept.Text, ", "), tool) {
			find("aiDlcRoles.%s.disallowedTools does not name %s, so the read-only role can write", repoReadOnlyRole, tool)
		}
	}
	return out, nil
}

// repoEntry is an entry of one of the manifest's lists.
type repoEntry struct {
	Text string
	Line int
}

// repoManifestList is the entries under a key of the manifest. A line at the margin that is no entry ends them.
func repoManifestList(text, key string) (out []repoEntry) {
	in := false
	for i, l := range repoLines(text) {
		item := strings.TrimPrefix(base.TrimBlank(l), "-")
		switch {
		case strings.TrimRight(l, base.Blanks) == key+":":
			in = true
		case in && item != "" && base.IsBlank(item[0]): // only what follows a dash can open with a blank
			out = append(out, repoEntry{base.TrimBlank(item), i + 1})
		case l != "" && !base.IsBlank(l[0]):
			in = false
		}
	}
	return out
}

func repoHasEntry(list []repoEntry, text string) bool {
	return slices.ContainsFunc(list, func(e repoEntry) bool { return e.Text == text })
}

// repoManifestJudge holds the manifest's three lists to each other and to the files. globs is the pattern of
// each core_manifest entry, in order, and files the paths that core's files have once installed.
func repoManifestJudge(text string, globs, files []string) (out []base.Finding, err error) {
	all, machinery, rulebook := repoManifestList(text, "core_manifest"), repoManifestList(text, "machinery"), repoManifestList(text, "rulebook")
	if len(machinery) == 0 || len(rulebook) == 0 || len(files) == 0 {
		return nil, fmt.Errorf("%s: %d machinery and %d rulebook entries and %d files were read; none of them may be 0", repoManifestFile, len(machinery), len(rulebook), len(files))
	}
	if len(all) != len(globs) {
		return nil, fmt.Errorf("%s: core_manifest was read as %d entries and as %d patterns", repoManifestFile, len(all), len(globs))
	}
	find := func(e repoEntry, says string) {
		out = append(out, repoFind("I28", repoManifestFile, e.Line, "%s %s", e.Text, says))
	}
	for i, e := range all {
		if !repoHasEntry(machinery, e.Text) && !repoHasEntry(rulebook, e.Text) {
			find(e, "is in neither machinery nor rulebook")
		}
		if !slices.ContainsFunc(files, func(f string) bool { _, ok := base.IsCore(globs[i:i+1], f); return ok }) {
			find(e, "names no file of core")
		}
	}
	for _, e := range machinery {
		if repoHasEntry(rulebook, e.Text) {
			find(e, "is in both machinery and rulebook")
		}
	}
	for _, e := range append(machinery, rulebook...) {
		if !repoHasEntry(all, e.Text) {
			find(e, "is no entry of core_manifest")
		}
	}
	return out, nil
}

// repoCopiedNames is the names that the installer's one loop over the skill root copies.
func repoCopiedNames(install string) ([]string, error) {
	var names []string
	loops, copies, in := 0, 0, false
	for _, l := range repoLines(install) {
		words, open := strings.CutPrefix(l, repoCopyLoop)
		switch {
		case open:
			loops, in = loops+1, true
			words, _, _ = strings.Cut(words, ";")
			names = base.FieldsBlank(words)
		case l == "done":
			in = false
		case in && base.TrimBlank(l) == repoCopyLine:
			copies++
		}
	}
	if loops != 1 || copies != 1 || len(names) == 0 {
		return nil, fmt.Errorf("%s: the loop that copies the skill root cannot be read (%d loops, %d copy lines, %d names)", repoInstall, loops, copies, len(names))
	}
	return names, nil
}

// repoFlatJudge: each file that stands at the skill root is copied by the installer and claimed by the
// manifest, or has a marker beside it and is neither. SKILL.md has a copy line of its own.
func repoFlatJudge(names, copied []string, claims []repoEntry) (out []base.Finding, err error) {
	judged := 0
	for _, n := range names {
		if n == "SKILL"+repoMD || strings.HasSuffix(n, repoNotShipped) {
			continue
		}
		judged++
		ships, claimed, marked := slices.Contains(copied, n), repoHasEntry(claims, n), slices.Contains(names, n+repoNotShipped)
		find := func(says string) { out = append(out, repoFind("I76", repoSkillDir+"/"+n, 0, "%s", says)) }
		switch {
		case marked && ships:
			find("is marked as not shipped, and the installer copies it")
		case !marked && !ships:
			find("is not copied by the installer and has no " + repoNotShipped + " marker")
		}
		switch {
		case marked && claimed:
			find("is marked as not shipped, and core_manifest claims it")
		case !marked && !claimed:
			find("ships, and core_manifest does not claim it")
		}
	}
	if judged == 0 {
		return nil, errors.New("no file to judge at " + repoSkillDir)
	}
	return out, nil
}

// repoHomeJudge: nothing of ours names the consumer's own home for machinery. globs are the patterns of the
// manifest's entries, in order; a comment line of a script may name the home.
func repoHomeJudge(manifest string, globs []string, scripts []repoFile) (out []base.Finding, err error) {
	var homes []string
	for _, l := range repoLines(manifest) {
		if v, ok := strings.CutPrefix(l, "consumer_machinery_home:"); ok {
			homes = append(homes, strings.TrimRight(base.TrimBlank(v), "/"))
		}
	}
	if len(homes) != 1 || homes[0] == "" {
		return nil, fmt.Errorf("%s declares no single consumer_machinery_home", repoManifestFile)
	}
	home := homes[0]
	for _, g := range globs {
		_, covers := base.IsCore([]string{g}, home+"/x")
		if covers || repoBelow(g, homes) {
			out = append(out, repoFind("I44", repoManifestFile, 0, "core_manifest claims %s, which reaches the consumer's own %s", g, home))
		}
	}
	for _, f := range scripts {
		for i, l := range repoLines(f.Text) {
			if !strings.HasPrefix(base.TrimBlank(l), "#") && repoNamesPath(l, home) {
				out = append(out, repoFind("I44", f.Path, i+1, "names the consumer's own %s", home))
			}
		}
	}
	return out, nil
}

// repoNamesPath says whether a line holds a path that is the given one or below it.
func repoNamesPath(l, p string) bool {
	for {
		_, rest, ok := strings.Cut(l, p)
		if !ok {
			return false
		}
		if rest == "" || !base.IsAlnumC(rest[0]) && strings.IndexByte("_.-", rest[0]) < 0 {
			return true
		}
		l = rest
	}
}

// repoCorpusJudge: the audit reads every rule file that ships.
func repoCorpusJudge(shipped, corpus []string) (out []base.Finding, err error) {
	if len(shipped) == 0 || len(corpus) == 0 {
		return nil, fmt.Errorf("%d shipped rule files and an audit of %d files were read; neither may be 0", len(shipped), len(corpus))
	}
	for _, p := range shipped {
		if !slices.Contains(corpus, p) {
			out = append(out, repoFind("I23", p, 0, "ships to every consumer, and the rule-file audit does not read it"))
		}
	}
	return out, nil
}
