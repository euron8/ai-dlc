package shard_test

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/shard"
)

// Every row of this unit that names a command names a verb this package registers, and the verb of this unit
// is named by a row.
func TestReplacedRowsOfS2(t *testing.T) {
	const end = "." + "sh"
	resolve, show := "core/scripts/resolve-cited-paths"+end, "core/scripts/show-cites"+end
	mine := map[string]bool{}
	for _, n := range base.Names() {
		if strings.HasPrefix(n, "cite ") {
			mine[n] = true
		}
	}
	if len(mine) != 1 || !mine[shard.CiteResolveVerb] {
		t.Fatalf("the cite verbs registered are %v, want %q alone", mine, shard.CiteResolveVerb)
	}
	seen := map[string]int{}
	for _, r := range base.ReplacedAll() {
		if r.Old != resolve && r.Old != show {
			continue
		}
		seen[r.Old]++
		if r.Form != "" {
			t.Errorf("row %s has a form %q", r.Old, r.Form)
		}
		if r.Verb == "" {
			continue
		}
		verb, ok := strings.CutPrefix(r.Verb, "ai-dlc ")
		if !ok || !mine[verb] {
			t.Errorf("row %s names %q, which is no verb this package registers", r.Old, r.Verb)
		}
	}
	if seen[resolve] != 1 || seen[show] != 1 {
		t.Errorf("rows: %v, want one for each of the two files", seen)
	}
	if rows := base.Replaced("resolve-cited-paths" + end); len(rows) != 1 || rows[0].Verb != "ai-dlc "+shard.CiteResolveVerb {
		t.Errorf("the resolve row: %+v", rows)
	}
	if rows := base.Replaced("show-cites" + end); len(rows) != 1 || rows[0].Verb != "" || rows[0].Note == "" {
		t.Errorf("the show row: %+v", rows)
	}
}
