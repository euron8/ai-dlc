package round

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// What a look-up shows of a round, read on the merge's and the join's own line rules.

// LookFile is one file of a round: the name its rows carry, and its bytes.
type LookFile struct {
	Name string
	Data []byte
}

// LookEntry is one entry that carries a disposition.
type LookEntry struct {
	File, Part  string // the file read; the shard marker above the entry, or File above the first
	Heading     string
	Line        int    // the heading's line in File, from 1; the marker's, or 1, for an entry above any heading
	Disposition string // the value's leading letters and hyphens; "" for a disposition line with no word
	Source      string
	Closes      []string
	ClosedBy    int // of an escalated entry of a record: the line of the later repaired entry that closes it
}

// Escalated says whether the entry was handed on.
func (e LookEntry) Escalated() bool { return strings.HasPrefix(e.Disposition, "escalat") }

// Repaired says whether the entry was repaired.
func (e LookEntry) Repaired() bool { return e.Disposition == "repaired" }

// LookPart is what one part said of the artifact it edited.
type LookPart struct {
	Name          string
	Before, After string // the first twelve digits of the first digest each line gives; "" for none
	Befores       int    // how many artifact_sha_before lines the part has
}

// LookEntries is every entry of a round's files, in the order read.
type LookEntries struct {
	Entries []LookEntry
	Parts   []LookPart // every part that has an entry or a digest line, in the order first seen
	// OpenFences names each file whose last code fence never closes, with the line that opened it: what
	// stands below it was not read.
	OpenFences []LookOpenFence
}

// LookOpenFence is one such file.
type LookOpenFence struct {
	File string
	Line int
}

var (
	lookEntrySourceRe = joinContractField("source")
	lookEntryBeforeRe = joinContractField("artifact_sha_before")
	lookEntryAfterRe  = joinContractField("artifact_sha_after")
	lookEntryShaRe    = regexp.MustCompile("[0-9a-f]{12}")
)

type lookEntryScan struct {
	out    LookEntries
	record bool
	cur    LookEntry
	keyed  bool
}

func (s *lookEntryScan) part(name string) *LookPart {
	for i := range s.out.Parts {
		if s.out.Parts[i].Name == name {
			return &s.out.Parts[i]
		}
	}
	s.out.Parts = append(s.out.Parts, LookPart{Name: name})
	return &s.out.Parts[len(s.out.Parts)-1]
}

func (s *lookEntryScan) start(part, heading string, line int) {
	if s.keyed {
		s.part(s.cur.Part)
		if s.record && s.cur.Repaired() {
			var names []joinEntryName
			var places []int
			for i, e := range s.out.Entries {
				if e.Escalated() {
					names, places = append(names, joinEntryName{e.Part, e.Heading}), append(places, i)
				}
			}
			for _, c := range s.cur.Closes {
				for _, n := range joinEntryMatch(names, c) {
					// The filter stands after the match: an entry closed before still answers for its name, as in the join.
					if e := &s.out.Entries[places[n]]; e.ClosedBy == 0 {
						e.ClosedBy = s.cur.Line
					}
				}
			}
		}
		s.out.Entries = append(s.out.Entries, s.cur)
	}
	s.keyed = false
	s.cur = LookEntry{File: s.cur.File, Part: part, Heading: heading, Line: line}
}

// LookEntriesOf reads the entries of a round's one record, or of its parts while there is none. Only in a
// record does a `closes:` line close an escalation, and only one that stands above it, as the join has it.
func LookEntriesOf(files []LookFile, isRecord bool) LookEntries {
	s := &lookEntryScan{record: isRecord}
	for _, f := range files {
		s.start("", "", 0)
		s.cur = LookEntry{File: f.Name, Part: f.Name, Heading: joinContractNoHeading, Line: 1}
		var fence mergeReviewFence
		opened := 0
		for i, line := range joinLines(f.Data) {
			was := fence.In()
			if fence.Skip(line) {
				if !was {
					opened = i + 1
				}
				continue
			}
			s.line(line, i+1)
		}
		if fence.In() {
			s.out.OpenFences = append(s.out.OpenFences, LookOpenFence{File: f.Name, Line: opened})
		}
	}
	s.start("", "", 0)
	return s.out
}

func (s *lookEntryScan) line(line string, nr int) {
	if m := joinContractMarkerRe.FindStringSubmatch(line); m != nil {
		s.start(m[1], joinContractNoHeading, nr)
		return
	}
	if h := joinContractHeadingRe.FindString(line); h != "" {
		s.start(s.cur.Part, strings.Trim(joinContractOneLine(line[len(h):]), " \t`"), nr)
		return
	}
	after := joinAfterColon(line)
	switch {
	case JoinDispositionKey(line):
		s.keyed = true
		s.cur.Disposition = joinContractLead(strings.TrimLeft(joinStrip(base.LowerASCII(after), "*_`"), base.Blanks), true)
	case joinContractClosesRe.MatchString(line):
		s.cur.Closes = append(s.cur.Closes, joinContractLink(after))
	case lookEntrySourceRe.MatchString(line):
		s.cur.Source = strings.Trim(after, " \t\r`*_")
	case lookEntryBeforeRe.MatchString(line):
		p := s.part(s.cur.Part)
		if p.Befores++; p.Befores == 1 {
			p.Before = lookEntryShaRe.FindString(after)
		}
	case lookEntryAfterRe.MatchString(line):
		if p := s.part(s.cur.Part); p.After == "" {
			p.After = lookEntryShaRe.FindString(after)
		}
	}
}

// LookMarked is the last line of a shard that is not blank and its number from 1, 0 for a file with none, and
// whether it is the marker a finished seat or a finished repair ends its file in: it opens as one, holds no
// carriage return, and no code fence is open above it.
func LookMarked(data []byte) (line string, nr int, marked bool) {
	var fence mergeReviewFence
	for i, l := range joinLines(data) {
		fence.Skip(l)
		if strings.Trim(l, " \t\r\v\f") != "" {
			line, nr = l, i+1
		}
	}
	if _, ok := record.MergeMarkerLast(data); ok {
		return line, nr, true
	}
	return line, nr, !fence.In() && strings.HasPrefix(line, WaitRepairToken) && !strings.Contains(line, "\r")
}

// LookRepairRound says whether a shard directory's name is a repair round's; any other is a review's.
func LookRepairRound(name string) bool {
	return strings.HasSuffix(name, "-repair") || joinNamePassed(name)
}

// LookRecordNames is what the record of a shard directory of that name is called, the likelier first: the
// merge or the join derives it from the directory's name alone, and so does its reader.
func LookRecordNames(name string) []string {
	own := name + ".md"
	if LookRepairRound(name) {
		return []string{own}
	}
	artifact, pass, refusal := mergeAdvPlaceName(name)
	if artifact == "" {
		return []string{own}
	}
	merged := artifact + "-adversarial-p" + pass + ".md"
	if refusal != "" {
		return []string{merged} // own would be another directory's pass file
	}
	return []string{merged, own}
}

// LookMergeAsk is what a merge's arguments ask for, as far as a caller that reports the round needs it.
type LookMergeAsk struct {
	Dir                 string
	Elicitation, DryRun bool
}

// LookMergeArgs reads an adversarial merge's arguments as the merge does. ok is false when the merge would not
// take them.
func LookMergeArgs(args []string) (ask LookMergeAsk, ok bool) {
	a, usage, refusal := mergeAdvMainParse(args, false)
	return LookMergeAsk{Dir: a.Dir, Elicitation: a.Elicitation, DryRun: a.DryRun}, !usage && refusal == ""
}
