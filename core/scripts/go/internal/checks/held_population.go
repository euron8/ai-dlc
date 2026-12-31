package checks

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// HeldPopulationVerb says which held stories an operator ruled out of two gates' population.
const HeldPopulationVerb = "check held-population"

func init() {
	base.Register(base.Verb{Name: HeldPopulationVerb, Usage: "[--snapshot <path>]", Run: HeldPopulation})
}

// HeldPopulation is the verb: one line per held story, then one per malformed hold line, then the count. A story
// is HELD when an escalation entry of its own sprint carries an operator authorization that names it, or names a
// timed decision that releases it. Values: `held`, the keys of the HELD stories, one per line; `unruled` and
// `malformed`, counts. Exit 2, with no line printed, when anything it needs cannot be read; a timed decision that
// cannot be verified is no such thing, and leaves its own story unruled.
func HeldPopulation(w base.World, args []string) base.Result {
	path, ok := heldArgs(w, args)
	if !ok {
		return base.Usage(w, HeldPopulationVerb)
	}
	res, out, err := heldPopulate(heldWorldOf(w), path)
	if err != nil {
		return base.Refuse(w, "held-population: UNEVALUABLE -- %s", artifactBudgetOneLine(err.Error()))
	}
	fmt.Fprint(w.Stdout, out)
	return res
}

func heldPopulate(w base.World, path string) (res base.Result, printed string, err error) {
	var out strings.Builder
	snap, stories, err := heldLoad(w, path)
	if err != nil {
		return res, "", err
	}
	rulings, err := heldRulings(w)
	if err != nil {
		return res, "", err
	}
	members, malformed := heldMembers(snap.Items, stories)
	var ruled []string
	unruled := 0
	for _, m := range members {
		label, is := base.ShownName(m.ID)+" (-)", false
		if m.Story >= 0 {
			label = stories[m.Story].label()
			if is, err = heldRuled(w, rulings, stories, m); err != nil {
				return res, "", err
			}
		}
		if is {
			fmt.Fprintf(&out, "HELD %s\n", label)
			ruled = append(ruled, stories[m.Story].Key)
		} else {
			fmt.Fprintf(&out, "HELD-UNRULED %s\n", label)
			unruled++
		}
	}
	for _, l := range malformed {
		fmt.Fprintf(&out, "MALFORMED-HOLD %s\n", base.ShownLine(l))
	}
	fmt.Fprintf(&out, "RESULT held=%d unruled=%d malformed=%d\n", len(ruled), unruled, len(malformed))
	return base.Result{Values: map[string]string{
		"held":      strings.Join(ruled, "\n"),
		"unruled":   strconv.Itoa(unruled),
		"malformed": strconv.Itoa(len(malformed)),
	}}, out.String(), nil
}

// heldRulings reads both escalation files. The first has to be there; the archive may be missing.
func heldRulings(w base.World) ([]heldRuling, error) {
	var out []heldRuling
	for i, p := range record.DecPendingPaths(w) {
		if _, err := heldFile(w, p, "escalations file"); err != nil {
			if _, stat := w.FS.Lstat(p); i > 0 && stat != nil && base.NothingThere(stat) {
				continue
			}
			return nil, err
		}
		doc, err := record.SuppressEntriesRead(w, p)
		if err != nil {
			return nil, err
		}
		for _, e := range doc.Records {
			out = append(out, heldRulingOf(e))
		}
	}
	return out, nil
}

// heldRuled says whether an entry of the story's own sprint rules its hold. An entry with an authorization line is
// judged on it alone; one with none may name a timed decision, which has to release this story's hold.
func heldRuled(w base.World, rulings []heldRuling, stories []heldStory, m heldMember) (bool, error) {
	s := stories[m.Story]
	if s.Sprint == "" {
		return false, nil
	}
	var timed []string
	for _, r := range rulings {
		switch {
		case !escNamesSprint(r.Header, s.Sprint):
		case len(r.Auth) > 0:
			if heldAuthorizes(r, stories, m) {
				return true, nil
			}
		case r.Timed != "" && !heldHas(timed, r.Timed):
			timed = append(timed, r.Timed)
		}
	}
	for _, id := range timed {
		if heldReleased(w, id, s.Key) {
			return true, nil
		}
	}
	return false, nil
}

// heldReleased asks the timed decision whether it releases the hold of a story. Only its own release says yes.
// A refusal, and a decision that cannot be verified, are named on standard error and leave this one story
// unruled: a transcript that is gone for good must not keep the gate from the other holds.
func heldReleased(w base.World, id, key string) bool {
	var said bytes.Buffer
	asked := w
	asked.Stdout, asked.Stderr = &said, &said
	res := record.DecVerify(asked, []string{id, "--release", "HOLD", key})
	line := heldFirstLine(said.String())
	switch {
	case res.Exit == 0 && res.Values["outcome"] == record.DecReleased:
		return true
	case res.Exit == 1:
		checksSay(w.Stderr, "timed decision %s does not release HOLD %s: %s", id, key, line)
	default:
		checksSay(w.Stderr, "timed decision %s could not be verified for HOLD %s: %s", id, key, line)
	}
	return false
}
