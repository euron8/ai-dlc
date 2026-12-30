package steer

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// Origin is what tells a prompt the harness raised from one a person typed. Its prefixes and its teammate
// tag come from the harness-origin declaration at run time; no file of this package holds one.
type Origin struct {
	Prefixes    []string // a prompt opening with one of these was raised by the harness
	TeammateTag string   // a prompt holding this anywhere is a teammate's traffic
}

// originTeammateName is the element a teammate's message arrives in, without its angle bracket: the
// declaration holds the opening tag, and the tag is taken from there.
const originTeammateName = "teammate" + "-" + "message"

// CompactResumeOpening is how the prompt the harness writes after a compaction opens. It is in no
// declaration.
const CompactResumeOpening = "This session is being continued from a previous conversation"

// OriginOf takes what the predicates need from the declaration. A declaration that names no teammate tag
// is an error: without the tag the rule would read every such message as the operator's.
func OriginOf(o record.StatefileOrigin) (Origin, error) {
	for _, p := range o.Prefixes {
		if strings.TrimPrefix(p, "<") == originTeammateName {
			return Origin{Prefixes: o.Prefixes, TeammateTag: p}, nil
		}
	}
	return Origin{}, errors.New("the harness-origin declaration names no teammate tag")
}

// The harness's reminder blocks, as the citation cuts them: from an opening tag to the next closing one. It is the
// cut of the program the citation replaces, and stays so: words this cut drops and reminderCut keeps are no
// quote the operator can be cited for.
var reminderRe = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)

const (
	reminderOpen  = "<system-reminder>"
	reminderClose = "</system-reminder>"
)

// reminderCut drops the harness's reminder blocks and keeps what a person wrote about one. A block ends at a
// closing tag. It starts at the first opening tag since the block before that has its line to itself, as the
// harness writes one, else at the last opening tag: an opening tag named in the operator's words is text, and the
// words after it are kept. A tag with no partner is text.
func reminderCut(raw string) string {
	var b strings.Builder
	for {
		end := strings.Index(raw, reminderClose)
		if end < 0 {
			return b.String() + raw
		}
		next := end + len(reminderClose)
		at := reminderLine(raw[:end])
		if at < 0 {
			at = strings.LastIndex(raw[:end], reminderOpen)
		}
		if at < 0 {
			at = next // no block: the closing tag is text
		}
		b.WriteString(raw[:at])
		raw = raw[next:]
	}
}

// reminderLine is where the first opening tag stands that has its line to itself, from the start of the text or
// of a line to the line's end; -1 for none.
func reminderLine(text string) int {
	for from := 0; ; {
		i := strings.Index(text[from:], reminderOpen+"\n")
		if i < 0 {
			return -1
		}
		if at := from + i; at == 0 || text[at-1] == '\n' {
			return at
		}
		from += i + len(reminderOpen)
	}
}

// OperatorPrompt is the text of a prompt when a person typed it, and "" when the harness or a teammate
// raised it: reminder blocks are cut, the ends trimmed, and a prompt that opens with a declared prefix,
// holds the teammate tag, or opens as the compaction prompt is refused.
func OperatorPrompt(o Origin, raw string) string { return promptOf(o, reminderCut(raw)) }

// citedPrompt is OperatorPrompt for the citation: the same text less what only reminderCut keeps.
func citedPrompt(o Origin, raw string) string {
	return promptOf(o, reminderRe.ReplaceAllString(raw, ""))
}

// promptOf is the prompt left when the reminder blocks are cut.
func promptOf(o Origin, cut string) string {
	txt := trimSpace(cut)
	if txt == "" {
		return ""
	}
	for _, p := range o.Prefixes {
		if p != "" && strings.HasPrefix(txt, p) {
			return ""
		}
	}
	if o.TeammateTag != "" && strings.Contains(txt, o.TeammateTag) {
		return ""
	}
	if strings.HasPrefix(txt, CompactResumeOpening) {
		return ""
	}
	return txt
}

// free is the text of a user record that could be a person's, "" for any other: one the harness marked as its
// own, one that carries a tool result. A harness or a teammate prompt is still in it: promptOf refuses those.
func (r rec) free() string {
	if r.kind != "user" || r.meta || r.hasResult() {
		return ""
	}
	return r.typedText()
}

// typed is the operator's words in this record, "" for none; cited is the same as the citation reads them.
func (r rec) typed(o Origin) string { return OperatorPrompt(o, r.free()) }
func (r rec) cited(o Origin) string { return citedPrompt(o, r.free()) }

// queued is a message the operator typed while the lead was mid-turn: a queued-command attachment whose
// origin kind is exactly "human". Any other kind, and no origin at all, is another session or the harness.
func (r rec) queued(o Origin) string {
	return citedPrompt(o, queuedByPerson(r.kind, r.attach))
}

