package record

import (
	"fmt"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// A gate-transition plan: what one gate of one story starts from, written only once every check of the gate has
// passed. Its lines, in this order:
//
//	story gate pass sha worktree manifest route   one each
//	nonce, lead-rows                              gate 3; close has the nonce alone
//	the partition's rows                          as PartDiffRow prints them
//	the inputs                                    `<key>: <value>`, in the order the gate found them
//
// The keys a merge reads are the MergePlan constants. Those and the LookPlan constants are declared apart; the
// others are here.
const (
	GatePlanCarried   = "carried"        // a finding of the earlier review; any number of lines
	GatePlanNarrow    = "narrow"         // what a narrowed re-review reads; two lines
	GatePlanRuleABase = "rule-a-base"    // <qa|gate1> <commit> <review file>
	GatePlanGate1     = "gate1-plan"     // the gate-1 plan made together with this gate-2 plan
	GatePlanNext      = "next"           // the command to run in place of a skipped gate
	GatePlanG3Base    = "g3-base"        // the commits a skipped gate 2 stands between
	GatePlanWaiver    = "check22-waiver" // <heading>[ digest=<object name>]; any number of lines
	GatePlanCheck22   = "check22"        // how close took a waived check 22
	GatePlanScope     = "gate3-scope"    // what a close that rests on a sprint's gate 3 cannot say
	GatePlanWorklist  = "worklist"
	GatePlanSteering  = "steering-count"
	GatePlanH2        = "h2"
)

// GatePlanSkip is the `gate:` of a plan that lets no seat be dispatched, and GatePlanNone the word for no
// manifest and for no row the lead owes.
const (
	GatePlanSkip = "skip"
	GatePlanNone = "none"
)

// GatePlanLine is one input of a plan.
type GatePlanLine struct{ Key, Value string }

// GatePlan is a plan's content.
type GatePlan struct {
	Story, Gate, Pass, Sha, Worktree, Manifest, Route string

	Nonce, LeadRows string // "" when the plan has no such line
	Map             []PartDiffRow
	Inputs          []GatePlanLine
}

// Add puts one more input at the plan's end.
func (p *GatePlan) Add(key, value string) { p.Inputs = append(p.Inputs, GatePlanLine{key, value}) }

// All is the value of every input with this key, in order.
func (p GatePlan) All(key string) (out []string) {
	for _, l := range p.Inputs {
		if l.Key == key {
			out = append(out, l.Value)
		}
	}
	return out
}

// gatePlanHead is the plan's own lines, in the order they are written.
func (p *GatePlan) gatePlanHead() []struct {
	Key   string
	Value *string
} {
	return []struct {
		Key   string
		Value *string
	}{
		{LookPlanStory, &p.Story}, {MergePlanGate, &p.Gate}, {LookPlanPass, &p.Pass}, {MergePlanSha, &p.Sha},
		{MergePlanWorktree, &p.Worktree}, {LookPlanManifest, &p.Manifest}, {LookPlanRoute, &p.Route},
		{MergePlanNonce, &p.Nonce}, {LookPlanLeadRows, &p.LeadRows},
	}
}

var gatePlanKey = regexp.MustCompile(`\A[a-z][a-z0-9-]*\z`)

// gatePlanMany says whether an input may stand on more than one line.
func gatePlanMany(key string) bool {
	return key == LookPlanGateLog || key == GatePlanCarried || key == GatePlanNarrow || key == GatePlanWaiver
}

// GatePlanEncode is a plan's bytes. A plan that would not read back as itself, or that says less than its gate
// needs, is an error: a skipped gate has no partition, gate 3 has its nonce and its lead rows, close its nonce.
func GatePlanEncode(p GatePlan) ([]byte, error) {
	var b strings.Builder
	put := func(key, value string) error {
		if strings.ContainsAny(value, "\n\x00") {
			return fmt.Errorf("the plan's %s holds a line end or a NUL: %q", key, value)
		}
		b.WriteString(key + ": " + value + "\n")
		return nil
	}
	own := map[string]bool{}
	for _, h := range p.gatePlanHead() {
		own[h.Key] = true
		if *h.Value == "" {
			if h.Key == MergePlanNonce || h.Key == LookPlanLeadRows {
				continue
			}
			return nil, fmt.Errorf("the plan has no %s", h.Key)
		}
		if err := put(h.Key, *h.Value); err != nil {
			return nil, err
		}
	}
	switch {
	case p.Gate == GatePlanSkip && len(p.Map) > 0:
		return nil, fmt.Errorf("the plan of a skipped gate names %d part(s) to dispatch", len(p.Map))
	case (p.Gate == "3" || p.Gate == "close") && p.Nonce == "":
		return nil, fmt.Errorf("the plan of gate %s has no nonce", p.Gate)
	case p.Gate == "3" && p.LeadRows == "":
		return nil, fmt.Errorf("the plan of gate 3 does not say which rows the lead owes")
	}
	for _, r := range p.Map {
		line := r.Line()
		if back, ok := PartDiffRowParse(line); !ok || back.Line() != line || strings.ContainsAny(line, "\n\x00") {
			return nil, fmt.Errorf("a part is no row of a partition: %q", line)
		}
		b.WriteString(line + "\n")
	}
	seen := map[string]bool{}
	for _, l := range p.Inputs {
		switch {
		case !gatePlanKey.MatchString(l.Key) || own[l.Key]:
			return nil, fmt.Errorf("%q is no key of a plan's input", l.Key)
		case seen[l.Key] && !gatePlanMany(l.Key):
			return nil, fmt.Errorf("the plan has two %s lines", l.Key)
		}
		seen[l.Key] = true
		if err := put(l.Key, l.Value); err != nil {
			return nil, err
		}
	}
	return []byte(b.String()), nil
}

// GatePlanParse reads a plan. Every line has to be one of a plan, and the last one ended: a damaged plan is an
// error, never a shorter plan. The lines may stand in any order, and one the plan lacks is left empty.
func GatePlanParse(data []byte) (GatePlan, error) {
	var p GatePlan
	text, ended := strings.CutSuffix(string(data), "\n")
	if !ended {
		return p, fmt.Errorf("its last line is cut short")
	}
	if strings.Contains(text, "\x00") {
		return p, fmt.Errorf("it holds a NUL")
	}
	head := map[string]*string{}
	for _, h := range p.gatePlanHead() {
		head[h.Key] = h.Value
	}
	seen := map[string]bool{}
	for n, l := range strings.Split(text, "\n") {
		if row, ok := PartDiffRowParse(l); ok {
			p.Map = append(p.Map, row)
			continue
		}
		key, value, ok := strings.Cut(l, ": ")
		if !ok || !gatePlanKey.MatchString(key) {
			return GatePlan{}, fmt.Errorf("line %d is no line of a plan: %q", n+1, l)
		}
		if seen[key] && !gatePlanMany(key) {
			return GatePlan{}, fmt.Errorf("line %d gives %s a second time", n+1, key)
		}
		seen[key] = true
		if at := head[key]; at != nil {
			*at = value
		} else {
			p.Add(key, value)
		}
	}
	return p, nil
}

// GatePlanAside is a gate-3 plan put aside when its pass was armed again: the plan's name, then a dot and the
// plan's own nonce. It is no plan, and lets no seat be dispatched.
type GatePlanAside struct {
	MergePlan
	Nonce string
}

// GatePlanAsideNonce says whether a plan can be put aside at this nonce: it has the form a gate is opened with, so
// that no other file beside a plan reads as an aside and no aside reads as a plan.
func GatePlanAsideNonce(nonce string) bool { return checkpointCanonicalRE.MatchString(nonce) }

// gatePlanAsideOf reads the file name of an aside. ok is false for any other file.
func gatePlanAsideOf(dir, name string) (a GatePlanAside, ok bool) {
	at := strings.LastIndex(name, mergePlanEnd+".")
	if at < 0 || !GatePlanAsideNonce(name[at+len(mergePlanEnd)+1:]) {
		return a, false
	}
	a.MergePlan, ok = mergePlanOf(dir, name[:at]+mergePlanEnd)
	a.Path, a.Nonce = dir+"/"+name, name[at+len(mergePlanEnd)+1:]
	return a, ok && a.Gate == "3" && a.Pass > 0
}
