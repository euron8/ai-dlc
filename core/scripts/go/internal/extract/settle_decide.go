package extract

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/record"
)

// settleGates decides the gate calls that did not show what came of them, from what else tells it. A gate that opened has
// a nonce minted while its call ran, and whoever works in it names the nonce in a later call. A gate that closed has its
// rows in the project's gate metrics, and a close that is tried again had failed. notes names each call so decided and what
// decided it.
func settleGates(leads []*transcript, agents map[string]bool, metrics []record.GatelogMetric) (notes []string) {
	nonces, rows := map[string]string{}, map[int64]bool{} // a nonce, and where it stands
	opened, closed := map[string]bool{}, map[string]bool{}
	first := int64(0) // the first row's time: the metrics say nothing of a gate before it
	var doubts []doubt
	ended := map[doubt]int64{} // the last record of the sessions that hold it
	for n := range agents {
		nonces[n] = "an agent's file names its nonce"
	}
	for _, l := range leads {
		for n := range l.Nonces {
			nonces[n] = "a call names its nonce"
		}
		for _, f := range l.Facts {
			opened[f.Nonce] = opened[f.Nonce] || f.Kind == factOpen
			closed[f.Nonce] = closed[f.Nonce] || f.Kind == factClose
		}
		for _, d := range l.Unclear {
			ended[d] = max(ended[d], l.Events[len(l.Events)-1].T)
			if !slices.Contains(doubts, d) { // a forked session's file repeats them
				doubts = append(doubts, d)
			}
		}
	}
	for _, m := range metrics {
		if t, ok := stamp(m.TS); ok {
			rows[t] = true
			if first == 0 || t < first {
				first = t
			}
			if n := m.Gate + nonceEnd(t); nonces[n] == "" {
				nonces[n] = "the gate metrics hold its nonce"
			}
		}
	}
	sort.SliceStable(doubts, func(i, j int) bool { return doubts[i].T < doubts[j].T })

	found := map[doubt][]string{} // the nonces an opening may have minted
	contested := map[doubt]bool{}
	for _, n := range sortedKeys(nonces) {
		t, _ := nonceTime(n)
		var in []doubt
		for _, d := range doubts {
			if d.Kind == factOpen && !opened[n] && t >= d.T-1000 && t <= d.F.T+1000 && strings.HasPrefix(d.F.Gate, nonceTimeRE.ReplaceAllString(n, "")) {
				in = append(in, d)
			}
		}
		for i, d := range in {
			if d.T != in[0].T {
				contested[in[0]], contested[d] = true, true
			} else if i == 0 { // of two programs of one call that may have opened it, one did
				found[d] = append(found[d], n)
			}
		}
	}
	last := map[string]int64{}
	for _, d := range doubts {
		if d.Kind == factClose {
			last[d.F.Nonce] = max(last[d.F.Nonce], d.T)
		}
	}

	did, by := map[doubt]fact{}, map[doubt]string{}
	for _, d := range doubts {
		f := d.F
		switch {
		case !d.Ended && slices.ContainsFunc(doubts, func(o doubt) bool { return o.Ended && o.key() == d.key() }): // a copy that was cut in the call
		case f.Gate == "": // the program that opens or closes by the nonce alone leaves no rows
		case d.Kind == factOpen && !contested[d]:
			if n := found[d]; len(n) == 1 {
				f.Nonce = n[0]
				did[d], by[d] = f, "it did: "+nonces[n[0]]
			} else if len(n) == 0 && d.Ended && ended[d]-d.F.T > 3600*1000 { // one that opened late is named after the time that was read
				by[d] = "it did not: no nonce of its time stands in a transcript or in the gate metrics"
			}
		case d.Kind == factClose && f.Nonce != "":
			t, ok := nonceTime(f.Nonce)
			switch {
			case closed[f.Nonce]:
				by[d] = "it did not: another call was seen to do it"
			case ok && rows[t] && d.T < last[f.Nonce]:
				by[d] = "it did not: the gate metrics hold that gate, and the last try is taken for the one that closed it"
			case ok && first != 0 && t >= first && !rows[t]:
				by[d] = "it did not: the gate metrics hold no row of that gate"
			case ok && rows[t]:
				f.Source = byMetrics
				did[d], by[d] = f, "it did: the gate metrics hold that gate, and no later call shows that it closed it"
			}
		}
	}
	told := map[doubt]bool{}
	for _, d := range doubts {
		if by[d] != "" {
			told[d.key()] = true
			notes = append(notes, fmt.Sprintf("the call of %s did not show whether it did %s; %s", isoTime(d.T), d.What, by[d]))
		}
	}
	for _, l := range leads {
		l.Unclear = slices.DeleteFunc(l.Unclear, func(d doubt) bool {
			f, ok := did[d]
			if ok {
				f.Session = l.Session
				l.Facts = append(l.Facts, f)
			}
			if by[d] != "" || !d.Ended && told[d.key()] {
				l.Settled = append(l.Settled, d)
				return true
			}
			return false
		})
	}
	return notes
}

// byMetrics is the source of a gate's close that only the gate metrics tell.
const byMetrics = "gate metrics"

// nonceEnd is how a nonce minted at t ends.
func nonceEnd(t int64) string {
	return "-" + strings.NewReplacer("-", "", ":", "").Replace(isoTime(t))
}
