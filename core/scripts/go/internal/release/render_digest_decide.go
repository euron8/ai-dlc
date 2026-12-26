package release

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

const (
	renderDigestHeading = "## The rulebook past the re-attach cut"
	renderDigestBegin   = "<!-- BEGIN GENERATED: postcompact-digest — source: SKILL.md past the re-attach cut -->"
	renderDigestEnd     = "<!-- END GENERATED: postcompact-digest -->"

	// renderDigestCut is where a skill file attached again after a compaction was measured to end, in bytes;
	// renderDigestCutEnv sets another.
	renderDigestCut    = 20121
	renderDigestCutEnv = "AI_DLC_REATTACH_CUT_BYTES"
	// renderDigestFloor is the fewest entries a whole digest has. Fewer means the file's form was lost.
	renderDigestFloor = 15
)

// renderCutOf reads the cut: the built-in figure for an unset variable, else a whole number from 1.
func renderCutOf(env string) (int, error) {
	if env == "" {
		return renderDigestCut, nil
	}
	for i := 0; i < len(env); i++ {
		if !base.IsDigitC(env[i]) {
			return 0, fmt.Errorf("%s is %q, not a whole number of bytes", renderDigestCutEnv, env)
		}
	}
	n, err := strconv.Atoi(env)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s is %q, not a whole number of bytes from 1", renderDigestCutEnv, env)
	}
	return n, nil
}

// renderDigestStart is the index of the last `## ` line that ends at or before the cut: the section the cut
// falls in. -1 when there is none.
func renderDigestStart(lines []string, cut int) int {
	at, start := 0, -1
	for i, l := range lines {
		at += len(l) + 1
		if at > cut {
			break
		}
		if strings.HasPrefix(l, "## ") {
			start = i
		}
	}
	return start
}

// renderColon says whether a line ends on a colon, spaces of either locale after it left out: it announces
// something that follows.
func renderColon(l string) bool {
	return strings.HasSuffix(strings.TrimRightFunc(l, base.IsSpaceEither), ":")
}

func renderEntryHead(l string) bool {
	n, _ := repoHeading(l)
	return n >= 2 && n <= 4
}

// renderListLine says whether a line can go on a block after an empty line: a list item, or an indented line.
func renderListLine(l string) bool {
	if l == "" {
		return false
	}
	if l[0] == '-' || l[0] == '*' || base.IsSpaceC(l[0]) {
		return true
	}
	n := 0
	for n < len(l) && base.IsDigitC(l[n]) {
		n++
	}
	return n > 0 && n < len(l) && l[n] == '.'
}

// renderSelect is the digest's entries: each heading of level 2 to 4 with its first paragraph and, where
// that ends on a colon, the block it announces. Every line is the source's own.
func renderSelect(lines []string) (entries [][]string) {
	const (
		para = iota
		list
		done
	)
	state, gap := done, false
	for _, l := range lines {
		if renderEntryHead(l) {
			entries = append(entries, []string{l})
			state, gap = para, false
			continue
		}
		if len(entries) == 0 || state == done {
			continue
		}
		cur := &entries[len(entries)-1]
		if repoBlank(l) {
			switch {
			case len(*cur) == 1:
			case renderColon((*cur)[len(*cur)-1]):
				state, gap = list, false
			case state == list:
				gap = true
			default:
				state = done
			}
			continue
		}
		if gap && !renderListLine(l) {
			state = done
			continue
		}
		gap = false
		*cur = append(*cur, l)
	}
	return entries
}

// renderDigestRegion is the generated region for a skill file's text and a cut. problem says why there is
// none: no section at the cut, too few entries, or an entry that announces what it does not carry.
func renderDigestRegion(skill string, cut int) (region, problem string) {
	lines := repoLines(skill)
	start := renderDigestStart(lines, cut)
	if start < 0 {
		return "", fmt.Sprintf("no `## ` section starts at or before byte %d", cut)
	}
	entries := renderSelect(lines[start:])
	if len(entries) < renderDigestFloor {
		return "", fmt.Sprintf("only %d headings stand past byte %d, and a whole digest has at least %d", len(entries), cut, renderDigestFloor)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\n%s\nDERIVED from `SKILL.md` past the %d-byte re-attach cut. Do not hand-edit: run\n"+
		"`ai-dlc-release %s`. Every line below is SKILL.md's own\ntext, selected — never summarised, never rewritten.\n\n",
		renderDigestHeading, renderDigestBegin, cut, RenderVerbDigest)
	for i, e := range entries {
		if len(e) > 1 && renderColon(e[len(e)-1]) {
			return "", fmt.Sprintf("the entry %q ends on a colon and does not carry what it announces", e[0])
		}
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(strings.Join(e, "\n") + "\n")
	}
	b.WriteString(renderDigestEnd + "\n")
	return b.String(), ""
}
