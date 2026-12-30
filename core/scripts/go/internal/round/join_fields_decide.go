package round

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The labelled lines of a repair record: the disposition key, a field's value, and the two lines a remediator
// states under its sha triple, `advisor:` and `derivations:`.

var (
	joinFieldKeyRE      = regexp.MustCompile("^([[:space:]-]*[*_`]*disposition|[[:space:]]*-[[:space:]]*[*_`]*[Dd][Ii][Ss][Pp][Oo][Ss][Ii][Tt][Ii][Oo][Nn])[*_`]*:")
	joinFieldEditRE     = joinFieldLabel("edit")
	joinFieldArtifactRE = joinFieldLabel("artifact")
	joinFieldAdvisorRE  = joinFieldLabel("advisor")
	joinFieldDerivRE    = joinFieldLabel("derivations")
	joinFieldSourceRE   = joinFieldLabel("source")
	joinFieldHeadingRE  = regexp.MustCompile(`^#+[ \t]`)
	joinFieldHashesRE   = regexp.MustCompile(`^#+[ \t]+`)
	joinFieldInsertedRE = regexp.MustCompile(`^n/a[ \t]*\((insertion|deletion)\)`)
	joinFieldShardRE    = regexp.MustCompile(`^<!-- shard: ([^ ]+) -->[ \t]*$`)
	joinFieldSealRE     = regexp.MustCompile(` sha=[0-9a-f]{64} findings=[0-9]+$`)

	joinFieldCalledRE   = joinFieldWords("called|unavailable")
	joinFieldNotRE      = joinFieldWords("not replayed")
	joinFieldReplayedRE = joinFieldWords("replayed [0-9]+")
	joinFieldDeferredRE = joinFieldWords("deferred to the join")
	joinFieldNoneRE     = joinFieldWords("n/a|none")
)

// joinFieldLabel matches a line that opens with a small-letter label, in a list item or not, with emphasis or not.
func joinFieldLabel(name string) *regexp.Regexp {
	return regexp.MustCompile("^[[:space:]-]*[*_`]*" + name + "[*_`]*:")
}

// joinFieldWords matches a value led by one of the keywords (alternatives split by `|`, `[0-9]+` for a number):
// after it the value ends, or a trailer opens with `(`, `;`, `,` or `--`.
func joinFieldWords(words string) *regexp.Regexp {
	return regexp.MustCompile("^(" + words + ")[ \t]*($|[(;,]|--)")
}

// joinFieldLines splits a record into lines; a line ends at a zero byte.
func joinFieldLines(data []byte) []string {
	lines := joinLines(data)
	for i, l := range lines {
		if z := strings.IndexByte(l, 0); z >= 0 {
			lines[i] = l[:z]
		}
	}
	return lines
}

// JoinDispositionKey says whether a line is a disposition line: the label in small letters, or in any letter
// case on a list item. A capitalised label that opens its line with no list mark is a summary, not a key.
func JoinDispositionKey(line string) bool { return joinFieldKeyRE.MatchString(line) }

// joinFieldVal is a labelled line's value: the text after the first colon less emphasis marks, backticks and
// carriage returns, in small letters, with no blank at either end.
func joinFieldVal(line string) string {
	return base.TrimBlank(base.LowerASCII(joinStrip(joinAfterColon(line), "*_`\r")))
}

// joinFieldKw says whether a value is led by one of the keywords; words is what joinFieldWords takes.
func joinFieldKw(v, words string) bool { return joinFieldWords(words).MatchString(v) }

// joinFieldNoedit says whether an `edit:` value names no write: `n/a` or `none`, but never `n/a (insertion)` or
// `n/a (deletion)`, which name text put in or taken out.
func joinFieldNoedit(v string) bool {
	return joinFieldNoneRE.MatchString(v) && !joinFieldInsertedRE.MatchString(v)
}

// joinFieldLead is a value's leading run of small letters and hyphens.
func joinFieldLead(v string) string {
	i := 0
	for i < len(v) && (v[i] >= 'a' && v[i] <= 'z' || v[i] == '-') {
		i++
	}
	return v[:i]
}

// What a check-field finding is about.
const (
	JoinChecksNoAdvisor     = "no-advisor"
	JoinChecksNoDerivations = "no-derivations"
	JoinChecksValue         = "value"        // a value outside the grammar
	JoinChecksNotReplayed   = "not-replayed" // `derivations: not replayed`
	JoinChecksNoTriple      = "no-triple"    // a serial block with no sha triple of its own
)

