package release

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// repoOriginTransition holds a harness-origin literal of its own for as long as it stays in the tree. The
// change that deletes the script deletes this exclusion.
const repoOriginTransition = "core/scripts/validate-steering-budget" + ".sh"

// repoOriginLiterals is the harness-origin texts that no other file may write: every declared prefix and the
// two texts of a hand-back, less those the declaration exempts.
func repoOriginLiterals(o record.StatefileOrigin) ([]string, error) {
	if o.Frame == "" || o.AgentMessageFrom == "" || o.Frame == o.AgentMessageFrom {
		return nil, errors.New("the harness-origin declaration has no usable pair of hand-back texts")
	}
	var out []string
	for _, l := range append(slices.Clone(o.Prefixes), o.Frame, o.AgentMessageFrom) {
		if !slices.Contains(o.CopyScanExempt, l) {
			out = append(out, l)
		}
	}
	return out, nil
}

// repoPauseLiterals is the five texts of the pause-routing declaration. Each stands on one line, with no tab: a
// file is searched for the whole of it.
func repoPauseLiterals(r record.HandoffRouting) ([]string, error) {
	out := []string{r.BranchText, r.PromptPreamble, r.AnswerPreamble, r.IntentPattern, r.MentionPattern}
	for _, l := range out {
		if strings.ContainsAny(l, "\t\n") {
			return nil, fmt.Errorf("the pause-routing declaration's text %q holds a tab or a line end", l)
		}
	}
	return out, nil
}

// repoLiteralsJudge finds the files that write a declared text again, each text once a file. The files are
// read as bytes, text or not; those in but are not judged.
func repoLiteralsJudge(rule, owner string, literals []string, files []repoFile, but ...string) (out []base.Finding, err error) {
	if len(literals) == 0 || len(files) == 0 {
		return nil, fmt.Errorf("%d texts of %s and %d files were read; neither may be 0", len(literals), owner, len(files))
	}
	for _, f := range files {
		if f.Path == owner || slices.Contains(but, f.Path) {
			continue
		}
		for _, l := range literals {
			if at := strings.Index(f.Text, l); at >= 0 {
				out = append(out, repoFind(rule, f.Path, 1+strings.Count(f.Text[:at], "\n"), "writes %q, which %s declares; read it from there", l, owner))
			}
		}
	}
	return out, nil
}
