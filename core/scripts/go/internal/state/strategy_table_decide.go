package state

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// strategyTable is a story's strategy table read strictly: the heading is level 2 with that exact text, and a
// cell is what stands in the file, backticks included. record.StrategyParse, which the handoff check reads the
// same table with, takes words after the heading and drops backticks.
type strategyTable struct {
	Heads   []int // the lines of the headings
	Stamped bool  // the era line stands whole under a heading
	Rows    []strategyTableRow
}

// strategyTableRow is a line of the table that is not its header or the rule under it.
type strategyTableRow struct {
	ID, Case, Kind, Resolves string // without the blanks around them; "" for a cell that is not there
	Line                     int
	Aligned                  bool // a rule with colons, `:---`
	Indented                 bool // the line does not begin with its `|`
	NoID                     bool // the first cell is dashes or the header's, and a later cell is filled in
}

// filled says whether the row has a Kind or Resolves to cell.
func (r strategyTableRow) filled() bool { return r.Kind != "" || r.Resolves != "" }

var (
	strategyTableHead    = regexp.MustCompile(`^## ` + regexp.QuoteMeta(record.StrategyHeading) + `[ \t]*$`)
	strategyTableRule    = regexp.MustCompile(`^-+$`)
	strategyTableAligned = regexp.MustCompile(`^:?-+:?$`)
)

// strategyReadTable reads the table. The section ends at the next level-2 heading; a fenced line is no
// heading, no era line and no row.
func strategyReadTable(t strategyText) (tab strategyTable) {
	on := false
	for i, l := range t.Lines {
		switch {
		case !t.live(i):
			continue
		case strategyTableHead.MatchString(l):
			on = true
			tab.Heads = append(tab.Heads, i+1)
			continue
		case strings.HasPrefix(l, "## "):
			on = false
			continue
		case !on:
			continue
		case l == base.EraToken:
			tab.Stamped = true
			continue
		case !strings.HasPrefix(strings.TrimLeft(l, base.Blanks), "|"):
			continue
		}
		cells := append(strings.Split(l, "|"), "", "", "", "")
		r := strategyTableRow{
			ID: base.TrimBlank(cells[1]), Case: base.TrimBlank(cells[2]), Kind: base.TrimBlank(cells[3]), Resolves: base.TrimBlank(cells[4]),
			Line: i + 1, Indented: l[0] != '|',
		}
		head := r.ID == record.StrategyTableColumns[0]
		if rule := strategyTableRule.MatchString(r.ID); head || rule {
			r.NoID = true
			if strategyPlain(r.Kind, record.StrategyTableColumns[2], head) && strategyPlain(r.Resolves, record.StrategyTableColumns[3], head) {
				continue
			}
		}
		r.Aligned = !r.NoID && strategyTableAligned.MatchString(r.ID)
		tab.Rows = append(tab.Rows, r)
	}
	return tab
}

// strategyPlain says whether a cell is one the header, or the rule under it, has: empty, the column's name in a
// header, dashes in a rule.
func strategyPlain(cell, column string, head bool) bool {
	return cell == "" || head && cell == column || !head && strategyTableRule.MatchString(cell)
}
