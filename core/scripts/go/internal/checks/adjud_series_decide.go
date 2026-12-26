package checks

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/record"
)

// adjudStallRun is how many consecutive passes one check may fail before its gate is stalled. No setting reads
// it: a number that can be raised turns the rung off.
const adjudStallRun = 3

// adjudPass is one verdict placed in its series.
type adjudPass struct {
	series, gate, nonce, path string
	checks                    map[string]string // check id to verdict word; a waived row no waiver covers is FAIL
}

// failing is how many checks of a pass failed, waived ones too.
func (p adjudPass) failing() int {
	n := 0
	for _, v := range p.checks {
		if v == record.AdjudFail || v == record.AdjudWaived {
			n++
		}
	}
	return n
}

// adjudRepairAsk is a repair a series shows: fewer checks fail at the pass after p than at p.
type adjudRepairAsk struct {
	pass     adjudPass
	number   int // p's place in its series, from 1
	from, to int // the failed checks at p and after it
}

// adjudSeriesFound is what the verdicts say as series.
type adjudSeriesFound struct {
	series  map[string][]adjudPass // each in nonce order
	defects []adjudSeriesDefect
	repairs []adjudRepairAsk
	outside []string // files of another sprint, and those older than every series, with the reason
}

type adjudSeriesDefect struct{ path, text string }

func (f *adjudSeriesFound) defect(path, format string, a ...any) {
	f.defects = append(f.defects, adjudSeriesDefect{path, fmt.Sprintf(format, a...)})
}

