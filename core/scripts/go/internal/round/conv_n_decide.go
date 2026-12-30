package round

import (
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// Arm N: a sharded pass after the series' first dispatched exactly the parts its derived set owes.

// convNDispatchID says whether an id opens as a dispatch id does and goes on after the opening.
func convNDispatchID(id string) bool {
	for _, p := range ConvDispatchIDPrefixes {
		if rest, ok := strings.CutPrefix(id, p); ok && rest != "" {
			return true
		}
	}
	return false
}

// convNSharded says whether a shard_tool_use_ids value carries a dispatch id under a key.
func convNSharded(ids string) bool {
	for i := 0; i < len(ids); i++ {
		if strings.IndexByte(mergeAdvDeriveSeps, ids[i]) >= 0 && convNDispatchID(ids[i+1:]) {
			return true
		}
	}
	return false
}

// convNSet is a list of ordinals without leading zeros, each once, in number order.
func convNSet(ordinals []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, o := range ordinals {
		if o = convOr(convBare(o), "0"); !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return convNumLess(out[i], out[j]) })
	return out
}

// convNDispatched is the ordinals a shard_tool_use_ids value carries a dispatch id for. A cross key is none.
func convNDispatched(ids string) []string {
	var out []string
	for _, t := range base.FieldsAwk(ids) {
		i := strings.IndexAny(t, mergeAdvDeriveSeps)
		if i < 1 || !convDigits(t[:i]) {
			continue
		}
		id := t[i+1:]
		if j := strings.IndexAny(id, mergeAdvDeriveSeps); j >= 0 {
			id = id[:j]
		}
		if convNDispatchID(id) {
			out = append(out, t[:i])
		}
	}
	return convNSet(out)
}

// convNFrom is the pass a shard_set_derived_from value names: the value up to its first blank.
func convNFrom(value string) string {
	for i := 0; i < len(value); i++ {
		if base.IsSpaceC(value[i]) {
			return value[:i]
		}
	}
	return value
}

// convNFix is the one remedy of every finding of the arm.
const convNFix = " Fix: dispatch the parts `" + base.ProgramPath + " " + MergeMapVerb + " --derived <the mode and the shard directory of this round's merge>` prints and the cross shard, merge them with `" + base.ProgramPath + " " + MergeAdversarialVerb + " <the arguments of this round's merge>`, and write the result as the next pass number."

// convNHeader judges the predecessor a sharded pass names: from is its shard_set_derived_from value, pred the
// name of the pass before it in the series. "" when they agree.
func convNHeader(name, from, pred string) string {
	from = convNFrom(from)
	switch {
	case from == "":
		return name + " is a sharded pass after the series' first and carries no `shard_set_derived_from:`." + convNFix
	case convBase(from) != pred:
		return fmt.Sprintf("%s derives its shard set from %q, but the pass before it in this series is %s.", name, from, pred) + convNFix
	}
	return ""
}

// convNWidth judges the parts a pass dispatched against the set derived for it. "" when the two are equal and
// the set was derived from the pass before it in the series.
func convNWidth(name, pred, ids string, got MergeAdvDerived) string {
	if at := convBase(got.From); at != pred {
		return fmt.Sprintf("%s owes the set derived from %s, the pass before it on disk, but the pass before it in this series is %s.", name, at, pred) + convNFix
	}
	have, owed := strings.Join(convNDispatched(ids), " "), strings.Join(convNSet(got.Ordinals), " ")
	if have == owed {
		return ""
	}
	full := ""
	if got.Full != "" {
		full = " (full width: " + got.Full + ")"
	}
	return fmt.Sprintf("%s dispatched parts {%s} but owed {%s}, derived from %s%s; the dispatched set must equal the derived set.", name, have, owed, pred, full) + convNFix
}
