package release

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The rules of the backlog that read the ledger's text alone. Everything here takes text and returns data.
//
// An entry's text is read two ways: the entry as parsed (its own lines, fenced ones apart), and its span,
// which runs on to the next entry with nothing left out. A rule here holds in both readings, so a line in a
// fence or in a section after the entry cannot take the place of the entry's own.

var (
	backlogTextPartialRe = regexp.MustCompile(`^(<br>)?\*\*PARTIAL`)
	backlogTextManualRe  = regexp.MustCompile(`^manual([^A-Za-z0-9_]|$)`)
	// The close line of a release with no number yet. It takes no `<br>`: a stamp numbers no status line after one.
	backlogTextUnnumberedRe = regexp.MustCompile(`^\*\*LANDED \(v` + regexp.QuoteMeta(backlogPlaceholder) + `\)\.\*\*`)
	// The two readings of a verified sha, of a document as it is now and as it was: no sha a push adds goes
	// unjudged.
	backlogTextShaRe    = regexp.MustCompile(`^(<br>)?\*\*LANDED \(v([^,]*), verified ([0-9a-f]{7,})([^0-9a-f]|$)`)
	backlogTextShaWasRe = regexp.MustCompile(`^(<br>)?\*\*LANDED \(v([^,]*), verified ([0-9a-f]{7,})[^0-9a-f]`)
)

// backlogTextSpan is what the span of one entry holds.
type backlogTextSpan struct {
	Entry   backlogEntry
	Partial int    // the first unfenced line opening with the partial mark, -1 for none
	Landed  int    // the first line opening with the close mark, fenced or not, -1 for none
	Release string // the first unfenced close line that names a version by number, "" for none
	// Unnumbered: the first unfenced close line of the entry's own lines is exactly the placeholder's.
	Unnumbered bool
	Verify     int    // the first `verify:` line, fenced or not, -1 for none
	VerifyVal  string // its text
	Asked      string // the text of the first `verify:` line that has any
	AskedAt    int
}

// backlogTextSpans reads the span of every entry of a ledger.
func backlogTextSpans(d backlogDoc) []backlogTextSpan {
	out := make([]backlogTextSpan, len(d.Entries))
	for n, e := range d.Entries {
		s := backlogTextSpan{Entry: e, Partial: -1, Landed: -1, Verify: -1, AskedAt: -1}
		end := len(d.Lines)
		if n+1 < len(d.Entries) {
			end = d.Entries[n+1].Start
		}
		for i := e.Start + 1; i < e.End; i++ {
			if !d.Info[i].InFence && backlogLandedAny.MatchString(d.Lines[i]) {
				s.Unnumbered = backlogTextUnnumberedRe.MatchString(d.Lines[i])
				break
			}
		}
		for i := e.Start + 1; i < end; i++ {
			l := d.Lines[i]
			if s.Landed < 0 && backlogLandedAny.MatchString(l) {
				s.Landed = i
			}
			if m := backlogVerifyRe.FindString(l); m != "" {
				if s.Verify < 0 {
					s.Verify, s.VerifyVal = i, l[len(m):]
				}
				if s.AskedAt < 0 && len(l) > len(m) {
					s.AskedAt, s.Asked = i, l[len(m):]
				}
			}
			if d.Info[i].InFence {
				continue
			}
			if s.Partial < 0 && backlogTextPartialRe.MatchString(l) {
				s.Partial = i
			}
			if s.Release == "" && backlogLandedRe.MatchString(l) {
				s.Release = l
			}
		}
		out[n] = s
	}
	return out
}

// backlogTextShell returns the one-liner of a shell receipt; ok is false for a receipt of another word.
func backlogTextShell(receipt string) (string, bool) {
	if receipt == "sh" {
		return "", true
	}
	return strings.TrimPrefix(receipt, "sh "), strings.HasPrefix(receipt, "sh ")
}

// backlogTextOpenReceipts returns the shell receipts rule R10 reads: those of the entries with no close line,
// as the entry gives them and as its span does.
func backlogTextOpenReceipts(spans []backlogTextSpan) (texts []string, at []backlogTextSpan) {
	for _, s := range spans {
		if s.Entry.State == backlogClosed || s.Entry.State == backlogPending {
			continue
		}
		asked, isShell := backlogTextShell(s.Asked)
		if isShell {
			texts, at = append(texts, asked), append(at, s)
		}
		if own, ok := backlogTextShell(s.Entry.Receipt); ok && s.Entry.HasReceipt && (!isShell || own != asked) {
			texts, at = append(texts, own), append(at, s)
		}
	}
	return texts, at
}

