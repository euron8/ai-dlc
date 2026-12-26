package round

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// The repair-introduced class. A MAJOR of a pass is repair-introduced when the repair between the pass before
// it and this one wrote every span the finding quotes. It is computed from the bytes the two passes reviewed,
// never taken from the finding, and a finding that cannot be joined blocks.

// The states of a derivation.
const (
	mergeAdvRepairFirst   = "first"   // no pass before this one: nothing to join
	mergeAdvRepairDerived = "derived" // the classes were computed
	mergeAdvRepairPending = "pending" // the bytes to join are not all there: every MAJOR is unjoinable
)

// The two measures of how much of an artifact a repair rewrote, and the ceiling, in percent, of each. A pass
// whose header names no measure was taken by lines.
const (
	mergeAdvRepairWords   = "words"
	mergeAdvRepairLines   = "lines"
	mergeAdvRepairWordPct = 15
	mergeAdvRepairLinePct = 25
)

// mergeAdvRepairMinQuote is the shortest span, in bytes, a quote may give.
const mergeAdvRepairMinQuote = 20

// mergeAdvRepairMeasure is the measure a stored pass's counts were taken under.
func mergeAdvRepairMeasure(pass []byte) string {
	if mergeAdvDeriveHeader(pass, "repair_share_measure") == mergeAdvRepairWords {
		return mergeAdvRepairWords
	}
	return mergeAdvRepairLines
}

func mergeAdvRepairCeiling(measure string) int64 {
	if measure == mergeAdvRepairWords {
		return mergeAdvRepairWordPct
	}
	return mergeAdvRepairLinePct
}

// mergeAdvRepairPairs is mergeAdvDerivePairs for an artifact_sha value that may also be one bare sha, which
// is a document's: its stem is `-`.
func mergeAdvRepairPairs(value string) []mergeAdvDerivePair {
	if v := strings.Trim(value, " "); mergeAdvDeriveSha.MatchString(base.LowerASCII(v)) {
		return []mergeAdvDerivePair{{"-", base.LowerASCII(v)}}
	}
	return mergeAdvDerivePairs(value)
}

// mergeAdvRepairText is one stem of one pass and the lines of the bytes it stood for.
type mergeAdvRepairText struct {
	Stem  string
	Lines []string
}

// mergeAdvRepairIn is what the derivation reads.
type mergeAdvRepairIn struct {
	Pass    MergeAdvParsed // the merged body read by MergeAdvFindings
	Name    string         // the pass file's own name: the key of a finding that stands under no shard heading
	Measure string
	First   bool                 // no pass before this one
	Missing []string             // what the join lacks, each as it is said; any at all makes the pass pending
	Now     []mergeAdvRepairText // this pass's stems, in its artifact_sha's order
	Before  []mergeAdvRepairText // the pass before's
}

// mergeAdvRepairOut is the derivation's answer.
type mergeAdvRepairOut struct {
	State      string   // mergeAdvRepairFirst, mergeAdvRepairDerived or mergeAdvRepairPending
	Why        string   // with pending: every thing that is missing
	Introduced int      // the MAJORs the repair introduced
	Unjoined   int      // the MAJORs that could not be joined
	Unquoted   int      // the CRITICALs and MAJORs that carry no quote line
	Keys       []string // the keys of the introduced ones, `<shard file>#<id>`
	Over       string   // the stems over the ceiling with their shares, "" for none
	CeilingPct int64    // the ceiling of the measure
	SnapsOnly  bool     // pending, and only because bytes are gone: the pass's records themselves were read
	Rows       []string // `H` one per stem, `C` the stems over the ceiling, `F` one per CRITICAL and MAJOR
}

// mergeAdvRepairWordShare is how many bytes of the words of now are not among the words of before, each word
// of before used once, and how many bytes of words now has.
func mergeAdvRepairWordShare(now, before []string) (changed, total int64) {
	have := map[string]int{}
	for _, l := range before {
		for _, t := range base.FieldsBlank(l) {
			have[t]++
		}
	}
	for _, l := range now {
		for _, t := range base.FieldsBlank(l) {
			total += int64(len(t))
			if have[t] > 0 {
				have[t]--
			} else {
				changed += int64(len(t))
			}
		}
	}
	return changed, total
}

// mergeAdvRepairShare prints a share in percent, cut to one decimal.
func mergeAdvRepairShare(changed, total int64) string {
	if total <= 0 {
		return "0%"
	}
	t := changed * 1000 / total
	s := strconv.FormatInt(t/10, 10)
	if t%10 != 0 {
		s += "." + strconv.FormatInt(t%10, 10)
	}
	return s + "%"
}

