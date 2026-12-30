package record

import (
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// What the operator wrote about a decision, read from the two histories the capture hooks keep.

// decHists is the two histories as entries. A nil list is a history that is not there.
type decHists struct {
	Requests []DecHistEntry
	Answers  []DecHistEntry
	Any      bool // at least one of the two files is there

	// The same files read by bytes, where more can be the operator's own. They can hold a decision and never release one.
	RequestsByBytes, AnswersByBytes []DecHistEntry

	Confirmed string // the entry (decEntryKey) of a request that is its scope decision's own by its words: decConfirmation
}

// decHistsOf reads the two histories; nil is a history that is not there.
func decHistsOf(requests, answers []byte) decHists {
	h := decHists{Any: requests != nil || answers != nil}
	if requests != nil {
		h.Requests = DecHistParse(requests, answers, false).Entries
		h.RequestsByBytes = decHistByBytes(requests, answers, false)
	}
	if answers != nil {
		h.Answers = DecHistParse(answers, requests, true).Entries
		h.AnswersByBytes = decHistByBytes(answers, requests, true)
	}
	// What a cut entry took into its body or its field lines is read back, from each file into that file's list, so that it can hold.
	rq := DecHistRecover(slices.Concat(h.Requests, h.RequestsByBytes), h.Answers, h.AnswersByBytes)
	an := DecHistRecover(slices.Concat(h.Answers, h.AnswersByBytes), h.Requests, h.RequestsByBytes)
	h.RequestsByBytes = append(h.RequestsByBytes, rq...)
	h.AnswersByBytes = append(h.AnswersByBytes, an...)
	return h
}

// DecSharedTag opens the line of a typed request that names no decision, one line for each of the several that were
// open when it was typed. It is spelled apart from the line of a request that answers its decision, so that only a
// reader that knows the others were open takes it: a standing ruling takes no such request as its source.
const DecSharedTag = "- Pending decision, one of several open, none named: "

// DecAstrayTag opens the line of a typed request that names only other decisions while this one alone was open. Such a request
// holds the decision and is not its answer, as one with DecSharedTag; the words may still be meant for it, with a wrong id.
const DecAstrayTag = "- Pending decision, the only one open, another named: "

// DecScopeTag opens the line of a typed request that is the confirmation of a scope and names no decision, for the one of
// several open whose scope it confirms. The others get DecSharedTag. Alone it holds the decision and is not its answer:
// decConfirmation says when it is.
const DecScopeTag = "- Pending decision, one of several open, its scope confirmed: "

// decReply is one entry that answers a decision: its heading and the operator's own lines.
type decReply struct {
	Heading string
	Body    []string
	Shared  bool     // it does not name this decision, and may answer it: several were open, or it is astray
	Astray  bool     // shared: this one alone was open, and it names only others
	Among   []string // shared: the other decisions open with this one

	entry   string // the heading and the field lines: answers taken in one prompt share a heading
	nulless bool   // read with its NULs dropped
}

// decFirstWord is the first word as the shell program's field split gives it: words end at a blank or a tab only.
func decFirstWord(s string) string {
	if f := base.FieldsAwk(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// decToSpace is the text up to the first space, the whole text when there is none: the time of a heading as
// the late lines print it.
func decToSpace(s string) string {
	word, _, _ := strings.Cut(s, " ")
	return word
}

func decCut(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// decNamesID: the line names the decision, with nothing before it that could be part of a longer name and
// no digit after it.
func decNamesID(l, id string) bool {
	for from := 0; ; {
		i := strings.Index(l[from:], id)
		if i < 0 {
			return false
		}
		at := from + i
		end := at + len(id)
		before := at == 0 || !(decNameByte(l[at-1]) || l[at-1] == '.')
		after := end == len(l) || l[end] < '0' || l[end] > '9'
		if before && after {
			return true
		}
		from = at + 1
	}
}

// decOwn is an entry's own lines: the body less every quoted line, a closing carriage return cut.
func decOwn(e DecHistEntry) []string {
	var out []string
	for _, l := range e.Lines {
		if !l.Quoted {
			out = append(out, strings.TrimSuffix(l.Text, "\r"))
		}
	}
	return out
}

// decAnswers: the entry answers the decision. A typed request does when the hook tagged it with the id; a
// captured answer does when its question or its own words name the id.
func decAnswers(e DecHistEntry, id string, isAnswer bool) bool {
	for _, f := range e.Fields {
		if !isAnswer && (decTagged(f, id) || decSharedID(f) == id) {
			return true
		}
		if isAnswer && strings.HasPrefix(f, "- Question") && decNamesID(f, id) {
			return true
		}
	}
	if isAnswer {
		for _, l := range decOwn(e) {
			if decNamesID(l, id) {
				return true
			}
		}
	}
	return false
}

// decSharedID is the decision that a line with DecSharedTag, DecScopeTag or DecAstrayTag names, "" for any other line.
func decSharedID(l string) string {
	for _, tag := range []string{DecSharedTag, DecScopeTag, DecAstrayTag} {
		if id, ok := strings.CutPrefix(decSeen(l), tag); ok {
			return decFirstWord(id)
		}
	}
	return ""
}

// decAstray: the request names only other decisions, and this one alone was open.
func decAstray(e DecHistEntry, id string) bool {
	return decShared(e, id) && slices.ContainsFunc(e.Fields, func(f string) bool {
		return strings.HasPrefix(decSeen(f), DecAstrayTag) && decSharedID(f) == id
	})
}

// decTagged: the line is the hook's own for a reply that answers this decision.
func decTagged(l, id string) bool {
	w := base.FieldsAwk(decSeen(l))
	return strings.HasPrefix(l, "- Pending decision: ") && len(w) >= 4 && w[3] == id
}

// decShared: the request does not name this decision, which was open. An entry that carries both lines for it, as
// a damaged one can where the operator pasted a piece of the history, is this decision's own reply.
func decShared(e DecHistEntry, id string) bool {
	return slices.ContainsFunc(e.Fields, func(f string) bool { return decSharedID(f) == id }) &&
		!slices.ContainsFunc(e.Fields, func(f string) bool { return decTagged(f, id) })
}

// decAmong lists the other decisions that a request may answer as well as this one.
func decAmong(e DecHistEntry, id string) []string {
	var out []string
	for _, f := range e.Fields {
		if o := decSharedID(f); o != "" && o != id && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	return out
}

// decHistory lists the entries that answer the decision and are dated from `from` up to but not at `to`
// ("" is no bound), requests first. With newest it keeps one: the latest, the later file winning a tie.
// An answer that only the reading by bytes finds, or finds with other words, is listed after these with no
// words: it holds the decision, and nobody can act on it as the operator's reply. Under newest it takes the place of a
// reply of another entry that is no later. A reply that names no decision never takes the place of one of
// this decision's own.
func decHistory(h decHists, id, from, to string, newest bool) []decReply {
	from, to = decCut(from, 19), decCut(to, 19)
	scan := func(out []decReply, entries []DecHistEntry, isAnswer bool) []decReply {
		for _, e := range entries {
			if e.Heading == "" || !decAnswers(e, id, isAnswer) {
				continue
			}
			if t := decCut(decFirstWord(e.Heading), 19); t >= from && (to == "" || t < to) {
				key := decEntryKey(e)
				out = append(out, decReply{Heading: e.Heading, Body: decOwn(e), Shared: !isAnswer && decShared(e, id) && key != h.Confirmed, Astray: !isAnswer && decAstray(e, id), Among: decAmong(e, id), entry: key, nulless: e.nulless})
			}
		}
		return out
	}
	out := scan(scan(nil, h.Requests, false), h.Answers, true)
	has := func(l []decReply, r decReply, words bool) bool {
		// Only the reading with the NULs dropped is compared so: the others hold for a copy that differs by a NUL.
		same := func(a, b string) bool { return a == b || r.nulless && decNulless(a) == b }
		return slices.ContainsFunc(l, func(o decReply) bool {
			return o.Shared == r.Shared && same(o.entry, r.entry) && (!words || slices.EqualFunc(o.Body, r.Body, same))
		})
	}
	var held []decReply
	for _, r := range scan(scan(nil, h.RequestsByBytes, false), h.AnswersByBytes, true) {
		if !has(out, r, !newest) && !has(held, r, false) {
			held = append(held, decReply{Heading: r.Heading, Shared: r.Shared, Astray: r.Astray, Among: r.Among, entry: r.entry, nulless: r.nulless})
		}
	}
	if !newest {
		return append(out, held...)
	}
	at := func(r decReply) string { return decCut(decFirstWord(r.Heading), 19) }
	var last []decReply
	for _, r := range append(out, held...) {
		if len(last) == 0 || last[0].Shared && !r.Shared || last[0].Shared == r.Shared && at(r) >= at(last[0]) {
			last = []decReply{r}
		}
	}
	return last
}

// decAgrees: the reply's one non-blank line is a literal the block's (Recommended) line carries.
func decAgrees(body []string, id string, lits []string) bool {
	one, n := "", 0
	for _, l := range body {
		if l = base.TrimSpaceC(l); l != "" {
			one = l
			n++
		}
	}
	if n != 1 {
		return false
	}
	if rest, ok := strings.CutPrefix(one, id+":"); ok {
		one = base.TrimLeftSpaceC(rest)
	}
	one = strings.TrimSuffix(one, " (Recommended)")
	for _, l := range lits {
		if l != "" && l == one {
			return true
		}
	}
	return false
}

// decLateOpen picks the first reply made after the act that the entry does not dispose of. A reply is
// disposed of when a Late answer line names its heading and it is the recommended literal itself.
func decLateOpen(replies []decReply, e DecEntry, id string, lits []string) (decReply, bool) {
	named := map[string]bool{}
	for _, l := range e.LateAnswers {
		named[strings.TrimPrefix(l, "## ")] = true
	}
	for _, r := range replies {
		if named[r.Heading] && decAgrees(r.Body, id, lits) {
			continue
		}
		return r, true
	}
	return decReply{}, false
}

// decNear is the first heading of a history dated from lo to hi ("" is no upper bound). With untagged, a
// request the hook tagged to a decision is passed over.
func decNear(entries []DecHistEntry, lo, hi string, untagged bool) string {
	for _, e := range entries {
		t := decFirstWord(e.Heading)
		if e.Heading == "" || t < lo || (hi != "" && t > hi) {
			continue
		}
		tagged := false
		for _, f := range e.Fields {
			if strings.HasPrefix(f, "- Pending decision: ") {
				tagged = true
			}
		}
		if untagged && tagged {
			continue
		}
		return e.Heading
	}
	return ""
}

// decAdvise turns the time of an operator message after the act, tagged to no decision, into the line the
// lead reads. It refuses nothing. A captured answer to another question and a message tagged to a decision
// are not it; then the next untagged request is. "" when there is nothing to show.
func decAdvise(h decHists, late string) string {
	sec, ok := decEpoch(late)
	if late == "" || !ok {
		return ""
	}
	lo, hi := decISO(sec-300), decISO(sec+300)
	m := decNear(h.Requests, lo, hi, true)
	if m == "" && (decNear(h.Answers, lo, hi, true) != "" || decNear(h.Requests, lo, hi, false) != "") {
		if m = decNear(h.Requests, late, "", true); m == "" {
			return ""
		}
		late = decToSpace(m)
	}
	line := "LATE-OPERATOR-RECORD " + late
	if m != "" {
		line += " " + m
	}
	return line
}

// decActBefore: the act's time, as the steering check dated it, is a time before the moment this check
// started (both as digits, year first). A call made by this very check is not the act.
func decActBefore(act, started string) bool {
	digits := make([]byte, 0, 14)
	for _, c := range []byte(act) {
		if c >= '0' && c <= '9' && len(digits) < 14 {
			digits = append(digits, c)
		}
	}
	if len(digits) == 0 {
		return false
	}
	a, _ := strconv.ParseInt(string(digits), 10, 64)
	s, _ := strconv.ParseInt(started, 10, 64)
	return a < s
}

// decMayRerun: an act already checked may run again under its decision only when it is a merge that ran
// and failed, and the check on record is for this same command.
func decMayRerun(cmd string, e DecEntry) bool {
	const merge = "gh pr merge "
	if !strings.HasPrefix(cmd, merge) {
		return false
	}
	s := cmd + ":" + e.ActResult
	if strings.HasSuffix(s, "rc=0") || strings.HasSuffix(s, ":") || strings.HasSuffix(s, ":-") {
		return false
	}
	rest := s[len(merge):]
	colon := strings.Index(rest, ":")
	if colon < 0 || !strings.Contains(rest[colon+1:], "rc=") {
		return false
	}
	return strings.HasSuffix(e.ActCheck, " MATCH "+cmd)
}

// decActFailed: the entry records an act that was checked, ran and failed.
func decActFailed(e DecEntry) bool {
	s := e.ActCheck + ":" + e.ActResult
	if e.ActCheck == "" || strings.HasSuffix(s, " rc=0") {
		return false
	}
	return strings.Contains(s, " rc=")
}
