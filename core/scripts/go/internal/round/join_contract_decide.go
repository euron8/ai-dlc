package round

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The entry contract. An entry is the text under one heading that carries a `disposition:` line. The scan
// reads the files in the order given and answers rows; nothing here is printed or refused.

type joinContractKind string

const (
	joinContractOpen     joinContractKind = "E"        // an escalated entry nothing closed
	joinContractClosed   joinContractKind = "X"        // an escalated entry a later repaired entry's closes: line names
	joinContractAside    joinContractKind = "SETASIDE" // a repair of a major finding that sets part of it aside
	joinContractGapFill  joinContractKind = "GAPFILL"  // a repair whose claim calls itself a gap fill or offers a veto
	joinContractBadDisp  joinContractKind = "BADDISP"  // a disposition that is none of the five words
	joinContractNoDisp   joinContractKind = "NODISP"   // an entry that edits and carries no disposition
	joinContractRuling   joinContractKind = "RULING"   // an operator-ruling entry's cite, to be resolved
	joinContractDangling joinContractKind = "DANGLING" // a supersedes: line naming no earlier escalation
	joinContractSup      joinContractKind = "SUP"      // an open member of a chain that a later open member stands for
	joinContractChain    joinContractKind = "CHAIN"    // a chain: its latest member, then the others
	joinContractChOpen   joinContractKind = "CHOPEN"   // a chain with closed and open members
)

// joinContractNoHeading names the entry that stands above a file's or a part's first heading.
const joinContractNoHeading = "(before any heading)"

// joinContractSep joins the members of a chain where they are printed on one line.
const joinContractSep = " ; "

// joinContractRow is one finding.
type joinContractRow struct {
	Kind joinContractKind
	// File is the name of the file read; Part is the shard marker above the entry, or File above the first.
	File, Part string
	Entry      string // the entry's heading
	Line       int    // SETASIDE: the heading's line in File
	// Value is GAPFILL's edit cite ("" for none), BADDISP's value, RULING's cite, DANGLING's link, and for
	// CHAIN and CHOPEN the second list (the other members; the open members).
	Value string
	ID    string // RULING: the entry's finding id
	Other string // RULING: another entry of the same part with the same finding id
	Sup   bool   // E: a later open member of its chain is counted in its place
}

// joinContractRows is what a scan found. Entries counts the entries with a disposition, Edited those of them
// whose edit: line names a file.
type joinContractRows struct {
	Rows            []joinContractRow
	Entries, Edited int
}

func joinContractField(name string) *regexp.Regexp {
	return regexp.MustCompile("^[[:space:]-]*[*_`]*" + name + "[*_`]*:")
}

var (
	joinContractEditRe       = joinContractField("edit")
	joinContractRulingRe     = joinContractField("ruling")
	joinContractClosesRe     = joinContractField("closes")
	joinContractSupersedesRe = joinContractField("supersedes")
	joinContractClaimRe      = joinContractField("claim now asserted")
	joinContractAnyFieldRe   = joinContractField("[a-z][a-z _]*")
	joinContractMarkerRe     = regexp.MustCompile("^<!-- shard: ([^ ]+) -->[ \t]*$")
	joinContractHeadingRe    = regexp.MustCompile("^#+[ \t]+")
	joinContractMajorRe      = regexp.MustCompile("(^|[^A-Za-z])([Cc][Rr][Ii][Tt][Ii][Cc][Aa][Ll]|[Mm][Aa][Jj][Oo][Rr])([^A-Za-z]|$)")
	joinContractAsideRe      = regexp.MustCompile("outside (this|my|the) (shard|part|section)|not required")
	joinContractHandOffRe    = regexp.MustCompile("escalat|serial remediator")
	joinContractGapFillRe    = regexp.MustCompile("gap[- ]?fill|veto")
	joinContractCiteRe       = regexp.MustCompilePOSIX("[A-Za-z0-9_./-]+[.](md|json|jsonl|yaml|yml|txt|csv)(:[0-9]+)?")
)

// joinContractWords are the dispositions an entry may carry.
var joinContractWords = map[string]bool{
	"repaired": true, "escalated": true, "skipped": true, "not-reproduced": true, "operator-ruling": true,
}

type joinContractEsc struct {
	part, entry string
	closed      bool
}

func (e joinContractEsc) name() string { return e.part + " " + e.entry }

type joinContractIDKey struct{ file, part, id string }

// joinContractScan is the state of one scan over the files.
type joinContractScan struct {
	record bool
	key    func(string) bool
	out    joinContractRows

	file, part string

	// the entry being read
	entry       string
	headed      bool // a heading stands above it
	major       bool
	headLine    int
	keyed       bool   // it carries a disposition line
	disp        string // the value's leading letters
	full, shown string // the value's leading letters and hyphens; the value as a refusal quotes it
	edits       bool   // it carries an edit: line
	names       bool   // that names a file
	cite        string // the last file (and line) an edit: line names
	ruling      string
	claim       string
	inClaim     bool
	closes      []string
	supersedes  []string

	escs  []joinContractEsc
	links [][2]int // the earlier escalation, the one that supersedes it
	timed []joinContractRow
	ids   map[joinContractIDKey][]string // the first two entries with this finding id
}