// mergeAdvRepairSide is one pass's stems by name. A stem listed twice reads as its last text.
type mergeAdvRepairSide struct {
	order []string            // for this pass every listing, for the one before each stem once
	lines map[string][]string // by stem
}

// mergeAdvRepairShares measures each stem against the pass before, and against the story it was renamed from.
// over lists the stems over the ceiling.
func mergeAdvRepairShares(measure string, now, before mergeAdvRepairSide, count map[string]map[string]int) (rows, over []string) {
	pct := mergeAdvRepairCeiling(measure)
	add := func(stem string, changed, total int64, held bool) {
		rows = append(rows, fmt.Sprintf("H\t%s\t%s\t%d\t%d", stem, mergeAdvRepairShare(changed, total), changed, total))
		if held && total > 0 && changed*100 > total*pct {
			over = append(over, stem+"="+mergeAdvRepairShare(changed, total))
		}
	}
	bytesOf := func(lines []string) (n int64) {
		for _, l := range lines {
			n += int64(len(l)) + 1
		}
		return n
	}
	for _, stem := range now.order {
		old, known := before.lines[stem]
		if measure == mergeAdvRepairWords {
			changed, total := mergeAdvRepairWordShare(now.lines[stem], old)
			add(stem, changed, total, known)
			continue
		}
		var changed int64
		left := count[stem]
		for _, l := range now.lines[stem] {
			if left[l] > 0 {
				left[l]--
			} else {
				changed += int64(len(l)) + 1
			}
		}
		add(stem, changed, bytesOf(now.lines[stem]), known)
	}
	// A renamed story: a stem new in this pass is held to the stem it shares the most lines with among those
	// this pass dropped, when they share at least a fifth of its bytes.
	used := map[string]bool{}
	for _, stem := range now.order {
		if _, known := before.lines[stem]; known {
			continue
		}
		total := bytesOf(now.lines[stem])
		from, shared := "", int64(0)
		for _, old := range before.order {
			if _, kept := now.lines[old]; kept || used[old] {
				continue
			}
			taken, n := map[string]int{}, int64(0)
			for _, l := range now.lines[stem] {
				if taken[l]++; taken[l] <= count[old][l] {
					n += int64(len(l)) + 1
				}
			}
			if n > shared {
				from, shared = old, n
			}
		}
		if from == "" || total == 0 || shared*5 < total {
			continue
		}
		used[from] = true
		changed := total - shared
		if measure == mergeAdvRepairWords {
			if changed, total = mergeAdvRepairWordShare(now.lines[stem], before.lines[from]); total == 0 {
				continue
			}
		}
		add(stem, changed, total, true)
	}
	return rows, over
}

// mergeAdvRepairOccurs counts the places a span stands in within lines, overlapping ones too, up to most.
func mergeAdvRepairOccurs(lines []string, span string, most int) int {
	n := 0
	for _, l := range lines {
		for {
			i := strings.Index(l, span)
			if i < 0 {
				break
			}
			if n++; n >= most {
				return n
			}
			l = l[i+1:]
		}
	}
	return n
}

// The class of one finding.
const (
	mergeAdvRepairNew  = "NEW" // the repair wrote every span it quotes
	mergeAdvRepairOld  = "OLD" // a span it quotes was there before
	mergeAdvRepairUnj  = "UNJ" // it cannot be joined
	mergeAdvRepairNone = "FIRST"
)

// mergeAdvRepairClass classes one finding by its quotes, in their order: the first quote that cannot be
// joined decides, whatever the ones before it said.
func mergeAdvRepairClass(quotes []string, now, before mergeAdvRepairSide) (class, why string) {
	document := len(now.order) == 1 && now.order[0] == "-"
	class = mergeAdvRepairNew
	for i, v := range quotes {
		quote := "quote " + strconv.Itoa(i+1)
		stem, span := "-", v
		if !document {
			p := strings.IndexByte(v, ':')
			if p < 1 {
				return mergeAdvRepairUnj, quote + " names no <stem>:"
			}
			stem, span = v[:p], strings.TrimPrefix(v[p+1:], " ")
		}
		lines, known := now.lines[stem]
		if !known {
			return mergeAdvRepairUnj, quote + " stem " + stem + " is not in artifact_sha"
		}
		if len(span) < mergeAdvRepairMinQuote {
			return mergeAdvRepairUnj, quote + " is under 20 bytes"
		}
		switch mergeAdvRepairOccurs(lines, span, 2) {
		case 0:
			return mergeAdvRepairUnj, quote + " occurs 0 times in this pass"
		case 1:
		default:
			return mergeAdvRepairUnj, quote + " occurs more than once in this pass"
		}
		if old, known := before.lines[stem]; known {
			if mergeAdvRepairOccurs(old, span, 1) > 0 {
				class = mergeAdvRepairOld
				why += " " + quote + " predates the repair;"
			}
			continue
		}
		for _, o := range before.order {
			if mergeAdvRepairOccurs(before.lines[o], span, 1) > 0 {
				class = mergeAdvRepairOld
				why += " " + quote + " predates the repair (in " + o + ");"
				break
			}
		}
	}
	if class == mergeAdvRepairNew {
		why = "every quote written by the repair"
	}
	return class, why
}

