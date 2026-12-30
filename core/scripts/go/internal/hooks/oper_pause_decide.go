package hooks

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

const (
	operPauseKindSkipped = "PAUSE_SKIPPED"
	operPauseTyped       = "(typed)" // the command field of a message that is no slash command
	operPauseFirstBytes  = 120
	operPauseCommandMax  = 64
)

// operPauseShellText is text as the shell held it: no NUL, and no line end at its end.
func operPauseShellText(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}

// operPauseJSON is a value as one line of JSON.
func operPauseJSON(v []byte) string {
	var b bytes.Buffer
	if json.Compact(&b, v) != nil {
		return ""
	}
	return strings.ToValidUTF8(b.String(), "\uFFFD")
}

// operPauseRaw is the prompt as typed. The frame leaves a prompt that is no string empty; it is read here as
// its JSON, so that it is recorded and pauses. null and false are no prompt.
func operPauseRaw(prompt string, payload []byte) string {
	if prompt == "" {
		var m map[string]json.RawMessage
		if json.Unmarshal(payload, &m) == nil {
			if v := string(m["prompt"]); v != "" && v != "null" && v != "false" && v[0] != '"' {
				prompt = operPauseJSON(m["prompt"])
			}
		}
	}
	return operPauseShellText(prompt)
}

// The tags of a reminder block.
const (
	operPauseOpen  = "<system-" + "reminder>"
	operPauseClose = "</system-" + "reminder>"
)

// operPauseStrip cuts every reminder block, across lines, and leaves the rest as it is. A block runs from the nearest
// opening tag before a closing one: a tag the operator only mentions above a block is text, and so is all that stands
// between the two. A tag with no partner is text.
func operPauseStrip(raw string) string {
	var b strings.Builder
	for {
		end := strings.Index(raw, operPauseClose)
		if end < 0 {
			return b.String() + raw
		}
		next := end + len(operPauseClose)
		if at := strings.LastIndex(raw[:end], operPauseOpen); at >= 0 {
			b.WriteString(raw[:at])
		} else {
			b.WriteString(raw[:next])
		}
		raw = raw[next:]
	}
}

// operPauseClass is what a prompt is.
type operPauseClass int

const (
	operPauseProse   operPauseClass = iota // a person typed it, or nothing says otherwise
	operPauseEmpty                         // nothing but white space and reminder blocks
	operPauseHarness                       // it opens with a prefix the harness-origin declaration names
)

// operPauseClassOf tells a prompt the harness raised from one a person typed. It is narrower than
// steer.OperatorPrompt, which also refuses text that holds the teammate tag anywhere or opens as the prompt
// after a compaction: here a message that only mentions a harness word is the operator's and pauses. White
// space is cut before the prefix on its own line only, and only the six bytes of the C locale are space.
func operPauseClassOf(raw string, prefixes []string) operPauseClass {
	text := operPauseStrip(raw)
	if base.TrimSpaceC(text) == "" {
		return operPauseEmpty
	}
	text = strings.TrimLeft(text, strings.ReplaceAll(base.SpacesC, "\n", ""))
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(text, p) {
			return operPauseHarness
		}
	}
	return operPauseProse
}

// operPauseSplit parts a slash command from what follows it. The command never holds a space of either
// locale, so the entry's heading keeps its four fields; it is cut at 64 characters. Only the
// command word is shortened, never the body. A message that is no command is all body.
func operPauseSplit(raw string) (command, body string) {
	text := operPauseStrip(raw)
	if !strings.HasPrefix(raw, "/") {
		return operPauseTyped, operPauseShellText(text)
	}
	line, rest, more := strings.Cut(text, "\n")
	command, line = line, ""
	if i := strings.IndexFunc(command, base.IsSpaceEither); i >= 0 {
		_, n := utf8.DecodeRuneInString(command[i:])
		command, line = command[:i], base.TrimLeftSpaceC(command[i+n:])
	}
	if r := []rune(command); len(r) > operPauseCommandMax {
		command = string(r[:operPauseCommandMax])
	}
	if more {
		line += "\n" + rest
	}
	return command, operPauseShellText(line)
}

// operPauseDecision is a timed decision made on the lead's recommendation. Open: it still waits, neither proceeded
// on nor reversed, not taken or checked for its act.
type operPauseDecision struct {
	ID   string
	Open bool
}

// operPauseTimed is the timed decisions, in the entries' order, open or not: a reply that names one answers it. An
// entry goes by the id on its last open window line. The "### " parts under one "## " heading are read together:
// see operPauseHeading.
func operPauseTimed(entries []record.DecEntry) []operPauseDecision {
	var out []operPauseDecision
	for _, parts := range operPauseGroups(entries) {
		out = append(out, operPauseHeading(parts)...)
	}
	return out
}

