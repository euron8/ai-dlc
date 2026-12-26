package checks

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit that names a command names a verb THIS package registers, written out here and not
// taken from the verb constants; every verb this package registers is named by a row or is on the short list
// of verbs that replace nothing; the rows with no command are exactly the list below; and every old file a
// row names is a file of this distribution.
func TestReplacedRowsOfC1(t *testing.T) {
	old := func(name, form string) string { return "validate-" + name + ".s" + "h " + form }
	want := map[string]string{
		old("gate-manifest", ""):                        "check gate-manifest",
		old("gate3-tables", ""):                         "check gate3-tables",
		old("handoff-evidence", ""):                     "check handoff evidence",
		old("handoff-evidence", "--gate2"):              "check handoff evidence --gate2",
		old("handoff-evidence", "--strategy"):           "check handoff strategy",
		old("handoff-evidence", "--smoke"):              "check handoff smoke",
		old("handoff-evidence", "--list-captures"):      "check handoff captures",
		old("handoff-evidence", "--render-dar"):         "check handoff dar",
		old("handoff-evidence", "--render-dar --check"): "check handoff dar-check",
		old("carried-findings", ""):                     "check carried-findings",
		old("spawn-ledger", ""):                         "check spawn-ledger",
		old("spawn-ledger", "--fold-architect"):         "check fold-architect",
		old("suppression-lifetime", ""):                 "check suppressions",
		old("stub-audit", ""):                           "check stub-audit",
		old("h2-attestation", "--digest"):               "check attestation digest",
		old("h2-attestation", "--attest"):               "check attestation attest",
		old("h2-attestation", "--verify"):               "check attestation verify",
		old("gate-adjudication", ""):                    "check adjudication verdict",
		old("gate-adjudication", "--expected"):          "check adjudication expected",
		old("gate-adjudication", "--subjects"):          "check adjudication subjects",
		old("gate-adjudication", "--carry-plan"):        "check adjudication carry-plan",
		old("gate-adjudication", "--read-roots"):        "check adjudication read-roots",
		old("gate-adjudication", "--merge"):             "check adjudication merge",
		old("gate-adjudication", "--check-part"):        "check adjudication check-part",
		old("gate-adjudication", "--coverage"):          "check adjudication coverage",
		old("gate-adjudication", "--series"):            "check adjudication series",
	}
	wantEmpty := []string{
		"gate_adjudication" + ".py ",
		old("spawn-ledger", "--remediated-keys"),
		old("suppression-lifetime", "--baseline"),
		old("suppression-lifetime", "--in-force"),
		old("suppression-lifetime", "--waivers"),
	}
	registered := map[string]bool{}
	for _, n := range base.Names() {
		registered[n] = true
	}
	root := replacedRoot(t)
	named := map[string]bool{}
	var empty []string
	rows := 0
	for _, r := range base.ReplacedAll() {
		const dir = "core/scripts/"
		if !strings.HasPrefix(r.Old, dir) {
			continue
		}
		key := strings.TrimPrefix(r.Old, dir) + " " + r.Form
		_, verb := want[key]
		note := false
		for _, e := range wantEmpty {
			note = note || e == key
		}
		if !verb && !note {
			continue
		}
		rows++
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(r.Old))); err != nil {
			t.Errorf("row %q: the old file is not in this distribution: %v", key, err)
		}
		if r.Verb == "" {
			empty = append(empty, key)
			continue
		}
		if r.Verb != "ai-dlc "+want[key] {
			t.Errorf("row %q: verb %q, want %q", key, r.Verb, "ai-dlc "+want[key])
		}
		// The registered verb is the row's command, or the command less a trailing flag.
		name := strings.TrimPrefix(r.Verb, "ai-dlc ")
		if i := strings.Index(name, " --"); i >= 0 {
			name = name[:i]
		}
		if !registered[name] {
			t.Errorf("row %q: %q is not a registered verb", key, name)
		}
		named[name] = true
	}
	if rows != len(want)+len(wantEmpty) {
		t.Errorf("%d rows of this unit, want %d", rows, len(want)+len(wantEmpty))
	}
	sort.Strings(empty)
	if strings.Join(empty, "\n") != strings.Join(wantEmpty, "\n") {
		t.Errorf("rows with no command:\n%s\nwant:\n%s", strings.Join(empty, "\n"), strings.Join(wantEmpty, "\n"))
	}
	// A verb of this unit no row names is a row missing, but for the one that replaces nothing old.
	replacesNothing := map[string]bool{"check attestation-seed": true}
	if !registered["check attestation-seed"] {
		t.Error("the verb that replaces nothing is not registered")
	}
	for n := range registered {
		if strings.HasPrefix(n, "check ") && !named[n] && !replacesNothing[n] && replacedMine(n) {
			t.Errorf("verb %q is registered by this package and no row names it", n)
		}
	}
}

// replacedMine says whether a verb name is one of this unit's rules.
func replacedMine(name string) bool {
	for _, p := range []string{
		"check gate-manifest", "check gate3-tables", "check handoff ", "check carried-findings", "check spawn-ledger",
		"check fold-architect", "check suppressions", "check stub-audit", "check adjudication ", "check attestation ", "check attestation-seed",
	} {
		if name == p || strings.HasSuffix(p, " ") && strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// replacedRoot walks up from the test's directory to the distribution's root, the directory holding core/scripts.
func replacedRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if st, err := os.Stat(filepath.Join(dir, "core", "scripts", "go", "go.mod")); err == nil && !st.IsDir() {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			t.Fatal("no distribution root above the test's directory")
		}
		dir = up
	}
}
