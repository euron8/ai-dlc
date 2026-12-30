package record

import (
	"bytes"
	"errors"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// gatelogTitle is the log's first line, which its rotation leaves behind alone.
const gatelogTitle = "# Gate Log\n"

var (
	gatelogEntryRE = regexp.MustCompile(`^## Gate Log: Sprint ([0-9]+)([ \t\r\v\f]|$)`)
	gatelogOtherRE = regexp.MustCompile(`^## Gate Log: Sprint [0-9]`)
	gatelogTimeRE  = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}(:[0-9]{2})?`)
	gatelogFieldRE = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*(?:\[\])?):(?:[ \t]+(.*))?$`)
	gatelogRuleRE  = regexp.MustCompile(`^[ |:-]*-[ |:-]*$`)
	gatelogLabelRE = regexp.MustCompile(`^\[([^\]]+)\][ \t]*(.*)$`)
	gatelogNumRE   = regexp.MustCompile(`^([0-9]+[a-z]?)[ \t]*(?:$|(?:—|-)[ \t]*(.*)$)`)
	gatelogIDRE    = regexp.MustCompile(`^(\S+)(?:[ \t]+(?:—|-)[ \t]+(.*))?$`)
	gatelogWhyRE   = regexp.MustCompile(`^(\S+)[ \t]+\(([^()]*)\)$`)
)

// GatelogJoin is what an entry adds to a log that holds have: the blank line between it and what is there, and
// the log's title first when the log is missing or empty.
func GatelogJoin(have, entry []byte) ([]byte, error) {
	first, _, _ := strings.Cut(string(entry), "\n")
	if !gatelogEntryRE.MatchString(first) {
		return nil, errors.New(`gate log: the entry does not open with "## Gate Log: Sprint <number>"`)
	}
	var out []byte
	switch {
	case len(have) == 0:
		out = []byte(gatelogTitle + "\n")
	case bytes.HasSuffix(have, []byte("\n\n")):
	case bytes.HasSuffix(have, []byte("\n")):
		out = []byte("\n")
	default:
		out = []byte("\n\n")
	}
	out = append(out, entry...)
	if !bytes.HasSuffix(entry, []byte("\n")) {
		out = append(out, '\n')
	}
	return out, nil
}

// GatelogHasNonce says whether the log holds this gate's entry.
func GatelogHasNonce(data []byte, nonce string) bool {
	return nonce != "" && bytes.Contains(data, []byte("nonce: "+nonce))
}

// GatelogField is one "key: value" line of an entry's heading block.
type GatelogField struct{ Key, Value string }

// GatelogStory is one story's recorded state.
type GatelogStory struct{ Story, State string }

// GatelogRow is one table row of the log. What a label or a cell does not say is "".
type GatelogRow struct {
	Line     int      // in the file, from 1
	Cells    []string // every cell, trimmed
	Header   []string // the cells of the header above the row's table; nil when the row has none
	Catalog  string   // "core", "ext:<id>", or "" for a row with no catalog
	Check    string   // the check's id
	Title    string
	Result   string // the second cell without its reason: PASSED, FAILED, SKIPPED, PENDING, or what a hand wrote
	Reason   string // what stands in brackets beside the result: a skipped row's reason
	Evidence string // the third cell
}

// GatelogSection is a part of the log: from one "## " heading up to the next, whatever the heading says.
// Everything before the first heading is a section with no heading.
type GatelogSection struct {
	Line    int    // the line in the file, from 1, that Lines[0] is
	Heading string // the heading's line; "" before the first heading
	Entry   bool   // the heading is a gate entry's
	Sprint  int    // of an entry; -1, which is no sprint, when SprintErr is set
	// SprintErr is set when the entry's sprint number cannot be held. The section is an entry all the same; a
	// reader that asks which sprint it is refuses.
	SprintErr error
	Title     string   // of an entry: what follows the sprint number, without its dash
	Lines     []string // every line, the heading's included, as written

	// Of the heading block: the lines from the heading up to the first table line.
	Times   []string // every ISO time in it, in order, to the second, with no zone letter
	Fields  []GatelogField
	Gate    string // the gate's id, which is not the gate type of the metrics
	Nonce   string
	Stories []GatelogStory

	// Every table row of the section that is not a header or a rule. A blank line does not end them: the
	// snapshot check's row stands after one, with no header.
	Rows []GatelogRow
}

// Field is the first value of a key in the heading block.
func (s GatelogSection) Field(key string) (string, bool) {
	for _, f := range s.Fields {
		if f.Key == key {
			return f.Value, true
		}
	}
	return "", false
}

