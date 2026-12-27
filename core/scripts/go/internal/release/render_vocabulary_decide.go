package release

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// repoVocabularies is the vocabulary table, the source of the first half of the vocabulary index.
func repoVocabularies() []repoVocabulary {
	const goDir = "core/scripts/go/internal/"
	step := func(names ...string) (out []string) {
		for _, n := range names {
			out = append(out, repoStepsDir+"/"+n+repoMD)
		}
		return out
	}
	return []repoVocabulary{
		{Name: "validation intensities", ID: "I80", Owner: repoSkillFile, Extract: renderIntensities,
			Readers: append(step("route-fresh-start", "gate-validation", "stories-test-strategy"), repoSkillDir+"/rule-bodies/rule-8"+repoMD)},
		{Name: "In-Flight Teammates row statuses", ID: "I110", Owner: goDir + "record/snapshot_names.go",
			Set: func() []string {
				return []string{record.SnapshotStatusInFlight, record.SnapshotStatusDelivered, record.SnapshotStatusStopped}
			},
			Readers: append(step("route", "route-fresh-start", "gate-validation", "_gate-procedures", "implementation", "handoff"), repoSkillFile)},
		{Name: "layer extension kinds", ID: "I46", Owner: goDir + "checks/layer_text_decide.go",
			Set: func() []string { return slices.Clone(checks.LayerKinds) }, Readers: []string{repoExtReadme}},
		{Name: "PR-class taxonomy grammar keys", ID: "I72", Owner: goDir + "checks/close_trunk_taxonomy_decide.go",
			Set: checks.CloseTrunkClassKeys, Readers: []string{repoClassPage}},
		{Name: "reasoning effort levels", ID: "I22", Owner: goDir + "record/effort_levels.go", Set: record.EffortLevels,
			Readers: []string{repoSettings}},
		{Name: "code-review verdicts", ID: "I112", Owner: repoRolesDir + "/code-reviewer" + repoMD, Extract: repoVerdicts,
			Readers: step("gate-validation")},
		{Name: "QA verdicts", ID: "I112", Owner: repoRolesDir + "/qa" + repoMD, Extract: repoVerdicts, Readers: step("gate-validation")},
		{Name: "finding classes", ID: "I129", Owner: repoRolesDir + "/code-reviewer" + repoMD, Extract: repoClasses,
			Readers: []string{repoRolesDir + "/qa" + repoMD, goDir + "shard/part_diff_route_decide.go"}},
	}
}

// renderIntensities is the names in the first column of each table headed Intensity and Trigger.
func renderIntensities(text string) (out []string) {
	in := false
	for _, l := range repoLines(text) {
		if strings.Contains(l, "| Intensity | Trigger") {
			in = true
		}
		if repoBlank(l) {
			in = false
		}
		rest, ok := strings.CutPrefix(l, "| `")
		if name, _, shut := strings.Cut(rest, "`"); in && ok && shut && renderWord(name, "-", false) {
			out = append(out, name)
		}
	}
	return out
}

// repoVerdicts is the verdicts a role file's `## Verdict` template gives: the first line under that heading
// that is nothing but two or more capital words joined by ` | `.
func repoVerdicts(text string) []string {
	in := false
	for _, l := range repoLines(text) {
		if l == "## Verdict" {
			in = true
			continue
		}
		if m, ok := repoAlternation(l); in && ok {
			return m
		}
	}
	return nil
}

// repoClasses is the finding classes a role file's `Class:` template gives: the first line at the margin
// that is `Class: ` and two or more capital words joined by ` | `.
func repoClasses(text string) []string {
	for _, l := range repoLines(text) {
		if rest, ok := strings.CutPrefix(l, "Class: "); ok {
			if m, ok := repoAlternation(rest); ok {
				return m
			}
		}
	}
	return nil
}

