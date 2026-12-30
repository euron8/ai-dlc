package hooks

import (
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

const (
	// agentLockMost is the longest a row's writer waits for the snapshot's lock: a lead sends dozens of dispatches
	// in one message, and their rows are written one after another.
	agentLockMost = 45 * time.Second
	// agentLockSpare is the time kept back for the advice when the lock never came.
	agentLockSpare = 2 * time.Second
)

// agentLockTenths is the lock wait in tenths of a second: what the caller's environment sets, else the longest one,
// and never past the time this check has left.
func agentLockTenths(set string, now, deadline time.Time) string {
	wait := agentLockMost
	if n, err := strconv.ParseUint(set, 10, 31); err == nil {
		wait = time.Duration(n) * 100 * time.Millisecond
	}
	if !deadline.IsZero() {
		wait = min(wait, deadline.Sub(now)-agentLockSpare)
	}
	return strconv.FormatInt(max(0, wait.Milliseconds()/100), 10)
}

// agentFlight is the In-Flight row of one dispatch.
type agentFlight struct {
	Use         string // the call's tool use id
	Agent       string // the agent's id, "" when the harness gave none that fits a cell
	Role        string
	Deliverable string // "" when the brief names none
	Time        string // the time the ledger gives the dispatch; "" when it gives none, and the row then prints `-`
	Status      string
}

func (f agentFlight) cell() string {
	if f.Agent == "" {
		return f.Use
	}
	return f.Agent + " " + f.Use
}

// key is the first word of the cell, which names the row.
func (f agentFlight) key() string {
	if f.Agent == "" {
		return f.Use
	}
	return f.Agent
}

func (f agentFlight) row() string {
	or := func(s, none string) string {
		if s == "" {
			return none
		}
		return base.ShownName(s)
	}
	return f.cell() + " | " + f.Role + " | " + or(f.Deliverable, "<deliverable path>") + " | " +
		or(f.Time, "-") + " | " + f.Status
}

func agentAllOf(s, more string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsAlnumC(s[i]) && strings.IndexByte(more, s[i]) < 0 {
			return false
		}
	}
	return true
}

// agentFlightOf reads a finished call; ok is false for one that is no dispatch by the lead that ran.
func agentFlightOf(p Payload) (f agentFlight, ok bool) {
	if p.ToolName != "Agent" && p.ToolName != "Task" || p.AgentID != "" || p.ToolUseID == "" || !agentAllOf(p.ToolUseID, "_-") {
		return f, false
	}
	response := agentObject(p.ToolResponse)
	switch agentScalar(response["status"]) {
	case "async_launched":
		f.Status = record.SnapshotStatusInFlight
	case "completed":
		f.Status = record.SnapshotStatusDelivered
	default:
		return f, false
	}
	f.Use = p.ToolUseID
	if id := agentScalar(response["agentId"]); agentAllOf(id, "_@.-") {
		f.Agent = id
	}
	return f, true
}

// agentFlightLedgerRow is the ledger's row of a dispatch. ok is false when no line names it, or several do. A line
// that names it and is no whole row answers with an empty row: its time then cannot be told, and the lead is told so.
func agentFlightLedgerRow(ledger []byte, use string) (row record.SpawnRow, ok bool) {
	named := 0
	for _, l := range agentFileLines(ledger) {
		if strings.Contains(l, `"tool_use_id":"`+use+`"`) {
			named++
		}
	}
	read := 0
	rows, _ := record.SpawnParse(ledger)
	for _, r := range rows {
		if r.ToolUseID == use {
			row = r
			read++
		}
	}
	return row, named == 1 || read == 1
}

// agentFlightRole is the role cell: the ledger's role, else the call's subagent type.
func agentFlightRole(row record.SpawnRow, kind string) string {
	for _, role := range []string{row.Role, kind} {
		if role = strings.ReplaceAll(role, "|", ""); role != "" {
			return role
		}
	}
	return "unknown"
}

// agentFlightFile is the file the row waits on: the one the brief names, else the one its mark command names. A
// placeholder that was never filled in, `<...>`, names none.
func agentFlightFile(text string, row record.SpawnRow) string {
	file, ok := record.BriefDeliverable([]byte(text))
	if !ok {
		file = row.MarkFile
		if n := len(file); n >= 2 && (file[0] == '"' || file[0] == '\'') && file[n-1] == file[0] {
			file = file[1 : n-1]
		}
		if strings.Contains(file, "|") {
			file = ""
		}
	}
	if n := len(file); n >= 2 && file[0] == '<' && file[n-1] == '>' && !strings.ContainsAny(file[1:n-1], "<>") {
		file = ""
	}
	return file
}

// agentFlightAdvice tells the lead that its dispatch ran and that its row is not in the table, with the one command
// that puts it there. replace is for a row that is there already with other cells.
func agentFlightAdvice(f agentFlight, why string, replace bool) string {
	runs := "The dispatch ran and the agent is running"
	if f.Status == record.SnapshotStatusDelivered {
		runs = "The dispatch ran and the agent has ended"
	}
	if f.Time == "" {
		why += "\nThe `-` in the row stands for a dispatch time that could not be told."
	}
	op := "--row-add "
	if replace {
		op = "--row-replace <agent: the first word of the existing row> "
	}
	return "AI/DLC in-flight row NOT written for dispatch " + f.cell() + ". " + runs + ": do NOT re-dispatch it.\nWhy: " + why +
		"\nFold this op into your next `" + base.ProgramPath + " " + record.SnapshotUpdateVerb + "` call, as one call with its ops in order:\n  " +
		round.WaitCommand(record.SnapshotUpdateVerb) + " " + op + writeArtpathQuote(f.row())
}

// agentFirstLines is the opening of what a program printed, on one line.
func agentFirstLines(out string) string {
	lines := strings.SplitN(strings.TrimRight(out, "\n"), "\n", 4)
	if len(lines) > 3 {
		lines = lines[:3]
	}
	return base.ShownName(strings.Join(lines, " "))
}
