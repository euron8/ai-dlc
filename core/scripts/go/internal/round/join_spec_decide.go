package round

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// joinSpecIn is what one caller asks about the sprint's SPEC.
//
//	the subject join:  Join, Stale, Write, Paths = the subject's files, Since, Until
//	a lane join:       Join, Write, Paths = the files written in its window, Since, Until
//	a record check:    Stale, Write, Records in the order given
type joinSpecIn struct {
	Sprint int  // 0: none was given
	Join   bool // a join reports a stale or unwritten render as deferred; a record check refuses it
	Stale  bool // ask whether a decision follows the last render
	Write  bool // ask whether every new Render line has a write of the SPEC
	Since  string
	Until  string
	// Paths, with Join: paths from the state directory's name on. The first that is a spec's memlog is judged.
	Paths []string
	// Records, without Join: the stale question is asked only when one of them cites the sprint's specs
	// directory. The first one's Path is the name a line prints.
	Records []joinFile
}

// joinSpecOut is the answer. Every line of Lines goes to standard output, and a record check prints them only
// when nothing was refused. State is "deferred" when any question was deferred, else "skip" when any was
// skipped, else "ok"; it is "" when something was refused or could not be read, or nothing was asked.
type joinSpecOut struct {
	Refusals []string // without the leading REFUSED:
	Lines    []string // whole lines, the stale question's first
	State    string
	Fault    string // a file that is there and could not be read
}

const (
	joinSpecOK       = "ok"
	joinSpecDeferred = "deferred"
	joinSpecSkipped  = "skip"
)

const joinSpecHead = "SPEC-RENDER: "

// skip, defers, pass and refuse add one question's answer.
func (o *joinSpecOut) skip(text string) {
	o.Lines = append(o.Lines, joinSpecHead+"SKIP "+text)
	if o.State != joinSpecDeferred {
		o.State = joinSpecSkipped
	}
}

func (o *joinSpecOut) defers(text string) {
	o.Lines = append(o.Lines, joinSpecHead+"DEFERRED -- "+text)
	o.State = joinSpecDeferred
}

func (o *joinSpecOut) pass(text string) {
	o.Lines = append(o.Lines, joinSpecHead+text)
	if o.State == "" {
		o.State = joinSpecOK
	}
}

func (o *joinSpecOut) refuse(text string) { o.Refusals = append(o.Refusals, text) }

var joinSpecPathRE = regexp.MustCompile(`(^|/)specs/s([0-9]+)/[^/]+/\.memlog\.md$`)

// joinSpecPick is the first path that is a spec's memlog. A sprint of its own is asked for with sprint text;
// "" takes any sprint's.
func joinSpecPick(paths []string, sprint string) string {
	for _, p := range paths {
		if m := joinSpecPathRE.FindStringSubmatch(p); m != nil && (sprint == "" || m[2] == sprint) {
			return p
		}
	}
	return ""
}

// joinSpecCites: one of the records names a file under the sprint's specs directory.
func joinSpecCites(records []joinFile, sprint int) bool {
	want := fmt.Appendf(nil, "specs/s%d/", sprint)
	for _, r := range records {
		if bytes.Contains(r.Data, want) {
			return true
		}
	}
	return false
}

// joinSpecScan finds the last Render line that says the SPEC was re-derived (0 for none), how many decisions
// follow it, and the first of them.
func joinSpecScan(m record.JoinMemlog) (render, after, first int) {
	for _, r := range m.Rows {
		switch {
		case r.Through:
			render, after, first = r.Line, 0, 0
		case r.Kind == record.JoinMemlogDecision && render > 0:
			after++
			if first == 0 {
				first = r.Line
			}
		}
	}
	return render, after, first
}

// joinSpecStale answers whether the SPEC carries every decision of its memlog, by line order. name is the
// memlog's path as printed.
func joinSpecStale(o *joinSpecOut, name string, m record.JoinMemlog, join bool) {
	render, after, first := joinSpecScan(m)
	switch {
	case render == 0:
		o.skip(fmt.Sprintf("-- %s carries no '(event) Render ... %s' line, so no render is recorded to compare against", name, record.JoinMemlogPhrase))
	case after > 0 && join:
		o.defers(fmt.Sprintf("%s:%d: %d (decision) entry(ies) after the last render (line %d); the SPEC part marked without rendering: re-dispatch it, with its generated brief, as a NEW agent, to re-derive SPEC.md from .memlog.md and append its Render line before any serial remediator, which renders only what it appends; this join is not run again; --sources/--escalations refuse a stale SPEC", name, first, after, render))
	case after > 0:
		o.refuse(fmt.Sprintf("%s:%d: %d (decision) entry(ies) after the last render (line %d), so SPEC.md does not carry them; re-derive SPEC.md whole from .memlog.md under the instructions Read from .claude/skills/bmad-spec/SKILL.md and append '- (event) Render <pass>: %s <last decision>' (a change applied with Edit is '(event) Hand-edit', never Render)", name, first, after, render, record.JoinMemlogPhrase))
	default:
		o.pass(fmt.Sprintf("%s -- rendered through its last decision (line %d)", name, render))
	}
}

