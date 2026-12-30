package hooks

import (
	"encoding/json"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// shcmdAdvAsk is the incoming call as the transcript is judged for it.
type shcmdAdvAsk struct {
	Lead     bool
	ID       string // the call's tool use id
	Home     string
	Kinds    []string // the kinds it holds
	Paths    []string // the deliverables it completes, "" for one that cannot be read
	Anchored bool
	Window   int // turns; 0 for none
}

// shcmdAdvJudged is what the transcript says for the call.
type shcmdAdvJudged struct {
	State record.AdvisorState
	Seen  bool     // the call's own line is in the transcript
	Owed  []string // its kinds that no advisor call covers
}

// shcmdAdvVerdict is what follows from it.
type shcmdAdvVerdict int

const (
	shcmdAdvCleared   shcmdAdvVerdict = iota
	shcmdAdvUnheld                    // owed by an agent that holds neither advisor: no call of its could clear a refusal
	shcmdAdvWithdrawn                 // owed, and the last answer of the built-in advisor was that it is unavailable
	shcmdAdvOwed
)

func (j shcmdAdvJudged) verdict() shcmdAdvVerdict {
	granted := j.State.Grant == record.AdvisorGrantOn
	switch {
	case len(j.Owed) == 0:
		return shcmdAdvCleared
	case !granted && !j.State.Held():
		return shcmdAdvUnheld
	case granted && j.State.Result == record.AdvisorResultUnavailable:
		return shcmdAdvWithdrawn
	}
	return shcmdAdvOwed
}

const shcmdAdvWindowDefault = 10

// shcmdAdvWindow is the window's size from its variable: a whole number in digits, 0 for no window, and the
// default for anything else.
func shcmdAdvWindow(value string) int {
	for i := 0; i < len(value); i++ {
		if !base.IsDigitC(value[i]) {
			return shcmdAdvWindowDefault
		}
	}
	n, err := strconv.Atoi(value)
	if err != nil && value != "" {
		return 1 << 30 // more turns than any transcript holds
	}
	if value == "" {
		return shcmdAdvWindowDefault
	}
	return min(n, 1<<30)
}

// shcmdAdvDone is one recorded gated call.
type shcmdAdvDone struct {
	line  int
	kinds []string
	paths []string // the deliverables it completed; none after the agent was given new work
}

// shcmdAdvJudge folds the transcript's lines, in file order. A recorded call that did not ship is no action:
// one that errored, a refusal by any hook included, unless its result shows that it took effect.
func shcmdAdvJudge(lines []record.TranscriptLine, q shcmdAdvAsk) shcmdAdvJudged {
	var out shcmdAdvJudged
	done := map[string]*shcmdAdvDone{}
	edits := map[string]int{} // a teammate's edits that did not error, by id: their line
	turn := map[string]int{}  // a message's place among the assistant turns
	var advised, consulted []bool
	own, last := -1, 0

	for _, l := range lines {
		last = l.N
		out.State = record.AdvisorStep(out.State, l)
		if l.Type == "user" && shcmdAdvNewWork(l) {
			for _, d := range done {
				d.paths = nil
			}
		}
		at := -1
		if l.Type == "assistant" {
			id := l.MessageID()
			if id == "" {
				id = "L" + strconv.Itoa(l.N)
			}
			n, have := turn[id]
			if !have {
				n = len(advised)
				turn[id] = n
				advised, consulted = append(advised, false), append(consulted, false)
			}
			at = n
		}
		for _, b := range record.AdvisorBlocks(l) {
			switch record.AdvisorBlockEvent(b) {
			case record.AdvisorEventAttempt:
				if at >= 0 {
					advised[at] = true
				}
				continue
			case record.AdvisorEventConsult:
				if at >= 0 {
					consulted[at] = true
				}
				continue
			case record.AdvisorEventAnswered, record.AdvisorEventUnavailable:
				continue
			}
			switch {
			case b.Type == "tool_use" && b.ID != "" && b.ID == q.ID:
				out.Seen, own = true, at
			case b.Type == "tool_use" && b.ID != "":
				c := shcmdAdvCallOf(b.Name, b.Fields["input"])
				if !q.Lead && c.isEdit() {
					edits[b.ID] = l.N
				}
				f := shcmdAdvKind(c, q.Lead, q.Home)
				if f.has(shcmdAdvGatelogW) {
					f.Kinds = append(f.without(shcmdAdvGatelogW), shcmdAdvGatelog)
				}
				if len(f.Kinds) > 0 {
					done[b.ID] = &shcmdAdvDone{line: l.N, kinds: f.Kinds, paths: f.Credit}
				}
			case b.Type == "tool_result" && b.IsError:
				delete(edits, b.ToolUseID)
				if d := done[b.ToolUseID]; d != nil {
					if d.kinds = shcmdAdvShipped(d.kinds, shcmdAdvResultText(b.Fields["content"])); len(d.kinds) == 0 {
						delete(done, b.ToolUseID)
					}
				}
			}
		}
	}

	// Without an id the call cannot be told from the others: what stands on the last line is taken for it.
	mine := func(line int) bool { return q.ID == "" && line == last }
	var wrote []string
	for _, d := range done {
		if !mine(d.line) {
			wrote = append(wrote, d.paths...)
		}
	}
	if len(q.Paths) > 0 && shcmdAdvAll(q.Paths, func(p string) bool { return p != "" && shcmdAdvWrote(p, wrote) }) {
		return out // it completed these files already
	}
	granted := out.State.Grant == record.AdvisorGrantOn
	// The window: the turn of the call and the ones before it. A call not in the file yet is in a turn of its own.
	here := len(advised)
	if own >= 0 {
		here = own
	}
	for n := max(0, here-q.Window+1); n <= here && n < len(advised); n++ {
		if advised[n] || !granted && consulted[n] {
			return out
		}
	}
	for _, kind := range q.Kinds {
		act := 0
		for _, d := range done {
			if d.line > act && !mine(d.line) && (shcmdAdvFacts{Kinds: d.kinds}).has(kind) {
				act = d.line
			}
		}
		if q.Anchored {
			first := 0
			for _, line := range edits {
				if line > act && !mine(line) && (first == 0 || line < first) {
					first = line
				}
			}
			act = max(act, first)
		}
		if out.State.Attempt > act || !granted && out.State.Consult > act {
			continue
		}
		out.Owed = append(out.Owed, kind)
	}
	return out
}

// shcmdAdvNewWork says whether a user line carries text a person or the lead sent: the agent was given new
// work, and what it writes next is a new deliverable. A background task's event is no such line.
func shcmdAdvNewWork(l record.TranscriptLine) bool {
	var origin map[string]json.RawMessage
	if json.Unmarshal(l.Fields["origin"], &origin) == nil && shcmdAdvText(origin["kind"]) == "task-notification" {
		return false
	}
	var text string
	if raw := l.Message()["content"]; len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &text) == nil {
		return true
	}
	for _, b := range l.Blocks() {
		if b.Type == "text" {
			return true
		}
	}
	return false
}