// operPauseGroups is the entries by "## " heading, each with its "### " parts.
func operPauseGroups(entries []record.DecEntry) [][]record.DecEntry {
	var out [][]record.DecEntry
	for from := 0; from < len(entries); {
		to := from + 1
		for to < len(entries) && entries[to].File == entries[from].File && strings.HasPrefix(entries[to].Text[0], "### ") {
			to++
		}
		out = append(out, entries[from:to])
		from = to
	}
	return out
}

// operPauseHeading is the timed decisions under one heading, each id once. What the last open window lacks is taken
// from the parts beside it. A part that closes a decision closes the one its own window lines name, open or closed,
// and every one when it names none; a decision whose lines are spread is closed by any part that proceeded.
func operPauseHeading(parts []record.DecEntry) []operPauseDecision {
	last := -1
	var decided, recommended, over, all bool
	var closed []string
	for i, e := range parts {
		decided, recommended = decided || e.Decided, recommended || e.Recommended
		if e.WindowOpen {
			last = i
		}
		over = over || e.Proceeded != ""
		if e.Proceeded != "" || e.ActCheck != "" || e.NotTakenSet || e.Reversed != "" {
			ids := record.OperWindowIDs(e)
			closed = append(closed, ids...)
			all = all || len(ids) == 0
		}
	}
	var out []operPauseDecision
	for i, e := range parts {
		joined := i == last && decided && recommended
		if !e.WindowOpen || !joined && !(e.Decided && e.Recommended) {
			continue
		}
		open := !all && !slices.Contains(closed, e.OpenID) && (record.DecEntryOpen(e) || joined && !over)
		if at := slices.IndexFunc(out, func(d operPauseDecision) bool { return d.ID == e.OpenID }); at >= 0 {
			out[at].Open = out[at].Open || open
		} else {
			out = append(out, operPauseDecision{e.OpenID, open})
		}
	}
	return out
}

// operPauseIDs lists the timed decisions the text names, in the entries' order, in either letter case. An id
// inside a longer id or word is not named.
func operPauseIDs(text string, entries []record.DecEntry) []string {
	low := base.LowerASCII(text)
	var out []string
	for _, d := range operPauseTimed(entries) {
		re := regexp.MustCompile(`(^|[^a-z0-9_.-])` + regexp.QuoteMeta(base.LowerASCII(d.ID)) + `($|[^0-9])`)
		if !slices.Contains(out, d.ID) && re.MatchString(low) {
			out = append(out, d.ID)
		}
	}
	return out
}

// operPauseReplyTo is the decisions a message is recorded for, by the kind of line each gets.
type operPauseReplyTo struct {
	IDs    []string // answered
	Shared []string // several are open, and the words name none
	Scope  string   // the one of those whose scope the words confirm
	Astray []string // the only one open, where the words name only others
}

// lines is the lines the message's entry carries.
func (r operPauseReplyTo) lines() []string {
	var out []string
	add := func(tag string, ids ...string) {
		for _, id := range ids {
			out = append(out, tag+id)
		}
	}
	add("- Pending decision: ", r.IDs...)
	if r.Scope != "" {
		add(record.DecScopeTag, r.Scope)
	}
	add(record.DecSharedTag, r.Shared...)
	add(record.DecAstrayTag, r.Astray...)
	return out
}

// operPauseAnswered is the decisions a reply answers. own is the body without the lines of a quoted entry: the
// ones it names win, then the ones named anywhere in the body, so that a reply that quotes an entry and names it
// in no word of its own still answers it. Naming none, it answers the one open decision. With several open it may
// answer any of them, and those are shared: the open ones these words can answer by the ids named in the whole body,
// quoted lines included, so words that name some other decision answer none. The steering check looks at the operator's
// own lines alone, so the two can differ. Where one is open and the words name only others, a closed one or none there is, it
// is astray: the check of the open one shows the words, and nobody takes them as its answer. Of several open ones the
// decision whose scope the words confirm is told apart. A command that resumes or hands off a session answers none it does not name, and
// one id open alone, but under two headings, gets no answer.
func operPauseAnswered(command, body, own string, entries []record.DecEntry) operPauseReplyTo {
	var ids []string
	for _, text := range []string{own, body} {
		if ids := operPauseIDs(text, entries); len(ids) > 0 {
			return operPauseReplyTo{IDs: ids}
		}
	}
	if strings.HasPrefix(command, "/") {
		switch base.LowerASCII(operPauseNoSpace(body)) {
		case "resume", "handoff":
			return operPauseReplyTo{}
		}
	}
	headings := 0
	for _, d := range operPauseTimed(entries) {
		if !d.Open {
			continue
		}
		headings++
		if !slices.Contains(ids, d.ID) {
			ids = append(ids, d.ID)
		}
	}
	said := steer.QuoteNormal(body)
	other := func(id string) bool { return !steer.OperatorAnswers(said, strings.HasPrefix(command, "/"), id) }
	switch {
	case headings == 1 && other(ids[0]):
		return operPauseReplyTo{Astray: ids}
	case headings < 2:
		return operPauseReplyTo{IDs: ids}
	case len(ids) < 2:
		return operPauseReplyTo{}
	}
	r := operPauseReplyTo{Shared: slices.DeleteFunc(ids, other)}
	if command == operPauseTyped {
		r.Scope = operPauseScope(body, entries)
	}
	r.Shared = slices.DeleteFunc(r.Shared, func(id string) bool { return id == r.Scope })
	return r
}

