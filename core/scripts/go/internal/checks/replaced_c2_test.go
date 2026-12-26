package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit that names a command names a verb this package registers, written out here and not
// taken from the verb constants; every verb of this unit is named by a row; the one form with no command is
// the one below; and both old files are files of this distribution.
func TestReplacedRowsOfC2(t *testing.T) {
	const res, voc = "resolution", "status-vocabulary"
	want := map[string]string{
		res + " --escalations":                               "check escalation-resolution sprint",
		res + " --any-authorized":                            "check escalation-resolution accepted",
		res + " --any-authorized --timed-release CORE-EDIT":  "check escalation-resolution releases CORE-EDIT",
		res + " --any-authorized --timed-release AUDIT-PAST": "",
		voc + " ":               "check escalation-status",
		voc + " --open":         "check escalation-open",
		voc + " --open-entries": "check escalation-entries",
	}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	root := replacedRoot(t)
	const prefix, suffix = "core/scripts/validate-escalation-", ".s" + "h"
	named := map[string]bool{}
	rows := 0
	for _, r := range base.ReplacedAll() {
		if !strings.HasPrefix(r.Old, prefix) || !strings.HasSuffix(r.Old, suffix) {
			continue
		}
		rows++
		key := strings.TrimSuffix(strings.TrimPrefix(r.Old, prefix), suffix) + " " + r.Form
		verb, ok := want[key]
		if !ok {
			t.Errorf("row %q is not one of this unit's forms", key)
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(r.Old))); err != nil {
			t.Errorf("row %q: the old file is not in this distribution: %v", key, err)
		}
		if verb == "" {
			if r.Verb != "" || r.Note == "" {
				t.Errorf("row %q: verb %q note %q, want no command and a note", key, r.Verb, r.Note)
			}
			continue
		}
		if r.Verb != "ai-dlc "+verb || r.Note != "" {
			t.Errorf("row %q: verb %q note %q, want %q and no note", key, r.Verb, r.Note, "ai-dlc "+verb)
		}
		// The registered verb is the first two words of the command; the rest is its argument form.
		words := strings.SplitN(verb, " ", 3)
		name := words[0] + " " + words[1]
		if !registered[name] {
			t.Errorf("row %q: %q is not a registered verb", key, name)
		}
		named[name] = true
	}
	if rows != len(want) {
		t.Errorf("%d rows of this unit, want %d", rows, len(want))
	}
	for n := range registered {
		if strings.HasPrefix(n, "check escalation-") && !named[n] {
			t.Errorf("verb %q is registered and no row names it", n)
		}
	}
	if len(named) != 4 {
		t.Errorf("the rows name %d verbs, want 4", len(named))
	}
}