// joinContractCheck reads the files in order. In record mode a closes: line closes earlier escalations of any
// file already read, and supersedes: lines are read; otherwise neither does anything. key says whether a line
// is a disposition line.
func joinContractCheck(files []joinFile, recordMode bool, key func(line string) bool) joinContractRows {
	s := &joinContractScan{record: recordMode, key: key, ids: map[joinContractIDKey][]string{}}
	for _, f := range files {
		s.flush()
		s.file, s.part = f.Name, f.Name
		s.above()
		s.headLine = 0
		var fence mergeReviewFence
		for i, line := range joinFieldLines(f.Data) {
			if fence.Skip(line) {
				s.inClaim = false
				continue
			}
			s.line(line, i+1)
		}
	}
	s.flush()
	s.finish()
	return s.out
}

// above starts the entry that stands above the first heading.
func (s *joinContractScan) above() {
	s.entry, s.headed, s.major = joinContractNoHeading, false, false
}

func (s *joinContractScan) line(line string, nr int) {
	if m := joinContractMarkerRe.FindStringSubmatch(line); m != nil {
		s.flush()
		s.above()
		s.part = m[1]
		return
	}
	if h := joinContractHeadingRe.FindString(line); h != "" {
		s.flush()
		s.entry = strings.Trim(joinContractOneLine(line[len(h):]), " \t`")
		s.headed, s.headLine, s.major = true, nr, joinContractMajorRe.MatchString(line)
		return
	}
	after := joinAfterColon(line)
	switch {
	case joinAllBlank(line):
		s.inClaim = false
	case s.key(line):
		v := strings.TrimLeft(joinStrip(base.LowerASCII(after), "*_`"), base.Blanks)
		s.keyed, s.inClaim = true, false
		s.disp, s.full = joinContractLead(v, false), joinContractLead(v, true)
		s.shown = strings.TrimRight(joinContractOneLine(v), base.Blanks)
	case joinContractEditRe.MatchString(line):
		s.edits, s.inClaim = true, false
		if c := joinContractCiteRe.FindString(after); c != "" {
			s.cite, s.names = c, true
		}
	case joinContractRulingRe.MatchString(line):
		s.ruling = strings.ReplaceAll(strings.Trim(after, " \t*_`\r"), "\t", " ")
		s.inClaim = false
	case joinContractClosesRe.MatchString(line):
		s.closes = append(s.closes, joinContractLink(after))
		s.inClaim = false
	case joinContractSupersedesRe.MatchString(line):
		if s.record {
			s.supersedes = append(s.supersedes, joinContractLink(after))
		}
		s.inClaim = false
	case joinContractClaimRe.MatchString(line):
		s.claim, s.inClaim = base.LowerASCII(line), true
	case joinContractAnyFieldRe.MatchString(line):
		s.inClaim = false
	case s.inClaim:
		s.claim += " " + base.LowerASCII(line)
	}
}

// flush judges the entry just read and starts an empty one.
func (s *joinContractScan) flush() {
	row := joinContractRow{File: s.file, Part: s.part, Entry: s.entry}
	add := func(k joinContractKind, value string) {
		r := row
		r.Kind, r.Value = k, value
		s.out.Rows = append(s.out.Rows, r)
	}
	switch {
	case s.disp != "":
		s.out.Entries++
		if s.names {
			s.out.Edited++
		}
		s.link(add)
		repaired := s.disp == "repaired"
		if (repaired || s.full == "operator-ruling") && s.major &&
			joinContractAsideRe.MatchString(s.claim) && !joinContractHandOffRe.MatchString(s.claim) {
			row.Line = s.headLine
			add(joinContractAside, "")
			row.Line = 0
		}
		if repaired && joinContractGapFillRe.MatchString(s.claim) {
			add(joinContractGapFill, s.cite)
		}
		if !joinContractWords[s.full] {
			add(joinContractBadDisp, s.shown)
		}
		row.ID = joinContractFindingID(s.entry)
		k := joinContractIDKey{s.file, s.part, row.ID}
		if len(s.ids[k]) < 2 {
			s.ids[k] = append(s.ids[k], s.entry)
		}
		if s.full == "operator-ruling" {
			if strings.HasPrefix(s.ruling, "DP-") {
				// Judged once every file is read: another entry with this finding id may still follow.
				r := row
				r.Kind, r.Value = joinContractRuling, s.ruling
				s.timed = append(s.timed, r)
			} else {
				add(joinContractRuling, s.ruling)
			}
		}
	case s.edits:
		add(joinContractNoDisp, "")
	case s.keyed && s.headed:
		add(joinContractBadDisp, s.shown)
	}
	s.keyed, s.disp, s.full, s.shown = false, "", "", ""
	s.edits, s.names, s.cite, s.ruling = false, false, "", ""
	s.claim, s.inClaim, s.closes, s.supersedes = "", false, nil, nil
}