// backlogTextWaiting says whether a close line is `**LANDED (v<version>).**` for a version by number at or above
// the tree's. backlogTextClosing reads the line with the placeholder.
func backlogTextWaiting(line, version string) bool {
	m := backlogShalessRe.FindStringSubmatch(line)
	return m != nil && !backlogVersionAbove(version, m[2])
}

// backlogTextClosing says whether the entry closes with the release being made: its close line waits for a version
// at or above the tree's, or it is the placeholder's and no close line by number stands in the entry or its span.
func backlogTextClosing(s backlogTextSpan, version string) bool {
	if backlogTextWaiting(s.Release, version) && backlogTextWaiting(s.Entry.Landed, version) {
		return true
	}
	return s.Unnumbered && s.Entry.State == backlogPending && s.Release == ""
}

// backlogTextPartials is rule R12: an entry with a partial line keeps `verify: manual`, unless it is closing
// (backlogTextClosing). It returns the findings, the count of entries with a partial
// line, and how many of those are closing.
func backlogTextPartials(spans []backlogTextSpan, version, path string) (out []base.Finding, partial, closing int) {
	for _, s := range spans {
		if s.Partial < 0 {
			continue
		}
		partial++
		if backlogTextClosing(s, version) {
			closing++
			continue
		}
		if s.Verify >= 0 && backlogTextManualRe.MatchString(s.VerifyVal) &&
			s.Entry.HasReceipt && backlogTextManualRe.MatchString(s.Entry.Receipt) {
			continue
		}
		line := s.Partial
		if s.Verify >= 0 {
			line = s.Verify
		}
		out = append(out, base.Finding{Rule: "R12", Path: path, Line: line + 1, Text: s.Entry.Label +
			" is PARTIAL and its receipt is not `verify: manual`: a receipt over the half that shipped would close the entry with work still owed. Write `verify: manual` (a reason may follow) until the entry closes"})
	}
	return out, partial, closing
}

// backlogTextLandedLines is rule R14: the close line of a live entry is in a form rotation moves, once a
// placeholder version is read as a number. It returns the findings and the count of entries with a close
// line.
func backlogTextLandedLines(d backlogDoc, spans []backlogTextSpan, path string) (out []base.Finding, landed int) {
	for _, s := range spans {
		if s.Landed < 0 {
			continue
		}
		landed++
		lines := []int{s.Landed}
		for i := s.Landed + 1; i < s.Entry.End; i++ {
			if !d.Fenced[i] && backlogLandedAny.MatchString(d.Lines[i]) {
				if d.Fenced[s.Landed] {
					lines = append(lines, i)
				}
				break
			}
		}
		for _, i := range lines {
			stamped := strings.ReplaceAll(d.Lines[i], "v"+backlogPlaceholder, "v0.0.0")
			if _, _, ok := BacklogLandedForm(stamped); ok {
				continue
			}
			out = append(out, base.Finding{Rule: "R14", Path: path, Line: i + 1, Text: s.Entry.Label +
				" has a close line in no form rotation moves: `" + backlogFirst(d.Lines[i], 120) +
				"`. Open it with exactly `**LANDED (v" + backlogPlaceholder + ").**` and put the rest after it"})
			break
		}
	}
	return out, landed
}

// backlogTextSha is one verified sha of a close line.
type backlogTextSha struct {
	Sha, Version string
	Line         int // from 1
}

// backlogTextShas returns the verified shas of a document's close lines, each once, in order.
func backlogTextShas(doc []byte) []backlogTextSha { return backlogTextShasBy(backlogTextShaRe, doc) }

func backlogTextShasBy(re *regexp.Regexp, doc []byte) []backlogTextSha {
	var out []backlogTextSha
	seen := map[string]bool{}
	for i, l := range record.LedgerSplit(doc) {
		if m := re.FindStringSubmatch(l); m != nil && !seen[m[3]] {
			seen[m[3]] = true
			out = append(out, backlogTextSha{Sha: m[3], Version: m[2], Line: i + 1})
		}
	}
	return out
}

// backlogTextAddedShas returns the shas of now that no document of was holds.
func backlogTextAddedShas(now []byte, was ...[]byte) []backlogTextSha {
	old := map[string]bool{}
	for _, doc := range was {
		for _, s := range backlogTextShasBy(backlogTextShaWasRe, doc) {
			old[s.Sha] = true
		}
	}
	var out []backlogTextSha
	for _, s := range backlogTextShas(now) {
		if !old[s.Sha] {
			out = append(out, s)
		}
	}
	return out
}
