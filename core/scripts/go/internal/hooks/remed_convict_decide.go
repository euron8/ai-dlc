package hooks

import (
	"bytes"
	"encoding/json"

	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// remedLedgerText is a ledger's bytes as one row to a line, for the ledger's own reader. ok is false for a ledger
// that does not read to its end as JSON values: then nothing can be told from it. A value that is not an object
// is no row and spoils nothing.
func remedLedgerText(data []byte) (lines []byte, ok bool) {
	docs, whole, _ := remedStream(data)
	if !whole {
		return nil, false
	}
	var b bytes.Buffer
	for _, d := range docs {
		if len(d) == 0 || d[0] != '{' {
			continue
		}
		if json.Compact(&b, d) != nil {
			return nil, false
		}
		b.WriteByte('\n')
	}
	return b.Bytes(), true
}

// remedLedgers is what the two ledgers hold. decided is false when either cannot be read: every pass is then
// taken as bound, and a failing one still holds the lead.
type remedLedgers struct {
	Writes  []record.StatefileVerdictWrite
	Spawns  []record.SpawnRow
	Decided bool
}

func remedLedgersOf(writes, spawns []byte) remedLedgers {
	w, ok := remedLedgerText(writes)
	s, ok2 := remedLedgerText(spawns)
	if !ok || !ok2 {
		return remedLedgers{}
	}
	var l remedLedgers
	var lost, lost2 int
	l.Writes, lost = record.StatefileVerdictParse(w)
	l.Spawns, lost2 = record.SpawnParse(s)
	l.Decided = lost+lost2 == 0
	return l
}

func (l remedLedgers) unbound(stem string) bool {
	return l.Decided && checks.AdjudBinding(stem, l.Writes, l.Spawns).Unbound()
}

func (l remedLedgers) newestBound(stems []string) string {
	return checks.AdjudNewestBound(stems, l.Writes, l.Spawns)
}

// remedCover is the operator's dispositions that were verified: nothing in it is taken on its own word.
type remedCover struct {
	InForce []checks.SuppressInForceRow
	Waivers []checks.SuppressWaiverRow
}

// remedOwed is one pass that still owes a repair, and for which checks.
type remedOwed struct {
	Stem   string
	Checks []string
}

// remedSplit is what became of the failing checks of every pass that was judged.
type remedSplit struct {
	Owed       []remedOwed // newest first
	Suppressed []string    // covered by a suppression in force
	Waived     []string    // lifted by a verified waiver
}

// judge parts one pass's failing checks. A plain failure is covered by a suppression in force that names this
// check, whole, in this pass's own catalog, and by nothing else; a waived one by its verified waiver first.
// waived is the ids the waiver rule lifts, none for a pass of the convict set.
func (s *remedSplit) judge(stem, catalog string, f remedFails, cover remedCover, waived []string) {
	covered := map[string]bool{}
	for _, r := range cover.InForce {
		c := r.Catalog
		if c == "" {
			c = "core"
		}
		if c == catalog && r.Check != "" {
			covered[r.Check] = true
		}
	}
	lifted := map[string]bool{}
	for _, id := range waived {
		lifted[id] = true
	}
	var left []string
	take := func(id string, isWaived bool) {
		switch {
		case isWaived && lifted[id]:
			s.Waived = append(s.Waived, id)
		case covered[id]:
			s.Suppressed = append(s.Suppressed, id)
		default:
			left = append(left, id)
		}
	}
	for _, id := range f.Plain {
		take(id, false)
	}
	for _, id := range f.Waived {
		take(id, true)
	}
	if len(left) > 0 {
		s.Owed = append(s.Owed, remedOwed{Stem: stem, Checks: left})
	}
}

// remedSplitLive judges the newest pass alone: it is bound, or whether it is cannot be told.
func remedSplitLive(stem string, l remedLiveRead, cover remedCover) remedSplit {
	var s remedSplit
	s.judge(stem, l.Catalog, l.Fails, cover, checks.AdjudWaivedChecks(l.Verdict, cover.Waivers))
	return s
}

// remedSplitSet judges a convict set, each pass under its own catalog and none by a waiver.
func remedSplitSet(set []remedPass, cover remedCover) remedSplit {
	var s remedSplit
	for _, p := range set {
		s.judge(p.Stem, p.Catalog, p.Fails, cover, nil)
	}
	return s
}
