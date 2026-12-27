package release

import (
	"strings"
	"testing"
)

func TestReplacedRL3(t *testing.T) {
	named, seen := map[string]bool{}, map[string]bool{}
	for _, r := range replacedRL3() {
		if (r.Verb == "") == (r.Note == "") {
			t.Errorf("%s %s has a verb and a note, or neither", r.Old, r.Form)
		}
		if seen[r.Old+" "+r.Form] {
			t.Errorf("%s %s stands twice", r.Old, r.Form)
		}
		seen[r.Old+" "+r.Form] = true
		if r.Verb != "" {
			verb, ok := strings.CutPrefix(r.Verb, "ai-dlc-release ")
			if !ok {
				t.Errorf("%s is another program's", r.Verb)
			}
			repoVerb(t, verb)
			named[verb] = true
		}
	}
	for _, v := range repoVerbNames {
		if !named[v] {
			t.Errorf("%s replaces nothing", v)
		}
	}
}