// link applies the entry's closes: and supersedes: lines to the escalations read before it.
func (s *joinContractScan) link(add func(joinContractKind, string)) {
	if s.disp == "repaired" && s.record {
		for _, c := range s.closes {
			for i := range s.escs {
				if s.escs[i].name() == c {
					s.escs[i].closed = true
				}
			}
		}
	}
	if !strings.HasPrefix(s.disp, "escalat") {
		return
	}
	for _, l := range s.supersedes {
		found := false
		for i, e := range s.escs {
			if e.name() == l {
				s.links = append(s.links, [2]int{i, len(s.escs)})
				found = true
			}
		}
		if !found {
			add(joinContractDangling, l)
		}
	}
	s.escs = append(s.escs, joinContractEsc{part: s.part, entry: s.entry})
}

// finish adds the rows that need every file read: the chains, the timed rulings, the escalations.
func (s *joinContractScan) finish() {
	sup := s.chains()
	for _, r := range s.timed {
		if two := s.ids[joinContractIDKey{r.File, r.Part, r.ID}]; len(two) == 2 {
			r.Other = two[0]
			if r.Entry == two[0] {
				r.Other = two[1]
			}
		}
		s.out.Rows = append(s.out.Rows, r)
	}
	for i, e := range s.escs {
		k := joinContractOpen
		if e.closed {
			k = joinContractClosed
		}
		s.out.Rows = append(s.out.Rows, joinContractRow{Kind: k, Part: e.part, Entry: e.entry, Sup: sup[i]})
	}
}

// chains joins the escalations that supersedes: lines link, through any number of links. A chain is named by
// its latest member and stands under its latest open one: every other open member is superseded. sup says
// which escalations those are.
func (s *joinContractScan) chains() (sup map[int]bool) {
	sup = map[int]bool{}
	if len(s.links) == 0 {
		return sup
	}
	root := make([]int, len(s.escs))
	for i := range root {
		root[i] = i
	}
	find := func(x int) int {
		for root[x] != x {
			x = root[x]
		}
		return x
	}
	for _, l := range s.links {
		if a, b := find(l[0]), find(l[1]); a < b {
			root[a] = b
		} else {
			root[b] = a
		}
	}
	members := map[int][]int{}
	latest := map[int]int{} // a chain's latest open member
	for i, e := range s.escs {
		r := find(i)
		members[r] = append(members[r], i)
		if !e.closed {
			latest[r] = i
		}
	}
	for i, e := range s.escs {
		if r := find(i); !e.closed && i != latest[r] {
			sup[i] = true
			s.out.Rows = append(s.out.Rows, joinContractRow{Kind: joinContractSup, Part: e.part, Entry: e.entry})
		}
	}
	for r, e := range s.escs {
		if len(members[r]) < 2 {
			continue
		}
		var others, closed, open []string
		for _, i := range members[r] {
			n := s.escs[i].name()
			if i != r {
				others = append(others, n)
			}
			if s.escs[i].closed {
				closed = append(closed, n)
			} else {
				open = append(open, n)
			}
		}
		s.out.Rows = append(s.out.Rows, joinContractRow{Kind: joinContractChain, Entry: e.name(), Value: strings.Join(others, joinContractSep)})
		if len(closed) > 0 && len(open) > 0 {
			s.out.Rows = append(s.out.Rows, joinContractRow{Kind: joinContractChOpen, Entry: strings.Join(closed, joinContractSep), Value: strings.Join(open, joinContractSep)})
		}
	}
	return sup
}

// joinContractLead is the small letters v opens with, hyphens among them when hyphen is set.
func joinContractLead(v string, hyphen bool) string {
	i := 0
	for i < len(v) && (v[i] >= 'a' && v[i] <= 'z' || hyphen && v[i] == '-') {
		i++
	}
	return v[:i]
}

// joinContractOneLine turns tabs and carriage returns into spaces.
func joinContractOneLine(s string) string {
	return strings.NewReplacer("\t", " ", "\r", " ").Replace(s)
}

// joinContractLink is the `<part> <heading>` a closes: or supersedes: line names.
func joinContractLink(v string) string { return strings.Trim(strings.TrimLeft(v, "*_`"), " \t`") }

// joinContractFindingID is a heading's finding id: the text before its em dash or ` -- ` tail.
func joinContractFindingID(h string) string {
	h, _, _ = strings.Cut(h, " \u2014 ")
	h, _, _ = strings.Cut(h, " -- ")
	return h
}