// mergeAdvRepairKey is the key a finding is counted under: the shard file it stands under, and its id or,
// without one, its line.
func mergeAdvRepairKey(name string, p MergeAdvParsed, f MergeAdvFinding) string {
	for _, s := range p.Shards {
		if s.Line < f.Line {
			name = s.File
		}
	}
	if f.ID == "" {
		return name + ":" + strconv.Itoa(f.Line)
	}
	return name + "#" + f.ID
}

// mergeAdvRepairDecide derives the class of every CRITICAL and MAJOR of a pass and the counts of its MAJORs.
func mergeAdvRepairDecide(in mergeAdvRepairIn) mergeAdvRepairOut {
	out := mergeAdvRepairOut{State: mergeAdvRepairDerived, CeilingPct: mergeAdvRepairCeiling(in.Measure)}
	switch {
	case in.First:
		out.State = mergeAdvRepairFirst
	case len(in.Missing) > 0:
		out.State, out.Why = mergeAdvRepairPending, strings.Join(in.Missing, " ")
	}
	now, before := mergeAdvRepairSide{lines: map[string][]string{}}, mergeAdvRepairSide{lines: map[string][]string{}}
	count := map[string]map[string]int{}
	if out.State == mergeAdvRepairDerived {
		for _, t := range in.Now {
			now.order = append(now.order, t.Stem)
			now.lines[t.Stem] = t.Lines
		}
		for _, t := range in.Before {
			if count[t.Stem] == nil {
				before.order = append(before.order, t.Stem)
				count[t.Stem] = map[string]int{}
			}
			before.lines[t.Stem] = t.Lines
			for _, l := range t.Lines {
				count[t.Stem][l]++
			}
		}
		rows, over := mergeAdvRepairShares(in.Measure, now, before, count)
		out.Rows, out.Over = rows, strings.Join(over, " ")
		if out.Over != "" {
			out.Rows = append(out.Rows, "C\t"+out.Over)
		}
	}
	for _, f := range in.Pass.Findings {
		if f.Severity != "CRITICAL" && f.Severity != "MAJOR" {
			continue
		}
		key := mergeAdvRepairKey(in.Name, in.Pass, f)
		if len(f.Quotes) == 0 {
			out.Unquoted++
		}
		class, why := mergeAdvRepairUnj, ""
		switch {
		case out.State == mergeAdvRepairFirst:
			out.Rows = append(out.Rows, "F\t"+key+"\t"+f.Severity+"\t"+mergeAdvRepairNone+"\tno predecessor")
			continue
		case out.State == mergeAdvRepairPending:
			why = "a snapshot is absent"
		case out.Over != "":
			why = fmt.Sprintf("the %d%% rewrite ceiling", out.CeilingPct)
		case len(f.Quotes) == 0:
			why = "no quote line"
		case f.ID == "":
			why = "no finding id"
		default:
			class, why = mergeAdvRepairClass(f.Quotes, now, before)
		}
		out.Rows = append(out.Rows, "F\t"+key+"\t"+f.Severity+"\t"+class+"\t"+why)
		if f.Severity != "MAJOR" {
			continue
		}
		switch class {
		case mergeAdvRepairUnj:
			out.Unjoined++
		case mergeAdvRepairNew:
			out.Introduced++
			out.Keys = append(out.Keys, key)
		}
	}
	return out
}

// mergeAdvRepairNotes is what the merge says on its standard error about a derivation. stood: the counts of
// the pass already on disk stand in place of a pending one's.
func mergeAdvRepairNotes(o mergeAdvRepairOut, stood bool) (notes []string) {
	if o.State == mergeAdvRepairPending && !stood {
		notes = append(notes, "NOTE: every MAJOR of this pass is unjoinable: "+o.Why)
	}
	if o.Over != "" {
		notes = append(notes, fmt.Sprintf("NOTE: every MAJOR of this pass counts blocking: the repair rewrote more than %d%% of %s", o.CeilingPct, o.Over))
	}
	if o.Unquoted > 0 && o.State != mergeAdvRepairFirst {
		notes = append(notes, fmt.Sprintf("NOTE: %d CRITICAL/MAJOR finding(s) carry no quote: line; each is unjoinable and blocks", o.Unquoted))
	}
	return notes
}
