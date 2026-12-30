package checks

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// artifactBudgetMeasured is one artifact and its size.
type artifactBudgetMeasured struct {
	Rel, Name      string
	Tokens, Budget int64
	Remedy         string
	Snapshot       *artifactBudgetSnapshot // of a snapshot
}

// artifactBudgetPooledSum is the pool: the artifacts one analyst reads whole, against a share of its window.
type artifactBudgetPooledSum struct {
	Window   int64
	Source   string // what gave the window
	Share    int64  // percent
	Pool     int64
	Files    []artifactBudgetMeasured
	Note     string // what was left out, and why
	Recorded string // the open backlog item that cites the pool; asked only when the verdict needs it
}

func (p *artifactBudgetPooledSum) total() (n int64) {
	for _, f := range p.Files {
		n += f.Tokens
	}
	return n
}

// artifactBudgetFound is everything one sweep read.
type artifactBudgetFound struct {
	Root       string
	Pool       *artifactBudgetPooledSum // nil when the call asked about something else
	Measured   []artifactBudgetMeasured
	Ungoverned []artifactBudgetMeasured
	Floor      int64
}

// artifactBudgetLine is one line of an answer and the stream it goes to.
type artifactBudgetLine struct {
	Err  bool
	Text string
}

type artifactBudgetReported struct {
	Lines  []artifactBudgetLine
	Result base.Result
}

func artifactBudgetFigures(tokens, budget int64, set artifactBudgetSettings) map[string]string {
	d := func(n int64) string { return strconv.FormatInt(n, 10) }
	return map[string]string{"tokens": d(tokens), "budget": d(budget), "ceiling": d(artifactBudgetCeiling(budget, set.Grace)), "bytes_per_token": d(set.BPT)}
}

// artifactBudgetSkipLines is two lines for each row that was not judged and refuses nothing.
func artifactBudgetSkipLines(skipped []artifactBudgetSkipped) []string {
	var out []string
	for _, s := range skipped {
		l := strings.TrimPrefix(s.Line, artifactBudgetUnjudgedTag)
		at, _, _ := strings.Cut(l, ": when the teammate")
		why := "nothing here says that its stamp is right"
		if s.Row.Stamp == "" {
			why = "its dispatched-at holds no full stamp, and no record tells one sure time"
		}
		out = append(out, "SKIP  "+l, "WARN  "+at+": this row was not judged for LATE; "+why)
	}
	return out
}

// artifactBudgetNotes is a line for each thing the resolver said beside its answers.
func artifactBudgetNotes(notes []string, rel string) []string {
	var out []string
	for _, n := range notes {
		out = append(out, "WARN  "+rel+": "+artifactBudgetOneLine(n)+"; a teammate recorded there is not seen")
	}
	return out
}

// artifactBudgetUnjudged says what about a snapshot's dispatch times was not judged, or was by a damaged record, a line each.
func artifactBudgetUnjudged(t artifactBudgetTimed, rel, ledger string) []string {
	var out []string
	say := func(format string, a ...any) { out = append(out, "SKIP  "+rel+": "+fmt.Sprintf(format, a...)) }
	if t.NoLedger {
		say("no spawn ledger at %s, dispatched-at not compared", ledger)
		say("no spawn ledger at %s, dispatched-at not judged for LATE", ledger)
	}
	if t.Unread > 0 {
		say("%d line(s) of the spawn ledger gave no dispatch, dispatched-at compared with the others only", t.Unread)
	}
	return append(append(out, artifactBudgetNotes(t.Notes, rel)...), t.Damaged...)
}

