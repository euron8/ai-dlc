package record

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// Task notices as the end of a turn reads them: which tasks the queued texts name as ended, and which notices still wait
// to be delivered.

// LifeNotice is one task notice the harness put in the session's queue, or one id a queued text names.
type LifeNotice struct {
	Line      int    // its place among the lines handed in
	Stamp     string // that line's time as written
	Task, Use string // the task's id and the tool use that started it; "" for one the notice does not give
}

// LifeNoticeSet is what the queue's lines say.
type LifeNoticeSet struct {
	// Named is every tool use and task id that stands between a notice's own marks anywhere in a queued text, whether
	// or not that text is a notice. One can be a quotation, so a name may say that a running task ended, and never
	// that an ended one runs.
	Named   []LifeNotice
	Waiting []LifeNotice // the notices, strictly read, that are not delivered and not taken out
}

var (
	lifeNoticeTaskRE = regexp.MustCompile(`<task-id>([^<]*)</task-id>`)
	lifeNamedTaskRE  = regexp.MustCompile(`<task-id>([^<]+)</task-id>`)
	lifeNamedUseRE   = regexp.MustCompile(`<tool-use-id>([^<]+)</tool-use-id>`)
)

// lifeNoticeRead reads one queued text as a notice, by the rule StatefileCompletedNotifications has for what a
// notice is: after leading white space alone the text opens with the tag, only its first element counts, and the
// ids are that element's own, ahead of its summary, its result and its closing tag. The status is not asked for:
// a notice of a task that failed or was stopped waits like any other.
func lifeNoticeRead(text, tag string) (n LifeNotice, ok bool) {
	open, shut := tag+">", "</"+strings.TrimPrefix(tag, "<")+">"
	text = strings.TrimLeft(text, statefileNoteSpace)
	if tag == "" || !strings.HasPrefix(text, open) || !strings.Contains(text, shut) {
		return n, false
	}
	head := text[len(open):]
	for _, stop := range append([]string{shut}, statefileNoteFree...) {
		if i := strings.Index(head, stop); i >= 0 {
			head = head[:i]
		}
	}
	if strings.Contains(head, open) {
		return n, false
	}
	if m := lifeNoticeTaskRE.FindStringSubmatch(head); m != nil {
		n.Task = m[1]
	}
	if m := statefileNoteIDRE.FindStringSubmatch(head); m != nil {
		n.Use = m[1]
	}
	return n, n.Task != "" || n.Use != ""
}

// LifeNamedUses is every tool use named between a notice's own marks anywhere in a transcript's bytes: on a line of
// a teammate, a copied one, or one that is no JSON object, too. A name that runs over a line end is none.
func LifeNamedUses(data []byte) (ids []string) {
	for _, m := range lifeNamedUseRE.FindAllSubmatch(data, -1) {
		if !bytes.ContainsRune(m[1], '\n') {
			ids = append(ids, string(m[1]))
		}
	}
	return ids
}

// LifeNotices reads the queue's lines of a session. tag is a notice's opening tag from the declaration; with
// none, nothing is a notice, and Named is the same. A notice waits until a line takes out its very text, a user's line holds that text,
// or the queue was emptied or something was done to it that is not known. One behind white space never waits.
func LifeNotices(lines []TranscriptLine, tag string) (set LifeNoticeSet) {
	type item struct {
		LifeNotice
		text string
	}
	var queue []item
	for i, l := range lines {
		if l.Sidechain {
			continue
		}
		if l.Type == "user" {
			for _, text := range statefileMessageTexts(l) {
				queue = slices.DeleteFunc(queue, func(q item) bool { return strings.Contains(text, q.text) })
			}
		}
		if l.Type != "queue-operation" {
			continue
		}
		var op, text, stamp string
		_ = json.Unmarshal(l.Fields["operation"], &op)
		_ = json.Unmarshal(l.Fields["content"], &text)
		_ = json.Unmarshal(l.Fields["timestamp"], &stamp)
		switch op {
		case "enqueue":
			for _, m := range lifeNamedUseRE.FindAllStringSubmatch(text, -1) {
				set.Named = append(set.Named, LifeNotice{Line: i, Use: m[1]})
			}
			for _, m := range lifeNamedTaskRE.FindAllStringSubmatch(text, -1) {
				set.Named = append(set.Named, LifeNotice{Line: i, Task: m[1]})
			}
			if n, ok := lifeNoticeRead(text, tag); ok && strings.HasPrefix(text, tag) {
				n.Line, n.Stamp = i, stamp
				queue = append(queue, item{n, text})
			}
		case "remove":
			queue = slices.DeleteFunc(queue, func(q item) bool { return q.text == text })
		case "dequeue":
		default:
			queue = nil
		}
	}
	for _, q := range queue {
		set.Waiting = append(set.Waiting, q.LifeNotice)
	}
	return set
}

// LifeBound says whether a row of the spawn ledger binds its dispatch to a role, as InflightLive reads the row.
func LifeBound(r SpawnRow) bool { return inflightLiveRow(r) }
