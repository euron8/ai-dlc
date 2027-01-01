package round

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// WaitDispatch is what the spawn ledger says about one dispatch id.
type WaitDispatch struct {
	ID    string
	TS    string // the ledger row's ts, as the row spells it; "" unless Found
	Epoch int64  // that instant in seconds; 0 unless Found
	Found bool   // exactly one row answered for the id
	// Fault: the question could not be asked (the ledger or a transcript cannot be read). Never with Found.
	// Without Found and without Fault the id names no single dispatch.
	Fault  bool
	Cause  string // not Found: one of the WaitDispatchCause words
	Why    string // not Found: what failed, one line
	Remedy string // not Found: what the caller does about it
	// Note, with Found or without: one line for the caller to print, that names a directory that could not be looked
	// into and was passed over; "" when there is none.
	Note string
	// DamagedTS, not Found: the time that a damaged transcript of the lead still holds for the dispatch, whole, on its line
	// DamagedLine; "" when it holds none. It is no dispatch time: a caller that goes by it says so.
	DamagedTS   string
	DamagedLine int
}

// WaitDispatchTime reads the instant one dispatch was made from the spawn ledger: the row of an agent id, of a
// `<name>@<team>`, or of a tool-use id. ledger names the ledger file; "" is the root's own. It takes no lock,
// never sleeps and writes nothing, so a caller may ask it while holding a lock of its own. A teammate bound to no
// role has no row: its time is the one the lead's transcript gives its tool use. Only an agent id and a dispatch
// without a row need this session's transcript, whose locator asks git where the main checkout is. It finds a
// teammate where a wait does not look: in the directory AI_DLC_TEAMMATE_DIR names, with the lead's transcript gone,
// under another project's name, and by an agent id in other letters where the disk takes them.
func WaitDispatchTime(w base.World, id, ledger string) WaitDispatch {
	return WaitDispatchTimeAgain(w, id, ledger, new(string))
}

// WaitDispatchTimeAgain is WaitDispatchTime for a caller that asks for several ids in one call. common is what
// record.TranscriptLocateAgain takes. The ledger and the transcripts are read again for each id.
func WaitDispatchTimeAgain(w base.World, id, ledger string, common *string) WaitDispatch {
	d, _ := waitDispatchAsk(w, id, ledger, common)
	return d
}

// waitDispatchAsk is WaitDispatchTime with the one word for what failed; "" when Found.
func waitDispatchAsk(w base.World, id, ledger string, common *string) (WaitDispatch, string) {
	r := &waitDispatchReader{w: w, ledgerPath: ledger, common: common}
	ts, epoch, stop := r.ask(id)
	if stop != nil {
		return WaitDispatch{ID: id, Fault: stop.Fault, Cause: stop.Cause, Why: stop.Why, Remedy: stop.Remedy, Note: r.passed,
			DamagedTS: r.damaged.TS, DamagedLine: r.damaged.Line}, stop.Cause
	}
	return WaitDispatch{ID: id, TS: ts, Epoch: epoch, Found: true, Note: r.passed}, ""
}

// waitDispatchRow is one dispatch a wait was told to follow, resolved against the ledger.
type waitDispatchRow struct {
	ID    string // as the caller gave it
	Agent string // the agent id whose transcript is the dispatch's; "" when the id gives none
	TS    string // the ledger row's ts
	Epoch int64  // that instant in seconds

	ToolUse    string // the tool-use id of the dispatch; never ""
	Transcript string // the transcript of Agent, which may not be there yet; "" when Agent is ""
	// Row is the dispatch's ledger row: its role, name, mark, mark file and shard, and which keys it carries. nil
	// for a teammate bound to no role, which has no row.
	Row *record.SpawnRow
}