// artifactBudgetReport turns what a sweep read into its lines, its exit and its values. A finding is printed
// whatever the exit is, and the closing line says what was printed, not what the exit is.
func artifactBudgetReport(call artifactBudgetCall, set artifactBudgetSettings, f artifactBudgetFound) artifactBudgetReported {
	var r artifactBudgetReported
	exit := 0
	var reported []string
	out := func(format string, a ...any) {
		r.Lines = append(r.Lines, artifactBudgetLine{Text: fmt.Sprintf(format, a...)})
	}
	errOut := func(text string) { r.Lines = append(r.Lines, artifactBudgetLine{Err: true, Text: text}) }
	// verdict opens a finding: FAIL on Stderr when it blocks, WARN on Stdout when not.
	verdict := func(blocks bool, channel, text string) {
		reported = append(reported, channel)
		out("")
		if blocks {
			exit = 1
			errOut("FAIL: " + text)
		} else {
			out("WARN: %s", text)
		}
	}
	rows := func(remedy string, lines ...string) {
		for _, l := range lines {
			errOut(l)
		}
		if remedy != "" {
			errOut(strings.TrimSuffix(remedy, "\n"))
		}
	}

	out("bytes/token divisor : %d (under-counts planning prose by 5-11%%)", set.BPT)
	out("project root        : %s", base.ShownName(f.Root))
	out("")

	var breaches []string
	var breached []artifactBudgetMeasured // the artifacts past their ceiling
	poolOver := false
	if p := f.Pool; p != nil {
		if p.Note != "" {
			out("  note: %s", p.Note)
		}
		out("whole-read pool     : %d tok  (%d%% of the analyst's %d-tok window, resolved from %s)", p.Pool, p.Share, p.Window, p.Source)
		for _, x := range p.Files {
			out("      %-44s %8d tok", base.ShownName(x.Rel), x.Tokens)
		}
		total := p.total()
		label := fmt.Sprintf("WHOLE-READ POOL (%d planning artifact%s)", len(p.Files), artifactBudgetPlural(len(p.Files), "", "s"))
		switch pct := total * 100 / p.Pool; {
		case total > artifactBudgetCeiling(p.Pool, set.Grace):
			poolOver = true
			breaches = append(breaches, fmt.Sprintf("OVER  %-44s %8d tok  (pool %6d, %d%% of it)  -> consolidate", label, total, p.Pool, pct))
		case total > p.Pool:
			out("warn  %-44s %8d tok  (pool %6d, %d%% — within %d%% grace)  -> consolidate soon", label, total, p.Pool, pct, set.Grace)
		default:
			out("  ok  %-44s %8d tok  (pool %6d, %d%% of it)", label, total, p.Pool, pct)
		}
		out("")
	}
	var all artifactBudgetSnapshot
	var unknown, struck, status, markers []string
	for _, m := range f.Measured {
		switch pct := m.Tokens * 100 / m.Budget; {
		case m.Tokens > artifactBudgetCeiling(m.Budget, set.Grace):
			breaches = append(breaches, fmt.Sprintf("OVER  %-32s %7d tok  (budget %6d, %d%% of it)  -> %s", base.ShownName(m.Rel), m.Tokens, m.Budget, pct, m.Remedy))
			breached = append(breached, m)
		case m.Tokens > m.Budget:
			out("warn  %-32s %7d tok  (budget %6d, %d%% — within %d%% grace)  -> %s soon", base.ShownName(m.Rel), m.Tokens, m.Budget, pct, set.Grace, m.Remedy)
		default:
			out("  ok  %-32s %7d tok  (budget %6d)", base.ShownName(m.Rel), m.Tokens, m.Budget)
		}
		s := m.Snapshot
		if s == nil {
			continue
		}
		for _, h := range s.Unknown {
			unknown = append(unknown, fmt.Sprintf("SCHEMA  %-32s unknown section: ## %s", base.ShownName(m.Rel), h))
		}
		for _, l := range s.Struck {
			struck = append(struck, fmt.Sprintf("INFLIGHT  %-30s struck row: %s", base.ShownName(m.Rel), artifactBudgetCut(l, 70)))
		}
		for _, l := range s.BadStatus {
			status = append(status, fmt.Sprintf("INFLIGHT  %-30s unknown status: %s", base.ShownName(m.Rel), artifactBudgetCut(l, 70)))
		}
		for _, k := range s.Markers {
			markers = append(markers, fmt.Sprintf("  %s line %d: supersession marker [%s]", base.ShownName(m.Rel), k.Line, k.How))
		}
		for _, e := range s.Misfiled {
			all.Misfiled = append(all.Misfiled, e)
			all.Unknown = append(all.Unknown, fmt.Sprintf("      misfiled  %s line %d: dated entry under ## %s -- %s", base.ShownName(m.Rel), e.Line, e.Section, e.Text))
		}
		all.Future = append(all.Future, s.Future...)
		all.Unjudged = append(all.Unjudged, s.Unjudged...)
		all.Backdated = append(all.Backdated, s.Backdated...)
		all.Late = append(all.Late, s.Late...)
		all.Unsettled = append(all.Unsettled, s.Unsettled...)
		all.Skipped = append(all.Skipped, s.Skipped...)
	}
	const snap = record.SnapshotName
	hard := call.blocks(snap)

	// The stamps come first, and their opening line carries the whole remedy: a caller that shows only the
	// first lines must not send the lead to trim a future stamp away.
	if len(all.Future) > 0 {
		verdict(hard, artifactBudgetSaidFuture, snap+artifactBudgetFutureLine)
		rows(artifactBudgetFutureRemedy, all.Future...)
	}
	if len(all.Unjudged) > 0 {
		out("")
		for _, l := range all.Unjudged {
			out("%s", l)
		}
	}
	if len(all.Backdated) > 0 {
		verdict(hard, artifactBudgetSaidBackdated, snap+artifactBudgetBackdatedLine)
		rows("", all.Backdated...)
	}
	if len(all.Late) > 0 {
		verdict(hard, artifactBudgetSaidLate, snap+artifactBudgetLateLine)
		rows("", all.Late...)
	}
	if len(breaches) > 0 {
		verdict(!call.WarnOnly, artifactBudgetSaidBreach, fmt.Sprintf("%d artifact(s) over the Rule 25(d) budget.", len(breaches)))
		rows(artifactBudgetBreachRemedy, breaches...)
		if call.WarnOnly {
			for _, m := range breached {
				if call.hard(m.Name) {
					exit = 1
					errOut("FAIL: " + base.ShownName(m.Rel) + " is over budget and was hardened with --fail-on, so this run blocks despite --warn-only.")
				}
			}
			if poolOver && call.hard(artifactBudgetPoolToken) {
				if f.Pool.Recorded == "" {
					exit = 1
					errOut("FAIL: the WHOLE-READ POOL is over budget, was hardened with --fail-on " + artifactBudgetPoolToken + ", and no OPEN carry-over item cites it.")
					rows(artifactBudgetPoolRemedy)
				} else {
					out("      pool breach recorded: OPEN carry-over item %s", f.Pool.Recorded)
				}
			}
		}
	}
	if len(unknown) > 0 {
		verdict(!call.WarnOnly, artifactBudgetSaidSchema, snap+" carries section(s) outside its seven-section schema.")
		rows(artifactBudgetSchemaRemedy(), unknown...)
	}
	if n := len(all.Misfiled); n > 0 {
		out("")
		out("WARN: %s files %d dated activity %s outside %s (%s) -- move each to %s.", snap, n, artifactBudgetPlural(n, "entry", "entries"),
			record.SnapshotSectionActivity, artifactBudgetMisfiledBy(all.Misfiled), record.SnapshotSectionActivity)
		rows(artifactBudgetMisfiledRemedy, all.Unknown...)
	}
	if len(markers) > 0 {
		verdict(hard, artifactBudgetSaidMarker, snap+" marks superseded content in place.")
		rows(artifactBudgetMarkerRemedy, markers...)
	}
	if len(struck) > 0 {
		verdict(!call.WarnOnly, artifactBudgetSaidStruck, "In-Flight Teammates carries struck-through row(s).")
		rows(artifactBudgetStruckRemedy, struck...)
	}
	if len(status) > 0 {
		verdict(!call.WarnOnly, artifactBudgetSaidStatus, "In-Flight Teammates carries row(s) with an unrecognised status.")
		rows(artifactBudgetStatusRemedy, status...)
	}
	if len(f.Ungoverned) > 0 {
		out("")
		out("WARN: read-path artifact(s) over %d tok that NO budget governs.", f.Floor)
		var lines []string
		for _, u := range f.Ungoverned {
			lines = append(lines, fmt.Sprintf("      %-44s %7d tok", base.ShownName(u.Rel), u.Tokens))
		}
		rows(artifactBudgetUngovernedRemedy, lines...)
	}

	// A lead that resumed in a new session still has the rows of the old one: they are named, and refuse nothing.
	for _, l := range artifactBudgetSkipLines(all.Skipped) {
		out("%s", l)
	}
	if len(all.Unsettled) > 0 {
		for _, l := range all.Unsettled {
			errOut(l)
		}
		errOut("ERROR: " + artifactBudgetUnsettledLine)
		if exit == 0 {
			exit = 2
		}
	}

	said := strings.Join(artifactBudgetInOrder(reported), ", ")
	r.Result = base.Result{Exit: exit, Values: map[string]string{"examined": strconv.Itoa(len(f.Measured)), "reported": said,
		artifactBudgetUnjudgedKey: strconv.Itoa(len(all.Unsettled) + len(all.Skipped))}}
	if call.Only != "" && len(f.Measured) == 1 {
		for k, v := range artifactBudgetFigures(f.Measured[0].Tokens, f.Measured[0].Budget, set) {
			r.Result.Values[k] = v
		}
	}
	switch {
	case exit != 0:
	case said != "":
		out("")
		out("WARN  this run reported %s and is NOT a clean result.", said)
		out("      Exit status is 0 because --warn-only was passed and no reported artifact was")
		out("      hardened with --fail-on. Read the rows above; do not read this run as a pass.")
	case len(f.Measured) == 0 && (f.Pool == nil || len(f.Pool.Files) == 0):
		out("")
		what := "no artifact with a budget"
		if call.Only != "" {
			what = "no " + artifactBudgetOneLine(call.Only)
		}
		out("SKIP  nothing was measured: %s is there.", what)
		r.Result.Status, r.Result.Reason = "SKIP", "empty"
	default:
		out("")
		out("PASS  every measured living artifact is within its Rule 25(d) budget.")
		if len(f.Ungoverned) > 0 {
			out("      Measured is not everything: this run also reported read-path artifact(s) that")
			out("      NO budget governs. They are unmeasured, not within budget.")
		}
	}
	return r
}

// The channels of the closing line, in the order it names them.
const (
	artifactBudgetSaidBreach    = "over-budget artifact(s)"
	artifactBudgetSaidSchema    = "off-schema section(s)"
	artifactBudgetSaidMarker    = "superseded content marked in place"
	artifactBudgetSaidStruck    = "struck-through In-Flight row(s)"
	artifactBudgetSaidStatus    = "unrecognised In-Flight status row(s)"
	artifactBudgetSaidFuture    = "future-stamped snapshot entr(ies)"
	artifactBudgetSaidBackdated = "back-dated In-Flight dispatched-at row(s)"
	artifactBudgetSaidLate      = "In-Flight dispatched-at row(s) not stamped from their ledger ts"
)

func artifactBudgetInOrder(said []string) []string {
	var out []string
	for _, c := range []string{artifactBudgetSaidBreach, artifactBudgetSaidSchema, artifactBudgetSaidMarker, artifactBudgetSaidStruck,
		artifactBudgetSaidStatus, artifactBudgetSaidFuture, artifactBudgetSaidBackdated, artifactBudgetSaidLate} {
		for _, s := range said {
			if s == c {
				out = append(out, c)
			}
		}
	}
	return out
}
