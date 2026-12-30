package steer

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The answers a timed decision gets. Each is the first word of Values["answer"].
const (
	TimedMatch            = "MATCH"
	TimedNoRecords        = "NOMATCH-NO-RECORDS"
	TimedPruned           = "NOMATCH-TRANSCRIPT-PRUNED"
	TimedNoHeading        = "NOMATCH-NO-HEADING"
	TimedNoRecommendation = "NOMATCH-NO-RECOMMENDATION"
	TimedUnbound          = "NOMATCH-UNBOUND"
	TimedEarly            = "NOMATCH-EARLY"
	TimedActedEarly       = "NOMATCH-ACTED-EARLY"
	TimedOperatorSpoke    = "NOMATCH-OPERATOR-SPOKE"
	TimedEntry            = "NOMATCH-ENTRY"
	TimedLateRecord       = "LATE-OPERATOR-RECORD"
)

// The block a lead puts up for a timed decision: the heading line of one decision, any decision's heading,
// and the shape of an option line under it.
var (
	DecisionHeadingRe    = pattern(`^\s*` + decisionOpens + ` \x{2014} (DP-[0-9]+-[0-9]+) \x{2014} proceeding on \(Recommended\) at ([0-9]{2}):([0-9]{2})Z unless you answer\s*$`)
	DecisionAnyHeadingRe = pattern(`^\s*DECISION PENDING \x{2014} DP-[0-9]+-[0-9]+ `)
	DecisionOptionRe     = pattern(`^\s*([-*\x{2022}]|[0-9]+[.)]|[A-Za-z][.)])\s+\S`)
	decisionIDWholeRe    = regexp.MustCompile(`^DP-[0-9]+-[0-9]+$`)
	blockFenceRe         = pattern("^\\s*(```|~~~)")
	nonBlankRe           = pattern(`\S`)
)

// decisionOpens is how a decision's heading opens.
const decisionOpens = "DECISION PENDING"

// DecisionRecommended is the badge exactly one option line of a block carries.
const DecisionRecommended = "(Recommended)"

func nameByte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// bounded: text holds lit as a whole token: not after a letter, digit, `_`, `.` or `-`, and not before a
// letter, digit, `_` or `-`, nor before a `.` that a letter or digit follows. DP-1-1 is not in DP-1-12.
func bounded(text, lit string) bool {
	if lit == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], lit)
		if i < 0 {
			return false
		}
		at := from + i
		end := at + len(lit)
		before := at == 0 || !(nameByte(text[at-1]) || text[at-1] == '.')
		if before && tokenEnds(text, end) {
			return true
		}
		from = at + 1
	}
}

// tokenEnds: a whole token may end at end, as bounded has it.
func tokenEnds(text string, end int) bool {
	return end == len(text) || !nameByte(text[end]) &&
		!(text[end] == '.' && end+1 < len(text) && (nameByte(text[end+1]) && text[end+1] != '_' && text[end+1] != '-'))
}

// names: text holds lit where no letter, digit, `_` or `-` follows it.
func names(text, lit string) bool {
	if lit == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], lit)
		if i < 0 {
			return false
		}
		end := from + i + len(lit)
		if end == len(text) || !nameByte(text[end]) {
			return true
		}
		from += i + 1
	}
}

var (
	sedPrintRe   = regexp.MustCompile(`\bsed[ \t]+-n[ \t]+(?:'[0-9,$]+p'|"[0-9,$]+p"|[0-9,$]+p)`)
	quotedRe     = pattern(`(^|[\s;&|(])#[^\n]*|\$'(?:[^'\\]|\\(?s:.))*'|\\(?s:.)|'[^']*'|"(?:[^"\\]|\\(?s:.))*"`)
	dupRe        = regexp.MustCompile(`[0-9]*>&[0-9-]`)
	nullRe       = pattern(`(?:[0-9]*|&)>>?\s*/dev/null`)
	hereDocRe    = regexp.MustCompile(`(^|[^<])<<([^<]|$)`)
	commandCutRe = regexp.MustCompile("\\|\\||&&|\\$\\(|[|;&\\n(){}`]")
	keywordRe    = pattern(`^(?:(?:if|then|else|elif|while|do|!)\s+)+`)

	readerPlainRe = pattern(`^(?:ls|cat|head|tail|wc|grep|egrep|fgrep|stat|cmp|diff|cut|tr|jq|basename|dirname|realpath|readlink|pwd|cd|echo|printf|test|\[|\[\[|true|false|shasum|sha256sum|md5|date)(?:\s|$)`)
	readerGitRe   = pattern(`^git\s+(?:log|diff|show|status|ls-files|grep|blame)(?:\s|$)`)
	// The two old checks by their script names, and the verbs that replace them and this package's own. A
	// program named wholly inside quotes is not read here: quoted text is dropped before this list is asked.
	readerOldRe    = pattern(`^(?:bash\s+)?(?:\S*/)?(?:` + regexp.QuoteMeta(oldConvergeName) + `|` + regexp.QuoteMeta(oldSteeringName) + `)(?:\s|$)`)
	readerNewRe    = pattern(`^(?:bash\s+)?(?:\S*/)?` + regexp.QuoteMeta(entryTail) + `\s+(?:` + readerVerbs() + `)(?:\s|$)`)
	readerAssignRe = pattern(`^[A-Za-z_][A-Za-z0-9_]*=\S*$`)
)

