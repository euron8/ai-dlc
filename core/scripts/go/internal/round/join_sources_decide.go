package round

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The `source:` lines of a repair: which seat finding each entry applies, and whether that seat file carries it.
// A source is the pair of a seat file and a finding id; the id alone names nothing.

// The kinds of a JoinSourceRow.
const (
	JoinSourceToken  = "TOKEN"    // Text is `<seat-file>.md#<finding-id>`
	JoinSourceBad    = "BADFORM"  // Text is a `source:` line that names no such token
	JoinSourceAbsent = "NOSOURCE" // Text is the heading of a dispositioned entry with no `source:` line
)

// JoinSourceRow is one thing the scan of a record found.
type JoinSourceRow struct{ Kind, Record, Text string }

// JoinSources is a record's source lines, in file order, with the number of dispositioned entries and of tokens.
type JoinSources struct {
	Rows             []JoinSourceRow
	Entries, Sources int
}

// Of is the text of every row of one kind, in order.
func (s JoinSources) Of(kind string) []string {
	var out []string
	for _, r := range s.Rows {
		if r.Kind == kind {
			out = append(out, r.Text)
		}
	}
	return out
}

var (
	joinSrcTokenRE = regexp.MustCompile(`[A-Za-z0-9_./-]+[.]md#[A-Za-z0-9][A-Za-z0-9.-]*`)
	joinSrcPartRE  = regexp.MustCompile(`^([0-9]+|cross(-[0-9]+)?)[.]md$`)
)

// joinSrcSqueeze makes one slash of every run of slashes.
func joinSrcSqueeze(p string) string {
	b := make([]byte, 0, len(p))
	for i := 0; i < len(p); i++ {
		if p[i] != '/' || i == 0 || p[i-1] != '/' {
			b = append(b, p[i])
		}
	}
	return string(b)
}

// JoinSourceTokens reads a record's `source:` lines outside code fences. An entry is the text under one heading;
// it needs a source when it carries a disposition other than `operator-ruling`. name is what the rows print.
func JoinSourceTokens(name string, data []byte) JoinSources {
	var (
		s                    JoinSources
		fence                mergeReviewFence
		heading              = "(before any heading)"
		entry, sourced, rule bool
	)
	add := func(kind, text string) {
		s.Rows = append(s.Rows, JoinSourceRow{Kind: kind, Record: name, Text: text})
	}
	flush := func() {
		if entry {
			s.Entries++
			if !sourced && !rule {
				add(JoinSourceAbsent, heading)
			}
		}
		entry, sourced, rule = false, false, false
	}
	for _, l := range joinFieldLines(data) {
		switch {
		case fence.Skip(l):
		case joinFieldHeadingRE.MatchString(l):
			flush()
			heading = joinFieldHashesRE.ReplaceAllString(l, "")
		case JoinDispositionKey(l):
			entry = true
			rule = joinFieldLead(strings.TrimLeft(joinStrip(joinAfterColon(base.LowerASCII(l)), "*_`"), base.Blanks)) == "operator-ruling"
		case joinFieldSourceRE.MatchString(l):
			sourced = true
			found := joinSrcTokenRE.FindAllString(joinAfterColon(l), -1)
			for _, t := range found {
				s.Sources++
				add(JoinSourceToken, joinSrcSqueeze(strings.TrimRight(t, ".-")))
			}
			if len(found) == 0 {
				add(JoinSourceBad, strings.TrimLeft(l, base.Blanks))
			}
		}
	}
	flush()
	return s
}

// JoinSourceBadForm is the refusal of a `source:` line that names no seat finding.
func JoinSourceBadForm(record, line string) string {
	return record + ": '" + line + "' names no <seat-file>.md#<finding-id>"
}

// JoinSourceNoSource is the refusal of a dispositioned entry with no `source:` line.
func JoinSourceNoSource(record, heading string) string {
	return record + ": the entry '" + heading + "' carries a disposition and no 'source:' line; a party repair names the seat finding it applies as 'source: <seat-file>#<finding-id>'"
}

// joinSrcIDs is every finding id a seat file's headings carry, in order, outside code fences.
func joinSrcIDs(data []byte) []string {
	var fence mergeReviewFence
	var out []string
	for _, l := range joinFieldLines(data) {
		if fence.Skip(l) {
			continue
		}
		if id, ok := MergeFindingID(l); ok {
			out = append(out, id)
		}
	}
	return out
}

// The kinds a joinSrcRow has beside JoinSourceBad and JoinSourceAbsent.
const (
	joinSrcForeign    = "FOREIGN"    // the token's path leads outside the seat directory
	joinSrcNoFile     = "NOFILE"     // no such seat file, or an empty one
	joinSrcUnresolved = "UNRESOLVED" // the seat file does not carry the id
)