// QueuedByPerson is a message a person typed while the session was working, as written, reminder blocks and all; ""
// for any other line. Whether the line is a teammate's is for the caller to ask.
func QueuedByPerson(l record.TranscriptLine) string {
	return queuedByPerson(l.Type, jsObject(l.Fields["attachment"]))
}

func queuedByPerson(kind string, attach map[string]json.RawMessage) string {
	if t, _ := jsString(attach["type"]); kind != "attachment" || t != "queued_command" {
		return ""
	}
	if from, _ := jsString(jsObject(attach["origin"])["kind"]); from != "human" {
		return ""
	}
	prompt, _ := jsString(attach["prompt"])
	return prompt
}

const commandOpen = "<command-"

var commandArgsRe = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)

// commandArgs is what the operator typed after a slash command: the argument side of the command envelope
// only, never the command's name and never a command's output.
func (r rec) commandArgs() string {
	if r.kind != "user" || r.hasResult() {
		return ""
	}
	txt := trimSpace(reminderRe.ReplaceAllString(r.typedText(), ""))
	if !strings.HasPrefix(txt, commandOpen) {
		return ""
	}
	var out []string
	for _, m := range commandArgsRe.FindAllStringSubmatch(txt, -1) {
		out = append(out, m[1])
	}
	return trimSpace(strings.Join(out, " "))
}

var answerRe = pattern(`"\s*=\s*"([^"]*)"`)

// answersOf is the answer side of every question-and-answer pair in one result block. The question side is
// text the lead wrote and is never returned.
func (b block) answersOf() []string {
	raw, ok := jsString(b.content)
	if !ok {
		list, _ := jsList(b.content)
		parts := make([]string, len(list))
		for i, x := range list {
			o := jsObject(x)
			if t, _ := jsString(o["type"]); t == "text" {
				parts[i], _ = jsString(o["text"])
			}
		}
		raw = strings.Join(parts, " ")
	}
	var out []string
	for _, m := range answerRe.FindAllStringSubmatch(raw, -1) {
		out = append(out, m[1])
	}
	return out
}

// OperatorTyped is the audit's reading of a transcript line: the words a person freely typed, or "". A
// subagent's line carries none.
func OperatorTyped(o Origin, l record.TranscriptLine, zone *time.Location) string {
	if sidechain(l) {
		return ""
	}
	return newRec(l, zone).typed(o)
}

// OperatorCitable is the citation's reading: the typed words, else the answers to the questions whose tool
// use ids are in asked, else a slash command's arguments, else a queued human message. A subagent's line
// carries none.
func OperatorCitable(o Origin, l record.TranscriptLine, asked map[string]bool, zone *time.Location) string {
	if sidechain(l) {
		return ""
	}
	r := newRec(l, zone)
	if t := r.cited(o); t != "" {
		return t
	}
	var answers []string
	if r.kind == "user" {
		for _, b := range r.blocks {
			if b.kind == "tool_result" && asked[b.useID] {
				answers = append(answers, b.answersOf()...)
			}
		}
	}
	if t := trimSpace(strings.Join(answers, " ")); t != "" {
		return t
	}
	if t := r.commandArgs(); t != "" {
		return t
	}
	return r.queued(o)
}

var (
	routingArgsRe  = regexp.MustCompile(`^(resume|handoff)$`)
	routingTypedRe = regexp.MustCompile(`^/ai-dlc( (resume|handoff))?$`)
)

// OperatorAnswers says whether citable text, normalised, can be an answer to the decision id: it is no
// bare routing command (a slash command whose whole argument is resume or handoff, or that command typed
// while the lead was mid-turn), and it names this id or no decision id at all. fromArgs: the text is a
// slash command's arguments.
func OperatorAnswers(normalised string, fromArgs bool, id string) bool {
	return !routingCommand(normalised, fromArgs) && namesDecisionOrNone(normalised, id)
}

// routingCommand says whether normalised text is a bare routing command.
func routingCommand(normalised string, fromArgs bool) bool {
	if fromArgs {
		return routingArgsRe.MatchString(normalised)
	}
	return routingTypedRe.MatchString(normalised)
}

// namesDecisionOrNone says whether normalised text names this id or no decision id at all.
func namesDecisionOrNone(normalised, id string) bool {
	ids := decisionIDs(normalised)
	if len(ids) == 0 {
		return true
	}
	want := base.LowerASCII(id)
	for _, x := range ids {
		if x == want {
			return true
		}
	}
	return false
}

var decisionIDRe = regexp.MustCompile(`dp-[0-9]+-[0-9]+`)

// decisionIDs lists the decision ids a normalised text names: each not preceded by a letter, digit, `_`,
// `.` or `-`.
func decisionIDs(t string) []string {
	var out []string
	for _, m := range decisionIDRe.FindAllStringIndex(t, -1) {
		if m[0] > 0 {
			if c := t[m[0]-1]; c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-' {
				continue
			}
		}
		out = append(out, t[m[0]:m[1]])
	}
	return out
}
