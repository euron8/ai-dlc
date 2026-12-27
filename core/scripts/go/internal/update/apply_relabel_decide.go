package update

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/checks"

	"ai-dlc/internal/base"
)

// applyRelabelEdit is one heading of an extension whose number core defines too. A line is what stands between two
// "\n": a "\r" before the "\n" belongs to it, in Old and in New.
type applyRelabelEdit struct {
	Entry    string // the extension, from the project's root
	Line     int    // counted from 1
	Old, New string // New is Old with one label, "[ext:<id>] ", put in
}

// applyRelabelText is text with each heading replaced by its labelled form. An edit whose line is not the one it
// names, or whose New is more than a label put in, is an error, and then no text comes back.
func applyRelabelText(text string, edits []applyRelabelEdit) (string, error) {
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return "", errors.New("it is not a UTF-8 text file")
	}
	lines, done := strings.Split(text, "\n"), map[int]bool{}
	for _, e := range edits {
		if e.Line < 1 || e.Line > len(lines) {
			return "", fmt.Errorf("it has no line %d", e.Line)
		}
		if done[e.Line] {
			return "", fmt.Errorf("line %d is to be labelled twice", e.Line)
		}
		done[e.Line] = true
		if lines[e.Line-1] != e.Old {
			return "", fmt.Errorf("line %d is no longer the heading that was read. Run the same command again", e.Line)
		}
		if !applyRelabelOnly(e.Old, e.New) {
			return "", fmt.Errorf("the new heading for line %d does more than add a label", e.Line)
		}
		lines[e.Line-1] = e.New
	}
	return strings.Join(lines, "\n"), nil
}

// applyRelabelOnly says whether to is from with one label put in and defines a number. A label takes no part in the
// number, so from defines the same one.
func applyRelabelOnly(from, to string) bool {
	size := len(to) - len(from)
	if size <= 0 || !applyRelabelHead(to) {
		return false
	}
	for at := 0; at <= len(from) && from[:at] == to[:at]; at++ {
		label, isLabel := strings.CutPrefix(to[at:at+size], "[ext:")
		label, closed := strings.CutSuffix(label, "] ")
		if isLabel && closed && from[at:] == to[at+size:] && label != "" && !strings.ContainsAny(label, "[]\t\r\n") {
			return true
		}
	}
	return false
}

// applyRelabelHead says whether a line is a heading that defines the number of a check or of a rule.
func applyRelabelHead(line string) bool {
	_, ok := checks.ManifestCheckHeadID(line)
	return ok || len(checks.LayerRuleHeads(line)) == 1
}

// applyRelabelEdits is the headings that need a label and can have one, and a row for each that needs one and cannot.
func applyRelabelEdits(hits []ClassifyHit) (edits []applyRelabelEdit, rows []ApplyRow) {
	for _, h := range hits {
		switch {
		case h.Labelled:
		case h.Kind != "" && h.Kind != "check" && h.Kind != "step-domain": // no other kind has numbers of its own
		case h.Relabelled == "":
			rows = append(rows, ApplyRow{Kind: ApplyWorklist, Code: "relabel", Advisory: true, Subject: fmt.Sprintf("%s:%d", base.ShownName(h.Entry), h.Line),
				Detail: "core has this number too, and no label is written for one of these: an entry with no `id:` or with one that no label can hold, a kind of entry that takes none, or a link. Put `[ext:<name>] ` after the number by hand, in the file a link leads to, or give the heading a number core does not use. The heading: " + base.ShownName(h.Heading)})
		default:
			edits = append(edits, applyRelabelEdit{Entry: h.Entry, Line: h.Line, Old: h.Heading, New: h.Relabelled})
		}
	}
	return edits, rows
}
