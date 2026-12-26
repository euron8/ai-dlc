package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit, written out here and not taken from the verb constants: its command names a verb
// this package registers, or it has none and says so in a note; and its old file is in this distribution.
func TestReplacedRowsOfC3(t *testing.T) {
	const none = ""
	want := map[string]string{
		"validate-spec-join.sh ":                         "check spec-join",
		"validate-spec-shape.sh ":                        "check spec-shape file",
		"validate-spec-shape.sh --sprint":                "check spec-shape sprint",
		"validate-spec-adoption.sh --verdict":            "check spec-adoption verdict",
		"validate-spec-adoption.sh --declare":            "check spec-adoption declare",
		"validate-spec-adoption.sh --report":             "check spec-adoption report",
		"validate-locked-anchor.sh ":                     "check locked-anchor",
		"validate-locked-anchor.sh --emit-blocks":        none,
		"validate-ac-falsifiability.sh ":                 "check ac-falsifiability",
		"validate-request-coverage.sh ":                  "check request-coverage",
		"validate-request-coverage.sh vrc_opening_steps": none,
		"validate-scope-confirmation.sh ":                "check scope-confirmation",
		"validate-draft-stamps.sh ":                      "check draft-stamps",
		"validate-mutation-red.sh ":                      "check mutation-red",
	}
	mine := map[string]bool{}
	for key := range want {
		old, _, _ := strings.Cut(key, " ")
		mine[old] = true
	}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	root := replacedRoot(t)
	seen := map[string]bool{}
	for _, r := range base.ReplacedAll() {
		old := strings.TrimPrefix(r.Old, "core/scripts/")
		if !mine[old] {
			continue
		}
		key := old + " " + r.Form
		verb, ok := want[key]
		if !ok || seen[key] {
			t.Errorf("row %q: not one of this unit's, or there twice", key)
			continue
		}
		seen[key] = true
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(r.Old))); err != nil {
			t.Errorf("row %q: the old file is not in this distribution: %v", key, err)
		}
		if verb == none {
			if r.Verb != "" || r.Note == "" {
				t.Errorf("row %q: verb %q note %q, want no command and a note", key, r.Verb, r.Note)
			}
			continue
		}
		if r.Verb != "ai-dlc "+verb || !registered[verb] {
			t.Errorf("row %q: verb %q (registered: %v), want %q", key, r.Verb, registered[verb], verb)
		}
	}
	if len(seen) != len(want) {
		t.Errorf("%d rows of this unit, want %d", len(seen), len(want))
	}
}