// waitDispatchResolve resolves every id a wait or a status was given, in the order given. A non-empty refusal
// is the one line that says which id names no single dispatch and what the caller does; rows are then not to
// be used. An id whose dispatch more than one teammate's meta file names is refused so too. It takes no lock, never
// sleeps and writes nothing. No id gives no row and no refusal. A row with no
// Agent is one whose teammate cannot be told: a wait that narrows itself to its dispatches' teammates may not
// narrow on the others alone.
func waitDispatchResolve(w base.World, ids []string, common *string) (rows []waitDispatchRow, refusal string) {
	r := &waitDispatchReader{w: w, common: common}
	for _, id := range ids {
		row, stop := r.time(id)
		if stop != nil {
			return nil, fmt.Sprintf("%s %q: %s. %s", WaitDispatchFlag, id, stop.Why, stop.Remedy)
		}
		agents := r.agentsOf(row.ToolUse)
		if r.metaErr != nil {
			return nil, fmt.Sprintf("%s %q: which teammate it started cannot be told: %v. Make that readable, then ask again.", WaitDispatchFlag, id, r.metaErr)
		}
		if len(agents) > 1 {
			return nil, fmt.Sprintf("%s %q: more than one teammate's meta file names its dispatch %s: agent-%s. Whose turns to follow cannot be told. Read those transcripts, then ask without %s.",
				WaitDispatchFlag, id, row.ToolUse, base.ShownName(strings.Join(agents, ", agent-")), WaitDispatchFlag)
		}
		if row.Agent == "" && len(agents) == 1 {
			// An id that ends a line would begin a line wherever this verb names the dispatch, so the dispatch is
			// left without a teammate rather than followed into one. The test is base.ShownName and not
			// waitLiveIDOK, which would also drop an id holding a `.` that this program takes today.
			if base.ShownName(agents[0]) == agents[0] {
				row.Agent = agents[0]
			}
		}
		if row.Agent != "" {
			row.Transcript = record.TranscriptSubagentPath(r.lead, row.Agent)
		}
		rows = append(rows, row)
	}
	return rows, ""
}

// waitDispatchReader reads each file once for all the ids of one call, and only when an id needs it.
type waitDispatchReader struct {
	w          base.World
	ledgerPath string // "" is the root's own
	ledger     []byte
	ledgerDone bool

	common    *string // the directory the worktrees share, for the search of the transcript
	lead      string  // this session's transcript
	leadErr   error
	leadDone  bool
	names     map[string]bool // what the directory of the session's teammates holds
	order     []string        // the same, sorted
	namesErr  error
	namesDone bool
	metas     map[string][]string // tool-use id -> the agent ids whose meta files name it
	metaErr   error               // the directory, or a meta file in it, cannot be read: metas may lack an agent

	passed  string              // one line on the directories places passed over; "" when there is none
	damaged waitDispatchDamaged // what a damaged transcript still holds of the id that ask was given
}

// waitDispatchRead is the whole of a plain file that holds no NUL byte: such a file is no text to read lines from.
func waitDispatchRead(w base.World, path string) ([]byte, error) {
	info, err := w.FS.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsRegular {
		return nil, errors.New(base.ShownName(path) + " is not a plain file")
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, fmt.Errorf("%s holds %w", base.ShownName(path), errWaitDispatchNUL)
	}
	return data, nil
}

// errWaitDispatchNUL is in the error for a file that is no text.
var errWaitDispatchNUL = errors.New("a NUL byte")

func (r *waitDispatchReader) readLedger() *waitDispatchStop {
	if r.ledgerDone {
		return nil
	}
	path := r.ledgerPath
	if path == "" {
		path = record.SpawnLedgerPath(r.w)
	}
	data, err := waitDispatchRead(r.w, path)
	if err != nil {
		return waitDispatchStopAt(WaitDispatchCauseLedger, true, "the spawn ledger cannot be read: "+err.Error(),
			"Ask from the project whose dispatch it was.")
	}
	r.ledger, r.ledgerDone = data, true
	return nil
}

// locate finds this session's transcript.
func (r *waitDispatchReader) locate() error {
	if !r.leadDone {
		r.lead, r.leadErr = record.TranscriptLocateAgain(r.w, r.w.Env(waitDispatchSessionEnv), r.common)
		r.leadDone = true
	}
	return r.leadErr
}

// waitDispatchSessionEnv is the variable the harness gives every command it starts: the session's id.
const waitDispatchSessionEnv = "CLAUDE_CODE_SESSION_ID"

