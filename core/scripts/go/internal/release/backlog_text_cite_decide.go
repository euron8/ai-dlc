package release

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// Rule CITE1: a citation on an evidence line of a changed entry names what its line holds. Everything here
// takes text and returns data; the grammar of a citation is BacklogCiteTokens and its companions.
//
// An entry is judged when its text (blank lines apart) in the ledger and its archive, taken together, is not
// what it was at the push's base. Of such an entry, a line that is new is judged; a line it already had is
// judged only when the entry is closed. The changelog and the live ledger move with every release, so they are
// cited by a phrase and never by a line number.

// backlogTextCiteChangelog is the release notes' name at the top of the tree.
const backlogTextCiteChangelog = "CHANGELOG" + backlogMD

var (
	backlogTextCiteClosedRe  = regexp.MustCompile(`^(<br>)?\*\*LANDED \(v([0-9]|` + backlogPlaceholder + `)`)
	backlogTextCiteQuotedRe  = regexp.MustCompile(`"[^"]*"`)
	backlogTextCiteMovingRef = regexp.MustCompilePOSIX(`(^|[^A-Za-z0-9_./-])(CHANGELOG[.]md|` + backlogDocs + `/backlog[.]md)` +
		strings.TrimPrefix(BacklogCiteTail.String(), "^"))
)

// backlogTextCiteDoc is one of the two files entries live in: its text now and at the push's base.
type backlogTextCiteDoc struct {
	Rel       string // from the top of the tree
	Path      string // as a finding names it
	Now, Base []byte
}

// backlogTextCiteBlock is the text of one entry in one file, its heading included.
type backlogTextCiteBlock struct {
	Label string
	Start int // from 0
	Lines []string
}

// backlogTextCiteBlocks cuts a ledger into its entries. An entry runs to the next one, or to a second-level
// heading that opens none.
func backlogTextCiteBlocks(doc []byte) []backlogTextCiteBlock {
	var out []backlogTextCiteBlock
	lines, open := record.LedgerSplit(doc), false
	for i, ll := range record.LedgerLines(doc) {
		if ll.Shape != "" {
			if label := record.LedgerBacklogLabel(lines[i]); label != "" {
				out = append(out, backlogTextCiteBlock{Label: label, Start: i})
				open = true
			} else if ll.Shape == "heading" && ll.Level == 2 {
				open = false
			}
		}
		if open {
			b := &out[len(out)-1]
			b.Lines = append(b.Lines, lines[i])
		}
	}
	return out
}

// backlogTextCiteEntry is one entry over both files.
type backlogTextCiteEntry struct {
	body   []string        // its lines that are not blank
	lines  map[string]bool // the same, as a set
	closed bool
}

func backlogTextCiteEntries(docs ...[]byte) map[string]*backlogTextCiteEntry {
	out := map[string]*backlogTextCiteEntry{}
	for _, doc := range docs {
		for _, b := range backlogTextCiteBlocks(doc) {
			e := out[b.Label]
			if e == nil {
				e = &backlogTextCiteEntry{lines: map[string]bool{}}
				out[b.Label] = e
			}
			for _, l := range b.Lines {
				if backlogCiteBlankRe.MatchString(l) {
					continue
				}
				e.body = append(e.body, l)
				e.lines[l] = true
				e.closed = e.closed || backlogTextCiteClosedRe.MatchString(l)
			}
		}
	}
	return out
}

// backlogTextCiteCounts is what one run of the rule looked at.
type backlogTextCiteCounts struct {
	Entries, Citations, Consumer int
}

