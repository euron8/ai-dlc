package release

import (
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// renderInvariantText is the invariant index of a rule table. problems says what keeps it from being one: no
// rule, an id of another form, an id twice, or a sentence that is empty or would break the table.
func renderInvariantText(rules []RepoRule) (text string, problems []string) {
	if len(rules) == 0 {
		return "", []string{"the rule table is empty"}
	}
	seen := map[string]bool{}
	sorted := append([]RepoRule{}, rules...)
	for _, r := range sorted {
		n, _ := repoRuleOrder(r.ID)
		switch {
		case n < 0:
			problems = append(problems, fmt.Sprintf("%q is no rule id", r.ID))
		case seen[r.ID]:
			problems = append(problems, r.ID+" stands twice in the rule table")
		case base.TrimSpaceC(r.Sentence) == "" || strings.ContainsAny(r.Sentence, "|\n\r"):
			problems = append(problems, r.ID+" has no sentence that fits a table row")
		}
		seen[r.ID] = true
	}
	if len(problems) > 0 {
		return "", problems
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		ni, si := repoRuleOrder(sorted[i].ID)
		nj, sj := repoRuleOrder(sorted[j].ID)
		return ni < nj || ni == nj && si < sj
	})
	var b strings.Builder
	b.WriteString("# Invariant index\n\n" +
		"GENERATED FILE — do not edit by hand. Rendered by `ai-dlc-release " + RenderVerbInvariants + "` from the rule\n" +
		"table of the release program, and byte-compared at pre-push, so a rule cannot be added, retired or\n" +
		"renamed without this file moving with it.\n\n" +
		"A rule is LIVE here when the table names it. A test holds that every rule the release checks report under\n" +
		"stands in the table, and that every id in the table has a rule. A retired id is not used again.\n\n" +
		"To change this file, change the table and render it again.\n\n" +
		"| ID | What it binds |\n|----|---------------|\n")
	for _, r := range sorted {
		fmt.Fprintf(&b, "| %s | %s |\n", r.ID, r.Sentence)
	}
	return b.String(), nil
}

// repoRuleOrder reads an id: `I`, a number, and at most one letter a to c. The number is -1 for another form.
func repoRuleOrder(id string) (number int, suffix string) {
	d, ok := strings.CutPrefix(id, "I")
	if ok && d != "" && d[len(d)-1] >= 'a' && d[len(d)-1] <= 'c' {
		d, suffix = d[:len(d)-1], d[len(d)-1:]
	}
	if !ok || d == "" || len(d) > 6 || d[0] == '0' {
		return -1, ""
	}
	for i := 0; i < len(d); i++ {
		if !base.IsDigitC(d[i]) {
			return -1, ""
		}
		number = number*10 + int(d[i]-'0')
	}
	return number, suffix
}