// joinSpecFloor is the last line of the memlog that its last commit already holds. ok is false when the
// committed text below the frontmatter is not the beginning of the text on disk.
func joinSpecFloor(now, committed record.JoinMemlog) (floor int, ok bool) {
	old := committed.Body
	if committed.FrontOpen {
		old = nil
	}
	if len(old) > len(now.Body) {
		return 0, false
	}
	for i, l := range old {
		if now.Body[i] != l {
			return 0, false
		}
	}
	return now.FrontEnd + len(old), true
}

// joinSpecUncorrected counts the Render lines after line floor that say the SPEC was re-derived, less each one
// a later Correction names, when another such Render line follows that Correction.
func joinSpecUncorrected(m record.JoinMemlog, floor int) int {
	open := map[int]bool{}
	cut := map[int]int{} // the named line, and its first Correction
	last := 0
	for _, r := range m.Rows {
		switch {
		case r.Through:
			last = r.Line
			if r.Line > floor {
				open[r.Line] = true
			}
		case r.Kind == record.JoinMemlogCorrection && open[r.Names]:
			if cut[r.Names] == 0 {
				cut[r.Names] = r.Line
			}
		}
	}
	n := len(open)
	for _, at := range cut {
		if last > at {
			n--
		}
	}
	return n
}

// joinSpecRows reads a write ledger that is JSON but not one object a line: values that are not objects
// count for nothing, and an object may span lines. ok is false when the bytes are not JSON.
func joinSpecRows(data []byte) (rows []record.ArtifactRow, ok bool) {
	var flat bytes.Buffer
	d := json.NewDecoder(bytes.NewReader(data))
	for {
		var v json.RawMessage
		err := d.Decode(&v)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false
		}
		if len(v) == 0 || v[0] != '{' {
			continue
		}
		if json.Compact(&flat, v) != nil {
			return nil, false
		}
		flat.WriteByte('\n')
	}
	rows, _, answer := record.ArtifactParse(flat.Bytes())
	return rows, answer == record.ArtifactOK
}

// joinSpecText: the row holds text under the key.
func joinSpecText(r record.ArtifactRow, key string) bool {
	v := r.Fields[key]
	return len(v) > 0 && v[0] == '"'
}

// joinSpecAgent: the row names an agent. No key, null, false and empty text name none.
func joinSpecAgent(r record.ArtifactRow) bool {
	switch string(r.Fields["agent_id"]) {
	case "", "null", "false", `""`:
		return false
	}
	return true
}

// joinSpecWrites counts, from the floor time on (every row when it is ""), the whole-file writes of the SPEC
// by an agent's tool or by the lead's sealed one, and the agents' writes of the memlog inside the window.
func joinSpecWrites(rows []record.ArtifactRow, memlog, spec, floor, since, until string) (specs, memlogs int) {
	for _, r := range rows {
		if !joinSpecText(r, "ts") || r.TS() < floor {
			continue
		}
		switch r.Kind {
		case record.ArtifactKindWrite:
			if !joinSpecAgent(r) {
				continue
			}
			if r.Write.Path == spec && r.Write.Tool == "Write" {
				specs++
			}
			if r.Write.Path == memlog && r.TS() >= since && (until == "" || r.TS() <= until) {
				memlogs++
			}
		case record.ArtifactKindSeal:
			if r.Seal.Actor == "session" && r.Seal.Tool == "Write" && r.Seal.Path == spec {
				specs++
			}
		}
	}
	return specs, memlogs
}

// joinSpecCount is what the write question is decided on.
type joinSpecCount struct {
	Name    string // the memlog's path as printed
	Spec    string // the SPEC's path in the ledger's spelling
	Floor   string // the time of the memlog's last commit; "" when it has none
	Renders int
	Specs   int
	Memlogs int
	Window  bool // the caller gave a window
	Join    bool
}

// joinSpecUnwritten answers whether some new Render line has no write of the SPEC behind it.
func joinSpecUnwritten(o *joinSpecOut, c joinSpecCount) {
	at, window := "", ""
	if c.Floor != "" {
		at = " (" + c.Floor + ")"
	}
	if c.Window {
		window = " in this window"
	}
	if (c.Window && c.Memlogs == 0) || c.Renders <= c.Specs {
		o.pass(fmt.Sprintf("%s -- %d uncorrected Render line(s) since its last commit%s, %d Write row(s) of SPEC.md since then; %d write(s) of the memlog%s", c.Name, c.Renders, at, c.Specs, c.Memlogs, window))
		return
	}
	text := fmt.Sprintf("%s: %d uncorrected Render line(s) since its last commit%s and only %d Write row(s) of %s since then: ", c.Name, c.Renders, at, c.Specs, c.Spec) +
		"a Render line whose writer made no Write of SPEC.md is a Hand-edit. A lead re-render is sanctioned: Write SPEC.md whole with the Write tool, then append the Render line. Otherwise correct it (a remediator dispatched as a repair-single, or the lead): append '- (event) Correction <pass>: line <n> \"<false Render line>\" was a Hand-edit', walk every (decision) since the last true Render, Write SPEC.md whole, then append '- (event) Render <new pass label>: " +
		record.JoinMemlogPhrase + " <last decision>'"
	if c.Join {
		o.defers(text + "; --sources/--escalations refuse an unwritten Render")
		return
	}
	o.refuse(text)
}

// joinSpecOf is the SPEC beside a memlog.
func joinSpecOf(memlog string) string {
	return strings.TrimSuffix(memlog, "/"+record.JoinMemlogName) + "/SPEC.md"
}