// joinSrcRow is one defect of one record's sources.
type joinSrcRow struct {
	Kind, Record string
	Text         string // the token; the line or the heading for the two kinds of JoinSourceRow
	File, ID     string // the seat file's base name and the finding id
	Who          string // the seat files that carry the id, or "no seat file"
	Carried      int    // how many ids the seat file carries
}

// joinSrcResult is every defect in record order, with the entries and tokens counted over all records.
type joinSrcResult struct {
	Rows             []joinSrcRow
	Entries, Sources int
}

// joinSrcInside says whether a token's path names the file b of the directory, whole or by its last parts.
func joinSrcInside(p, b, dir, physical string) bool {
	if p == b {
		return true
	}
	for _, full := range []string{dir + "/" + b, physical + "/" + b} {
		if p == full || strings.HasSuffix(full, "/"+p) {
			return true
		}
	}
	return false
}

// joinSrcCheck resolves every source of the records against the seat files. seatDir is the directory as the
// caller spells it, seatDirPhysical the same with no link in it.
func joinSrcCheck(seatDir, seatDirPhysical string, seatFiles []joinFile, records []joinFile) joinSrcResult {
	type key struct{ file, id string }
	var (
		res     joinSrcResult
		present = map[string]bool{}
		has     = map[key]bool{}
		carried = map[string]int{}
		who     = map[string]string{}
	)
	for _, f := range seatFiles {
		b := joinBase(f.Name)
		if len(f.Data) > 0 {
			present[b] = true
		}
		for _, id := range joinSrcIDs(f.Data) {
			has[key{b, id}] = true
			carried[b]++
			if who[id] != "" {
				who[id] += " "
			}
			who[id] += b
		}
	}
	for _, rec := range records {
		s := JoinSourceTokens(rec.Name, rec.Data)
		res.Entries += s.Entries
		res.Sources += s.Sources
		for _, r := range s.Rows {
			row := joinSrcRow{Kind: r.Kind, Record: r.Record, Text: r.Text}
			if r.Kind == JoinSourceToken {
				p, id, _ := strings.Cut(r.Text, "#")
				b := joinBase(p)
				switch {
				case !joinSrcInside(p, b, seatDir, seatDirPhysical):
					row.Kind = joinSrcForeign
				case !present[b]:
					row.Kind = joinSrcNoFile
				case !has[key{b, id}]:
					row.Kind, row.Carried, row.Who = joinSrcUnresolved, carried[b], who[id]
					if row.Who == "" {
						row.Who = "no seat file"
					}
				default:
					continue
				}
				row.File, row.ID = b, id
			}
			res.Rows = append(res.Rows, row)
		}
	}
	return res
}

// joinSrcRefusals is one refusal text per defect, in order. A line or a heading is printed up to its first tab.
func joinSrcRefusals(seatDir string, r joinSrcResult) []string {
	var out []string
	for _, d := range r.Rows {
		text, _, _ := strings.Cut(d.Text, "\t")
		source := d.Record + ": source " + d.Text
		switch d.Kind {
		case JoinSourceAbsent:
			out = append(out, JoinSourceNoSource(d.Record, text))
		case JoinSourceBad:
			out = append(out, JoinSourceBadForm(d.Record, text))
		case joinSrcForeign:
			out = append(out, source+" names a file outside "+seatDir+"; a party repair applies its own sprint's seat findings")
		case joinSrcNoFile:
			out = append(out, source+" names no seat file ("+seatDir+"/"+d.File+" does not exist)")
		case joinSrcUnresolved:
			if d.Carried == 0 {
				out = append(out, source+" is UNRESOLVED -- "+d.File+" carries no finding id at all (no '## <id> ...' heading); the seat wrote findings nothing can attribute")
			} else {
				out = append(out, source+" is UNRESOLVED -- "+d.File+" carries no finding "+d.ID+"; a source is keyed on the seat file AND the id, because ids collide across seats ("+d.ID+" is in: "+d.Who+")")
			}
		}
	}
	return out
}

// joinSrcKind says what a record's sources name: "PART" when every one names a repair part (`<N>.md`,
// `cross.md`, `cross-<N>.md`), "PARTY" when one names another file, "NONE" when there is no source.
func joinSrcKind(data []byte) string {
	var fence mergeReviewFence
	kind := "NONE"
	for _, l := range joinFieldLines(data) {
		if fence.Skip(l) || !joinFieldSourceRE.MatchString(l) {
			continue
		}
		for _, t := range joinSrcTokenRE.FindAllString(joinAfterColon(l), -1) {
			p, _, _ := strings.Cut(t, "#")
			if !joinSrcPartRE.MatchString(joinBase(p)) {
				return "PARTY"
			}
			kind = "PART"
		}
	}
	return kind
}
