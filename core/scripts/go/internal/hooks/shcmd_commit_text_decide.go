package hooks

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// Who is live beside the caller of a commit, and what the refusal says.

// shcmdCommitLive is what was read about the teammates.
type shcmdCommitLive struct {
	Table  record.InflightTable
	Open   []string                    // the dispatches that have not ended
	Spawns []record.SpawnRow           // the spawn ledger's rows
	Metas  []record.TranscriptSubagent // the teammates' meta files
	// Unknown says why the reading cannot tell who is live; "" when it can.
	Unknown string

	Caller   string // the calling teammate's agent id; "" for the lead
	CallerID string // the dispatch that started it; "" when that is not known
	Unread   bool   // the call is refused for text that could not be read, not for a commit that was
}

// The operations of the snapshot verb that a refusal prints; a test holds them to the verb's own usage.
const (
	shcmdCommitRowAdd     = "--row-add"
	shcmdCommitRowReplace = "--row-replace"
	shcmdCommitRowStatus  = "--row-status"
)

const shcmdCommitName = "ai-dlc-commit-inflight-guard"

var shcmdCommitIDRe = regexp.MustCompile(`(toolu|call)_[A-Za-z0-9_-]+`)

// shcmdCommitRowWords is the words of a row's agent cell, code quotes taken out, cut at each blank.
func shcmdCommitRowWords(r record.InflightRow) []string {
	if len(r.Cells) == 0 {
		return nil
	}
	return base.FieldsBlank(strings.ReplaceAll(r.Cells[0], "`", ""))
}

// shcmdCommitRow is one in-flight row that is not the caller's.
type shcmdCommitRowOf struct {
	first string // the agent cell's first word
	cells string
}

// shcmdCommitOpen is one open dispatch no row carries.
type shcmdCommitOpen struct {
	id, name, role, ts, deliverable, agent string
}

// own says whether a row is the caller's: by its agent id in front, or by the dispatch that started it.
func (l shcmdCommitLive) own(r record.InflightRow) bool {
	words := shcmdCommitRowWords(r)
	return l.Caller != "" && len(words) > 0 && words[0] == l.Caller || l.CallerID != "" && slices.Contains(words, l.CallerID)
}

// shcmdCommitNotOwn is a snapshot with the caller's own rows left empty.
func shcmdCommitNotOwn(snapshot []byte, l shcmdCommitLive) []byte {
	lines := bytes.Split(snapshot, []byte("\n"))
	for _, r := range record.InflightParse(snapshot).Rows {
		if l.own(r) {
			lines[r.Line] = nil
		}
	}
	return bytes.Join(lines, []byte("\n"))
}

// shcmdCommitOthers is the live teammates beside the caller: the in-flight rows, and the open dispatches no row
// carries the id of. A row that carries a dispatch's id speaks for it, whatever its status.
func shcmdCommitOthers(l shcmdCommitLive) (rows []shcmdCommitRowOf, open []shcmdCommitOpen) {
	carried := map[string]bool{}
	for _, r := range l.Table.Rows {
		for _, c := range r.Cells {
			for _, id := range shcmdCommitIDRe.FindAllString(c, -1) {
				carried[id] = true
			}
		}
	}
	for _, r := range l.Table.InFlightRows() {
		if l.own(r) {
			continue
		}
		words := shcmdCommitRowWords(r)
		row := shcmdCommitRowOf{}
		if len(words) > 0 {
			row.first = words[0]
		}
		last := len(r.Cells) - 1
		for last > 0 && r.Cells[last] == "" {
			last--
		}
		row.cells = strings.Join(r.Cells[:last], " | ")
		rows = append(rows, row)
	}
	for _, id := range l.Open {
		if id == "" || id == l.CallerID || carried[id] {
			continue
		}
		o := shcmdCommitOpen{id: id}
		for _, s := range l.Spawns {
			if s.ToolUseID == id {
				o.name, o.role, o.ts, o.deliverable = shcmdCommitCell(s.Name), shcmdCommitCell(s.Role), shcmdCommitCell(s.TS), shcmdCommitCell(s.MarkFile)
			}
		}
		for _, m := range l.Metas {
			if m.ToolUseID == id {
				o.agent = shcmdCommitCell(m.AgentID)
			}
		}
		open = append(open, o)
	}
	return rows, open
}

// shcmdCommitCell is a value as it can stand in one cell of a row.
func shcmdCommitCell(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c == '|' || c < ' ' {
			b[i] = ' '
		}
	}
	return string(b)
}

func shcmdCommitOr(s, other string) string {
	if s == "" {
		return other
	}
	return s
}

// shcmdCommitArg is a word as it is typed in a command.
func shcmdCommitArg(s string) string {
	for i := 0; i < len(s); i++ {
		if !base.IsAlphaC(s[i]) && !base.IsDigitC(s[i]) && strings.IndexByte("_-.:@/", s[i]) < 0 {
			return shcmdCommitQuoted(s)
		}
	}
	return shcmdCommitOr(s, "''")
}

