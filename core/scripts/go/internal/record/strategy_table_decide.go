package record

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// StrategyHeading is the text of the level-2 heading a story's strategy table stands under.
const StrategyHeading = "Strategy Test IDs"

// StrategyRow is one row of that table: `| Strategy id | Case | Kind | Resolves to |`.
type StrategyRow struct {
	ID, Case, Kind, ResolvesTo string // each cell without its backticks and surrounding blanks
	Line                       int    // counted from 1
	Short                      bool   // fewer than four cells, under a header that carries `Resolves to`
}

// StrategyTable is what a story's text holds of the table.
type StrategyTable struct {
	Rows     []StrategyRow
	Unclosed int // the line a fence opened on that is never closed, 0 for none: no row after it is read
}

const strategyBlanks = " \t\n\v\f\r"

var (
	strategyFenceEnd   = regexp.MustCompile("^[ \t]*(```+|~~~+)[ \t]*$")
	strategyFenceStart = regexp.MustCompile("^[ \t]*(```+[^`]*|~~~+.*)$")
	strategyFenceRun   = regexp.MustCompile("^(```+|~~~+)")
	strategyRule       = regexp.MustCompile(`^:?-+:?$`)
)

// StrategyLevel is the level of a markdown heading whose text is h, alone or followed by a blank and
// anything; 0 for any other line. A heading whose text runs on into more characters is another heading.
func StrategyLevel(line, h string) int {
	line = strings.TrimSuffix(line, "\r")
	rest := strings.TrimLeft(line, "#")
	lvl := len(line) - len(rest)
	if lvl == 0 {
		return 0
	}
	text := strings.TrimLeft(rest, " \t")
	if len(text) == len(rest) || !strings.HasPrefix(text, h) {
		return 0
	}
	after := text[len(h):]
	if after == "" || after[0] == ' ' || after[0] == '\t' {
		return lvl
	}
	return 0
}

// StrategyParse reads the strategy table out of a story's text. A fenced line, its delimiters included, is
// never the heading, a section boundary or a row. The table ends at the next level-2 heading. The header
// row and the rule under it are not rows; a row short of four cells is kept, marked Short, only when a
// header row carries `Resolves to`. Cells after the fourth belong to the fourth, joined with `|`.
func StrategyParse(story []byte) StrategyTable {
	var t StrategyTable
	if len(story) == 0 {
		return t
	}
	var (
		fence, on, hasRes bool
		char              byte
		size, opened      int
	)
	// A zero byte is dropped before the lines are cut.
	for i, line := range strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(story), "\x00", ""), "\n"), "\n") {
		n := i + 1
		if !fence {
			opened = n
		}
		if fence && strategyFenceEnd.MatchString(line) {
			run := strings.NewReplacer(" ", "", "\t", "").Replace(line)
			if run[0] == char && len(run) >= size {
				fence = false
				continue
			}
		}
		if !fence && strategyFenceStart.MatchString(line) {
			body := strings.TrimLeft(line, " \t")
			fence, char, size = true, body[0], len(strategyFenceRun.FindString(body))
			continue
		}
		if fence {
			continue
		}
		if StrategyLevel(line, StrategyHeading) == 2 {
			on = true
			continue
		}
		if !on {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			break
		}
		body := strings.TrimLeft(line, strategyBlanks)
		if !strings.HasPrefix(body, "|") {
			continue
		}
		body = body[1:]
		if end := strings.TrimRight(body, strategyBlanks); strings.HasSuffix(end, "|") {
			body = end[:len(end)-1]
		}
		var cells []string
		if body != "" {
			cells = strings.Split(body, "|")
		}
		for k, c := range cells {
			cells[k] = strings.Trim(strings.ReplaceAll(c, "`", ""), strategyBlanks)
		}
		first := ""
		if len(cells) > 0 {
			first = cells[0]
		}
		if first == "Strategy id" {
			for _, c := range cells {
				if c == "Resolves to" {
					hasRes = true
				}
			}
			continue
		}
		if strategyRule.MatchString(first) {
			continue
		}
		if len(cells) < 4 {
			if hasRes {
				t.Rows = append(t.Rows, StrategyRow{ID: first, Line: n, Short: true})
			}
			continue
		}
		t.Rows = append(t.Rows, StrategyRow{
			ID: first, Case: cells[1], Kind: cells[2], ResolvesTo: strings.Join(cells[3:], "|"), Line: n,
		})
	}
	if fence {
		t.Unclosed = opened
	}
	return t
}
