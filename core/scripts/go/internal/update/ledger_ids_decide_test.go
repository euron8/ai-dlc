package update

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestLedgerIDs(t *testing.T) {
	basetest.Beside(t)
	// listed is "id state" and stray "line id", each joined by commas; noID is "line text" joined by "|".
	for _, c := range []struct {
		name, doc, listed string
		noID              string
		stray             string
	}{
		{"heading level 2", "## PC-S1-A\n", "PC-S1-A open", "", ""},
		{"heading level 3", "### PC-S1-A — text\n", "PC-S1-A open", "", ""},
		{"heading level 6", "###### PC-S1-A\n", "PC-S1-A open", "", ""},
		{"heading id in backticks", "## `PC-S1-A` — text\n", "PC-S1-A open", "", ""},
		{"bold bullet", "- **PC-S1-A**\n", "PC-S1-A open", "", ""},
		{"text after the bold", "- **PC-S1-A** — text\n", "PC-S1-A open", "", ""},
		{"text inside the bold", "- **PC-S1-A — text**\n", "PC-S1-A open", "", ""},
		{"bold backticked bullet", "- **`PC-S1-A`** — text\n", "PC-S1-A open", "", ""},
		{"bold at column 0", "**PC-S1-A** —\n", "PC-S1-A open", "", ""},
		{"relabel line adopted", "## A title\n`PC-S1-A` —\n", "PC-S1-A open", "", ""},
		{"id heading inside an open fence", "```\n## PC-S1-A\n", "PC-S1-A open", "", ""},
		{"inner dots", "## PC-S1-AT-0.242.0\n", "PC-S1-AT-0.242.0 open", "", ""},
		{"underscore", "## PC-S1-A_B\n", "PC-S1-A_B open", "", ""},
		{"trailing dot", "## PC-S1-A. text\n", "PC-S1-A open", "", ""},
		{"backlog id", "## BL-12\n", "BL-12 open", "", ""},
		{"duplicate not adjacent", "## PC-S1-A\n## PC-S1-B\n## PC-S1-A\n", "PC-S1-A open,PC-S1-B open,PC-S1-A open", "", ""},
		{"closed in the title", "## PC-S1-A — ADOPTED UPSTREAM\n## PC-S1-B\n", "PC-S1-A closed,PC-S1-B open", "", ""},
		{"closed by a bold title", "## PC-S1-A — **WITHDRAWN**\n## PC-S1-B\n", "PC-S1-A closed,PC-S1-B open", "", ""},
		{"closed in the body", "## PC-S1-A\n**WITHDRAWN**\n## PC-S1-B\n", "PC-S1-A closed,PC-S1-B open", "", ""},
		{"closed by a wrapped title", "- **PC-S1-A — a long title\n  and it was WITHDRAWN**\n- **PC-S1-B**\n", "PC-S1-A closed,PC-S1-B open", "", ""},

		{"level 1 heading", "# PC-S1-X\n## PC-S1-A\n", "PC-S1-A open", "", "1 PC-S1-X"},
		{"unbolded bullet", "## PC-S1-A\n- PC-S1-X\n", "PC-S1-A open", "", ""},
		{"id with no mark", "## PC-S1-A\nPC-S1-X —\n", "PC-S1-A open", "", ""},
		{"bold text at column 0", "## PC-S1-A\n**PC-S1-X text**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"bold backticked text at column 0", "## PC-S1-A\n**`PC-S1-X` text**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"bold backlog id", "## PC-S1-A\n**BL-12 text**\n", "PC-S1-A open", "", "2 BL-12"},
		{"backticked bullet", "## PC-S1-A\n- `PC-S1-X` text\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"text after the dash", "## A title\n`PC-S1-X` — text\n## PC-S1-A\n", "PC-S1-A open", "1 ## A title", "2 PC-S1-X"},
		{"no dash", "## PC-S1-A\n`PC-S1-X`\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"text after the dash under an id", "## PC-S1-A\n`PC-S1-X` — text\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"relabel line under an id", "## PC-S1-A\n`PC-S1-X` —\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"relabel line above every entry", "`PC-S1-X` —\n## PC-S1-A\n", "PC-S1-A open", "", "1 PC-S1-X"},
		{"second relabel line", "## A title\n`PC-S1-A` —\n`PC-S1-X` —\n", "PC-S1-A open", "", "3 PC-S1-X"},
		{"id-less deeper heading", "## PC-S1-A\n### A part\n`PC-S1-X` —\n", "PC-S1-A open", "", "3 PC-S1-X"},
		{"id-less heading inside a fence", "## PC-S1-A\n```\n## A title\n`PC-S1-X` —\n```\n", "PC-S1-A open", "", "4 PC-S1-X"},
		{"bold text inside a fence", "## PC-S1-A\n```\n**PC-S1-X text**\n```\n", "PC-S1-A open", "", "3 PC-S1-X"},
		{"two entries with no id", "## A title\n## PC-S1-A\n- **Another**\n", "PC-S1-A open", "1 ## A title|3 - **Another**", ""},

		{"level 3 bold id under an entry", "## PC-S1-A\n### **PC-S1-X** — text\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"bold id in a heading", "## PC-S1-A\n## **PC-S1-X** — text\n", "PC-S1-A open", "2 ## **PC-S1-X** — text", "2 PC-S1-X"},
		{"bold id in a title that adopted another", "## **PC-S1-X** — text\n`PC-S1-A` —\n", "PC-S1-A open", "", "1 PC-S1-X"},
		{"indented bullet", "## PC-S1-A\n  - **PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"star bullet", "## PC-S1-A\n* **PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"ordered item", "## PC-S1-A\n1. **PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"two blanks after the dash", "## PC-S1-A\n-  **PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"bold level 1 heading", "## PC-S1-A\n# **PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"id after a word in a heading", "## PC-S1-A\n## Candidate PC-S1-X\n", "PC-S1-A open", "2 ## Candidate PC-S1-X", ""},
		{"prose", "## PC-S1-A\nPC-S1-X does\n  PC-S1-X\n- PC-S1-X text\n", "PC-S1-A open", "", ""},
		{"checked box", "## PC-S1-A\n- [x] **PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"numbered subheading", "## PC-S1-A\n### 3. PC-S1-X\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"number after the dash", "## PC-S1-A\n- 1. **PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"number and bracket", "## PC-S1-A\n1) **PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"a non-ASCII space", "## PC-S1-A\n-\u00a0**PC-S1-X**\n", "PC-S1-A open", "", "2 PC-S1-X"},
		{"a date before the id", "## PC-S1-A\n## 2026-12-01 — **PC-S1-X** — text\n", "PC-S1-A open", "2 ## 2026-12-01 — **PC-S1-X** — text", "2 PC-S1-X"},
		{"id after a letter", "## PC-S1-A\n**XPC-S1-Y**\n", "PC-S1-A open", "", ""},
		{"a word before a bold id", "## PC-S1-A\nsee **PC-S1-X**\n", "PC-S1-A open", "", ""},
		{"a word before an id in a subheading", "## PC-S1-A\n### Candidate PC-S1-X\n", "PC-S1-A open", "", ""},
		{"id after the dash of a title", "## PC-S1-A\n## A title — PC-S1-X\n", "PC-S1-A open", "2 ## A title — PC-S1-X", ""},
		{"id after a bold title", "## PC-S1-A\n- **A title** (PC-S1-X)\n", "PC-S1-A open", "2 - **A title** (PC-S1-X)", ""},
	} {
		got := ledgerIDs([]byte(c.doc), ledgerGrammarSays([]byte(c.doc)))
		var listed, noID, stray []string
		for _, e := range got.Listed {
			state := "open"
			if e.Closed {
				state = "closed"
			}
			listed = append(listed, e.ID+" "+state)
		}
		for _, e := range got.NoID {
			noID = append(noID, fmt.Sprintf("%d %s", e.Line, e.Text))
		}
		for _, s := range got.Stray {
			stray = append(stray, fmt.Sprintf("%d %s", s.Line, s.ID))
		}
		want := []string{c.listed, c.noID, c.stray}
		if have := []string{strings.Join(listed, ","), strings.Join(noID, "|"), strings.Join(stray, ",")}; !slices.Equal(have, want) {
			t.Errorf("%s: got %q, want %q", c.name, have, want)
		}
	}
}
