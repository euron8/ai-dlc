package update

import "strings"

// pullDecisionsAdd is the decisions file with the rows it does not hold yet added, each once. A row takes the place of the one
// it decides anew: that of the same kind, path and digest.
func pullDecisionsAdd(text []byte, add []ApplyDecision) ([]byte, error) {
	if _, err := pullDecisionPaths(text); err != nil {
		return nil, err
	}
	out := string(text)
	if out == "" {
		out = ApplyDecisionHead
	}
	lines := pullUnsaid(strings.Split(strings.TrimSuffix(out, "\n"), "\n"), add)
	have, at := map[string]bool{}, map[string]int{}
	key := func(d ApplyDecision) string { return d.Kind + "\t" + d.Path + "\t" + d.Digest }
	for i, l := range lines {
		have[l] = true
		if d, ok := ApplyDecisionParse(l); ok && pullAnew(d) {
			at[key(d)] = i
		}
	}
	for _, d := range add {
		line, err := ApplyDecisionLine(d)
		if err != nil {
			return nil, err
		}
		if have[line] {
			continue
		}
		have[line] = true
		if i, there := at[key(d)]; there && pullAnew(d) {
			lines[i] = line
			continue
		}
		at[key(d)] = len(lines)
		lines = append(lines, line)
	}
	return []byte(strings.Join(lines, "\n") + "\n"), nil
}

// pullAnew says whether a decision is of a family: the digest is then of one row alone.
func pullAnew(d ApplyDecision) bool {
	for _, f := range keyFamilies {
		if f.Name == d.Kind {
			return true
		}
	}
	return false
}

// pullUnsaid is the lines without the rows of blocks that the report no longer holds so: add has every block of a file it has one of.
// The digest of a judgment is of no row alone: its row stands only as it is said now.
func pullUnsaid(lines []string, add []ApplyDecision) (out []string) {
	ofBlock := func(d ApplyDecision) bool { return strings.HasPrefix(d.Evidence, pullBlockSay) }
	files, now := map[string]bool{}, map[string]bool{}
	said := func(d ApplyDecision) string {
		key := d.Kind + "\t" + d.Path + "\t" + d.Digest
		if !pullAnew(d) {
			key += "\t" + d.Verdict + "\t" + d.Evidence
		}
		return key
	}
	for _, d := range add {
		if ofBlock(d) {
			files[d.Path], now[said(d)] = true, true
		}
	}
	for _, l := range lines {
		if d, ok := ApplyDecisionParse(l); ok && ofBlock(d) && files[d.Path] && !now[said(d)] {
			continue
		}
		out = append(out, l)
	}
	return out
}