// operPauseOption is an option line of an entry: its marker, a label it may have, and the option.
var operPauseOption = regexp.MustCompile(`^[ \t]*(?:[-*\x{2022}]|[0-9]+[.)]|[A-Za-z][.)])[ \t]+(?:[A-Za-z0-9]+[:.)][ \t]+)?(.*)$`)

// operPauseScope is the open decision whose scope the message confirms, where only that decision can be meant: the message
// is the confirmation and nothing else; one open decision recommends an option that opens with it, and no other option there
// holds those words; no other decision, open or closed, is under its heading, and it is under no other; and no other open
// decision speaks of a scope. "" otherwise.
func operPauseScope(body string, entries []record.DecEntry) string {
	words := record.DecScopeWords(body)
	if words == "" {
		return ""
	}
	found := ""
	var elsewhere []string // the ids of the windows under the other headings
	for _, parts := range operPauseGroups(entries) {
		open, recommends, holds := false, 0, 0
		var windows, text []string
		for _, d := range operPauseHeading(parts) {
			open = open || d.Open
		}
		for _, e := range parts {
			windows, text = append(windows, record.OperWindowIDs(e)...), append(text, e.Text...)
		}
		for _, l := range text {
			m := operPauseOption.FindStringSubmatch(base.TrimRightSpaceC(l))
			if m == nil || !operPauseHolds(m[1], words) {
				continue
			}
			holds++
			if strings.HasPrefix(m[1], words) && strings.HasSuffix(m[1], " "+steer.DecisionRecommended) {
				recommends++
			}
		}
		switch {
		case open && recommends == 1 && holds == 1 && found == "" && len(slices.Compact(slices.Clone(windows))) == 1:
			found = windows[0]
		case open && strings.Contains(base.LowerASCII(strings.Join(text, "\n")), "scope"):
			return ""
		default:
			elsewhere = append(elsewhere, windows...)
		}
	}
	if slices.Contains(elsewhere, found) {
		return ""
	}
	return found
}

// operPauseHolds: the option holds the confirmation, and not one of a sprint whose number only begins the same.
func operPauseHolds(option, words string) bool {
	for {
		i := strings.Index(option, words)
		if i < 0 {
			return false
		}
		option = option[i+len(words):]
		if option == "" || !base.IsDigitC(option[0]) {
			return true
		}
	}
}

func operPauseNoSpace(s string) string {
	return strings.Map(func(r rune) rune {
		if base.IsSpaceEither(r) {
			return -1
		}
		return r
	}, s)
}

// operPauseOwn is the lines of a split message that are not of a quoted entry.
func operPauseOwn(lines []record.DecHistLine) string {
	var b strings.Builder
	for _, l := range lines {
		if !l.Quoted {
			b.WriteString(l.Text + "\n")
		}
	}
	return b.String()
}

// operPauseQuoteCounts is what is told when no history says whether a text quotes an entry; the read's error follows it.
const operPauseQuoteCounts = "a quoted entry counts as the operator's own words when a request for a handoff is looked for"

// operPauseOwnRuns is the unbroken runs of a text's own lines, less the entries it quotes, none when it says nothing else: each
// is judged by itself, for the words on two sides of a quote are no one text. split is steer.OwnLines's. With its error, a
// history that cannot be read, the whole text is the one run.
func operPauseOwnRuns(split func(string) ([]record.DecHistLine, error), text string) (runs []string, err error) {
	whole := []string{text}
	lines, err := split(text)
	if err == nil {
		whole = steer.OwnRuns(lines)
	}
	for _, r := range whole {
		if r = base.TrimSpaceC(r); r != "" {
			runs = append(runs, r)
		}
	}
	return runs, err
}