// JoinChecksRow is one finding: Text says what is wrong and, in a joined record, in which block.
type JoinChecksRow struct{ Kind, Text string }

// JoinChecks is what JoinChecksField read.
type JoinChecks struct {
	Findings []JoinChecksRow
	// NotReplayed holds the line numbers of the `not replayed` values in the judged segment: a whole part, or
	// the block a record's last terminator closes. Replayed says that segment states `replayed <n>`, and then
	// First and Last are its line range.
	NotReplayed []int
	Replayed    bool
	First, Last int
	// Edits holds one value per `edit:` line that names a write under an entry not dispositioned escalated, and
	// `(no edit: line)` per repaired or operator-ruling entry with none. An empty value counts.
	Edits []string
}

// Refusals is one refusal text per finding; name is the file as the text prints it.
func (c JoinChecks) Refusals(name string) []string {
	var out []string
	for _, f := range c.Findings {
		out = append(out, name+": "+strings.TrimRight(f.Text, "\t")+"; a remediator's record states under its sha triple whether the advisor ran ('- advisor: called|unavailable') and whether its derivations were replayed ('- derivations: replayed <n>|deferred to the join (section/subject shard)'), and the join refuses 'not replayed' (team-roles/remediator.md)")
	}
	return out
}

// joinFieldChunk is a run of a record's lines. A chunk opens at line 1, at a shard marker, at an `artifact:` line
// and after a terminator.
type joinFieldChunk struct {
	open       byte // 'H' the head, 'M' a shard marker, 'T' an artifact line, 'E' after a terminator
	line       int  // its first line; after a terminator, that terminator's line
	shard      string
	after      bool // an artifact line below an entry or a seal of the same shard
	advisor    int
	derivation int
	repaired   int
	replayed   bool
	notAt      []int
	bad        string // each value outside the grammar, with its label
	endLine    int    // the line of the terminator that closes it; 0 none
	end        string
	serial     bool // the terminator closes a serial block
}

// How joinFieldJudge holds a segment to the two lines.
const (
	joinFieldEra    = 'E' // owed once the segment carries one of them
	joinFieldOwed   = 'S' // owed
	joinFieldValues = 'V' // values only
)

// joinFieldScan is the state of one JoinChecksField.
type joinFieldScan struct {
	chunks  []joinFieldChunk
	lines   int
	entries int
	out     JoinChecks
}

// JoinChecksField reads the `advisor:` and `derivations:` lines of one part (record false) or of a whole record
// (record true). deferOK says that `deferred to the join` is an answer here.
//
// A part is one segment and owes both lines once it holds an entry. In a record every shard's segment owes them
// once it carries one, a block closed by `repair-complete: serial` owes them always, any other closed block is
// held to its values, and the serial block opens at the first `artifact:` line below an entry, or the seal, of
// the last shard.
func JoinChecksField(data []byte, record bool, deferOK bool) JoinChecks {
	s := joinFieldRead(joinFieldLines(data), record, deferOK)
	if record {
		s.judgeRecord()
	} else if s.entries > 0 {
		s.judge(0, len(s.chunks)-1, "", joinFieldOwed, false, true)
	}
	s.out.Edits = joinFieldEdits(data)
	return s.out
}

