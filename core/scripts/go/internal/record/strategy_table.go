package record

import "strings"

// StrategyTableColumns is the header of the strategy table, the one StrategyParse reads.
var StrategyTableColumns = [4]string{"Strategy id", "Case", "Kind", "Resolves to"}

// StrategyTableText is the strategy table of a story as it is written: the header, the rule under it and one
// line for each row, every line ended. An empty cell is written as two blanks. A row's Line and Short are not
// written. The caller gives cells that hold no `|` and no line end.
func StrategyTableText(rows []StrategyRow) string {
	var b strings.Builder
	b.WriteString("| " + strings.Join(StrategyTableColumns[:], " | ") + " |\n")
	b.WriteString("|" + strings.Repeat("---|", len(StrategyTableColumns)) + "\n")
	for _, r := range rows {
		b.WriteString("| " + strings.Join([]string{r.ID, r.Case, r.Kind, r.ResolvesTo}, " | ") + " |\n")
	}
	return b.String()
}
