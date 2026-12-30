package checks

import (
	"strconv"
	"strings"
	"time"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// AdjudBindingStatus says what ties a verdict file's nonce to a dispatched adjudicator, from records the
// lead does not write from its own input: the ledger of verdict writes and the spawn ledger.
type AdjudBindingStatus string

const (
	// AdjudBoundWrite: an agent wrote the verdict file at or after the nonce's time.
	AdjudBoundWrite AdjudBindingStatus = "bound-write"
	// AdjudBoundDispatch: a gate adjudicator was dispatched inside the window that opens at the nonce's time.
	AdjudBoundDispatch AdjudBindingStatus = "bound-dispatch"
	// AdjudExempt: the nonce is older than the first row either ledger holds.
	AdjudExempt AdjudBindingStatus = "exempt"
	// AdjudNoCorpus: neither ledger holds a dated row.
	AdjudNoCorpus AdjudBindingStatus = "nocorpus"
	// AdjudUnbound: nothing ties the nonce to a dispatch.
	AdjudUnbound AdjudBindingStatus = "unbound"
	// AdjudUnboundMalformed: the stem does not end in a nonce time.
	AdjudUnboundMalformed AdjudBindingStatus = "unbound-malformed"
)

// Unbound says whether the status is one of the two that tie the nonce to nothing.
func (s AdjudBindingStatus) Unbound() bool {
	return s == AdjudUnbound || s == AdjudUnboundMalformed
}

// AdjudDispatchWindow is how long after a nonce's time a dispatch still binds it. No setting reads it.
const AdjudDispatchWindow = 900 * time.Second

// adjudAdjudicatorRole is the role of the dispatch that binds a nonce.
const adjudAdjudicatorRole = "gate-adjudicator"

var (
	adjudRowTimeRE   = regexp.MustCompile(`^([0-9]{4})-(1[0-2]|0[1-9]|[1-9])-(3[01]|[12][0-9]|0[1-9]|[1-9]| [1-9])[Tt](2[0-3]|[01][0-9]|[0-9]):([0-5][0-9]|[0-9]):(6[01]|[0-5][0-9]|[0-9])[Zz]$`)
	adjudRowExactRE  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z$`)
	adjudNonceTimeRE = regexp.MustCompile(`^([0-9]{4})(1[0-2]|0[1-9])(3[01]|[12][0-9]|0[1-9])T(2[0-3]|[01][0-9])([0-5][0-9])([0-5][0-9])Z$`)
	adjudZeroRE      = regexp.MustCompile(`^-?0+(\.0*)?([eE][+-]?[0-9]+)?$`)
)

// adjudEpoch turns the six matched fields into seconds since 1970, UTC. A day the month does not have is no
// time. A seconds field of 60 or 61 counts on into the next minute.
func adjudEpoch(m []string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	var n [6]int
	for i := range n {
		v, err := strconv.Atoi(strings.TrimLeft(m[i+1], " "))
		if err != nil {
			return 0, false
		}
		n[i] = v
	}
	day := time.Date(n[0], time.Month(n[1]), n[2], 0, 0, 0, 0, time.UTC)
	if int(day.Month()) != n[1] {
		return 0, false
	}
	return day.Unix() + int64(n[3])*3600 + int64(n[4])*60 + int64(n[5]), true
}

// adjudRowTime reads a ledger row's time, for dating the corpus: one- and two-digit fields both read.
func adjudRowTime(ts string) (int64, bool) { return adjudEpoch(adjudRowTimeRE.FindStringSubmatch(ts)) }

// adjudRowTimeExact reads a ledger row's time for binding: only the form the ledgers' writers write.
func adjudRowTimeExact(ts string) (int64, bool) {
	if !adjudRowExactRE.MatchString(ts) {
		return 0, false
	}
	return adjudRowTime(ts)
}

// adjudNonceTime reads the time a stem ends in: its last sixteen bytes.
func adjudNonceTime(stem string) (int64, bool) {
	if len(stem) < 16 {
		return 0, false
	}
	return adjudEpoch(adjudNonceTimeRE.FindStringSubmatch(stem[len(stem)-16:]))
}

// adjudOddTime says whether a row's time is one this reader cannot date and cannot rule out either: text
// that holds a byte outside ASCII. Such a row may be older than every row that was dated.
func adjudOddTime(ts string) bool {
	if _, ok := adjudRowTime(ts); ok {
		return false
	}
	for i := 0; i < len(ts); i++ {
		if ts[i] >= 0x80 {
			return true
		}
	}
	return false
}

// adjudNamesAgent says whether a write row's agent id names an agent: it is not blank, and it is not a JSON
// value that stands for nothing (false, zero, an empty list or object).
func adjudNamesAgent(id string) bool {
	id = adjudStrip(id)
	if id == "" || id == "false" || adjudZeroRE.MatchString(id) {
		return false
	}
	if id[0] == '[' && id[len(id)-1] == ']' || id[0] == '{' && id[len(id)-1] == '}' {
		return adjudStrip(id[1:len(id)-1]) != ""
	}
	return true
}

// AdjudBinding is the binding status of one verdict stem against the rows of the two ledgers. Reading the
// ledgers, and what an unreadable one means, stays with the caller.
func AdjudBinding(stem string, writes []record.StatefileVerdictWrite, spawns []record.SpawnRow) AdjudBindingStatus {
	nonce, ok := adjudNonceTime(stem)
	if !ok {
		return AdjudUnboundMalformed
	}
	var (
		first   int64
		dated   bool
		undated bool
	)
	see := func(ts string) {
		t, ok := adjudRowTime(ts)
		switch {
		case ok && (!dated || t < first):
			first, dated = t, true
		case !ok && adjudOddTime(ts):
			undated = true
		}
	}
	for _, r := range writes {
		see(r.TS)
	}
	for _, r := range spawns {
		see(r.TS)
	}
	if dated && nonce >= first {
		for _, r := range writes {
			if r.Stem != stem || !adjudNamesAgent(r.AgentID) {
				continue
			}
			if t, ok := adjudRowTimeExact(r.TS); ok && t >= nonce {
				return AdjudBoundWrite
			}
		}
		for _, r := range spawns {
			if r.Role != adjudAdjudicatorRole {
				continue
			}
			if t, ok := adjudRowTimeExact(r.TS); ok && t >= nonce && t <= nonce+int64(AdjudDispatchWindow/time.Second) {
				return AdjudBoundDispatch
			}
		}
		return AdjudUnbound
	}
	// Older than every dated row, or no dated row at all: exempt only when no row is left undated.
	if undated {
		return AdjudUnbound
	}
	if !dated {
		return AdjudNoCorpus
	}
	return AdjudExempt
}

// AdjudNewestBound is the stem with the newest nonce time among those whose status is not unbound, "" when
// there is none. An empty stem is not asked. Of two stems with one nonce time the later in the list wins.
func AdjudNewestBound(stems []string, writes []record.StatefileVerdictWrite, spawns []record.SpawnRow) string {
	var (
		best  string
		bestT int64
		found bool
	)
	for _, stem := range stems {
		if stem == "" || AdjudBinding(stem, writes, spawns).Unbound() {
			continue
		}
		t, _ := adjudNonceTime(stem)
		if !found || t >= bestT {
			best, bestT, found = stem, t, true
		}
	}
	return best
}