func shcmdCommitQuoted(s string) string {
	if base.ShownName(s) != s {
		return base.ShellControlWord(s)
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// shcmdCommitNewRow is the row that names an open dispatch by its id, under the header's columns, as one word
// of a command.
func shcmdCommitNewRow(header []string, o shcmdCommitOpen, status string) string {
	if len(header) == 0 {
		header = strings.Split(record.InflightHeader, " | ")
	}
	cells := make([]string, len(header))
	for i, h := range header {
		switch {
		case i == 0:
			cells[i] = strings.TrimPrefix(o.agent+" "+o.id, " ")
		case h == "role":
			cells[i] = shcmdCommitOr(o.role, "<role>")
		case h == record.InflightDeliverableCell:
			cells[i] = shcmdCommitOr(o.deliverable, "<deliverable>")
		case h == record.InflightDispatchedCell:
			cells[i] = shcmdCommitOr(o.ts, "<dispatched-at>")
		case base.LowerASCII(h) == record.InflightStatusCell:
			cells[i] = status
		default:
			cells[i] = "<" + shcmdCommitOr(h, "cell") + ">"
		}
	}
	return shcmdCommitQuoted(strings.Join(cells, " | "))
}

// shcmdCommitReason is the refusal of a commit into the lead tree; "" when nobody else is live.
func shcmdCommitReason(l shcmdCommitLive) string {
	rows, open := shcmdCommitOthers(l)
	n := len(rows) + len(open)
	if n == 0 && l.Unknown == "" {
		return ""
	}
	inFlight, anyRow, dispatched := map[string]int{}, map[string]int{}, map[string]int{}
	for _, r := range rows {
		inFlight[r.first]++
	}
	for _, r := range l.Table.Rows {
		if w := shcmdCommitRowWords(r); len(w) > 0 && !r.Separator {
			anyRow[w[0]]++
		}
	}
	for _, o := range open {
		dispatched[o.name]++
	}

	update := shcmdProgram + " " + record.SnapshotUpdateVerb + " "
	var live, clear strings.Builder
	joined := map[string]bool{}
	ambiguous := false
	for _, o := range open {
		// The one row that is this teammate's though it does not carry the dispatch's id: it opens with its
		// agent id, or with its name when one row and one open dispatch have that name.
		key := ""
		if o.agent != "" && anyRow[o.agent] == 1 {
			key = o.agent
		} else if o.name != "" && dispatched[o.name] == 1 && anyRow[o.name] == 1 {
			key = o.name
		}
		who := "`" + base.ShownName(o.id) + "` -- " + shcmdCommitOr(base.ShownName(o.name), "<no ledger row>") + " | " + shcmdCommitOr(base.ShownName(o.role), "<no role>")
		op := shcmdCommitRowAdd
		switch {
		case key != "" && inFlight[key] == 1:
			joined[key] = true
			n--
			fmt.Fprintf(&live, "\n  - %s: its In-Flight row `%s` reads %s and does not carry the dispatch's id", who, base.ShownName(key), record.InflightToken)
			op = shcmdCommitRowReplace + " " + shcmdCommitArg(key)
		case key != "":
			fmt.Fprintf(&live, "\n  - %s (dispatched; its In-Flight row `%s` does not carry the dispatch's id, so that row does not clear it; no stop record, no completed notification)", who, base.ShownName(key))
			op = shcmdCommitRowReplace + " " + shcmdCommitArg(key)
		default:
			ambiguous = ambiguous || o.name != "" && inFlight[o.name] > 0
			fmt.Fprintf(&live, "\n  - %s (dispatched; no In-Flight row carries its id, no stop record, no completed notification)", who)
		}
		fmt.Fprintf(&clear, "\n  - `%s`: `%s%s %s` once it has delivered; to stop it, TaskStop, then the same with `%s` in place of `%s`.",
			base.ShownName(o.id), update, op, shcmdCommitNewRow(l.Table.Header, o, record.SnapshotStatusDelivered), record.SnapshotStatusStopped, record.SnapshotStatusDelivered)
	}
	for _, r := range rows {
		if joined[r.first] {
			continue
		}
		fmt.Fprintf(&live, "\n  - %s (In-Flight row reads %s)", base.ShownLine(r.cells), record.InflightToken)
		set := update + shcmdCommitRowStatus + " " + shcmdCommitArg(r.first) + " "
		fmt.Fprintf(&clear, "\n  - `%s`: `%s%s` once it has delivered; to stop it, TaskStop, then `%s%s`.",
			base.ShownName(r.first), set, record.SnapshotStatusDelivered, set, record.SnapshotStatusStopped)
	}
	if ambiguous {
		live.WriteString("\nA dispatch above shares its ledger name with more than one In-Flight row or dispatch, so it is not paired with a row and may be counted twice.")
	}

	what := "this git commit targets the lead tree"
	if l.Unread {
		what = "part of this command line is nested too deep or is too long to be read, and it may hold a git commit into the lead tree"
	}
	other := ""
	if l.Caller != "" {
		other = "other "
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: DENIED -- %s while ", shcmdCommitName, what)
	if n > 0 {
		fmt.Fprintf(&b, "%d %sdispatched teammate(s) are live:%s", n, other, live.String())
	} else {
		fmt.Fprintf(&b, "it cannot be told whether %sdispatched teammates are live.", other)
	}
	if l.Unknown != "" {
		b.WriteString("\nWho is live could not be read whole: " + l.Unknown + ".")
	}
	b.WriteString("\nA commit runs the pre-commit framework, and one that stashes unstaged files around its hooks rolls back the files a live teammate is writing, journals included. ")
	if l.Caller != "" {
		b.WriteString("Do not retry this commit and do not wait for them. Report done, and name every file you left uncommitted in that report; the lead commits them after the wave drains.")
		return b.String()
	}
	b.WriteString("Defer the commit and keep working; commit between waves, once every teammate has delivered.")
	if clear.Len() > 0 {
		b.WriteString(" What clears each one:" + clear.String())
	}
	if l.Unknown != "" {
		b.WriteString("\nWhat clears the reading: put right the file named above, then commit again.")
	}
	if l.Unread {
		b.WriteString("\nWhat clears the command: run its parts as calls of their own.")
	}
	b.WriteString("\n`git commit --dry-run` is not refused.")
	return b.String()
}