// backlogTextCiteJudge judges the citations of the entries that changed. live and archive are the two files,
// tracked the tracked paths, and read returns the text of a tracked file, false when it is not a file that can
// be read.
func backlogTextCiteJudge(live, archive backlogTextCiteDoc, tracked []string, read func(rel string) ([]byte, bool)) ([]base.Finding, backlogTextCiteCounts) {
	var (
		out []base.Finding
		n   backlogTextCiteCounts
	)
	was := backlogTextCiteEntries(live.Base, archive.Base)
	now := backlogTextCiteEntries(live.Now, archive.Now)
	changed := map[string]bool{}
	for label, e := range now {
		old := was[label]
		if old == nil || strings.Join(old.body, "\n") != strings.Join(e.body, "\n") {
			changed[label] = true
		}
	}
	n.Entries = len(changed)

	texts := map[string][]string{live.Rel: record.LedgerSplit(live.Now), archive.Rel: record.LedgerSplit(archive.Now)}
	text := func(rel string) ([]string, bool) {
		if lines, ok := texts[rel]; ok {
			return lines, true
		}
		data, ok := read(rel)
		if !ok {
			return nil, false
		}
		texts[rel] = record.LedgerSplit(data)
		return texts[rel], true
	}

	for _, doc := range []backlogTextCiteDoc{live, archive} {
		for _, b := range backlogTextCiteBlocks(doc.Now) {
			if !changed[b.Label] {
				continue
			}
			for _, i := range BacklogCiteEvidence(b.Lines) {
				l, at := b.Lines[i], b.Start+i+1
				fresh := was[b.Label] == nil || !was[b.Label].lines[l]
				if !fresh && !now[b.Label].closed {
					continue
				}
				find := func(code, detail string) {
					out = append(out, base.Finding{Rule: "CITE1", Path: doc.Path, Line: at, Text: code + ": " + b.Label + ": " + detail})
				}
				for _, c := range BacklogCiteTokens(l) {
					n.Citations++
					rel := BacklogCiteResolve(tracked, c.Path)
					switch {
					case rel == BacklogCiteConsumer:
						n.Consumer++
					case rel == backlogTextCiteChangelog || rel == live.Rel:
						find("CITE-MOVING-LINE", rel+":"+c.Span+" is a line number into a file that moves with every release; cite it as `"+rel+" \"phrase\"`")
					case rel == BacklogCiteNoFile:
						if c.Phrase != "" || fresh {
							find("CITE-NO-FILE", c.Path+" names no tracked file, or more than one")
						}
					case c.Phrase == "":
						if fresh {
							find("CITE-NO-PHRASE", rel+":"+c.Span+" names no phrase; a new citation carries the phrase it points at")
						}
					case rel == archive.Rel && doc.Rel == archive.Rel && at >= c.From && at <= c.To:
						find("CITE-STALE-LINE", rel+":"+c.Span+" is the citing line itself")
					default:
						lines, ok := text(rel)
						if !ok {
							find("CITE-NO-FILE", rel+" could not be read")
						} else if why := backlogTextCiteHeld(lines, c); why != "" {
							find("CITE-STALE-LINE", rel+":"+c.Span+" "+why)
						}
					}
				}
				for s := l; ; {
					m := backlogTextCiteMovingRef.FindStringSubmatchIndex(s)
					if m == nil {
						break
					}
					ref, named := s[m[0]:m[1]], s[m[4]:m[5]]
					s = s[m[1]:]
					n.Citations++
					phrase := ref[strings.IndexByte(ref, '"')+1 : len(ref)-1]
					files := [][]string{}
					names := []string{}
					if named == backlogTextCiteChangelog || strings.Contains(ref, backlogTextCiteChangelog) {
						lines, ok := text(backlogTextCiteChangelog)
						if !ok {
							find("CITE-NO-FILE", backlogTextCiteChangelog+" could not be read")
							continue
						}
						files, names = append(files, lines), append(names, backlogTextCiteChangelog)
					}
					if named != backlogTextCiteChangelog {
						both := append(append([]string{}, texts[live.Rel]...), texts[archive.Rel]...)
						files, names = append(files, both), append(names, live.Rel+" or its archive")
					}
					for k, lines := range files {
						if !backlogTextCiteOutsideQuotes(lines, phrase) {
							find("CITE-PHRASE-ABSENT", `"`+backlogCiteSquash(phrase)+`" is on no line of `+names[k]+" outside a quoted span")
							break
						}
					}
				}
			}
		}
	}
	return out, n
}

// backlogTextCiteHeld says why the cited lines do not hold the citation's phrase, "" when they do.
func backlogTextCiteHeld(lines []string, c BacklogCite) string {
	if c.From >= 1 && c.From <= c.To && c.To <= len(lines) && BacklogCitePhraseIn(strings.Join(lines[c.From-1:c.To], " "), c.Phrase) {
		return ""
	}
	var at []string
	for i, l := range lines {
		if BacklogCitePhraseIn(l, c.Phrase) {
			if len(at) == 5 {
				at = append(at, "...")
				break
			}
			at = append(at, strconv.Itoa(i+1))
		}
	}
	where := "the phrase is on no line of it"
	if len(at) > 0 {
		where = "the phrase is at line(s) " + strings.Join(at, " ")
	}
	switch {
	case c.From < 1 || c.From > c.To:
		return "names no line; " + where
	case c.To > len(lines):
		return fmt.Sprintf("is past the end of the file (%d lines); %s", len(lines), where)
	}
	return fmt.Sprintf("holds \"%s\" and not the phrase \"%s\"; %s", backlogFirst(backlogCiteSquash(lines[c.From-1]), 90), backlogCiteSquash(c.Phrase), where)
}

// backlogTextCiteOutsideQuotes says whether a line holds the phrase with every quoted span of the line taken out,
// so no citation of the phrase can answer for it.
func backlogTextCiteOutsideQuotes(lines []string, phrase string) bool {
	for _, l := range lines {
		if strings.Contains(l, `"`) {
			l = backlogTextCiteQuotedRe.ReplaceAllString(l, " ")
		}
		if BacklogCitePhraseIn(l, phrase) {
			return true
		}
	}
	return false
}