func readerVerbs() string {
	var out []string
	// The longer name before the name it starts with.
	for _, v := range []string{VerbRoundConvergeState, VerbRoundConvergeKinds, VerbRoundConverge, VerbAudit, VerbCite, VerbTimed} {
		out = append(out, strings.ReplaceAll(words(v), `[ \t]+`, `\s+`))
	}
	return strings.Join(out, "|")
}

// readsOnly: one simple command that only reads.
func readsOnly(x string) bool {
	if readerPlainRe.MatchString(x) || readerOldRe.MatchString(x) || readerNewRe.MatchString(x) || readerAssignRe.MatchString(x) {
		return true
	}
	if m := readerGitRe.FindStringIndex(x); m != nil {
		return !strings.Contains(x[m[1]:], "--output")
	}
	return false
}

func endsCommand(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == ';' || c == '|' || c == '&' || c == ')'
}

// OnlyReads says whether a shell command only reads. It is an allow list, so a form it does not know counts
// as a write. Quoted text is dropped first; then no `>` may remain beyond a duplicate or the null device,
// and every simple command must open with a reader. Where the quotes cannot be trusted (a substitution in
// double quotes beside an apostrophe or holding double quotes of its own, a here-document) the command
// counts as a write.
func OnlyReads(cmd string) bool {
	c := strings.ReplaceAll(cmd, "\\\n", " ")
	// A print of numbered lines is a read, whatever its quotes.
	var b strings.Builder
	last := 0
	for _, m := range sedPrintRe.FindAllStringIndex(c, -1) {
		if m[1] < len(c) && !endsCommand(c[m[1]]) {
			continue
		}
		b.WriteString(c[last:m[0]])
		b.WriteString("head")
		last = m[1]
	}
	b.WriteString(c[last:])
	c = b.String()

	blind := false
	b.Reset()
	last = 0
	for _, m := range quotedRe.FindAllStringSubmatchIndex(c, -1) {
		whole := c[m[0]:m[1]]
		b.WriteString(c[last:m[0]])
		last = m[1]
		switch {
		case whole[0] == '\\':
			b.WriteString("_")
		case m[2] >= 0: // a comment: what stood before it stays
			b.WriteString(c[m[2]:m[3]])
		case whole[0] != '"' || !strings.Contains(whole, "$(") && !strings.Contains(whole, "`"):
			b.WriteString("Q")
		default:
			if strings.Contains(cmd, "'") || strings.Count(whole, "(") != strings.Count(whole, ")") || strings.Count(whole, "`")%2 == 1 {
				blind = true
			}
			b.WriteString(whole[1 : len(whole)-1])
		}
	}
	b.WriteString(c[last:])
	c = dupRe.ReplaceAllString(b.String(), " ")

	b.Reset()
	last = 0
	for _, m := range nullRe.FindAllStringIndex(c, -1) {
		if m[1] < len(c) && !endsCommand(c[m[1]]) {
			if next, _ := utf8.DecodeRuneInString(c[m[1]:]); !isSpace(next) {
				continue
			}
		}
		b.WriteString(c[last:m[0]])
		b.WriteString(" ")
		last = m[1]
	}
	b.WriteString(c[last:])
	c = b.String()

	if blind || strings.Contains(c, ">") || hereDocRe.MatchString(c) {
		return false
	}
	for _, x := range commandCutRe.Split(c, -1) {
		x = keywordRe.ReplaceAllString(trimSpace(x), "")
		if x != "" && x != "fi" && x != "done" && !readsOnly(x) {
			return false
		}
	}
	return true
}

