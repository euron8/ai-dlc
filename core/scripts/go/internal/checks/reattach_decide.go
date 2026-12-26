package checks

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

const (
	// ReattachWindowDefault is how many tokens of an invoked skill file the harness attaches again after a
	// compaction.
	ReattachWindowDefault = 5000
	// ReattachMarginDefault is kept free below that window, for the spread of the token estimate.
	ReattachMarginDefault = 250
	// ReattachDivisorDefault is the bytes one token is counted as.
	ReattachDivisorDefault = 4

	reattachHeading = "## POST-COMPACT RECOVERY PROTOCOL"
	reattachSkill   = ".claude/skills/ai-dlc/SKILL.md"
	reattachDigest  = ".claude/skills/ai-dlc/postcompact-digest.md"
	reattachRouter  = ".claude/skills/ai-dlc/steps/route.md"
)

// reattachReading is what the rule measures in a skill file.
type reattachReading struct {
	Start, End             int // the protocol's first and last line, counted from 1
	Bytes, Whole           int64
	Skill, Digest, Routers int // the protocol's lines that name each path outside a comment
}

// reattachRead measures the protocol section. problem says why there is nothing to measure.
func reattachRead(text []byte) (r reattachReading, problem string) {
	r.Whole = int64(len(text))
	if bytes.IndexByte(text, 0) >= 0 || !utf8.Valid(text) {
		return r, "holds a NUL or bytes that are not UTF-8, so its lines cannot be trusted"
	}
	lines := strings.SplitAfter(string(text), "\n")
	for i, l := range lines {
		if r.Start == 0 && strings.HasPrefix(l, reattachHeading) {
			r.Start = i + 1
			continue
		}
		if r.Start != 0 && strings.HasPrefix(l, "## ") {
			r.End = i
			break
		}
	}
	switch {
	case r.Start == 0:
		return r, "has no '" + reattachHeading + "' heading: the section was renamed or removed"
	case r.End == 0:
		return r, "has no '## ' section after the POST-COMPACT RECOVERY PROTOCOL, so the protocol has no end"
	}
	for _, l := range lines[:r.End] {
		r.Bytes += int64(len(l))
	}
	// A path counts when the line holds it as written, not only once a comment is out of it, and it is live both
	// read from the file's first line and read from the protocol's own.
	whole := reattachLive(lines[:r.End])[r.Start-1:]
	alone := reattachLive(lines[r.Start-1 : r.End])
	for i := range alone {
		for _, p := range []struct {
			path string
			n    *int
		}{{reattachSkill, &r.Skill}, {reattachDigest, &r.Digest}, {reattachRouter, &r.Routers}} {
			if strings.Contains(lines[r.Start-1+i], p.path) && strings.Contains(alone[i], p.path) && strings.Contains(whole[i], p.path) {
				*p.n++
			}
		}
	}
	return r, ""
}

// reattachLive takes the HTML comments out of the lines, one that spans lines included.
func reattachLive(lines []string) []string {
	out := make([]string, len(lines))
	in := false
	for i, l := range lines {
		for l != "" {
			mark := "<!--"
			if in {
				mark = "-->"
			}
			before, after, found := strings.Cut(l, mark)
			if !in {
				out[i] += before
			}
			if !found {
				break
			}
			l, in = after, !in
		}
	}
	return out
}
