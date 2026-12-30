package checks

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The rules of the findings.
const (
	adjudRuleEnvelope = "adjudication-envelope"
	adjudRuleBinding  = "adjudication-binding"
	adjudRuleCarry    = "adjudication-carry"
	adjudRuleCoverage = "adjudication-coverage"
	adjudRuleFailed   = "adjudication-failed"
	adjudRuleSeries   = "adjudication-series"
)

// adjudDefect is why a verdict does not stand; nil when nothing is wrong.
type adjudDefect struct{ Rule, Text string }

func adjudWrong(rule, format string, a ...any) *adjudDefect {
	return &adjudDefect{rule, fmt.Sprintf(format, a...)}
}

// AdjudEscalated is the ids of the checks an adjudicator owns at a gate type, in the map's order: the one set
// that is printed, sliced, merged and judged against. A check with a class the schema does not list, and a
// per-gate class for a gate type no check declares, are errors wherever they stand in the map.
func AdjudEscalated(m AdjudMap, s record.AdjudSchema, gateType string) ([]string, error) {
	if len(m.Checks) == 0 {
		return nil, errors.New("the enforcement map lists no check")
	}
	known := map[string]bool{}
	for _, c := range m.Checks {
		for _, g := range c.GateTypes {
			known[g] = g != "universal"
		}
	}
	for _, c := range m.Checks {
		if !slices.Contains(s.Classes, c.Adjudication) {
			return nil, checksErrorf("check %s has the adjudication class %q, which is not one of %v", c.ID, c.Adjudication, s.Classes)
		}
		for g, class := range c.AdjudicationByGate {
			if !known[g] || !slices.Contains(s.Classes, class) {
				return nil, checksErrorf("check %s: adjudication_by_gate names %q: %q; the gate type must be one some check declares and the class one of %v", c.ID, g, class, s.Classes)
			}
		}
	}
	var out []string
	for _, c := range m.ForGate(gateType) {
		class := c.Adjudication
		if own, ok := c.AdjudicationByGate[gateType]; ok {
			class = own
		}
		if class == s.Escalated {
			out = append(out, c.ID)
		}
	}
	return out, nil
}

// adjudDeclared is the escalated checks whose verdict may be carried at a gate type.
func adjudDeclared(m AdjudMap, expected []string, gateType string) []string {
	var out []string
	for _, c := range m.Checks {
		if slices.Contains(expected, c.ID) && slices.Contains(c.CarryByGate, gateType) {
			out = append(out, c.ID)
		}
	}
	return out
}

// adjudNeverCarried: the checks that are judged at every pass.
func adjudNeverCarried(check string) bool { return check == "3" || check == "3a" }

var adjudShardRE = regexp.MustCompile(`^([1-9][0-9]*)/([1-9][0-9]*)$`)

// adjudShard is shard i of N of a list, written "i/N". The N slices are contiguous, disjoint and together the
// list. A count above the list's length is an error: some shard would have nothing to judge.
func adjudShard(ids []string, spec string) ([]string, error) {
	m := adjudShardRE.FindStringSubmatch(spec)
	if m == nil {
		return nil, checksErrorf("the shard %q is not <i>/<N>", spec)
	}
	i, ierr := strconv.Atoi(m[1])
	n, nerr := strconv.Atoi(m[2])
	if ierr != nil || nerr != nil || n > len(ids) {
		return nil, checksErrorf("the shard %q: there are %d checks to judge, and no shard may have none", spec, len(ids))
	}
	if i > n {
		return nil, checksErrorf("the shard %q: its index is above its count", spec)
	}
	return ids[(i-1)*len(ids)/n : i*len(ids)/n], nil
}

// adjudNonceOf says whether a nonce is one of a gate type.
func adjudNonceOf(s record.AdjudSchema, nonce, gateType string) bool {
	i := strings.LastIndexByte(nonce, '-')
	return i > 0 && s.Nonce.MatchString(nonce) && nonce[:i] == gateType
}

func adjudHasText(v record.AdjudValue) bool {
	return v.Kind == record.AdjudText && adjudStrip(v.Text) != ""
}

// adjudWordPlain says whether a verdict word is written as the word between its quotes, with no escape in it: a word
// that is looked for in the file's bytes must be there to be found.
func adjudWordPlain(v record.AdjudValue) bool {
	return v.Kind == record.AdjudText && string(v.Raw) == `"`+v.Text+`"`
}

// adjudSeriesFormFrom: a pass whose nonce time is this or later carries a series id of the lead's form.
const adjudSeriesFormFrom = "20261015T000000Z"

