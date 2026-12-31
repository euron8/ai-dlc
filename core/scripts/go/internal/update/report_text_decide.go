package update

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"ai-dlc/internal/base"
)

// The region as text: where it stands in a report, which refs it is for, its rows, and the record's format.

const (
	reportBegin = "BEGIN GENERATED: reconcile-mechanical"
	reportEnd   = "END GENERATED: reconcile-mechanical"

	reportRecordVersion = "ai-dlc-approved-region 1"
	reportHard          = "HARD-"
	reportGap           = "  " // stands between a row's status and its path
)

// ReportRegionOf returns the region of a report, from the opening marker's line to the closing one's, a newline
// at the end. A marker opens a region wherever it stands in its line, so nothing that reads like a second region goes
// unseen; one closes it only at the start of a line, where no printed row can put it. ok is false when the report has none.
func ReportRegionOf(report []byte) (region string, ok bool) {
	var b strings.Builder
	in := false
	for _, l := range reportLines(string(report)) {
		in = in || strings.Contains(l, reportBegin)
		if in {
			b.WriteString(l + "\n")
			ok = true
		}
		if strings.HasPrefix(l, "<!-- "+reportEnd) {
			in = false
		}
	}
	return b.String(), ok
}

// ReportSplice puts region in the place of the report's own. ok is false, and nothing is changed, when the
// report holds no region with both its markers, a second one, or an opening one that does not start its line: to replace what such a
// marker opens would drop the words of others.
func ReportSplice(report []byte, region string) (out []byte, ok bool) {
	var b strings.Builder
	in, closed := false, false
	rest := string(report)
	for rest != "" {
		l, after, more := strings.Cut(rest, "\n")
		rest = after
		if !in && strings.Contains(l, reportBegin) && (closed || !strings.HasPrefix(l, "<!-- "+reportBegin)) {
			return report, false
		}
		if !in && !closed && strings.HasPrefix(l, "<!-- "+reportBegin) {
			in = true
			b.WriteString(strings.TrimRight(region, "\n") + "\n")
		}
		if !in {
			b.WriteString(l)
			if more {
				b.WriteString("\n")
			}
		}
		if in && strings.HasPrefix(l, "<!-- "+reportEnd) {
			in, closed = false, true
		}
	}
	if !closed {
		return report, false
	}
	return []byte(b.String()), true
}

// ReportPairOf returns the refs a region says it was rendered for, as they were typed.
func ReportPairOf(region string) (baseRef, theirs string, ok bool) {
	for _, l := range reportLines(region) {
		rest, is := strings.CutPrefix(l, "_base_ `")
		if !is {
			continue
		}
		b, rest, is := strings.Cut(rest, "` → _theirs_ `")
		if !is {
			continue
		}
		t, is := strings.CutSuffix(rest, "`.")
		if is && reportRef(b) && reportRef(t) {
			return b, t, true
		}
	}
	return "", "", false
}

func reportRef(s string) bool {
	return s != "" && !strings.ContainsAny(s, "` ") && base.ShownName(s) == s
}

// ReportHardRows returns the region's HARD rows in their order, one for all that differ in blanks alone.
func ReportHardRows(region string) []ReportRow {
	var out []ReportRow
	seen := map[string]bool{}
	for _, l := range reportLines(region) {
		if k := reportFolded(l); strings.HasPrefix(l, reportHard) && !seen[k] {
			seen[k] = true
			out = append(out, reportRowOf(l))
		}
	}
	return out
}

// reportRowOf reads a printed row: a status, a gap of two blanks or more, then a path that may hold single
// blanks, then a layer row's adjudication key. A status as wide as its column has one blank after it.
func reportRowOf(l string) ReportRow {
	r := ReportRow{Text: l}
	rest := ""
	if i := strings.Index(l, reportGap); i >= 0 {
		r.Status, rest = l[:i], l[i:]
	} else {
		r.Status, rest, _ = strings.Cut(l, " ")
	}
	rest, _, _ = strings.Cut(rest, " [adjudication-key ")
	r.Path = strings.Trim(rest, " ")
	return r
}