// list reads the names in the directory of the session's teammates. A session that started none has no names.
func (r *waitDispatchReader) list() error {
	if r.namesDone {
		return r.namesErr
	}
	r.namesDone = true
	if r.namesErr = r.locate(); r.namesErr != nil {
		return r.namesErr
	}
	r.order, r.namesErr = r.w.FS.ReadDir(record.TranscriptSubagentDir(r.lead))
	if errors.Is(r.namesErr, fs.ErrNotExist) {
		r.namesErr = nil
	}
	r.names = map[string]bool{}
	for _, n := range r.order {
		r.names[n] = true
	}
	return r.namesErr
}

// The two ends of the name of a teammate's meta file.
const (
	waitDispatchMetaHead = "agent-"
	waitDispatchMetaTail = ".meta.json"
)

// waitDispatchIsMeta says whether a name is that of a teammate's meta file.
func waitDispatchIsMeta(name string) bool {
	return waitHasPrefix(name, waitDispatchMetaHead) && waitHasSuffix(name, waitDispatchMetaTail) &&
		len(name) > len(waitDispatchMetaHead)+len(waitDispatchMetaTail)
}

// agentsOf is the agent ids of the session whose meta files name the dispatch. It leaves in metaErr what could
// not be read; one name is then not known to be the only one. A meta file that is gone names none.
func (r *waitDispatchReader) agentsOf(toolUse string) []string {
	if r.metas == nil {
		r.metas = map[string][]string{}
		if err := r.list(); err != nil && r.leadErr == nil {
			r.metaErr = err
		} else if err != nil {
			if u, ok := waitTranscriptUnread(r.w); ok {
				r.metaErr = u.Err
			}
		} else {
			for _, name := range r.order {
				if !waitDispatchIsMeta(name) {
					continue
				}
				agent := name[len(waitDispatchMetaHead) : len(name)-len(waitDispatchMetaTail)]
				path := record.TranscriptSubagentMetaPath(r.lead, agent)
				old, err := waitBeatWasOf(r.w, path)
				if err != nil {
					r.metaErr = err
					continue
				}
				if !old.there {
					continue
				}
				if use := waitDispatchMetaToolUse(old.data); use != "" {
					r.metas[use] = append(r.metas[use], agent)
				}
			}
		}
	}
	return r.metas[toolUse]
}

// time resolves one id to its dispatch and the time it was made. Agent is set only for an agent id.
func (r *waitDispatchReader) time(id string) (waitDispatchRow, *waitDispatchStop) {
	none := waitDispatchRow{}
	kind, name := waitDispatchClassify(id)
	if kind == waitDispatchBad {
		return none, waitDispatchStopAt(WaitDispatchCauseID, false,
			"not an agent id, a <name>@<team> or a tool-use id", "Pass the id the Agent result returned.")
	}
	if stop := r.readLedger(); stop != nil {
		return none, stop
	}
	out := waitDispatchRow{ID: id}
	switch kind {
	case waitDispatchToolUse:
		out.ToolUse = id
	case waitDispatchNamed:
		row, _, n := waitDispatchLedgerRow(r.ledger, "name", name)
		if stop := waitDispatchCount(row, n, "the name "+strconv.Quote(name)); stop != nil {
			return none, stop
		}
		if out.ToolUse = row.ToolUseID; out.ToolUse == "" {
			return none, waitDispatchStopAt(WaitDispatchCauseNoToolUse, false, "its ledger row carries no tool-use id",
				"No time is known for this teammate.")
		}
	default:
		use, stop := r.toolUseOf(id)
		if stop != nil {
			return none, stop
		}
		out.ToolUse, out.Agent = use, id
	}
	row, line, n := waitDispatchLedgerRow(r.ledger, "tool_use_id", out.ToolUse)
	if n == 0 {
		return r.roleless(out)
	}
	if stop := waitDispatchCount(row, n, "the tool-use id "+strconv.Quote(out.ToolUse)); stop != nil {
		return none, stop
	}
	epoch, ok := waitDispatchStamp(row.TS)
	if !ok || !waitDispatchSpelled(line, "ts", row.TS) {
		return none, waitDispatchStopAt(WaitDispatchCauseTime, false,
			"its ledger row's ts is no stamp: "+strconv.Quote(row.TS), "No time is known for this dispatch.")
	}
	out.TS, out.Epoch, out.Row = row.TS, epoch, row
	return out, nil
}

