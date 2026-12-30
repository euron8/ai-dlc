package shard

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const (
	// PartCap is the most parts a document is split into.
	PartCap = 8
	// PartMaxSharePct is the largest share of the weighed bytes one part may hold.
	PartMaxSharePct = 50

	partDocRead = 16384 // one context read, in bytes: nothing smaller is worth a cut of its own
)

// PartDocMap is what mapping a document came to: Serial is the reason it is one part, or Rows are its parts;
// neither means that nothing is in scope. Runs are the tables a cut left in more than one part: each is the
// numbers of the parts, from 1.
type PartDocMap struct {
	Serial string
	Rows   []record.PartSectionRow
	Runs   [][]int
}

// Text is what the map verb prints.
func (m PartDocMap) Text() string {
	if m.Serial != "" {
		return partDocSerialLine(m.Serial)
	}
	var b strings.Builder
	for _, r := range m.Rows {
		b.WriteString(r.Line() + "\n")
	}
	return b.String()
}

func partDocSerialLine(reason string) string { return "SERIAL: " + reason + "\n" }

// partDocScope is the lines in scope, in the order the diff gave them; a line named twice counts twice in
// what decides whether the whole file is in scope.
type partDocScope []int

// partDocPartition is the one speller of the section grammar and of the scoped rules. A nil scope maps the
// whole document. When the scoped map is one part, the whole document's map decides: one part too, and that is
// the answer; otherwise the parts in scope are given, however few or large.
func partDocPartition(data []byte, scope *partDocScope) PartDocMap {
	lines := partDocSplit(data)
	if scope == nil {
		return partDocGrammar(lines, nil, false)
	}
	m := partDocGrammar(lines, scope, false)
	if m.Serial == "" {
		return m
	}
	if whole := partDocGrammar(lines, nil, false); whole.Serial != "" {
		return whole
	}
	return partDocGrammar(lines, scope, true)
}

// partDocOffsets is where each line begins, and at the end the document's length. A last line without a
// newline counts.
func partDocOffsets(data []byte) []int {
	off := []int{0}
	for i, c := range data {
		if c == '\n' {
			off = append(off, i+1)
		}
	}
	if off[len(off)-1] != len(data) {
		off = append(off, len(data))
	}
	return off
}

// partDocCount is the number of lines.
func partDocCount(data []byte) int { return len(partDocOffsets(data)) - 1 }

// partDocSlice is the bytes of lines first to last; lines the document does not have are left out.
func partDocSlice(data []byte, first, last int) []byte {
	off := partDocOffsets(data)
	n := len(off) - 1
	if first > n || last < first {
		return nil
	}
	return data[off[first-1]:off[min(last, n)]]
}

// partDocSplit is the document's lines without their newlines, each cut at a NUL byte: the recorded maps
// were made by a reader that sees no further.
func partDocSplit(data []byte) []string {
	off := partDocOffsets(data)
	out := make([]string, 0, len(off)-1)
	for i := 0; i+1 < len(off); i++ {
		l := bytes.TrimSuffix(data[off[i]:off[i+1]], []byte("\n"))
		if z := bytes.IndexByte(l, 0); z >= 0 {
			l = l[:z]
		}
		out = append(out, string(l))
	}
	return out
}

var partDocSeparator = regexp.MustCompile(`^\|[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$`)

// partDocLine is what one line is to the grammar. Inside a fence or a comment a line is nothing.
type partDocLine struct {
	size           int // its bytes, newline included
	table          bool
	separator      bool
	blank          bool
	section, minor bool // a "## " and a "### " heading
}

// partDocClassify reads the lines from the top. Index 0 stands before the first line and is empty.
func partDocClassify(lines []string) []partDocLine {
	out := make([]partDocLine, len(lines)+1)
	fence, comment := "", false
	for i, l := range lines {
		k := &out[i+1]
		k.size = len(l) + 1
		lead := strings.TrimLeft(l, " \t")
		bare := strings.TrimSuffix(l, "\r")
		if fence != "" {
			if partDocRun(lead, fence[0]) >= len(fence) {
				fence = ""
			}
			continue
		}
		if comment {
			comment = !strings.Contains(l, "-->")
			continue
		}
		switch {
		case strings.HasPrefix(lead, "```") || strings.HasPrefix(lead, "~~~"):
			fence = lead[:partDocRun(lead, lead[0])]
		case strings.HasPrefix(lead, "<!--"):
			comment = !strings.Contains(lead[4:], "-->")
		case strings.Trim(bare, " \t") == "":
			k.blank = true
		case strings.HasPrefix(l, "|"):
			k.table, k.separator = true, partDocSeparator.MatchString(bare)
		case strings.HasPrefix(l, "## "):
			k.section = true
		case strings.HasPrefix(l, "### "):
			k.minor = true
		}
	}
	return out
}

