package update

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// applyMergePart is one stretch of an override's body, and the core section it was made from, before and now.
type applyMergePart struct {
	First, Last  int // lines of the body, counted from 1
	Anchor       string
	Base, Theirs []byte
}

// applyMergePlan finds in the body the sections that theirs changed, in the body's order. Missed are the changed
// ones that the body holds no heading for. A body that holds none of the headings is the text of the one section it
// shadows; with several, refused says why nothing can be placed.
func applyMergePlan(r applyReadopt) (parts []applyMergePart, missed []string, refused string) {
	body := r.Override.Body
	found := 0
	for i, a := range r.Shadow.Anchors {
		first, last, ok := SectSpan(body, a)
		if ok {
			found++
		} else if len(r.Shadow.Anchors) == 1 {
			first, last, ok, found = 1, len(sectLines(body)), true, 1
		}
		switch {
		case bytes.Equal(r.AtBase[i], r.AtTheirs[i]):
		case ok:
			parts = append(parts, applyMergePart{first, last, a, r.AtBase[i], r.AtTheirs[i]})
		default:
			missed = append(missed, a)
		}
	}
	if found == 0 {
		shown := make([]string, len(r.Shadow.Anchors))
		for i, a := range r.Shadow.Anchors {
			shown[i] = base.ShownLine(a)
		}
		return nil, nil, fmt.Sprintf("it shadows %d headings and its body holds none of them, so no text can be placed: #%s", len(r.Shadow.Anchors), strings.Join(shown, ", #"))
	}
	// A section inside another one is merged with it, when core's outer section holds the inner one too.
	slices.SortStableFunc(parts, func(a, b applyMergePart) int {
		if a.First != b.First {
			return a.First - b.First
		}
		return b.Last - a.Last
	})
	var out []applyMergePart
	for _, p := range parts {
		if n := len(out); n > 0 && p.First <= out[n-1].Last {
			if !bytes.Contains(out[n-1].Theirs, p.Theirs) {
				return nil, nil, fmt.Sprintf("#%s and #%s share lines of its body, and not in core", base.ShownLine(out[n-1].Anchor), base.ShownLine(p.Anchor))
			}
			continue
		}
		out = append(out, p)
	}
	return out, missed, ""
}

// applyMergeBody is the body with each part merged. What no part covers comes out byte for byte, and so do the blank
// lines at a part's ends. Merge is called with three texts that end in one line end each.
func applyMergeBody(body []byte, parts []applyMergePart, merge func(ours, base, theirs []byte) ([]byte, bool, error)) (out []byte, conflicts []string, err error) {
	lines, at := sectLines(body), 0
	for _, p := range parts {
		out = append(out, bytes.Join(lines[at:p.First-1], nil)...)
		at = p.Last
		lead, ours, tail := applyCore(bytes.Join(lines[p.First-1:p.Last], nil))
		_, was, _ := applyCore(p.Base)
		_, now, _ := applyCore(p.Theirs)
		text, conflict, err := merge(applyEnded(ours), applyEnded(was), applyEnded(now))
		if err != nil {
			return nil, nil, fmt.Errorf("#%s: %w", base.ShownLine(p.Anchor), err)
		}
		if conflict {
			conflicts = append(conflicts, p.Anchor)
		} else {
			text = bytes.TrimSuffix(text, []byte("\n"))
		}
		out = append(append(out, lead...), text...)
		if !conflict {
			out = append(out, tail...)
		} else { // the closing mark has its line end already
			out = append(out, bytes.TrimPrefix(tail, []byte("\n"))...)
		}
	}
	return append(out, bytes.Join(lines[at:], nil)...), conflicts, nil
}

// applyCore cuts a text into its blank lines before, what stands between, without its last line end, and the rest.
func applyCore(text []byte) (lead, mid, tail []byte) {
	lines := sectLines(text)
	blank := func(l []byte) bool { return len(bytes.Trim(l, " \t\n")) == 0 }
	i, j := 0, len(lines)
	for i < j && blank(lines[i]) {
		i++
	}
	for j > i && blank(lines[j-1]) {
		j--
	}
	mid = bytes.Join(lines[i:j], nil)
	tail = bytes.Join(lines[j:], nil)
	if cut := bytes.TrimSuffix(mid, []byte("\n")); len(cut) < len(mid) {
		mid, tail = cut, append([]byte("\n"), tail...)
	}
	return bytes.Join(lines[:i], nil), mid, tail
}

// applyEnded is a text with a line end, or nothing when it is empty.
func applyEnded(text []byte) []byte {
	if len(text) == 0 {
		return nil
	}
	return append(bytes.Clone(text), '\n')
}
