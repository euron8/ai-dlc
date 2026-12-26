package round

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The decisions of arm P1J: every CRITICAL and MAJOR of the pass that opened a carry-over series is answered on a
// repair record of that pass.

// convP1JSeries says whether a series is a carry-over evaluation's.
func convP1JSeries(stem string) bool { return stem == "coe" || stem == "carry-over-evaluation" }

// convP1JOpening reads the opening pass's number off the series' first file; ok is false when that file is not a
// pass of the series.
func convP1JOpening(first, stem string) (s convJ3Subject, ok bool) {
	s, ok = convJ3SubjectOf(first)
	return s, ok && s.Stem == stem
}

// convP1JDeclared is how many CRITICALs or MAJORs a pass declares: the larger of its header's count and the count
// the run settled on.
func convP1JDeclared(header, settled string) int {
	return max(convJ3Count(header), convJ3Count(settled))
}

// convP1JRecord is one repair record of the opening pass, and how many lines each part's own file has. A part
// whose file is not there has no row.
type convP1JRecord struct {
	Rec   record.ConvRepairRecord
	Parts map[int]int // by shard marker, from 1
}

// convP1JPart is the shard file whose part of a joined record a triple stands in, when that part answers for the
// document of the record's header; "" otherwise. The part must be of a record a parallel repair was joined into:
// its header stands above every marker and ends at the sha its assembly line names. The last part ends where its
// own file does; what follows it is nobody's part.
func convP1JPart(rec convP1JRecord, i int) string {
	t, h := rec.Rec.Triples[i], rec.Rec.Header
	if h == 0 || t.Shard == 0 || rec.Rec.Assembled == "" {
		return ""
	}
	header, shard := rec.Rec.Triples[h-1], rec.Rec.Shards[t.Shard-1]
	lines, there := rec.Parts[t.Shard]
	switch {
	case header.After != rec.Rec.Assembled || t.Artifact == "" || t.Artifact != header.Artifact || !there:
		return ""
	case t.Shard == len(rec.Rec.Shards) && t.Line > shard.Line+lines:
		return ""
	}
	return convJ3ShardName(shard.Name)
}

// convP1JPartFile says whether a shard marker's name is a file's own name.
func convP1JPartFile(name string) bool { return name != "" && !strings.Contains(name, "/") }

// convP1JTokens lists the source tokens the records of the opening pass answer: those of every escalated entry,
// and those of the repaired entries under a linked triple.
//
// A triple that moved its file is linked when it starts from a sha the pass notarized or from the sha another
// linked one ended at, in either record and in any order. One that kept its bytes is linked when they are bytes a
// linked repair of the same artifact produced. A part of a joined record that kept the bytes its linked header
// started from is linked too, for the findings of its own shard file alone.
func convP1JTokens(records []convP1JRecord, notarized map[string]bool) []string {
	type triple struct {
		convJ3Bytes
		Artifact, Part  string
		Header          int // the header's place in the list, for a part
		Linked, OwnOnly bool
	}
	var all []*triple
	first := make([]int, len(records))
	for n, rec := range records {
		first[n] = len(all)
		for i, t := range rec.Rec.Triples {
			x := &triple{convJ3Bytes: convJ3BytesOf(t), Artifact: t.Artifact, Part: convP1JPart(rec, i), Header: first[n] + rec.Rec.Header - 1}
			all = append(all, x)
		}
	}
	reached, produced, made := map[string]bool{}, map[string]bool{}, map[[2]string]bool{}
	for s := range notarized {
		reached[s] = true
	}
	for again := true; again; {
		again = false
		for _, t := range all {
			if t.Linked || !t.Moved || !convP1JAny(t.Before, func(s string) bool { return reached[s] }) {
				continue
			}
			t.Linked, again = true, true
			for _, s := range t.After {
				if !reached[s] || produced[s] {
					produced[s], made[[2]string{s, t.Artifact}] = true, true
				}
				reached[s] = true
			}
		}
	}
	for _, t := range all {
		if t.Kept && t.Artifact != "" && convP1JAny(t.Before, func(s string) bool { return made[[2]string{s, t.Artifact}] }) {
			t.Linked = true
		}
	}
	for n, rec := range records {
		for i, own := range rec.Rec.Triples {
			t := all[first[n]+i]
			if t.Linked || t.Part == "" || own.Before != own.After {
				continue
			}
			if all[t.Header].Linked && own.Before == rec.Rec.Triples[rec.Rec.Header-1].Before {
				t.Linked, t.OwnOnly = true, true
			}
		}
	}
	var out []string
	for n, rec := range records {
		out = append(out, convJ3Sources(rec.Rec, "escalated", func(record.ConvRepairEntry) bool { return true })...)
		for _, e := range rec.Rec.Entries {
			if e.Triple == 0 || base.LowerASCII(e.Disposition) != "repaired" {
				continue
			}
			t := all[first[n]+e.Triple-1]
			if !t.Linked {
				continue
			}
			for _, token := range record.ConvRepairTokens(e.Source) {
				if !t.OwnOnly || convP1JTokenShard(token) == t.Part {
					out = append(out, token)
				}
			}
		}
	}
	return out
}

func convP1JAny(shas []string, is func(string) bool) bool {
	for _, s := range shas {
		if is(s) {
			return true
		}
	}
	return false
}

// convP1JTokenShard is the shard file a token names.
func convP1JTokenShard(token string) string {
	file, _, _ := strings.Cut(token, "#")
	return convJ3ShardName(convBase(file))
}

// convP1JOpen lists the keys no record answers.
func convP1JOpen(keys []string, answered map[string]bool) (open []string) {
	for _, k := range keys {
		if !answered[k] {
			open = append(open, k)
		}
	}
	return open
}