// partDocRun is how many times c opens s.
func partDocRun(s string, c byte) int {
	n := 0
	for n < len(s) && s[n] == c {
		n++
	}
	return n
}

// partDocAtom is a run of lines the packer never cuts.
type partDocAtom struct {
	first, last int
	heading     string
	weight      int
	run         int // changes across dropped atoms, so that no part spans them
	table       int // the table cut this is a piece of; 0 for none
}

// partDocGrammar cuts the lines into atoms and packs those into parts. With a scope, a line outside it weighs
// nothing. relax waives the one-part and the largest-share tests.
func partDocGrammar(lines []string, scope *partDocScope, relax bool) PartDocMap {
	n := len(lines)
	ln := partDocClassify(lines)
	scoped := scope != nil
	in := map[int]bool{}
	named := 0
	if scoped {
		named = len(*scope)
		for _, k := range *scope {
			in[k] = true
		}
	}
	weight := make([]int, n+1)
	upTo := make([]int, n+1) // the document's bytes through this line, in scope or not
	total := 0
	for k := 1; k <= n; k++ {
		if !scoped || in[k] {
			weight[k] = ln[k].size
		}
		total += weight[k]
		upTo[k] = upTo[k-1] + ln[k].size
	}
	whole := upTo[n]
	weigh := func(a, z int) (s int) {
		for k := a; k <= z; k++ {
			s += weight[k]
		}
		return s
	}
	if scoped && total == 0 {
		return PartDocMap{}
	}
	atoms := partDocSections(lines, ln, weigh, total)
	if len(atoms) == 0 {
		return PartDocMap{Serial: "no ## heading outside a fence"}
	}
	atoms = partDocCuts(ln, weight, atoms, scoped, total, whole)

	// Keep what is in scope. The run number moves on across a dropped atom.
	kept, run, largest := []partDocAtom(nil), 1, 0
	for _, a := range atoms {
		a.weight = weigh(a.first, a.last)
		if scoped && a.weight == 0 {
			if len(kept) > 0 && kept[len(kept)-1].run == run {
				run++
			}
			continue
		}
		a.run = run
		kept = append(kept, a)
		largest = max(largest, a.weight)
	}
	if kept[len(kept)-1].run > PartCap { // more gaps than parts allowed: bridge them
		for i := range kept {
			kept[i].run = 1
		}
	}

	// The span cap, for a file only partly in scope: how much of the document one part may reach over. It
	// starts at a PartCap-th and grows by a quarter until the parts fit.
	span := 0
	if scoped && named < n {
		span = max(whole/PartCap+1, partDocRead)
		for g := 0; g < 60 && len(partDocPack(kept, total, span, upTo)) > PartCap; g++ {
			span = int(float64(span)*1.25) + 1
		}
	}
	target := max((total+PartCap-1)/PartCap, largest)
	if len(partDocPack(kept, target, span, upTo)) > PartCap {
		lo, hi := target, total
		for hi-lo > 1 {
			if mid := (lo + hi) / 2; len(partDocPack(kept, mid, span, upTo)) > PartCap {
				lo = mid
			} else {
				hi = mid
			}
		}
		target = hi
	}
	parts := partDocPack(kept, target, span, upTo)

	big := parts[0]
	for _, p := range parts[1:] {
		if p.weight > big.weight {
			big = p
		}
	}
	if len(parts) < 2 && !relax {
		return PartDocMap{Serial: "one part"}
	}
	if big.weight*100 > total*PartMaxSharePct && !relax {
		why := "no-boundary"
		for k := big.first; k <= big.last; k++ {
			if weight[k]*100 > total*PartMaxSharePct {
				why = "single-line"
			}
		}
		of := "document"
		if scoped {
			of = "in-scope bytes"
		}
		pct := big.weight * 100 / total
		return PartDocMap{Serial: fmt.Sprintf("largest part is %d%% of the %s (lines %d-%d, %d%%, %s)", pct, of, big.first, big.last, pct, why)}
	}
	return PartDocMap{Rows: partDocRows(parts), Runs: partDocRuns(kept, parts)}
}

