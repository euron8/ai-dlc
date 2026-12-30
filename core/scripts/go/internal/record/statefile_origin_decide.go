package record

import (
	"encoding/json"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// StatefileOrigin is the harness-origin declaration: how a prompt the harness raised itself opens. Its
// values live in the declaration alone; no Go file holds one.
type StatefileOrigin struct {
	Prefixes         []string
	CopyScanExempt   []string
	Frame            string // the hand-back frame line
	AgentMessageFrom string // the agent-message prefix up to its from attribute
}

// StatefileOriginParse reads the declaration's bytes. A declaration that is not a JSON object, or has no
// prefix that is a string, is StatefileMalformed.
func StatefileOriginParse(data []byte) (StatefileOrigin, error) {
	var raw struct {
		Prefixes []json.RawMessage `json:"prefixes"`
		Exempt   []json.RawMessage `json:"copy_scan_exempt"`
		Handback struct {
			Frame string `json:"frame"`
			From  string `json:"agent_message_from"`
		} `json:"handback"`
	}
	if !strings.HasPrefix(base.TrimSpaceC(string(data)), "{") || json.Unmarshal(data, &raw) != nil {
		return StatefileOrigin{}, StatefileMalformed
	}
	o := StatefileOrigin{Frame: raw.Handback.Frame, AgentMessageFrom: raw.Handback.From}
	strs := func(in []json.RawMessage) (out []string) {
		for _, r := range in {
			var s string
			if json.Unmarshal(r, &s) == nil && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	o.Prefixes, o.CopyScanExempt = strs(raw.Prefixes), strs(raw.Exempt)
	if len(o.Prefixes) == 0 {
		return StatefileOrigin{}, StatefileMalformed
	}
	return o, nil
}

// statefileNotificationName is the element a completed background task is reported in, without its angle
// bracket: the declaration holds the opening tag, and the tag is taken from there.
const statefileNotificationName = "task" + "-" + "notification"

// NotificationTag is the opening tag of a task notification as the declaration spells it: the first prefix
// that is the notification's name after its angle bracket. ok is false when the declaration names none.
func (o StatefileOrigin) NotificationTag() (tag string, ok bool) {
	for _, p := range o.Prefixes {
		if strings.TrimPrefix(p, "<") == statefileNotificationName {
			return p, true
		}
	}
	return "", false
}

var (
	statefileNoteStatusRE = regexp.MustCompile(`<status>([^<]*)</status>`)
	statefileNoteIDRE     = regexp.MustCompile(`<tool-use-id>([^<]*)</tool-use-id>`)
)

const (
	statefileNoteDone  = "completed"
	statefileNoteSpace = " \t\r\n"
)

// statefileNoteFree are the fields of a notification whose text is a teammate's: nothing from the first of
// them on is the harness's own word.
var statefileNoteFree = []string{"<summary>", "<result>"}

// StatefileCompletedNotifications returns the tool-use id of every dispatch that a task notification in the
// transcript reports as completed, in the order found. tag is the notification's opening tag from the
// declaration.
//
// A wrong id here hides a live teammate, so only what the harness itself wrote counts: a line of the session
// (type user, no sidechain) whose text, after leading white space alone, OPENS with the tag, and only the
// FIRST element of that text. The id and the status are that element's own, the first of each ahead of its
// summary, its result and its closing tag: what a teammate's text quotes, a closing tag and whole
// notifications included, is never reached. A text with no closing tag holds no whole notification.
//
// What this reads as none: a second notification in one text, and one behind anything but white space. Such
// a teammate stays counted as live until its stopped row is written, which refuses and never hides.
func StatefileCompletedNotifications(lines []TranscriptLine, tag string) []string {
	if tag == "" {
		return nil
	}
	open, shut := tag+">", "</"+strings.TrimPrefix(tag, "<")+">"
	var out []string
	for _, l := range lines {
		if l.Type != "user" || l.Sidechain {
			continue
		}
		for _, text := range statefileMessageTexts(l) {
			text = strings.TrimLeft(text, statefileNoteSpace)
			if !strings.HasPrefix(text, open) || !strings.Contains(text, shut) {
				continue
			}
			head := text[len(open):]
			for _, stop := range append([]string{shut}, statefileNoteFree...) {
				if i := strings.Index(head, stop); i >= 0 {
					head = head[:i]
				}
			}
			if strings.Contains(head, open) {
				continue
			}
			status := statefileNoteStatusRE.FindStringSubmatch(head)
			id := statefileNoteIDRE.FindStringSubmatch(head)
			if status != nil && status[1] == statefileNoteDone && id != nil && id[1] != "" {
				out = append(out, id[1])
			}
		}
	}
	return out
}

// statefileMessageTexts: the texts of a line's message: its content when that is a string, else the text of
// each text block.
func statefileMessageTexts(l TranscriptLine) []string {
	content := l.Message()["content"]
	var s string
	if json.Unmarshal(content, &s) == nil {
		return []string{s}
	}
	var out []string
	for _, b := range l.Blocks() {
		if b.Type != "text" {
			continue
		}
		var t string
		if json.Unmarshal(b.Fields["text"], &t) == nil {
			out = append(out, t)
		}
	}
	return out
}