// shcmdAdvWrote says whether p is one of the files: equal, or one is the end of the other from a slash on
// and holds a slash itself.
func shcmdAdvWrote(p string, files []string) bool {
	for _, f := range files {
		if f != "" && (p == f || strings.Contains(p, "/") && strings.HasSuffix(f, "/"+p) || strings.Contains(f, "/") && strings.HasSuffix(p, "/"+f)) {
			return true
		}
	}
	return false
}

var (
	shcmdAdvRefMovedRe = regexp.MustCompile(`(^|\n) +[0-9a-f]+\.\.\.?[0-9a-f]+ |\* \[new (branch|tag|reference)\]|\+ .*\(forced update\)`)
	shcmdAdvMergedRe   = regexp.MustCompile(`Squashed and merged|Merged pull request|successfully merged`)
)

// shcmdAdvShipped is the kinds of an errored call that its result shows took effect: a push that moved a
// remote ref, a merge that merged.
func shcmdAdvShipped(kinds []string, result string) []string {
	var out []string
	for _, k := range kinds {
		if k == shcmdAdvPush && shcmdAdvRefMovedRe.MatchString(result) || k == shcmdAdvMerge && shcmdAdvMergedRe.MatchString(result) {
			out = append(out, k)
		}
	}
	return out
}

// shcmdAdvResultText is a result's text: a string, or its list's texts joined.
func shcmdAdvResultText(raw json.RawMessage) string {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return shcmdAdvText(raw)
	}
	var parts []string
	for _, r := range list {
		var b map[string]json.RawMessage
		if json.Unmarshal(r, &b) == nil && b != nil {
			parts = append(parts, shcmdAdvText(b["text"]))
		}
	}
	return strings.Join(parts, "\n")
}

// shcmdAdvStateOnly: the names git listed are at least one, and every one is under the state directory. A
// name git had to quote does not start with it.
func shcmdAdvStateOnly(names string) bool {
	some := false
	for _, name := range strings.Split(names, "\n") {
		if name == "" {
			continue
		}
		if !strings.HasPrefix(name, record.OutputName+"/") {
			return false
		}
		some = true
	}
	return some
}