// partDocSections is the atoms at the "## " headings, the first with what stands above it. One over half the
// weighed bytes is cut at its own "### " headings.
func partDocSections(lines []string, ln []partDocLine, weigh func(a, z int) int, total int) (atoms []partDocAtom) {
	var at []int
	for k := range ln {
		if ln[k].section {
			at = append(at, k)
		}
	}
	for i, h := range at {
		a, z := h, len(ln)-1
		if i == 0 {
			a = 1
		}
		if i+1 < len(at) {
			z = at[i+1] - 1
		}
		cur := partDocAtom{first: a, last: z, heading: lines[h-1]}
		if weigh(a, z)*2 > total {
			for k := h + 1; k <= z; k++ {
				if ln[k].minor {
					cur.last = k - 1
					atoms = append(atoms, cur)
					cur = partDocAtom{first: k, last: z, heading: lines[k-1]}
				}
			}
		}
		atoms = append(atoms, cur)
	}
	return atoms
}

// partDocCuts cuts the atoms that are still too large: between table rows below a separator row; with a
// scope, a long atom partly out of scope at its blank lines; without one, a long atom that has neither a
// table row nor a "### " heading at its blank lines.
func partDocCuts(ln []partDocLine, weight []int, atoms []partDocAtom, scoped bool, total, whole int) (out []partDocAtom) {
	below := make([]bool, len(ln)) // this table row's unbroken run holds a separator row at or above it
	sections := 0
	for k := 1; k < len(ln); k++ {
		below[k] = ln[k].table && (below[k-1] || ln[k].separator)
		if ln[k].section {
			sections++
		}
	}
	for i, a := range atoms {
		first, from := a.first, len(out)
		cut := func(k int) { // a piece ends before line k
			out = append(out, partDocAtom{first: first, last: k - 1, heading: a.heading})
			first = k
		}
		weighed, size, outside, structured := 0, 0, false, false
		for k := a.first; k <= a.last; k++ {
			weighed += weight[k]
			size += ln[k].size
			outside = outside || weight[k] == 0
			structured = structured || ln[k].table || ln[k].minor
		}
		if weighed*100 > total*PartMaxSharePct {
			for k := a.first + 2; k <= a.last; k++ {
				if ln[k].table && ln[k-1].table && ln[k-2].table && below[k-1] {
					cut(k)
				}
			}
		}
		if scoped && len(out) == from && outside && size*PartCap > whole && size > partDocRead {
			for k := a.first + 1; k <= a.last; k++ {
				if ln[k-1].blank && !ln[k].blank {
					r := k // the blank lines open the piece after them
					for r-1 > first && ln[r-1].blank {
						r--
					}
					if r > first {
						cut(r)
					}
				}
			}
		}
		if !scoped && sections > 1 && len(out) == from && !structured && weighed > partDocRead &&
			weighed*100 > total*(PartMaxSharePct*2/3) {
			for k := a.first + 1; k <= a.last; k++ {
				if ln[k-1].blank && !ln[k].blank && k > first {
					cut(k)
				}
			}
		}
		cut(a.last + 1)
		if len(out) > from+1 {
			for j := from; j < len(out); j++ {
				out[j].table = i + 1
			}
		}
	}
	return out
}

// partDocPack joins consecutive atoms into parts of at most target weight, never across a run's end and, with
// a span, never reaching over more of the document than that.
func partDocPack(atoms []partDocAtom, target, span int, upTo []int) (parts []partDocAtom) {
	for i, a := range atoms {
		if i > 0 {
			p := &parts[len(parts)-1]
			full := p.weight > 0 && p.weight+a.weight > target
			wide := span > 0 && p.weight > 0 && upTo[a.last]-upTo[p.first-1] > span
			if !full && !wide && a.run == atoms[i-1].run {
				p.last = a.last
				p.weight += a.weight
				continue
			}
		}
		parts = append(parts, a)
	}
	return parts
}

func partDocRows(parts []partDocAtom) (rows []record.PartSectionRow) {
	for i, p := range parts {
		h := strings.ReplaceAll(strings.TrimSuffix(p.heading, "\r"), "\t", " ")
		rows = append(rows, record.PartSectionRow{Ordinal: partDocOrdinal(i+1, len(parts)), First: p.first, Last: p.last, Heading: h})
	}
	return rows
}

// partDocOrdinal is i, zero-padded to the width of n.
func partDocOrdinal(i, n int) string { return fmt.Sprintf("%0*d", len(strconv.Itoa(n)), i) }

// partDocRuns is, for each atom that was cut, the parts its pieces landed in, where that is two or more.
func partDocRuns(atoms, parts []partDocAtom) (runs [][]int) {
	at, last := map[int]int{}, 0
	p := 0
	for _, a := range atoms {
		for a.first > parts[p].last {
			p++
		}
		if a.table == 0 {
			continue
		}
		if a.table != last {
			last = a.table
			at[last] = len(runs)
			runs = append(runs, nil)
		}
		r := &runs[at[last]]
		if len(*r) == 0 || (*r)[len(*r)-1] != p+1 {
			*r = append(*r, p+1)
		}
	}
	kept := runs[:0]
	for _, r := range runs {
		if len(r) > 1 {
			kept = append(kept, r)
		}
	}
	return kept
}

