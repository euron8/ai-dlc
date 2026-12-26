package checks

import "strings"

// The opening planning steps, read from the route table. A row of the table is a line starting `|` with
// at least four cells; its third cell names the route's first step as a backticked `<name>.md`, its second
// the route's sequence, steps parted by an arrow. Every step before the first one that authors the brief is
// opening: the first step as written, each later one as `<token>.md`. A route whose first step is an
// author, or that names no author, adds none. The table is read byte for byte; a blank is a space or a tab.

// coverageAuthors are the steps that author the brief.
func coverageAuthors() []string { return []string{"discovery", "requirements"} }

func coverageStepByte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-'
}

// coverageFirstStep finds the first backticked step file name in a cell: a backtick, one or more name
// characters ending `.md` after at least one of them, a backtick.
func coverageFirstStep(cell string) (string, bool) {
	for i := 0; i < len(cell); i++ {
		if cell[i] != '`' {
			continue
		}
		j := i + 1
		for j < len(cell) && coverageStepByte(cell[j]) {
			j++
		}
		if name := cell[i+1 : j]; j < len(cell) && cell[j] == '`' && len(name) >= 4 && strings.HasSuffix(name, ".md") {
			return name, true
		}
	}
	return "", false
}

// CoverageOpeningStepsOf gives the opening planning steps of a route table's text, each once, in the order
// first met.
func CoverageOpeningStepsOf(text string) []string {
	if text == "" {
		return nil
	}
	text = strings.TrimSuffix(text, "\n")
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 5 {
			continue
		}
		first, ok := coverageFirstStep(cells[3])
		if !ok {
			continue
		}
		steps := strings.Split(cells[2], "→")
		k := 0
		for i, s := range steps {
			steps[i] = strings.Trim(s, " \t")
			author := false
			for _, a := range coverageAuthors() {
				author = author || a == steps[i]
			}
			if author {
				k = i + 1
				break
			}
		}
		if k < 2 {
			continue
		}
		add(first)
		for i := 1; i < k-1; i++ {
			add(steps[i] + ".md")
		}
	}
	return out
}