var (
	adjudSeriesIDRE   = regexp.MustCompile(`(?s)^(?:(.*?)-)?s([0-9]+)-(.*)$`)
	adjudSeriesNumRE  = regexp.MustCompile(`^[1-9][0-9]*$`)
	adjudSeriesSlugRE = regexp.MustCompile(`^story[a-z0-9]+$`)
	adjudSeriesTimeRE = regexp.MustCompile(`^[0-9]{8}T[0-9]{6}Z$`)
)

// adjudSeriesForm says what is wrong with a series id: "<gate type>-s<N>-<time>", with a story's slug before
// the sprint at a gate of one story, and a time no later than the pass's own.
func adjudSeriesForm(id, gateType, nonceTS string) string {
	rest, ok := strings.CutPrefix(id, gateType+"-")
	if !ok {
		return fmt.Sprintf("does not start with this verdict's gate type %q", gateType)
	}
	m := adjudSeriesIDRE.FindStringSubmatchIndex(rest)
	if m == nil {
		return "holds no -s<N>- sprint field after its gate type"
	}
	if n := rest[m[4]:m[5]]; !adjudSeriesNumRE.MatchString(n) {
		return fmt.Sprintf("holds the sprint s%s, which is not a number with no leading zero", n)
	}
	if m[2] >= 0 && !adjudSeriesSlugRE.MatchString(rest[m[2]:m[3]]) {
		return fmt.Sprintf("holds the slug %q, which is not `story` and small letters or digits", rest[m[2]:m[3]])
	}
	ts := rest[m[6]:m[7]]
	if !adjudSeriesTimeRE.MatchString(ts) {
		return "does not end in a time <YYYYMMDDTHHMMSSZ> right after its sprint field"
	}
	if ts > nonceTS {
		return fmt.Sprintf("is dated %s, later than its own pass, %s", ts, nonceTS)
	}
	return ""
}

// adjudEnvelope judges everything of a verdict but its rows.
func adjudEnvelope(v record.AdjudVerdict, s record.AdjudSchema, gateType string) *adjudDefect {
	no := func(format string, a ...any) *adjudDefect { return adjudWrong(adjudRuleEnvelope, format, a...) }
	if !v.SchemaID.Is(s.Marker) {
		return no("its schema_id is not %q", s.Marker)
	}
	for _, f := range []struct {
		name string
		v    record.AdjudValue
	}{{"gate_type", v.GateType}, {"gate_series_id", v.GateSeriesID}, {"gate_nonce", v.GateNonce}, {"generated_at", v.GeneratedAt},
		{"adjudicator_agent_id", v.AdjudicatorAgentID}, {"catalog", v.Catalog}} {
		if !adjudHasText(f.v) {
			return no("the field %s is %s, or blank; it must be text", f.name, f.v.Kind)
		}
	}
	nonce := v.GateNonce.Text
	switch {
	case v.GateType.Text != gateType:
		return no("it is a verdict of the gate type %q, not %q", v.GateType.Text, gateType)
	case nonce != v.Stem:
		return no("its gate_nonce %q is not its file's name %q: it is stale, or another pass's", nonce, v.Stem)
	case !adjudNonceOf(s, nonce, gateType):
		return no("its gate_nonce %q is not <gate type>-<UTC time> for this gate type", nonce)
	}
	if ts := nonce[strings.LastIndexByte(nonce, '-')+1:]; ts >= adjudSeriesFormFrom {
		if why := adjudSeriesForm(v.GateSeriesID.Text, gateType, ts); why != "" {
			return no("its gate_series_id %q %s; the lead mints it as <gate type>-s<N>-<time> at gate entry", v.GateSeriesID.Text, why)
		}
	}
	if !s.Time.MatchString(v.GeneratedAt.Text) {
		return no("its generated_at %q is not an ISO 8601 time with a zone", v.GeneratedAt.Text)
	}
	return nil
}

// adjudWaiverWrong: a waiver id stands on a FAIL_WAIVED row, as text, and on no other.
func adjudWaiverWrong(verdict, waiver record.AdjudValue) string {
	if verdict.Is(record.AdjudWaived) {
		if !adjudHasText(waiver) {
			return "is FAIL_WAIVED and names no waiver_id"
		}
	} else if waiver.Has() {
		return "carries a waiver_id, which only a FAIL_WAIVED row has"
	}
	return ""
}