// partDocHunks reads the new-file side of every hunk header of a diff with no context: the changed lines, and
// for a hunk that only deletes the line it follows (line 1 at the top of the file).
func partDocHunks(diff []byte) partDocScope {
	scope := partDocScope{}
	for _, l := range strings.Split(string(diff), "\n") {
		if !strings.HasPrefix(l, "@@ ") {
			continue
		}
		f := base.FieldsAwk(l)
		if len(f) < 3 {
			continue
		}
		at, size, has := strings.Cut(strings.TrimPrefix(f[2], "+"), ",")
		c, _ := strconv.Atoi(at)
		d := 1
		if has {
			d, _ = strconv.Atoi(size)
		}
		if d == 0 {
			scope = append(scope, max(c, 1))
		}
		for i := c; i < c+d; i++ {
			scope = append(scope, i)
		}
	}
	return scope
}

// partDocEvery is every line of a document with n lines.
func partDocEvery(n int) partDocScope {
	s := make(partDocScope, n)
	for i := range s {
		s[i] = i + 1
	}
	return s
}

// partDocTiles is the split's rows in line order: the parts, and a gap for each range between them, before the
// first and after the last.
func partDocTiles(data []byte, rows []record.PartSectionRow) (tiles []record.PartSectionTile) {
	next := 1
	gap := func(last int) {
		if next <= last {
			tiles = append(tiles, record.PartSectionTile{Gap: true, SHA256: partDocSHA(partDocSlice(data, next, last)),
				PartSectionRow: record.PartSectionRow{First: next, Last: last}})
		}
	}
	for _, r := range rows {
		gap(r.First - 1)
		tiles = append(tiles, record.PartSectionTile{PartSectionRow: r})
		next = r.Last + 1
	}
	gap(partDocCount(data))
	return tiles
}

// PartDocDigests is a document's parts by hash. Runs are printed after the parts: `run:<o>,<o>,...`, a cut
// table whose pieces landed in two or more parts.
type PartDocDigests struct {
	Serial string
	Parts  []PartDocDigest
	Runs   []string
}

// PartDocDigest is one part: its ordinal as the map gives it and the hash of its lines, the hash of the
// section copy a split would write.
type PartDocDigest struct{ Ordinal, SHA256 string }

// Text is the digests a line each, or the SERIAL line.
func (d PartDocDigests) Text() string {
	if d.Serial != "" {
		return partDocSerialLine(d.Serial)
	}
	var b strings.Builder
	for _, p := range d.Parts {
		b.WriteString(p.Ordinal + "=" + p.SHA256 + "\n")
	}
	for _, r := range d.Runs {
		b.WriteString(r + "\n")
	}
	return b.String()
}

// partDocRunLine is a run's line, the numbers unpadded.
func partDocRunLine(run []int) string {
	s := make([]string, len(run))
	for i, o := range run {
		s[i] = strconv.Itoa(o)
	}
	return "run:" + strings.Join(s, ",")
}

// partDocJoinRuns turns one file's runs, numbered in that file's own map, into the numbers of rows, which name
// the same line ranges of the file. A run with a part no row names is left out.
func partDocJoinRuns(m PartDocMap, file string, rows []record.PartSubjectRow) (out []string) {
	type span struct{ first, last int }
	global := map[span]int{}
	for _, r := range rows {
		if n, err := strconv.Atoi(r.Ordinal); err == nil && r.File == file {
			global[span{r.First, r.Last}] = n
		}
	}
	for _, run := range m.Runs {
		joined := make([]int, 0, len(run))
		for _, o := range run {
			if g, ok := global[span{m.Rows[o-1].First, m.Rows[o-1].Last}]; ok {
				joined = append(joined, g)
			}
		}
		if len(joined) == len(run) {
			out = append(out, partDocRunLine(joined))
		}
	}
	return out
}

// partDocCheckRow says what is wrong with a row to hash; "" for nothing.
func partDocCheckRow(r record.PartSubjectRow) string {
	switch {
	case !record.PartDigits(r.Ordinal):
		return fmt.Sprintf("row ordinal '%s' is not a number", r.Ordinal)
	case r.First < 1 || r.Last < r.First-1:
		return fmt.Sprintf("row %s: lines '%d'-'%d' are not a range", r.Ordinal, r.First, r.Last)
	}
	return ""
}
