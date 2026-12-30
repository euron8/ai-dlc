package round

import (
	"fmt"

	"ai-dlc/internal/base"
)

// convArmN holds every sharded pass after the series' first to its derived set. A series whose rulebook has no
// rule about it is not asked; one that opened before the rule is not judged. The answer is non-nil only when
// the arm could not run.
func (r *convRun) convArmN() *base.Result {
	stop := func(format string, a ...any) *base.Result {
		res := convCouldNotRun(r.w, r.mode, "%s: arm N cannot derive the set a pass owes: %s", ConvergeVerb, fmt.Sprintf(format, a...))
		return &res
	}
	var sharded []int
	for i := 1; i < len(r.passes); i++ {
		if convNSharded(ConvBlockField(r.passes[i].Data, "shard_tool_use_ids")) {
			sharded = append(sharded, i)
		}
	}
	if len(sharded) == 0 {
		return nil
	}
	first := r.passes[0]
	if !r.n.eraDone {
		era, err := r.convEraAsk()
		if err != nil {
			return stop("%v", err)
		}
		r.n.era, r.n.eraDone = era, true
	}
	switch era := r.n.era; era.State {
	case ConvEraBound:
	case ConvEraNoToken:
		return nil
	case ConvEraLegacy:
		r.unjudge("N", convWhyLegacy, fmt.Sprintf("the series opened (%s) before the installed rulebook's derived-width sentence was committed (%s); its later passes owe the full map", convOr(first.At, "<no time>"), convOr(era.Stamp, "<no commit>")))
		return nil
	default:
		return stop("the era of the series reads %q", era.State)
	}
	for _, i := range sharded {
		p := r.passes[i]
		name, pred := convBase(p.File), convBase(r.passes[i-1].File)
		if text := convNHeader(name, ConvBlockField(p.Data, "shard_set_derived_from"), pred); text != "" {
			r.fail("N", p.File, text)
			continue
		}
		got, res := MergeAdvDerivedSet(r.w, p.File)
		switch {
		case got.Open > 0: // an open fence adds a finding and never lets a pass off
			r.fail("N", p.File, fmt.Sprintf("%s: the set it owed could not be derived: its shard ordinal map cannot be read, because the fence that line %d opens is not closed, or another fence line stands in it. Fix: close that fence where its block ends.", name, got.Open))
		case res.Exit == 1:
			r.unjudge("N", convWhyRefused, name+": the set it owed could not be derived: "+got.Refused)
		case res.Exit != 0:
			return stop("%s", got.Refused)
		case got.From == "":
			r.unjudge("N", convWhyNoRecord, name+": no pass stands before it in its own directory, so no set can be derived")
		default:
			if text := convNWidth(name, pred, ConvBlockField(p.Data, "shard_tool_use_ids"), got); text != "" {
				r.fail("N", p.File, text)
			}
		}
	}
	return nil
}