// wrote: the call wrote a path one of the literals names: a file tool whose target holds it, or a shell
// command that holds it and does not only read.
func (b block) wrote(literals []string) bool {
	var target string
	switch b.name {
	case "Bash":
		target = b.inputString("command")
	case "NotebookEdit":
		target = b.inputString("notebook_path")
	case "Write", "Edit", "MultiEdit":
		target = b.inputString("file_path")
	default:
		return false
	}
	named := false
	for _, lit := range literals {
		if names(target, lit) {
			named = true
			break
		}
	}
	return named && (b.name != "Bash" || !OnlyReads(target))
}

// heading is one block that put a decision up with exactly one recommended option.
type heading struct {
	ms     int64
	hh, mm int
	text   string // the decision's own segment of the block
	badge  string // its recommended option line
}

type act struct {
	id string
	ms int64
	turn
}

// turn is where a record of the lead stands, and the message it is a part of.
type turn struct {
	file  string
	line  int
	msgID string
}

// timedReply is the answers one result block carries, whether or not the question they reply to is known.
type timedReply struct {
	file  string
	line  int
	useID string
	at    bound
	text  string
}

// lostLine is a damaged line and the file it stands in.
type lostLine struct {
	file string
	damagedLine
}

// timedScan gathers, from the lead's records in corpus order, what the judgment of one decision reads.
type timedScan struct {
	id       string
	acted    []string
	since    bound
	heads    []heading
	first    int64 // the first turn that put this id up, whatever its options
	hasFirst bool
	unbadged bool // a block that failed only the option-line test
	acts     []act
	failed   map[string]bound // calls whose result is an error, by the result's time: a refused or failed call wrote nothing

	// What doubt reads, from every record of the lead: of an SDK session, and with no time, too.
	calls   map[string]bool // the ids of the tool calls, of any tool
	results map[string]bool // the calls that have a result
	replies []timedReply
	turns   []turn     // the lead's records that name their message
	lost    []lostLine // the damaged lines, in corpus order

	split   ownSplit // the root's marks; asked about a message that names a decision id
	quoting ownSplit // the marks of the root and the quoting projects together; nil when there is none
}

// answerable says whether a message, as written, can answer the decision. A bare routing command answers none. The decision
// ids are looked for in the operator's own lines, so those of a history entry quoted in it do not count; in the whole text
// when the own lines hold nothing but blanks. unsure: the message names another id and not this one, and a history that
// cannot be read leaves open whether that id is only quoted. split is asked only for a message that names a decision id.
func answerable(message string, fromArgs bool, id string, split ownSplit) (can, unsure bool) {
	whole := QuoteNormal(message)
	if routingCommand(whole, fromArgs) {
		return false, false
	}
	if len(decisionIDs(whole)) == 0 {
		return true, false
	}
	lines, err := split(message)
	if err != nil {
		can = namesDecisionOrNone(whole, id)
		return can, !can
	}
	text := QuoteNormal(strings.Join(OwnRuns(lines), "\n"))
	if text == "" {
		text = whole
	}
	return namesDecisionOrNone(text, id), false
}

// answerable is answerable by the root's marks alone and, with quoting projects, by the combined marks too. A message that
// answers under either reading answers, so another project's history never takes an answer away; unsure when neither reading
// says so and one cannot tell.
func (s *timedScan) answerable(message string, fromArgs bool) (can, unsure bool) {
	can, unsure = answerable(message, fromArgs, s.id, s.split)
	if can || s.quoting == nil {
		return can, unsure
	}
	can, also := answerable(message, fromArgs, s.id, s.quoting)
	return can, !can && (unsure || also)
}

func newTimedScan(id string, acted []string, since bound) *timedScan {
	return &timedScan{id: id, acted: acted, since: since, failed: map[string]bound{}, calls: map[string]bool{}, results: map[string]bool{}}
}

