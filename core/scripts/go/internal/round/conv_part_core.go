package round

import "ai-dlc/internal/steer"

// convCore is what the arms every verb runs, the records and the cap have learned about the series.
type convCore struct {
	ScopeGrew int // passes that found CRITICALs in scope the pass before them had not reviewed

	// The stall is the series' longest run of passes that held the blocking MAJOR count above the ceiling, not
	// the run the last pass stands in.
	StallPeak int    // how many passes that run counts beside its first
	StallFrom string // the first pass counted in it
	StallAt   string // the last pass counted in it
	StallLive bool   // the run reached ConvStallThreshold and the last pass did not close the series

	Diverged     []bool   // per pass: its prior-scope CRITICALs rose and it does not stamp the hard block
	DivergedText []string // per pass: the finding for that, "" when Diverged is false
	DivergedLive bool     // one of them is not resolved on the record

	EarlierStop int  // the first hard block or rise a pass ran past without a valid record; -1 when there is none
	Resolved    bool // a valid record for the last pass whose change was made resolves it
	Sound       bool // a sound record for the last pass was found, made or not

	EarlierReopen int // the first closing pass a pass on other bytes ran past without a valid record; -1 when there is none

	Releases    int    // records of this series that release it, one whose only fault is its after-state included
	ReleaseTop  int    // the pass the latest of them resolves; -1 when there is none
	ReleaseRec  string // that record
	ReleaseLast int    // the highest pass any of them resolves; -1 when there is none
	CeilingLive bool   // more releases than the ceiling, the latest of a kind no bytes can check or of a change that is not there

	CapAny     bool    // a pass numbered 3 or more did not close the series and is not provisional
	Era        ConvEra // the cap's era for this series; State "" when it was not asked, because CapAny is false
	CapLive    bool    // the last pass is such a pass, in a series the era binds
	EarlierCap int     // the first such pass a pass ran past without a valid record; -1 when there is none

	AfterWalked   string // the first after-state failure of a record a pass followed; "" for none
	OwesWalked    bool   // AfterWalked is about a pass that owes its artifact_sha
	OwesTerminal  bool   // AfterTerminal is
	OwesCeiling   string // with CeilingLive: why, where the newest release does not count for a pass that owes its artifact_sha; else ""
	AfterTerminal string // the first after-state failure of a record that resolves the last pass, a cut that was not made among them; "" for none

	Unbounded    int      // times a record's citation was verified with no time of its own to bound it
	Unverifiable []string // lines `<record>\t<why>`: citations and timers nothing could check, each once
	Late         []string // lines `<record>\t<time>`: operator records after a timed decision proceeded, each once

	counted []convRelease
	next    convShaOwed // what the pass after the newest release owes, where that release waits on it
	after   []convAfterMiss
	noted   map[string]bool
	files   map[string]convRecordFile
	records map[convRecordKey]convRecordAnswer
	cites   map[convCiteKey]steer.CiteAnswer
	placed  map[convFileKey]string // the one file that a word names (convFileOf); "" where it is not known
	real    map[string]string      // a place as convMadeReal resolved it; "" where it cannot be
}

// convAfterMiss is an after-state failure of a record a pass followed: the part a finding about it holds, the
// whole of it, and the record.
type convAfterMiss struct{ Short, Why, Record string }

// convLast is the index of the series' last pass.
func (r *convRun) convLast() int { return len(r.passes) - 1 }
