package checks

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row names a file of this distribution and a registered verb, or says why there is no command; and each of
// the six verbs has a row.
func TestReplacedRowsOfC6(t *testing.T) {
	want := map[string]string{
		"audit-rule-files ": "check rule-files", "audit-rule-files --fail-on=local": "check rule-files --fail-on local",
		"audit-rule-files --fail-on=local-deterministic": "check rule-files --fail-on local-deterministic",
		"audit-rule-files --fail-on=deterministic":       "check rule-files --fail-on deterministic",
		"audit-rule-files --list":                        "",
		"validate-layer-entries ":                        "check layer-entries",
		"validate-hook-registration ":                    "check hook-registration",
		"validate-artifact-paths ":                       "check artifact-paths",
		"validate-fixture-drivability ":                  "check drivability",
		"validate-write-format-steering ":                "check write-format",
	}
	root, seen := replacedRoot(t), 0
	for _, r := range base.ReplacedAll() {
		key := strings.TrimSuffix(strings.TrimPrefix(r.Old, "core/scripts/"), "."+"sh") + " " + r.Form
		verb, mine := want[key]
		if !mine {
			continue
		}
		seen++
		if _, err := os.Lstat(filepath.Join(root, r.Old)); err != nil {
			t.Errorf("%s: %v", key, err)
		}
		if verb == "" {
			if r.Verb != "" || r.Note == "" {
				t.Errorf("%s: verb %q and note %q; want no verb, and a reason", key, r.Verb, r.Note)
			}
			continue
		}
		name, _, _ := strings.Cut(verb, " --")
		if r.Verb != "ai-dlc "+verb || !slices.Contains(base.Names(), name) {
			t.Errorf("%s: verb %q, want %q, registered", key, r.Verb, verb)
		}
	}
	if seen != len(want) {
		t.Errorf("%d rows, want %d", seen, len(want))
	}
}
