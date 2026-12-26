package round

import (
	"ai-dlc/internal/base"
)

// The calls the mark makes into the join of remediator parts. Every one of them goes through waitJoin, whose
// answers are the join's own: no rule of the join is written here.

// waitPartCheck is the join's own check of one part.
type waitPartCheck struct {
	Refused  []string // the lines that refuse the part; with any, the part is not marked
	Warnings []string // lines the writer is shown, in the order the check gave them; the part is marked
	Notes    []string
	Verdict  bool   // the check ran to its verdict line
	Fault    string // the check could not judge the part: why. The part is not marked
}

// waitSegments is what the join's reading of a record's `derivations:` lines gives the mark.
type waitSegments struct {
	NotReplayed []int // the lines that state the derivations were not replayed, in the segment this call closes
	Replayed    bool  // that segment states `replayed <n>`
	First, Last int   // with Replayed: the segment's first and last line
}

// waitSourceRow is one line of the join's source-grammar scan of a record's bytes.
type waitSourceRow struct {
	Kind    string // waitSourceBadForm, waitSourceNoSource
	Record  string
	Heading string // the entry's heading, or the join's words for a line above every heading
	// NoHeading: the entry stands above every heading of the bytes scanned.
	NoHeading bool
	Text      string // the refusal the join would print for this row
}

const (
	waitSourceBadForm  = JoinSourceBad
	waitSourceNoSource = JoinSourceAbsent
)

// waitJoinCalls is the five calls.
type waitJoinCalls interface {
	// CheckPart is the join's check of a part whose bytes are data and whose place is path.
	CheckPart(w base.World, path string, data []byte) (waitPartCheck, error)
	// Segments reads data as the join will; repair says it is a serial repair record and not a part.
	Segments(data []byte, repair bool) (waitSegments, error)
	// LaneCopiesKept says whether the round in dir keeps its lanes' copies.
	LaneCopiesKept(w base.World, dir string) (bool, error)
	// PartyName says whether a record's file name is a party record's.
	PartyName(name string) (bool, error)
	// SourceRows scans the entries of data for the source grammar; name is the record's file name.
	SourceRows(name string, data []byte) ([]waitSourceRow, error)
}

// waitJoin is the one place the mark reaches the join. A test may set it to a stand-in and puts it back.
var waitJoin waitJoinCalls = waitJoinReal{}

type waitJoinReal struct{}

// waitJoinVerdictHead opens the line a part's check ends on when it passes.
const waitJoinVerdictHead = "CHECK-PART: "

func (waitJoinReal) CheckPart(w base.World, path string, data []byte) (waitPartCheck, error) {
	a := JoinCheckPart(w, path, data)
	out := waitPartCheck{Fault: a.Fault}
	for _, r := range a.Refusals {
		out.Refused = append(out.Refused, "REFUSED: "+r)
	}
	for _, l := range a.Lines {
		if waitHasPrefix(l, waitJoinVerdictHead) {
			out.Verdict = true
			continue
		}
		out.Warnings = append(out.Warnings, l)
	}
	if len(out.Refused) > 0 {
		out.Verdict = true
	}
	return out, nil
}

func (waitJoinReal) Segments(data []byte, repair bool) (waitSegments, error) {
	c := JoinChecksField(data, repair, false)
	return waitSegments{NotReplayed: c.NotReplayed, Replayed: c.Replayed, First: c.First, Last: c.Last}, nil
}

func (waitJoinReal) LaneCopiesKept(w base.World, dir string) (bool, error) {
	at, err := JoinLaneCopiesAt(w, dir)
	return at != "", err
}

func (waitJoinReal) PartyName(name string) (bool, error) { return JoinPartyName(name), nil }

// waitJoinProbe is a heading put above the bytes of a second scan. An entry the second scan files under it,
// and the first scan under another name, stands above every heading of the bytes.
const waitJoinProbe = "# wait-probe-heading"

func (waitJoinReal) SourceRows(name string, data []byte) ([]waitSourceRow, error) {
	plain := JoinSourceTokens(name, data).Rows
	probed := JoinSourceTokens(name, append([]byte(waitJoinProbe+"\n"), data...)).Rows
	var out []waitSourceRow
	for i, r := range plain {
		switch r.Kind {
		case JoinSourceBad:
			out = append(out, waitSourceRow{Kind: r.Kind, Record: r.Record, Text: JoinSourceBadForm(r.Record, r.Text)})
		case JoinSourceAbsent:
			row := waitSourceRow{Kind: r.Kind, Record: r.Record, Heading: r.Text, Text: JoinSourceNoSource(r.Record, r.Text)}
			row.NoHeading = len(probed) == len(plain) && probed[i].Kind == r.Kind && probed[i].Text != r.Text
			out = append(out, row)
		}
	}
	return out, nil
}