// joinFieldRead cuts the lines into chunks and counts what each holds.
func joinFieldRead(lines []string, record, deferOK bool) *joinFieldScan {
	s := &joinFieldScan{chunks: []joinFieldChunk{{open: 'H', line: 1}}, lines: len(lines)}
	var fence mergeReviewFence
	seen := false // an entry or a seal stands since the last shard marker
	for i, l := range lines {
		if fence.Skip(l) {
			continue
		}
		nr := i + 1
		c := &s.chunks[len(s.chunks)-1]
		if record {
			if strings.HasPrefix(l, "seat-complete: ") && joinFieldSealRE.MatchString(l) {
				seen = true
			}
			if m := joinFieldShardRE.FindStringSubmatch(l); m != nil {
				seen = false
				s.chunks = append(s.chunks, joinFieldChunk{open: 'M', line: nr, shard: m[1]})
				continue
			}
			if strings.HasPrefix(l, "repair-complete:") {
				c.endLine = nr
				c.end = strings.TrimRight(strings.NewReplacer("\t", " ", "\r", " ").Replace(l), " ")
				_, rest, _ := strings.Cut(c.end, " ")
				word, _, _ := strings.Cut(strings.TrimLeft(rest, " "), " ")
				c.serial = word == "serial"
				s.chunks = append(s.chunks, joinFieldChunk{open: 'E', line: nr})
				continue
			}
			if joinFieldArtifactRE.MatchString(l) {
				s.chunks = append(s.chunks, joinFieldChunk{open: 'T', line: nr, after: seen})
				continue
			}
		}
		switch {
		case joinFieldAdvisorRE.MatchString(l):
			if v := joinFieldVal(l); joinFieldCalledRE.MatchString(v) {
				c.advisor++
			} else {
				c.bad += " advisor: " + v
			}
		case joinFieldDerivRE.MatchString(l):
			v := joinFieldVal(l)
			switch {
			case joinFieldNotRE.MatchString(v):
				c.derivation++
				c.notAt = append(c.notAt, nr)
			case joinFieldReplayedRE.MatchString(v):
				c.derivation++
				c.replayed = true
			case joinFieldDeferredRE.MatchString(v):
				c.derivation++
				if !deferOK {
					c.bad += " derivations: deferred in a files-mode part"
				}
			default:
				c.bad += " derivations: " + v
			}
		case JoinDispositionKey(l):
			s.entries++
			seen = true
			if joinFieldLead(joinFieldVal(l)) == "repaired" {
				c.repaired++
			}
		}
	}
	return s
}

// judge holds chunks lo to hi to the two lines. where is added to each finding. need: a segment with no repaired
// entry is charged nothing. own: this is the segment whose replay lines are reported.
func (s *joinFieldScan) judge(lo, hi int, where string, mode byte, need, own bool) {
	var advisor, derivation, repaired int
	var replayed bool
	var notAt []int
	bad := ""
	for _, c := range s.chunks[lo : hi+1] {
		advisor += c.advisor
		derivation += c.derivation
		repaired += c.repaired
		replayed = replayed || c.replayed
		notAt = append(notAt, c.notAt...)
		bad += c.bad
	}
	if need && repaired == 0 || mode == joinFieldEra && advisor+derivation == 0 {
		return
	}
	if mode != joinFieldValues {
		if advisor == 0 {
			s.add(JoinChecksNoAdvisor, "no advisor: line"+where)
		}
		if derivation == 0 {
			s.add(JoinChecksNoDerivations, "no derivations: line"+where)
		}
	}
	if bad != "" {
		s.add(JoinChecksValue, "a value outside the grammar:"+bad+where)
	}
	if len(notAt) > 0 {
		s.add(JoinChecksNotReplayed, "derivations: not replayed"+where)
	}
	if !own {
		return
	}
	s.out.NotReplayed = notAt
	if replayed {
		s.out.Replayed, s.out.First, s.out.Last = true, s.chunks[lo].line, s.lines
		if hi+1 < len(s.chunks) {
			s.out.Last = s.chunks[hi+1].line - 1
		}
	}
}

func (s *joinFieldScan) add(kind, text string) {
	s.out.Findings = append(s.out.Findings, JoinChecksRow{Kind: kind, Text: text})
}