// repoAlternation is the words of a template line, each once, and whether the line is one. A line that gives one
// word again and again is one and gives no set.
func repoAlternation(l string) (out []string, ok bool) {
	words := strings.Split(l, " | ")
	for _, w := range words {
		if !renderWord(w, "_", true) {
			return nil, false
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	if len(out) < 2 {
		out = nil
	}
	return out, len(words) > 1
}

// renderWord says whether a word is one or more letters of one case, or the one joining byte.
func renderWord(w, join string, upper bool) bool {
	for i := 0; i < len(w); i++ {
		if w[i] != join[0] && (upper && !base.IsUpperC(w[i]) || !upper && !base.IsLowerC(w[i])) {
			return false
		}
	}
	return w != ""
}

// renderVocabRow is a vocabulary with what was read for it.
type renderVocabRow struct {
	V       repoVocabulary
	Members []string
}

// renderVocabularyText is the vocabulary index. problems says what keeps it from being one.
func renderVocabularyText(rows []renderVocabRow, enums []renderEnum, rules []RepoRule) (text string, problems []string) {
	live, names := map[string]bool{}, map[string]bool{}
	for _, r := range rules {
		live[r.ID] = true
	}
	if len(rows) == 0 {
		problems = append(problems, "the vocabulary table is empty")
	}
	if len(enums) == 0 {
		problems = append(problems, "no schema declares an enum")
	}
	var b strings.Builder
	b.WriteString("# Vocabulary index\n\n" +
		"GENERATED FILE — do not edit by hand. Rendered by `ai-dlc-release " + RenderVerbVocabulary + "` and\n" +
		"byte-compared at pre-push, so a controlled vocabulary cannot gain or lose a member without\n" +
		"this file moving with it.\n\n" +
		"Every row's members are read from the OWNER at render time. This is a derived view, not a second\n" +
		"declaration: to change a vocabulary, change its owner and render this file again. The invariant\n" +
		"named in each row is what holds the owner and its readers to one set.\n\n" +
		"## Cross-file vocabularies\n\n" +
		"Each of these is one set spread across an owner and one or more readers.\n\n" +
		"| Vocabulary | Members | Owner | Bound by | Readers |\n|---|---|---|---|---|\n")
	for _, r := range rows {
		v := r.V
		if names[v.Name] {
			problems = append(problems, fmt.Sprintf("the vocabulary %q stands twice in the table", v.Name))
		}
		names[v.Name] = true
		if !live[v.ID] {
			problems = append(problems, fmt.Sprintf("the vocabulary %q is bound by %s, which is no live rule", v.Name, v.ID))
		}
		members, owner := "— consumer-owned", v.Reason
		if v.Reason == "" {
			owner = "`" + v.Owner + "`"
			set := append([]string{}, r.Members...)
			sort.Strings(set)
			cell, why := renderCodes(renderOnce(set))
			if why != "" {
				problems = append(problems, fmt.Sprintf("the vocabulary %q, read from %s, %s", v.Name, v.Owner, why))
			}
			members = cell
		}
		readers := "—"
		if len(v.Readers) > 0 {
			readers = "`" + strings.Join(v.Readers, "`, `") + "`"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", v.Name, members, owner, v.ID, readers)
	}
	b.WriteString("\n## Schema enums\n\n" +
		"Every `enum` declared in `core/schemas/*.json`. Each document is walked whole, so a schema cannot\n" +
		"gain a vocabulary this table does not show.\n\n" +
		"| Schema | Field | Members |\n|---|---|---|\n")
	for _, e := range enums {
		cell, why := renderCodes(e.Members)
		if _, bad := renderCodes([]string{e.Field}); why == "" {
			why = bad
		}
		if why != "" {
			problems = append(problems, fmt.Sprintf("the enum %s of %s %s", e.Field, e.File, why))
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | %s |\n", e.File, e.Field, cell)
	}
	if len(problems) > 0 {
		return "", problems
	}
	return b.String(), nil
}

// renderCodes is a table cell of words in backticks. why says what makes it none: no member, or one that is
// empty or holds a character the cell cannot carry.
func renderCodes(words []string) (cell, why string) {
	if len(words) == 0 {
		return "", "has no member"
	}
	for _, w := range words {
		if w == "" || strings.ContainsFunc(w, func(r rune) bool { return r == '|' || r == '`' || r < ' ' || base.IsSpaceEither(r) }) {
			return "", fmt.Sprintf("has a member that fits no table cell: %q", w)
		}
	}
	return "`" + strings.Join(words, "` `") + "`", ""
}

func renderOnce(sorted []string) (out []string) {
	for i, s := range sorted {
		if i == 0 || s != sorted[i-1] {
			out = append(out, s)
		}
	}
	return out
}