func (f *adjudSeriesFound) ids() []string {
	var out []string
	for id := range f.series {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// adjudSeries groups verdicts by series and judges each series as a whole. sprint "" takes every sprint. The
// files are given in path order. The error is a verdict that cannot be placed at all.
func adjudSeries(files []record.AdjudVerdict, s record.AdjudSchema, sprint string, waivers []SuppressWaiverRow) (*adjudSeriesFound, *adjudSeriesDefect) {
	f := &adjudSeriesFound{series: map[string][]adjudPass{}}
	first := map[string]string{} // gate type: the first pass of any series, another sprint's too
	starts := func(gate, nonce string) {
		if at, ok := first[gate]; !ok || nonce < at {
			first[gate] = nonce
		}
	}
	var legacy, unplaced []record.AdjudVerdict
	short := map[string]bool{} // series that lost a pass
	for _, v := range files {
		id := v.GateSeriesID.Text
		old := v.GateSeriesID.Kind == record.AdjudAbsent || v.GateSeriesID.Kind == record.AdjudNull ||
			v.GateSeriesID.Kind == record.AdjudText && adjudStrip(id) == ""
		n, placed := AdjudVerdictSprint(id)
		gate, nonce := v.GateType.Text, v.GateNonce.Text
		whole := adjudHasText(v.GateType) && adjudNonceOf(s, nonce, gate)
		if sprint != "" && placed && n != sprint {
			if whole {
				starts(gate, nonce)
			}
			if near := adjudNonceNear(s, nonce); near != "" && adjudNonceOf(s, near, gate) {
				f.defect(v.Path, "its gate_nonce %q is one of %s but for a line end or a digit of another script, so where its series starts cannot be told", nonce, gate)
				continue
			}
			f.outside = append(f.outside, v.Path+": of sprint "+n)
			continue
		}
		if !adjudHasText(v.GateType) || !adjudHasText(v.GateNonce) {
			return nil, &adjudSeriesDefect{v.Path, "its gate_type or its gate_nonce is not text, so the pass cannot be placed in a series"}
		}
		if !old && v.GateSeriesID.Kind != record.AdjudText {
			f.defect(v.Path, "its gate_series_id is %s; it must be text", v.GateSeriesID.Kind)
			continue
		}
		if !whole {
			switch {
			case old && sprint != "" && !s.Nonce.MatchString(nonce) && adjudNonceNear(s, nonce) == "":
				unplaced = append(unplaced, v)
				continue
			case !old:
				short[id] = true
			}
			f.defect(v.Path, "its gate_nonce %q is not <gate type>-<UTC time> for %s; the nonce puts the passes of a series in order, and one out of order makes a run look short", nonce, gate)
			continue
		}
		if old {
			legacy = append(legacy, v)
			continue
		}
		if sprint != "" && !placed {
			f.defect(v.Path, "its gate_series_id %q holds no -s<N>- field, so it cannot be said to be of another sprint than %s", id, sprint)
		}
		starts(gate, nonce)
		f.series[id] = append(f.series[id], adjudPass{id, gate, nonce, v.Path, f.rows(v, waivers)})
	}
	for _, v := range legacy {
		if at, ok := first[v.GateType.Text]; ok && v.GateNonce.Text >= at {
			f.defect(v.Path, "it has no gate_series_id and its nonce %q is not older than the first pass of a series, %s: it is a pass of one that lost its id", v.GateNonce.Text, at)
			continue
		}
		f.outside = append(f.outside, v.Path+": it has no gate_series_id, and is older than every series of its gate type")
	}
	for _, v := range unplaced {
		at, ok := first[v.GateType.Text]
		if t, dated := adjudPlainTime(v.GeneratedAt.Text); ok && dated && t < at[strings.LastIndexByte(at, '-')+1:] {
			f.outside = append(f.outside, v.Path+": it has no gate_series_id, and was made before every series of its gate type")
			continue
		}
		f.defect(v.Path, "its gate_nonce %q is not <gate type>-<UTC time>, and its generated_at does not show it older than every series of %s", v.GateNonce.Text, v.GateType.Text)
	}
	for _, id := range f.ids() {
		f.judge(id, short[id])
	}
	f.splits()
	return f, nil
}

// adjudNonceNear is the nonce, of any gate type, that a text would be with the line end after it gone and a digit in
// place of each character outside ASCII; "" for a text that is a nonce as it stands, and for one that would be none.
func adjudNonceNear(s record.AdjudSchema, nonce string) string {
	near := strings.Map(func(r rune) rune {
		if r >= 0x80 {
			return '0'
		}
		return r
	}, strings.TrimSuffix(nonce, "\n"))
	if near == nonce || !s.Nonce.MatchString(near) {
		return ""
	}
	return near
}

// rows is what a pass says of each check. A row that cannot be read is a defect: left out, it would break a run.
// So is a second row for one check.
func (f *adjudSeriesFound) rows(v record.AdjudVerdict, waivers []SuppressWaiverRow) map[string]string {
	out := map[string]string{}
	if v.VerdictsKind != record.AdjudList {
		f.defect(v.Path, "its verdicts field is %s, not a list", v.VerdictsKind)
	}
	sprint, ok := AdjudVerdictSprint(v.GateSeriesID.Text)
	for i, r := range v.Verdicts {
		word := r.Verdict.Text
		if !adjudHasText(r.CheckID) || !slices.Contains([]string{record.AdjudPass, record.AdjudFail, record.AdjudWaived}, word) || !adjudWordPlain(r.Verdict) {
			f.defect(v.Path, "verdicts[%d] has no check_id that is text, or a verdict that is not PASS, FAIL or FAIL_WAIVED", i)
			continue
		}
		if word == record.AdjudWaived && !adjudRowWaived(r, waivers, sprint, ok, v.Catalog.Text) {
			word = record.AdjudFail
		}
		if _, twice := out[r.CheckID.Text]; twice {
			f.defect(v.Path, "check %s has two rows in one pass, and which of them counts cannot be told", r.CheckID.Text)
		}
		if out[r.CheckID.Text] != record.AdjudFail { // the failed one keeps its place in a run
			out[r.CheckID.Text] = word
		}
	}
	return out
}

func (f *adjudSeriesFound) judge(id string, short bool) {
	passes := f.series[id]
	sort.SliceStable(passes, func(i, j int) bool { return passes[i].nonce < passes[j].nonce })
	for i, p := range passes[1:] {
		if q := passes[i]; p.gate != q.gate {
			f.defect(p.path, "the series %q spans the gate types %s and %s; a series is one gate entry", id, q.gate, p.gate)
		}
		if q := passes[i]; p.path == q.path {
			f.defect(p.path, "the file is named by two spellings of its path, which makes two passes with the nonce %s of one", p.nonce)
		} else if p.nonce == q.nonce {
			f.defect(p.path, "the series %q has two passes with the nonce %s (%s is the other), so a pass is missing from the count", id, p.nonce, q.path)
		}
	}
	runs := adjudRuns(passes)
	for _, check := range runs.stalled() {
		r := runs[check]
		f.defect(passes[r.at].path, "STALLED: check %s failed at %d consecutive passes of the series %q, %s to %s; the repairs do not converge, and the gate goes to the operator as a HARD_BLOCK",
			check, adjudStallRun, id, r.from, passes[r.at].nonce)
	}
	if short {
		return // two passes that look adjacent may have a lost one between them
	}
	for i := range passes[1:] {
		if a, b := passes[i].failing(), passes[i+1].failing(); b < a {
			f.repairs = append(f.repairs, adjudRepairAsk{passes[i], i + 1, a, b})
		}
	}
}

// adjudRun is one check's longest run of failures: peak passes, and where a run first got as long as a stall.
type adjudRun struct {
	peak    int
	reached bool
	at      int    // the index of the pass it got there at
	from    string // the nonce it began at
}

type adjudRunSet map[string]adjudRun

func (s adjudRunSet) stalled() []string {
	var out []string
	for id, r := range s {
		if r.reached {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// adjudRuns is the one definition of a run of failures. A pass where the check is absent, passes or is waived
// ends it.
func adjudRuns(passes []adjudPass) adjudRunSet {
	out := adjudRunSet{}
	length, from := map[string]int{}, map[string]string{}
	for i, p := range passes {
		for id := range length {
			if p.checks[id] != record.AdjudFail {
				delete(length, id)
			}
		}
		for id, word := range p.checks {
			if word != record.AdjudFail {
				continue
			}
			length[id]++
			if length[id] == 1 {
				from[id] = p.nonce
			}
			r := out[id]
			r.peak = max(r.peak, length[id])
			if length[id] >= adjudStallRun && !r.reached {
				r.reached, r.at, r.from = true, i, from[id]
			}
			out[id] = r
		}
	}
	return out
}

// splits finds a stall that a new series id cut in two: series of one gate type, one ended before the next
// began, that are a stall together and not alone.
func (f *adjudSeriesFound) splits() {
	byGate := map[string][][]adjudPass{}
	for _, id := range f.ids() {
		p := f.series[id]
		byGate[p[0].gate] = append(byGate[p[0].gate], p)
	}
	var gates []string
	for g := range byGate {
		gates = append(gates, g)
	}
	sort.Strings(gates)
	for _, g := range gates {
		// Series that start together have two orders, by id and by where they end; the neighbours of both are asked.
		byID := byGate[g]
		sort.SliceStable(byID, func(i, j int) bool { return byID[i][0].nonce < byID[j][0].nonce })
		byEnd := slices.Clone(byID)
		sort.SliceStable(byEnd, func(i, j int) bool {
			a, b := byEnd[i], byEnd[j]
			return a[0].nonce < b[0].nonce || a[0].nonce == b[0].nonce && a[len(a)-1].nonce < b[len(b)-1].nonce
		})
		var pairs [][2][]adjudPass
		asked := map[[2]string]bool{}
		for _, list := range [][][]adjudPass{byEnd, byID} {
			for i := range list[1:] {
				if ids := [2]string{list[i][0].series, list[i+1][0].series}; !asked[ids] {
					asked[ids] = true
					pairs = append(pairs, [2][]adjudPass{list[i], list[i+1]})
				}
			}
		}
		for _, p := range pairs {
			a, b := p[0], p[1]
			if b[0].nonce <= a[len(a)-1].nonce {
				continue
			}
			ra, rb, both := adjudRuns(a), adjudRuns(b), adjudRuns(append(slices.Clone(a), b...))
			for _, check := range both.stalled() {
				if !ra[check].reached && !rb[check].reached {
					f.defect(b[0].path, "SPLIT SERIES: check %s failed at %d consecutive passes of %s across the series %q and %q, and at %d and %d within them; a new series id did not repair it",
						check, both[check].peak, g, a[0].series, b[0].series, ra[check].peak, rb[check].peak)
				}
			}
		}
	}
}

// adjudPlainTime reads a time in UTC as a nonce writes it.
func adjudPlainTime(s string) (string, bool) {
	t, ok := adjudRowTimeExact(s)
	if !ok || t < 0 {
		return "", false
	}
	return strings.NewReplacer("-", "", ":", "").Replace(s), true
}

// adjudRepairNames says whether a file's name is a gate's repair or resolution record of one pass, and own
// whether it is this gate type's.
func adjudRepairNames(name, gate string, pass int) (own, match bool) {
	for _, kind := range []string{"repair", "resolution"} {
		end := fmt.Sprintf("-%s-p%d.md", kind, pass)
		if name == "gate-"+gate+end {
			return true, true
		}
		match = match || len(name) >= len("gate-")+len(end) && strings.HasPrefix(name, "gate-") && strings.HasSuffix(name, end)
	}
	return false, match
}