// reportLines are the lines of s, without the empty one after a last newline.
func reportLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// reportFolded is a line with each run of blanks made one space, the form rows are compared in.
func reportFolded(l string) string {
	var b strings.Builder
	in := false
	for i := 0; i < len(l); i++ {
		if base.IsSpaceC(l[i]) {
			in = true
			continue
		}
		if in {
			b.WriteByte(' ')
			in = false
		}
		b.WriteByte(l[i])
	}
	if in {
		b.WriteByte(' ')
	}
	return b.String()
}

const reportDistWord = " --dist " // the last option of a command the region prints

// reportNormal is a region with the clone's path taken out of its commands, the one difference two renders of
// the same state may have. Only one word of a command goes: anything written beside it stays a difference. Newlines
// at the end do not count.
func reportNormal(region, theirs string) string {
	lines := reportLines(strings.TrimRight(region, "\n"))
	from, to := "git -C ", " show "+reportWord(theirs)+":"
	for i, l := range lines {
		if a := strings.Index(l, from); a >= 0 {
			a += len(from)
			if z := a + reportWordLen(l[a:]); z > a && strings.HasPrefix(l[z:], to) {
				lines[i] = l[:a] + "<dist>" + l[z:]
			}
		}
		if !strings.HasPrefix(l, reportRefusal) {
			continue // a command in a finding or in a project's own line is content
		}
		for a := max(strings.Index(l, NextProgram), 0); ; {
			d := strings.Index(l[a:], reportDistWord)
			if d < 0 || !strings.Contains(l, NextProgram) {
				break
			}
			a += d + len(reportDistWord)
			if z := a + reportWordLen(l[a:]); z > a && (z == len(l) || l[z] == '`') {
				lines[i] = l[:a] + "<dist>" + l[z:]
				break
			}
		}
	}
	return strings.Join(lines, "\n")
}

// reportWordLen is the length of the one word that opens s, plain or quoted as nextQuote quotes; 0 for none.
func reportWordLen(s string) int {
	if strings.HasPrefix(s, "$'") { // a word with a control character in it: a backslash takes the byte behind it
		for at := 2; at < len(s); at++ {
			switch s[at] {
			case '\\':
				at++
			case '\'':
				return at + 1
			}
		}
		return 0
	}
	if !strings.HasPrefix(s, "'") {
		n := 0
		for n < len(s) && nextQuote(s[n:n+1]) == s[n:n+1] {
			n++
		}
		return n
	}
	for at := 1; ; at += len(`\''`) {
		q := strings.IndexByte(s[at:], '\'')
		if q < 0 {
			return 0
		}
		at += q
		if !strings.HasPrefix(s[at+1:], `\''`) {
			return at + 1
		}
		at++
	}
}

// reportDigest names a normalised region in a re-approval.
func reportDigest(normal string) string {
	sum := sha256.Sum256([]byte(normal + "\n"))
	return hex.EncodeToString(sum[:])
}

// reportRecordParse reads the record's text: the format's line, the two commits, then the region.
func reportRecordParse(text string) (ReportRecord, error) {
	first, rest, _ := strings.Cut(text, "\n")
	if first != reportRecordVersion {
		return ReportRecord{}, errors.New("its first line is not `" + reportRecordVersion + "`")
	}
	second, region, _ := strings.Cut(rest, "\n")
	key, is := strings.CutPrefix(second, "key ")
	b, t, two := strings.Cut(key, " ")
	if !is || !two || !reportCommit(b) || !reportCommit(t) {
		return ReportRecord{}, errors.New("its second line does not name two commits")
	}
	region = strings.TrimRight(region, "\n")
	if region == "" {
		return ReportRecord{}, errors.New("it holds no region")
	}
	return ReportRecord{BaseCommit: b, TheirsCommit: t, Region: region}, nil
}

func reportRecordText(r ReportRecord) string {
	return reportRecordVersion + "\nkey " + r.BaseCommit + " " + r.TheirsCommit + "\n" + r.Region + "\n"
}

// reportCommit: a full object id, of either hash git has.
func reportCommit(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// ReportSame says whether two regions are one: the clone's path in their commands and newlines at the end do not
// count. A record's region is held against a report's with this, never byte for byte.
func ReportSame(a, b string) bool {
	_, ta, _ := ReportPairOf(a)
	_, tb, _ := ReportPairOf(b)
	return ta == tb && reportNormal(a, ta) == reportNormal(b, tb)
}
