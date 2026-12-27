package update

import (
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullDriftExit(t *testing.T) {
	basetest.Beside(t)
	done := ClassifyRegistered{Outcome: "registered", Override: "o", Reverted: "r"}
	with := func(f func(*ClassifyRegistered)) ClassifyRegistered {
		r := done
		f(&r)
		return r
	}
	for name, c := range map[string]struct {
		r    ClassifyRegistered
		exit int
	}{
		"written":        {done, 0},
		"extension only": {with(func(r *ClassifyRegistered) { r.Override, r.Extension = "", "e" }), 0},
		"nothing named":  {ClassifyRegistered{Outcome: "registered"}, 2},
		"not reverted":   {with(func(r *ClassifyRegistered) { r.Reverted = "" }), 2},
		"no layer":       {with(func(r *ClassifyRegistered) { r.Override = "" }), 2},
		"no word":        {with(func(r *ClassifyRegistered) { r.Outcome = "" }), 2},
		"a dry run":      {with(func(r *ClassifyRegistered) { r.Outcome = "would-register" }), 2},
		"no-difference":  {ClassifyRegistered{Outcome: "no-difference"}, 1},
		"no-layer-grain": {ClassifyRegistered{Outcome: "no-layer-grain"}, 1},
		"not-conserved":  {ClassifyRegistered{Outcome: "not-conserved"}, 1},
		"layer-exists":   {with(func(r *ClassifyRegistered) { r.Outcome = "layer-exists" }), 1},
		"absent":         {ClassifyRegistered{Outcome: "absent"}, 1},
	} {
		if got := pullDriftExit(c.r); got != c.exit {
			t.Errorf("%s: %d, want %d", name, got, c.exit)
		}
	}
}