// judgeRecord cuts a record into the head, its shards and the blocks after them, and judges each.
func (s *joinFieldScan) judgeRecord() {
	end := len(s.chunks) - 1
	marker, closed := -1, -1 // the last shard marker's chunk and the last one a terminator closes
	for j, c := range s.chunks {
		if c.open == 'M' {
			marker = j
		}
		if c.endLine > 0 {
			closed = j
		}
	}
	lo := 0
	if marker < 0 && closed < 0 {
		s.judge(0, end, "", joinFieldEra, false, false)
		return
	}
	if marker >= 0 {
		from := 0
		for j := 1; j <= marker; j++ {
			if s.chunks[j].open != 'M' {
				continue
			}
			where := " (above the first shard marker)"
			if from > 0 {
				where = " (shard " + s.chunks[from].shard + ")"
			}
			s.judge(from, j-1, where, joinFieldEra, from > 0, false)
			from = j
		}
		serial := -1 // the chunk that opens the serial block
		for j := marker + 1; j <= end; j++ {
			if s.chunks[j].open == 'T' && s.chunks[j].after {
				serial = j
				break
			}
		}
		last := end
		if serial >= 0 {
			last = serial - 1
		}
		shard := s.chunks[marker].shard
		for _, c := range s.chunks[marker : last+1] {
			if c.endLine > 0 && c.serial {
				s.add(JoinChecksNoTriple, "the serial block closed at line "+strconv.Itoa(c.endLine)+" by '"+c.end+"' opens with no sha triple of its own after the entries of the last shard, so its advisor: and derivations: lines cannot be told from those of shard "+shard)
			}
		}
		s.judge(marker, last, " (shard "+shard+")", joinFieldEra, true, false)
		if serial < 0 {
			return
		}
		lo = serial
	}
	for j := lo; j <= end; j++ {
		c := s.chunks[j]
		if c.endLine == 0 {
			continue
		}
		mode := byte(joinFieldValues)
		if c.serial {
			mode = joinFieldOwed
		}
		where := " (the block closed at line " + strconv.Itoa(c.endLine) + " by '" + c.end + "')"
		s.judge(lo, j, where, mode, marker >= 0 && !c.serial, j == closed)
		lo = j + 1
	}
	if lo <= end {
		where := ""
		if marker >= 0 {
			where = " (the unterminated block from line " + strconv.Itoa(s.chunks[lo].line) + ")"
		}
		s.judge(lo, end, where, joinFieldEra, marker >= 0, false)
	}
}

// joinFieldEdits reads the values JoinChecks.Edits holds. An entry is the text under one heading.
func joinFieldEdits(data []byte) []string {
	var (
		fence     mergeReviewFence
		out, held []string
		word      string
		stated    bool
	)
	flush := func() {
		if !strings.HasPrefix(word, "escalat") {
			out = append(out, held...)
		}
		if (strings.HasPrefix(word, "repaired") || strings.HasPrefix(word, "operator-ruling")) && !stated {
			out = append(out, "(no edit: line)")
		}
		held, word, stated = nil, "", false
	}
	for _, l := range joinFieldLines(data) {
		switch {
		case fence.Skip(l):
		case joinFieldHeadingRE.MatchString(l):
			flush()
		case JoinDispositionKey(l):
			word = joinFieldVal(l)
		case joinFieldEditRE.MatchString(l):
			stated = true
			if v := joinFieldVal(l); !joinFieldNoedit(v) {
				held = append(held, v)
			}
		}
	}
	flush()
	return out
}

var (
	joinFieldBlankRE    = regexp.MustCompile(`^[[:space:]]*$`)
	joinFieldSealedRE   = regexp.MustCompile(`^seat-complete:[[:space:]]`)
	joinFieldDeepRE     = regexp.MustCompile(`^[[:space:]]*##+[[:space:]]`)
	joinFieldAnyHeadRE  = regexp.MustCompile(`^[[:space:]]*#+[[:space:]]`)
	joinFieldListRE     = regexp.MustCompile(`^[[:space:]]*([-*+]|[0-9]+[.)])[ \t]`)
	joinFieldStrongRE   = regexp.MustCompile(`^[[:space:]]*(\*\*|__)`)
	joinFieldSeverityRE = regexp.MustCompile(`CRITICAL|MAJOR|MINOR`)
	joinFieldLabelledRE = regexp.MustCompile("^[[:space:]-]*[*_`]?[*_`]?[A-Za-z][A-Za-z ()_-]*[*_`]?[*_`]?:")
)

// joinFieldEntryless says whether a part holds a title and plain prose only: at least one line that is not
// blank, no `##` or deeper heading, no heading after the first such line, no list item, no line opening in
// strong emphasis, no severity word and no labelled line. A `seat-complete:` line is not read.
func joinFieldEntryless(data []byte) bool {
	n := 0
	for _, l := range joinFieldLines(data) {
		if joinFieldBlankRE.MatchString(l) || joinFieldSealedRE.MatchString(l) {
			continue
		}
		n++
		if joinFieldDeepRE.MatchString(l) || n > 1 && joinFieldAnyHeadRE.MatchString(l) ||
			joinFieldListRE.MatchString(l) || joinFieldStrongRE.MatchString(l) ||
			joinFieldSeverityRE.MatchString(l) || joinFieldLabelledRE.MatchString(l) {
			return false
		}
	}
	return n > 0
}