func (s *timedScan) see(file string, r rec, answers []answerBlock) {
	here := turn{file: file, line: r.n, msgID: r.msgID}
	if r.kind == "assistant" && r.msgID != "" {
		s.turns = append(s.turns, here)
	}
	for _, b := range r.blocks {
		switch {
		case b.kind == "tool_use":
			s.calls[b.id] = true
		case b.kind == "tool_result" && r.kind == "user":
			s.results[b.useID] = true
			if len(s.acted) > 0 && b.isErr {
				s.failed[b.useID] = bound{ms: r.ms, set: r.timed}
			}
		}
	}
	for _, a := range answers {
		s.replies = append(s.replies, timedReply{file: file, line: r.n, useID: a.useID, at: bound{ms: r.ms, set: r.timed}, text: strings.Join(a.answers, " ")})
	}
	// The lead's own turn in an interactive session: a record with no entrypoint, or the SDK's, is neither.
	if r.kind != "assistant" || r.entrypoint == "" || r.entrypoint == "sdk-cli" || !r.isList || !r.timed {
		return
	}
	if len(s.acted) > 0 {
		for _, b := range r.blocks {
			if b.kind == "tool_use" && b.wrote(s.acted) {
				s.acts = append(s.acts, act{id: b.id, ms: r.ms, turn: here})
			}
		}
	}
	if r.stop != "end_turn" || s.since.set && r.ms < s.since.ms {
		return
	}
	for _, b := range r.blocks {
		if b.kind != "text" || !strings.Contains(b.text, s.id) {
			continue
		}
		h, put, ok := blockHeading(b.text, s.id)
		if !put {
			continue
		}
		if !s.hasFirst || r.ms < s.first {
			s.first, s.hasFirst = r.ms, true
		}
		if !ok {
			s.unbadged = true
			continue
		}
		h.ms = r.ms
		s.heads = append(s.heads, h)
	}
}

