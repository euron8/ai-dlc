package jointest

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// pushRules is every rule a push of this repository is judged by through `ai-dlc-release check`. The program
// runs what is registered and cannot tell that a rule is missing, so the names are held here.
var pushRules = []string{
	"backlog closes",
	"backlog receipts",
	"backlog size",
	"check doc-refs",
	"check enforcement-map",
	"check invariant-index",
	"check path-mapping",
	"check postcompact-digest",
	"check pushed-tree",
	"check release-version",
	"check rulebook-joins",
	"check vocabulary-index",
	"plan coverage",
	"plan shape",
}

func TestThePushRunsEveryRule(t *testing.T) {
	built := builtRegistry(t)["ai-dlc-release"] // a rule in a package that program does not link does not run
	var got []string
	for _, v := range base.Verbs() {
		if v.Group == base.GroupReleasePush && slices.Contains(built, v.Name) {
			got = append(got, v.Name)
		}
	}
	sort.Strings(got)
	if g, w := strings.Join(got, "\n"), strings.Join(pushRules, "\n"); g != w {
		t.Errorf("`ai-dlc-release check` runs %d rule(s), want %d.\nregistered:\n%s\nwant:\n%s", len(got), len(pushRules), g, w)
	}
}
