package release

import (
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// Every row of this unit that names a command names a verb this package registers, and every backlog and
// plan verb is named by a row.
func TestReplacedRowsOfRL2(t *testing.T) {
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if strings.HasPrefix(n, "backlog ") || strings.HasPrefix(n, "plan ") {
			mine[n] = true
		}
	}
	want := []string{VerbBacklogReverify, VerbBacklogRotate, VerbBacklogRotateApply, VerbBacklogSize, VerbBacklogReceipts,
		VerbBacklogCloses, planVerbShape, planVerbCoverage, planVerbRotate, planVerbApply}
	if len(mine) != len(want) {
		t.Fatalf("this package registers %d backlog and plan verbs, want %d: %v", len(mine), len(want), mine)
	}
	for _, v := range want {
		if !mine[v] {
			t.Errorf("verb %q is not registered", v)
		}
	}
	rows := replacedRL2()
	if len(rows) != 19 {
		t.Errorf("%d rows, want 19", len(rows))
	}
	all := map[base.Replacement]bool{}
	for _, r := range base.ReplacedAll() {
		all[r] = true
	}
	named := map[string]bool{}
	for _, r := range rows {
		if !all[r] {
			t.Errorf("row %s %q is not in the table", r.Old, r.Form)
		}
		if (r.Verb == "") == (r.Note == "") {
			t.Errorf("row %s %q: exactly one of a verb and a note", r.Old, r.Form)
		}
		if r.Verb == "" {
			continue
		}
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc-release ")
		if !ok || !mine[verb] {
			t.Errorf("row %s %q names %q, which is no verb this package registers", r.Old, r.Form, r.Verb)
		}
		named[verb] = true
	}
	var unnamed []string
	for v := range mine {
		if !named[v] {
			unnamed = append(unnamed, v)
		}
	}
	sort.Strings(unnamed)
	if len(unnamed) > 0 {
		t.Errorf("no row names %v", unnamed)
	}
}

// Every backlog and plan verb answers Exit 2 outside the distribution: it read nothing there.
func TestRL2VerbsRefuseOutsideTheDistribution(t *testing.T) {
	for _, v := range base.Verbs() {
		if !strings.HasPrefix(v.Name, "backlog ") && !strings.HasPrefix(v.Name, "plan ") {
			continue
		}
		w, c, _ := rotWorld(t)
		w.Layout = base.Installed
		args := []string{}
		if v.Name == planVerbRotate || v.Name == planVerbApply {
			args = []string{"x"}
		}
		if r := v.Run(w, args); r.Exit != 2 || r.Status != "" || len(r.Findings) != 0 {
			t.Errorf("%s outside the distribution: %+v, want Exit 2", v.Name, r)
		}
		if !strings.Contains(c.Stderr(), "distribution") {
			t.Errorf("%s outside the distribution does not say why it stopped: %q", v.Name, c.Stderr())
		}
	}
}