// blockHeading reads one text block for the decision id. put: the block holds the id's heading outside a
// code fence. ok: under it stand option lines only, exactly one of them recommended. A block may carry
// several decisions; each is judged on its own segment, from the line after the heading before it's last
// option line (or the block's start) through its own options.
func blockHeading(text, id string) (h heading, put, ok bool) {
	lines := strings.Split(text, "\n")
	fence := false
	at := -1
	var all []int
	var m []string
	for i, l := range lines {
		if blockFenceRe.MatchString(l) {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if DecisionAnyHeadingRe.MatchString(l) {
			all = append(all, i)
		}
		if x := DecisionHeadingRe.FindStringSubmatch(l); x != nil && x[1] == id {
			at, m = i, x
		}
	}
	if at < 0 {
		return h, false, false
	}
	lastOption := func(from, to int) int {
		j := to
		for j > from && !DecisionOptionRe.MatchString(lines[j]) {
			j--
		}
		return j
	}
	k := sort.SearchInts(all, at)
	from, to := 0, len(lines)
	if k > 0 {
		from = lastOption(all[k-1], at-1) + 1
	}
	if k < len(all)-1 {
		to = lastOption(at, all[k+1]-1) + 1
	}
	var rest, badge []string
	for _, l := range lines[at+1 : to] {
		if !nonBlankRe.MatchString(l) {
			continue
		}
		rest = append(rest, l)
		if strings.Contains(l, DecisionRecommended) {
			badge = append(badge, l)
		}
	}
	if len(rest) == 0 || len(badge) != 1 {
		return h, true, false
	}
	for _, l := range rest {
		if !DecisionOptionRe.MatchString(l) {
			return h, true, false
		}
	}
	h.hh, _ = strconv.Atoi(m[2])
	h.mm, _ = strconv.Atoi(m[3])
	h.text, h.badge = strings.Join(lines[from:to], "\n"), badge[0]
	return h, true, true
}

// shellHeadRe is where the shell cut an escalation file into entries: "## " at the start of the text or
// after any character its pattern took for a line end.
var shellHeadRe = regexp.MustCompile(`(^|[\n\r\x{2028}\x{2029}])## `)

// entryMinute reduces the pending entries that name the decision to the minute it proceeds at. ok is false
// unless exactly ONE entry names the id on its veto window line, and that entry was decided on the
// recommendation, was not reversed, and states its time. entries are the files' sections in order;
// texts are the same files whole.
func entryMinute(entries []record.DecEntry, texts []string, id string) (minute int64, ok bool) {
	// Two readings, and a release needs both to agree on one minute.
	//   - The shell's, taken from the file text exactly as the shell cut it: a piece runs from one "## "
	//     to the next, the heading's own text and the text before the first heading included. The piece
	//     names the id on a veto window line, any line of it is the decided status and the
	//     recommendation, no line of it is a reversal, and its minute is its first Proceeds line. So a
	//     reversal anywhere in the piece refuses, and nothing is released here that the shell refused.
	//   - Section by section (a section opens at "## " or "### "; the lines before a file's first heading
	//     are none): the one section that names the id carries its own status, source and minute. So
	//     nothing is released on another section's lines, and two sections for one decision refuse.
	// judged is one reading of some lines: whether they name the id, and the minute when they are sound.
	judged := func(lines []string) (named bool, at int64, sound bool) {
		const proceeds = "**Proceeds at:** "
		var decided, reversed, recommended bool
		p, stated := "", false
		for _, l := range lines {
			switch {
			case strings.HasPrefix(l, "**Veto window:**") && bounded(l, id):
				named = true
			case l == "**Status:** DECIDED_AUTONOMOUSLY":
				decided = true
			case strings.HasPrefix(strings.ReplaceAll(l, "\x00", ""), "**Reversed:**"): // a NUL hides no reversal
				reversed = true
			case strings.HasPrefix(l, "**Decision/Question:** source: recommendation"):
				recommended = true
			case strings.HasPrefix(l, proceeds) && !stated:
				p, stated = l[len(proceeds):], true
			}
		}
		if !named || !decided || reversed || !recommended || !stated {
			return named, 0, false
		}
		ms, parsed := ParseTime(p, nil)
		return named, floorDiv(ms, 60000), parsed
	}
	var whole, alone []int64 // the minute of each reading that names the id; -1 for one that is not sound
	note := func(list *[]int64, raw []string) {
		lines := make([]string, len(raw))
		for i, l := range raw {
			lines[i] = strings.TrimRightFunc(l, isSpace)
		}
		if named, at, sound := judged(lines); named {
			if !sound {
				at = -1
			}
			*list = append(*list, at)
		}
	}
	for _, t := range texts {
		for _, piece := range shellHeadRe.Split(t, -1) {
			note(&whole, strings.Split(piece, "\n"))
		}
	}
	for _, e := range entries {
		note(&alone, e.Text)
	}
	if len(whole) != 1 || len(alone) != 1 || whole[0] < 0 || whole[0] != alone[0] {
		return 0, false
	}
	return whole[0], true
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

// facts is what the scan saw beside its answer. blocks: for each time the decision was put up, the newest first, that
// time and the first act that did not fail after it and before it was put up again, "-" for none. failed: the times of
// each act that failed and of its result, for those whose result has a time.
func (s *timedScan) facts() (blocks, failed []string) {
	heads := append([]heading{}, s.heads...)
	sort.SliceStable(heads, func(i, j int) bool { return heads[i].ms > heads[j].ms })
	acts := append([]act{}, s.acts...)
	sort.SliceStable(acts, func(i, j int) bool { return acts[i].ms < acts[j].ms })
	for i, h := range heads {
		first := "-"
		for _, a := range acts {
			if _, bad := s.failed[a.id]; !bad && a.ms > h.ms && (i == 0 || a.ms <= heads[i-1].ms) {
				first = formatTime(a.ms)
				break
			}
		}
		blocks = append(blocks, formatTime(h.ms)+" "+first)
	}
	for _, a := range acts {
		if end := s.failed[a.id]; end.set {
			failed = append(failed, formatTime(a.ms)+" "+formatTime(end.ms))
		}
	}
	return blocks, failed
}

// timedVerdict is the judgment's answer: the first line, and the late record's time.
type timedVerdict struct {
	answer               string
	late                 string
	heading, stated, act string
	end                  int64 // on a match: the end of the quiet window
	ended                *act  // on a match: the act that ended it, nil when none was seen
}

// judge decides one decision from what the corpus holds. Each heading is judged alone, earliest first, and
// the first that passes wins; with none, the failure given is the first in the order unbound, early, acted
// early, operator spoke, entry over all of them. spoke are the operator records that can answer this
// decision, in time order. actedAt is the act's time as the caller gave it, set false when it gave none,
// and actedRaw its text, which is the answer's when it cannot be read.
func judge(s *timedScan, spoke []candidate, binds, badged []string, actedRaw string, actedAt bound, entry int64, entryOK bool, now int64) timedVerdict {
	const minute = int64(60000)
	heads := append([]heading{}, s.heads...)
	sort.SliceStable(heads, func(i, j int) bool { return heads[i].ms < heads[j].ms })
	acts := append([]act{}, s.acts...)
	sort.SliceStable(acts, func(i, j int) bool { return acts[i].ms < acts[j].ms })

	order := map[string]int{TimedUnbound: 0, TimedEarly: 1, TimedActedEarly: 2, TimedOperatorSpoke: 3, TimedEntry: 4}
	worst, worstVal := "", ""
	fail := func(kind, val string) {
		if worst == "" || order[kind] < order[worst] {
			worst, worstVal = kind, val
		}
	}
	for _, h := range heads {
		miss, missing := "", false
		for _, x := range binds {
			if !bounded(h.text, x) {
				miss, missing = x, true
				break
			}
		}
		if !missing {
			for _, x := range badged {
				if !bounded(h.badge, x) {
					miss, missing = x, true
					break
				}
			}
		}
		if missing {
			fail(TimedUnbound, miss)
			continue
		}
		// The stated minute is the first such minute at or after the block, 29 to 60 minutes on.
		if h.hh > 23 || h.mm > 59 {
			fail(TimedEarly, formatTime(h.ms))
			continue
		}
		d := time.UnixMilli(h.ms).UTC()
		stated := time.Date(d.Year(), d.Month(), d.Day(), h.hh, h.mm, 0, 0, time.UTC).UnixMilli()
		if stated < h.ms {
			stated += 24 * 60 * minute
		}
		if stated < h.ms+29*minute || stated > h.ms+60*minute || now < stated {
			fail(TimedEarly, formatTime(h.ms))
			continue
		}
		var first int64
		var ended *act
		for i, a := range acts {
			if _, bad := s.failed[a.id]; a.ms > h.ms && !bad {
				first, ended = a.ms, &acts[i]
				break
			}
		}
		seen := ended != nil
		// A given act time that cannot be read shows no wait, so it denies like an act before the time.
		if actedRaw != "" && !actedAt.set {
			fail(TimedActedEarly, actedRaw)
			continue
		}
		acted := now
		switch {
		case seen && actedAt.set:
			acted = min(first, actedAt.ms)
		case seen:
			acted = first
		case actedAt.set:
			acted = actedAt.ms
		}
		if acted < stated {
			fail(TimedActedEarly, formatTime(acted))
			continue
		}
		// The quiet window runs from the id's FIRST block to the act that was seen; a given act time ends
		// it only when no act was seen.
		end := now
		switch {
		case seen:
			end = first
		case actedAt.set:
			end = actedAt.ms
		}
		spokeIn := false
		for _, c := range spoke {
			if c.ms <= end && c.ms > s.first {
				fail(TimedOperatorSpoke, c.stamp)
				spokeIn = true
				break
			}
		}
		if spokeIn {
			continue
		}
		if !entryOK || entry != stated/minute {
			fail(TimedEntry, "")
			continue
		}
		v := timedVerdict{heading: formatTime(h.ms), stated: formatTime(stated), act: formatTime(acted), end: end, ended: ended}
		v.answer = TimedMatch + " " + v.heading + " " + v.stated + " " + v.act
		for _, c := range spoke {
			if c.ms > end {
				v.late = c.stamp
				break
			}
		}
		return v
	}
	if worstVal != "" {
		return timedVerdict{answer: worst + " " + worstVal}
	}
	return timedVerdict{answer: worst}
}

// doubt finds the damaged line for which a match does not stand: one that can have held what would have refused it. ok is
// false when there is none. spoke are the operator records judge was given, and v is its match.
func (s *timedScan) doubt(spoke []candidate, v timedVerdict) (d lostLine, ok bool) {
	// The window: the operator's reply, or an act.
	for _, d := range s.lost {
		if d.from <= v.end && d.to > s.first {
			return d, true
		}
	}
	// The question an answer in the window replies to: without it the answer is not read as the operator's.
	for _, a := range s.replies {
		if !a.at.set || a.at.ms <= s.first || a.at.ms > v.end {
			continue
		}
		if d, ok := s.lostQuestion(a); ok {
			return d, true
		}
	}
	// An earlier block of this decision, with a reply after it.
	for i, d := range s.lost {
		if s.lostBlock(spoke, i) {
			return d, true
		}
	}
	// The error result of the act that ended the window: a failed act ends none.
	if v.ended == nil || s.results[v.ended.id] {
		return d, false
	}
	next := math.MaxInt
	for _, t := range s.turns {
		if t.file == v.ended.file && t.line > v.ended.line && t.msgID != v.ended.msgID {
			next = min(next, t.line)
		}
	}
	for _, d := range s.lost {
		if d.file == v.ended.file && d.n > v.ended.line && d.n < next {
			return d, true
		}
	}
	return d, false
}

// lostQuestion: the reply could answer this decision, the corpus holds no call it is the result of, and a damaged line
// stands above it in its file, which can have been that call.
func (s *timedScan) lostQuestion(a timedReply) (lostLine, bool) {
	if s.calls[a.useID] {
		return lostLine{}, false
	}
	text := trimSpace(a.text)
	if QuoteNormal(text) == "" {
		return lostLine{}, false
	}
	if can, unsure := s.answerable(text, false); !can && !unsure {
		return lostLine{}, false
	}
	for _, d := range s.lost {
		if d.file == a.file && d.n < a.line {
			return d, true
		}
	}
	return lostLine{}, false
}

// The start of a record that can be the operator's, as the harness writes it. Inside a text its quotes are escaped.
var operatorRecordOpens = []string{`"type":"user"`, `"type":"queued_command"`}

// lostBlock: damaged line i holds the decision's heading from before the first sound block, it can stand at or after the
// lower bound, and a reply can stand between it and that block.
func (s *timedScan) lostBlock(spoke []candidate, i int) bool {
	d := s.lost[i]
	after := headingEnd(string(d.raw), s.id)
	if after < 0 || s.since.set && d.to < s.since.ms {
		return false
	}
	start := d.from
	if s.since.set {
		start = max(start, s.since.ms)
	}
	between := func(ms int64) bool { return ms > start && ms <= s.first }
	for _, c := range spoke {
		if between(c.ms) {
			return true
		}
	}
	for _, a := range s.replies {
		if a.at.set && between(a.at.ms) {
			if _, ok := s.lostQuestion(a); ok {
				return true
			}
		}
	}
	if start >= s.first {
		return false
	}
	for k, o := range s.lost {
		if k != i && o.from <= s.first && o.to > start && (o.file != d.file || o.n > d.n) {
			return true
		}
	}
	// The next record can have been written onto the cut line.
	for _, open := range operatorRecordOpens {
		if strings.Contains(string(d.raw[after:]), open) {
			return true
		}
	}
	return false
}

// headingEnd is where the first heading of the decision ends in a damaged line's bytes, -1 for none: the words before the
// id and the id, or the id and the words after it. The dash is written as itself or escaped.
func headingEnd(raw, id string) int {
	at := -1
	take := func(end int) {
		if at < 0 || end < at {
			at = end
		}
	}
	for _, dash := range []string{"\u2014", `\u2014`} {
		opens := decisionOpens + " " + dash + " " + id
		eachIndex(raw, opens, func(i int) {
			if end := i + len(opens); tokenEnds(raw, end) {
				take(end)
			}
		})
		closes := " " + dash + " proceeding on " + DecisionRecommended + " at"
		eachIndex(raw, id+closes, func(i int) {
			// A line end before the id stands as an escape, whose letter is no part of the id.
			escape := i > 1 && raw[i-2] == '\\' && strings.IndexByte("nrt", raw[i-1]) >= 0
			if escape || bounded(raw[max(0, i-1):i+len(id)], id) {
				take(i + len(id) + len(closes))
			}
		})
	}
	return at
}

func eachIndex(text, lit string, f func(at int)) {
	for from := 0; ; {
		i := strings.Index(text[from:], lit)
		if i < 0 {
			return
		}
		f(from + i)
		from += i + 1
	}
}

// timedDoubtNote says which line an answer could not be given for, and what to do. file is its file, as it is shown.
func timedDoubtNote(id, file string, d damagedLine) string {
	const fix = "Fix: quote the operator; or, where the decision is still open, its act is not done and no later pass has run, put it up again under a new id."
	if d.cut {
		return fmt.Sprintf("run the command again: line %d of %s has no line end and may still be being written. When it stays so, it can have held what refuses %s. %s", d.n, file, id, fix)
	}
	return fmt.Sprintf("line %d of %s is damaged, and it can have held what refuses %s. %s", d.n, file, id, fix)
}