// toolUseOf is the dispatch that started a teammate of this session. The meta file's name must stand in the
// directory exactly as the id spells it.
func (r *waitDispatchReader) toolUseOf(agent string) (string, *waitDispatchStop) {
	if err := r.list(); err != nil {
		return "", waitDispatchStopAt(WaitDispatchCauseTranscript, true,
			"this session's teammates cannot be read: "+err.Error(),
			"Ask from the session that made the dispatch, or pass the tool-use id.")
	}
	if !r.names[waitDispatchMetaHead+agent+waitDispatchMetaTail] {
		return "", waitDispatchNoAgent()
	}
	data, err := waitDispatchRead(r.w, record.TranscriptSubagentMetaPath(r.lead, agent))
	if err != nil {
		return "", waitDispatchStopAt(WaitDispatchCauseTranscript, true, "its meta file cannot be read: "+err.Error(),
			"Pass the tool-use id of the dispatch.")
	}
	use := waitDispatchMetaToolUse(data)
	if use == "" {
		return "", waitDispatchNoUse(data)
	}
	return use, nil
}

// roleless gives the time of a dispatch the ledger holds no row for. It must have started a teammate of this
// session, and the lead's transcript must hold it as waitDispatchLeadTime asks.
func (r *waitDispatchReader) roleless(out waitDispatchRow) (waitDispatchRow, *waitDispatchStop) {
	stop := waitDispatchCount(nil, 0, "the tool-use id "+strconv.Quote(out.ToolUse))
	agents := r.agentsOf(out.ToolUse)
	if r.metaErr != nil {
		return waitDispatchRow{}, waitDispatchStopAt(WaitDispatchCauseTranscript, true,
			stop.Why+", and this session's teammates cannot be read: "+r.metaErr.Error(), stop.Remedy)
	}
	if len(agents) == 0 {
		return waitDispatchRow{}, stop
	}
	data, err := waitDispatchRead(r.w, r.lead)
	if err != nil {
		return waitDispatchRow{}, waitDispatchStopAt(WaitDispatchCauseTranscript, true,
			stop.Why+", and this session's transcript cannot be read: "+err.Error(), stop.Remedy)
	}
	ts, epoch, ok := waitDispatchLeadTime(data, out.ToolUse)
	if !ok {
		stop.Why += ", and the lead's transcript gives no single dispatch of it that names no role"
		return waitDispatchRow{}, stop
	}
	out.TS, out.Epoch = ts, epoch
	return out, nil
}

// waitDispatchTsRun prints the time of one dispatch and nothing else on standard output.
func waitDispatchTsRun(w base.World, args []string) base.Result {
	refuse := func(cause string, res base.Result) base.Result {
		res.Values = map[string]string{WaitValueRefused: cause}
		return res
	}
	usage := func(why string) base.Result {
		base.Refuse(w, "%s: %s", WaitDispatchTsVerb, why)
		return refuse(WaitDispatchCauseUsage, base.Usage(w, WaitDispatchTsVerb))
	}
	id, ledger := "", ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == WaitLedgerFlag:
			if ledger != "" {
				return usage(WaitLedgerFlag + " is given twice")
			}
			if i++; i == len(args) || args[i] == "" {
				return usage(WaitLedgerFlag + " needs a file")
			}
			ledger = args[i]
		case a == "":
			return usage("an id is empty")
		case a[0] == '-':
			return usage("no flag " + strconv.Quote(a))
		case id != "":
			return usage("one id a call: one dispatch, one time")
		default:
			id = a
		}
	}
	if id == "" {
		return usage("no id is given")
	}
	d, cause := waitDispatchAsk(w, id, ledger, new(string))
	if d.Note != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", WaitDispatchTsVerb, base.ShownName(d.Note))
	}
	if !d.Found {
		return refuse(cause, base.Refuse(w, "%s: %q: %s. %s", WaitDispatchTsVerb, id, d.Why, d.Remedy))
	}
	fmt.Fprintln(w.Stdout, d.TS)
	return base.Result{Values: map[string]string{WaitValueTS: d.TS}}
}
