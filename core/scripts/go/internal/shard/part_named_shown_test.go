package shard

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A prior that was read and whose directory then cannot be entered is named quoted, by a map and by a route. The
// directory is asked about more than once, so each later asking is failed in turn until the one after the read.
func TestPartPriorNotEnteredShown(t *testing.T) {
	r := partDiffSeed(t)
	partDiffStub(t)
	const prior = "p\u2028/evidence.md"
	r.put(prior, strings.ReplaceAll(partDiffPriors["evidence"], "@big@", r.refs["big"]))
	at := r.w.Root + "/" + prior
	dir := strings.TrimSuffix(at, "/evidence.md")
	for _, c := range []struct {
		label, want string
		ask         func(from int) (line string, f *failing)
	}{
		{"a map", "cannot enter the directory of --narrow-from " + strconv.Quote(prior), func(from int) (string, *failing) {
			w, f := failAt(r.w, func(q string) bool { return q == "stat "+dir }, from, false)
			a := PartDiffMap(w, PartDiffOptions{Worktree: r.w.Root, Base: r.refs["c0"], Sha: r.refs["big"], NarrowFrom: prior})
			return a.Refused, f
		}},
		{"a route", "prior review " + strconv.Quote(at) + " is not a readable file", func(from int) (string, *failing) {
			w, f := failAt(r.w, func(q string) bool { return q == "stat "+dir }, from, false)
			return PartRoute(w, r.w.Root, at, r.refs["rework"], "").Line, f
		}},
	} {
		seen := ""
		for from := 1; from <= 16 && seen == ""; from++ {
			line, f := c.ask(from)
			// Read, so the refusal is the second one and not that of the read itself.
			read := slices.ContainsFunc(f.order, func(q string) bool { return strings.HasPrefix(q, "read ") && strings.HasSuffix(q, "/"+prior) })
			if read && f.asked == from && (strings.Contains(line, "cannot enter the directory") || strings.Contains(line, "is not a readable file")) {
				seen = line
			}
		}
		if !strings.Contains(seen, c.want) || strings.Contains(seen, "\u2028") {
			t.Errorf("%s:\n got %q\nwant %q", c.label, seen, c.want)
		}
	}
}
