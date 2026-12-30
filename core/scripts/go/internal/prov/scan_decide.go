package prov

import "strings"

// The words of the envelope for a reader that is handed no schema. jointest holds them equal to the schema that
// ships. They stand here in parts, for the stray scan reads this tree and takes a file with the marker for a carrier.
const (
	Marker    = "SKILL_INVOCATION" + "_PROVENANCE v1"
	MarkerEnd = "SKILL_INVOCATION" + "_PROVENANCE_END"
)

// Place is where a line stands to the blocks of its file.
type Place int

const (
	Outside Place = iota
	Opening       // the line opens a block, inside another one too
	Inside
	Closing // the line closes a block, or would if one were open
)

// Scan says of each line of a file, given in order, where it stands. It looks for its two words anywhere in a
// line, cuts nothing off and asks nothing about the text: which bytes make a line is the caller's rule. A block
// that is never closed runs to the end. The zero Scan has no words; BlockScan gives one for provenance blocks.
type Scan struct {
	Open, Close string
	// CloseWins makes a line that holds both words a closing one. Without it such a line opens a block.
	CloseWins bool
	in        bool
}

// BlockScan is a Scan for provenance blocks.
func BlockScan() Scan { return Scan{Open: Marker, Close: MarkerEnd} }

// Next takes the next line.
func (s *Scan) Next(line string) Place {
	opens, closes := strings.Contains(line, s.Open), strings.Contains(line, s.Close)
	switch {
	case opens && !(closes && s.CloseWins):
		s.in = true
		return Opening
	case closes:
		s.in = false
		return Closing
	case s.in:
		return Inside
	}
	return Outside
}