// GatelogSections cuts the log at its "## " headings.
func GatelogSections(data []byte) []GatelogSection {
	var out []GatelogSection
	for i, l := range splitLines(data) {
		if strings.HasPrefix(l, "## ") || len(out) == 0 {
			out = append(out, GatelogSection{Line: i + 1})
		}
		s := &out[len(out)-1]
		s.Lines = append(s.Lines, l)
	}
	for i := range out {
		gatelogFill(&out[i])
	}
	return out
}

func gatelogFill(s *GatelogSection) {
	if strings.HasPrefix(s.Lines[0], "## ") {
		s.Heading = strings.TrimRight(s.Lines[0], "\r")
		if m := gatelogEntryRE.FindStringSubmatch(s.Heading); m != nil {
			s.Entry = true
			if s.Sprint, s.SprintErr = sprintNumber(m[1]); s.SprintErr != nil {
				s.Sprint = -1
			}
			title := base.TrimSpaceC(s.Heading[len(m[0]):])
			for _, dash := range []string{"— ", "- "} {
				title = strings.TrimPrefix(title, dash)
			}
			s.Title = title
		}
	}
	block, stories := true, false
	var header, above []string // the header in force; the row above, while it can still be one
	inTable := false
	for i, l := range s.Lines {
		l = strings.TrimRight(l, "\r")
		if strings.HasPrefix(l, "|") {
			block = false
			if gatelogRuleRE.MatchString(l) {
				if above != nil {
					header = above
					s.Rows = s.Rows[:len(s.Rows)-1]
					above = nil
				}
				inTable = true
				continue
			}
			row := gatelogRow(l)
			row.Line, row.Header = s.Line+i, header
			s.Rows = append(s.Rows, row)
			above = nil
			if !inTable {
				above = row.Cells
			}
			inTable = true
			continue
		}
		header, above, inTable = nil, nil, false
		if !block {
			continue
		}
		for _, t := range gatelogTimeRE.FindAllString(l, -1) {
			if len(t) == len("2030-01-02T03:04") {
				t += ":00"
			}
			s.Times = append(s.Times, t)
		}
		if stories && strings.HasPrefix(l, "  ") {
			if name, state, ok := strings.Cut(base.TrimSpaceC(l), ": "); ok {
				s.Stories = append(s.Stories, GatelogStory{name, base.TrimSpaceC(state)})
			}
			continue
		}
		stories = false
		if m := gatelogFieldRE.FindStringSubmatch(l); m != nil {
			v := base.TrimSpaceC(m[2])
			stories = m[1] == "story_status"
			if gate, nonce, two := strings.Cut(v, " | nonce: "); m[1] == "Gate" && two {
				v = base.TrimSpaceC(gate)
				if s.Nonce == "" {
					s.Nonce = base.TrimSpaceC(nonce)
				}
			}
			if m[1] == "Gate" && s.Gate == "" {
				s.Gate = v
			}
			s.Fields = append(s.Fields, GatelogField{m[1], v})
		}
	}
}

func gatelogRow(l string) GatelogRow {
	r := GatelogRow{Cells: gatelogCells(l, true)}
	for i, c := range r.Cells {
		r.Cells[i] = base.TrimSpaceC(c)
	}
	label := r.Cells[0]
	if m := gatelogLabelRE.FindStringSubmatch(label); m != nil {
		r.Catalog, label = m[1], m[2]
	}
	var m []string
	if !strings.HasPrefix(r.Catalog, "ext:") {
		m = gatelogNumRE.FindStringSubmatch(label)
	}
	if m == nil {
		m = gatelogIDRE.FindStringSubmatch(label)
	}
	if m != nil {
		r.Check, r.Title = m[1], m[2]
	}
	if len(r.Cells) > 1 {
		r.Result = r.Cells[1]
		if m := gatelogWhyRE.FindStringSubmatch(r.Result); m != nil {
			r.Result, r.Reason = m[1], m[2]
		}
	}
	if len(r.Cells) > 2 {
		r.Evidence = r.Cells[2]
	}
	return r
}

// GatelogSprintLines is one sprint's part of the log: every line from an entry of that sprint up to the next
// entry of another, headings that are not entries included. It is wider than the sections whose Sprint is n.
func GatelogSprintLines(data []byte, n int) []string {
	var out []string
	in := false
	for _, l := range splitLines(data) {
		if gatelogOtherRE.MatchString(l) {
			m := gatelogEntryRE.FindStringSubmatch(l)
			in = m != nil && m[1] == strconv.Itoa(n)
		}
		if in {
			out = append(out, l)
		}
	}
	return out
}