// adjudCoverage judges a verdict's rows against the checks it must hold, and gives the ids of the rows that
// failed, waived ones included, in the verdict's order.
func adjudCoverage(v record.AdjudVerdict, expected []string) (fails []string, bad *adjudDefect) {
	no := func(format string, a ...any) ([]string, *adjudDefect) {
		return nil, adjudWrong(adjudRuleCoverage, format, a...)
	}
	if v.VerdictsKind != record.AdjudList {
		return no("its verdicts field is %s, not a list", v.VerdictsKind)
	}
	var seen []string
	for i, r := range v.Verdicts {
		if !adjudHasText(r.CheckID) {
			return no("verdicts[%d] is not an object with a check_id that is text", i)
		}
		id := r.CheckID.Text
		if slices.Contains(seen, id) {
			return no("check %s has two rows", id)
		}
		seen = append(seen, id)
		failed := r.Verdict.Is(record.AdjudFail) || r.Verdict.Is(record.AdjudWaived)
		if !failed && !r.Verdict.Is(record.AdjudPass) || !adjudWordPlain(r.Verdict) {
			return no("check %s: its verdict is not PASS, FAIL or FAIL_WAIVED; a check that cannot be evaluated is a FAIL with its reason", id)
		}
		if why := adjudWaiverWrong(r.Verdict, r.WaiverID); why != "" {
			return no("check %s %s", id, why)
		}
		if !adjudHasText(r.Evidence) {
			return no("check %s has no evidence", id)
		}
		if failed {
			fails = append(fails, id)
		}
	}
	missing, extra := adjudDiffer(expected, seen)
	if len(missing) > 0 {
		return no("these escalated checks have no row: %s", strings.Join(missing, ", "))
	}
	if len(extra) > 0 {
		return no("these checks are not escalated at %s: %s", v.GateType.Text, strings.Join(extra, ", "))
	}
	return fails, nil
}

// adjudDiffer is what each list holds that the other does not, in the order of ids.
func adjudDiffer(want, got []string) (missing, extra []string) {
	less := func(a, b []string) (out []string) {
		for _, x := range a {
			if !slices.Contains(b, x) && !slices.Contains(out, x) {
				out = append(out, x)
			}
		}
		record.AdjudSortIDs(out)
		return out
	}
	return less(want, got), less(got, want)
}

// adjudPartWrong judges one line of a part by what needs no other part. derived: the agent that wrote the part
// is known from its seal, so the id the line gives must only be text.
func adjudPartWrong(r record.AdjudPartRow, s record.AdjudSchema, nonce string, derived bool) string {
	if r.Wrong != nil {
		return "is no row: " + r.Wrong.Error()
	}
	if slices.Contains(r.Keys, "carried") || slices.Contains(r.Keys, "carried_from") {
		return "holds a carried field (CARRY-PART-FIELD); only the merge records what is carried"
	}
	may := []string{"gate_nonce", "gate_series_id", "catalog", "adjudicator_agent_id"}
	must := slices.Clone(may)
	for _, f := range s.Rows {
		may = append(may, f.Name)
		if f.Required {
			must = append(must, f.Name)
		}
	}
	missing, _ := adjudDiffer(must, r.Keys)
	_, extra := adjudDiffer(may, r.Keys)
	if len(missing)+len(extra) > 0 {
		return fmt.Sprintf("must hold the fields %v and no other: missing %v, unexpected %v", must, missing, extra)
	}
	switch {
	case !r.GateNonce.Is(nonce):
		return fmt.Sprintf("is another pass's: its gate_nonce is not %q", nonce)
	case !adjudHasText(r.GateSeriesID):
		return "has no gate_series_id"
	case !adjudHasText(r.Catalog):
		return "has no catalog"
	case r.AdjudicatorAgentID.Kind != record.AdjudText || !derived && !adjudHasText(r.AdjudicatorAgentID):
		return "has no adjudicator_agent_id"
	}
	values := map[string]record.AdjudValue{"check_id": r.CheckID, "verdict": r.Verdict, "waiver_id": r.WaiverID, "evidence": r.Evidence}
	for _, f := range s.Rows {
		v, ok := values[f.Name]
		switch {
		case !ok:
			return fmt.Sprintf("holds the field %s, which this program does not read", f.Name)
		case !v.Has():
		case f.NonEmpty && !adjudHasText(v):
			return fmt.Sprintf("has an empty %s", f.Name)
		case f.Enum != nil && (v.Kind != record.AdjudText || !slices.Contains(f.Enum, v.Text)):
			return fmt.Sprintf("has a %s that is not one of %v", f.Name, f.Enum)
		}
	}
	if !adjudWordPlain(r.Verdict) {
		return "has a verdict that is not written as the plain word"
	}
	return adjudWaiverWrong(r.Verdict, r.WaiverID)
}