// operPauseEntry is one message's entry in the history of requests.
func operPauseEntry(at, session, command, body string, to operPauseReplyTo) record.DecHistEntry {
	return record.DecHistEntry{
		Heading: at + " -- " + command,
		Before:  []string{"- Session: " + record.OperOneLine(session)},
		After:   to.lines(),
		Body:    body,
	}
}

// The words a skipped pause gives for the kind of session a message was typed in; "" pauses.
const (
	operPauseNewSession = "new-session"
	operPauseNoMarker   = "none"
)

// operPauseCommanded is the session kind a prompt that is itself the pipeline's or the updater's command
// says. Where a character is a space in one locale only, the answer is the one that pauses.
func operPauseCommanded(raw string) steer.Marker {
	if rest, ok := strings.CutPrefix(raw, "/"+steer.SkillUpdater); ok && (rest == "" || base.IsSpaceC(rest[0])) {
		return steer.MarkerUpdater
	}
	if rest, ok := strings.CutPrefix(raw, "/"+steer.SkillPipeline); ok {
		if r, _ := utf8.DecodeRuneInString(rest); rest == "" || base.IsSpaceEither(r) {
			return steer.MarkerPipeline
		}
	}
	return steer.MarkerNone
}

// operPauseKindOf is the word a session's facts skip the pause with, "" when it is a pipeline's lead. The
// last marker decides; with none, a list of skills that names the pipeline is a lead's.
func operPauseKindOf(f steer.SessionFacts) string {
	switch {
	case f.Marker == steer.MarkerUpdater:
		return steer.SkillUpdater
	case f.Marker == steer.MarkerPipeline, f.AttachPipeline:
		return ""
	}
	return operPauseNoMarker
}

// operPauseFirst is the first 120 bytes of a text on one line. The count is of bytes, as the scripts' was
// under every locale; a character the count falls inside is left out whole.
func operPauseFirst(s string) string {
	if len(s) > operPauseFirstBytes {
		n := operPauseFirstBytes
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		s = s[:n]
	}
	return record.OperOneLine(s)
}

// operPauseRow is one row of the flow log: its heading, its session and its lines, closed by an empty line.
func operPauseRow(at, kind, session string, lines ...string) string {
	return "## " + at + " -- " + kind + "\n- Session: " + record.OperOneLine(session) + "\n" + strings.Join(lines, "\n") + "\n\n"
}

// operPauseSkipClass is the lines of a skip because no person typed the prompt.
func operPauseSkipClass(c operPauseClass, raw string, originLost bool) []string {
	lines := []string{"- Reason: UserPromptSubmit carried no operator prose (empty after stripping system-reminders)"}
	if c == operPauseHarness {
		lines = []string{
			"- Reason: prompt was raised by the harness, not the operator (matched a prefix in schemas/harness-origin.json)",
			"- Preview: " + operPauseFirst(raw),
		}
	}
	if originLost {
		lines = append(lines, "- HARNESS_ORIGIN_UNRESOLVED: schemas/harness-origin.json was not found or could not be read, so no prompt could be",
			"  classified as harness-raised this run. Every prompt was treated as operator prose, which is the",
			"  safe direction and the wrong answer. Reinstall ai-dlc.")
	}
	return lines
}

// operPauseSkipSession is the lines of a skip because the session is no lead's.
func operPauseSkipSession(word, raw string) []string {
	why := "operator prose typed in a session that is not an /ai-dlc session (its transcript's last ai-dlc marker: " + word + ")"
	if word == operPauseNewSession {
		why = "operator prose typed in a new session whose transcript is not written yet (the harness writes it after the first prompt, so no /ai-dlc marker can exist)"
	}
	return []string{
		"- Reason: " + why + "; captured in " + record.HistoryRequestsName + ", no pause",
		"- Preview: " + operPauseFirst(raw),
	}
}

// operPauseLines is the lines of a pause.
func operPauseLines(raw string, originLost, routingLost bool) []string {
	lines := []string{"- Channel: UserPromptSubmit (typed message)", "- Prompt (first 120 chars): " + operPauseFirst(raw)}
	if originLost {
		lines = append(lines, "- HARNESS_ORIGIN_UNRESOLVED: schemas/harness-origin.json was not found or could not be read, so this pause may have been",
			"  raised by the harness rather than the operator and nothing could tell. Reinstall ai-dlc.")
	}
	if routingLost {
		lines = append(lines, "- PAUSE_ROUTING_UNRESOLVED: schemas/pause-routing.json was not found or could not be read, so this pause was recorded",
			"  but the lead was given NO branch instruction with it. Reinstall ai-dlc.")
	}
	return lines
}
