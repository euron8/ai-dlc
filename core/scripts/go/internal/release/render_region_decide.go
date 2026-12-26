package release

import "strings"

// renderDiffers is the first line on which two texts differ, or 0 when they are the same bytes.
func renderDiffers(a, b string) int {
	if a == b {
		return 0
	}
	n := 1
	for i := 0; i < len(a) && i < len(b) && a[i] == b[i]; i++ {
		if a[i] == '\n' {
			n++
		}
	}
	return n
}

// renderInto puts a region in place of the one that stands in a text: from the line that is its heading to
// the line that is its end marker, with the one empty line after it. With legacy set, a region with no end
// marker ends at the next `## ` heading instead: it was written by hand before there was a marker. Without
// it a missing marker is refused, as is a heading or a marker that stands twice. problem says why there is
// no answer.
func renderInto(text, heading, end, region string, legacy bool) (out, problem string) {
	lines := repoLines(text)
	from, to := -1, -1
	for i, l := range lines {
		switch {
		case l == heading && from >= 0:
			return "", "the heading `" + heading + "` stands twice"
		case l == heading:
			from = i
		case l == end && from < 0:
			return "", "the end marker of the generated region stands before its heading"
		case l == end && to >= 0:
			return "", "the end marker of the generated region stands twice"
		case l == end:
			to = i
		}
	}
	if from < 0 {
		return "", "there is no heading `" + heading + "`, so nothing says where the generated region goes"
	}
	rest := len(lines)
	switch {
	case to >= 0:
		rest = to + 1
		if rest < len(lines) && lines[rest] == "" {
			rest++
		}
	case !legacy:
		return "", "the generated region has no end marker, so nothing says where it stops"
	default:
		for i := from + 1; i < len(lines); i++ {
			if strings.HasPrefix(lines[i], "## ") {
				rest = i
				break
			}
		}
	}
	kept := append([]string{}, lines[:from]...)
	kept = append(kept, repoLines(region)...)
	kept = append(kept, "")
	kept = append(kept, lines[rest:]...)
	return strings.Join(kept, "\n") + "\n", ""
}
