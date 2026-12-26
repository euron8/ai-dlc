package checks

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The three verbs of the status rule. Each gives the same verdict: every status an escalation entry carries
// is in the closed set the escalation rules publish, every dated entry carries one, and every core-ambiguity
// line cites a push candidate a ledger heading carries.
const (
	EscStatusVerb  = "check escalation-status"  // the verdict
	EscOpenVerb    = "check escalation-open"    // the verdict and the open report
	EscEntriesVerb = "check escalation-entries" // the verdict and one row per entry
)

const escStatusUsage = "[<pending.md>]"

func init() {
	base.Register(base.Verb{Name: EscStatusVerb, Usage: escStatusUsage, Run: EscStatus})
	base.Register(base.Verb{Name: EscOpenVerb, Usage: escStatusUsage, Run: EscOpen})
	base.Register(base.Verb{Name: EscEntriesVerb, Usage: escStatusUsage, Run: EscEntries})
}

// escVocabPath is the file that publishes the set, under a project root, in either layout; "" when neither
// has one. The second layout is asked only when the first has nothing of that name: something that is there
// and is no plain file is an error.
func escVocabPath(w base.World, root string) (string, error) {
	const name = "/skills/ai-dlc/" + "escalations" + ".md"
	for _, dir := range []string{"/core", "/.claude"} {
		p := root + dir + name
		if _, err := w.FS.Lstat(p); err != nil {
			if base.NothingThere(err) {
				continue
			}
			return "", checksErrorf("the escalation rules file %s could not be looked at: %w", p, err)
		}
		st, err := w.FS.Stat(p)
		if err != nil {
			return "", checksErrorf("the escalation rules file %s cannot be followed: %w", p, err)
		}
		if !st.IsRegular {
			return "", checksErrorf("the escalation rules file %s is there and is no plain file", p)
		}
		return p, nil
	}
	return "", nil
}

// escStatusRun is one run of the status rule over one escalation file.
type escStatusRun struct {
	Path     string
	Result   base.Result // Exit, Status and Reason, Findings and Values
	Findings []EscFinding
	Read     escStatusRead
	Report   []string // the open report
	Counts   EscCounts
	Notes    []string // what the run says beside its verdict
}

func escStatusRefuse(path string, why any) escStatusRun {
	return escStatusRun{Path: path, Result: base.Result{Exit: 2}, Notes: []string{fmt.Sprintf("%v; nothing was judged", why)}}
}

// escFindingText is a finding's words after its rule, path and line.
func escFindingText(f EscFinding, ledgers int) string {
	switch f.Kind {
	case EscKindStatusless:
		return "a dated entry with no status field: " + f.Header
	case EscKindOutOfVocab:
		return "'" + f.Token + "' is outside the status set: " + f.Header
	}
	return escCoreText(f, ledgers)
}

// escStatus runs the rule. root is the project whose set and ledgers judge the file; pending "" is the
// escalation file of the work tree the caller stands in.
func escStatus(w base.World, root, pending string) escStatusRun {
	if pending == "" {
		var err error
		if pending, err = escPendingPath(w); err != nil {
			return escStatusRefuse("", err)
		}
	}
	spec, err := escVocabPath(w, root)
	if err != nil {
		return escStatusRefuse(pending, err)
	}
	if spec == "" {
		return escStatusRefuse(pending, checksErrorf("the escalation rules file is not under %s: the status set is read from it and from nowhere else", root))
	}
	specText, err := checksReadFile(w, spec)
	if err != nil {
		return escStatusRefuse(pending, checksErrorf("%s cannot be read: %w", spec, err))
	}
	if err := escText(spec, specText, true); err != nil {
		return escStatusRefuse(pending, err)
	}
	vocab, ok := escVocabOf(escLines(specText))
	if !ok {
		return escStatusRefuse(pending, checksErrorf("%s gives fewer than two status tokens (%s): the set was not read", spec, strings.Join(vocab.Sorted, " ")))
	}
	text, there, err := escRead(w, pending)
	if err != nil {
		return escStatusRefuse(pending, err)
	}
	if escPlain.blank(string(text)) {
		state := "is blank"
		if !there {
			state = "is not there"
		}
		return escStatusRun{Path: pending, Result: base.Result{Status: "SKIP", Reason: "empty"},
			Notes: []string{fmt.Sprintf("nothing to examine: %s %s", base.ShownName(pending), state)}}
	}
	doc, err := record.SuppressEntriesParse(text)
	if err != nil {
		return escStatusRefuse(pending, checksErrorf("%s: %w", pending, err))
	}
	read, err := escStatusOf(pending, doc, vocab)
	if err != nil {
		return escStatusRefuse(pending, checksErrorf("%s: %w", pending, err))
	}
	run := escStatusRun{Path: pending, Read: read, Findings: append([]EscFinding{}, read.Findings...)}
	statusless, outside := 0, 0
	for _, f := range read.Findings {
		if f.Kind == EscKindStatusless {
			statusless++
		} else {
			outside++
		}
	}

	// The ledgers are touched only when a core-ambiguity line exists.
	core, ledgers, ledgerFailed := 0, 0, false
	if len(read.Core) > 0 {
		ids, found, err := record.EscLedgerIDs(w, root)
		if err != nil {
			ledgerFailed = true
			run.Notes = append(run.Notes, fmt.Sprintf("%v; the core-ambiguity lines were not resolved", err))
		} else {
			ledgers = len(found)
			run.Notes = append(run.Notes, fmt.Sprintf("core ambiguity: resolving %d field line(s) against: %s", len(read.Core), escShownList(found)))
			scored := escCoreFindings(pending, read.Core, ids, ledgers)
			core = len(scored)
			run.Findings = append(run.Findings, scored...)
		}
	}

	var truncated int
	run.Report, run.Counts, truncated = escOpenReport(read.Open, doc.Lines, vocab, escOpenBudget)
	// A file in which the rule found nothing to judge (no status, no dated entry, no core-ambiguity field
	// line) has no open report at all, not a report of zero.
	if read.Judged == 0 && len(read.Entries) == 0 && len(read.Core) == 0 {
		run.Report = nil
	}
	for _, f := range run.Findings {
		run.Result.Findings = append(run.Result.Findings, base.Finding{Rule: escFindingRule[f.Kind], Path: f.Path, Line: f.Line, Text: escFindingText(f, ledgers)})
	}
	run.Result.Exit = escStatusExit(statusless+outside, core, ledgerFailed)
	run.Result.Values = map[string]string{
		"entries": strconv.Itoa(read.Judged), "open": strconv.Itoa(run.Counts.Open), "total": strconv.Itoa(run.Counts.Total),
		"statusless": strconv.Itoa(statusless), "out_of_vocab": strconv.Itoa(outside), "core_ambiguity": strconv.Itoa(core),
		"truncated": strconv.Itoa(truncated),
	}
	if run.Result.Exit == 0 {
		run.Notes = append(run.Notes, fmt.Sprintf("PASS: n=%d every status token is in the set read from %s (%s)", read.Judged, base.ShownName(spec), strings.Join(vocab.Sorted, " ")))
	}
	return run
}

// escStatusVerb runs the rule for a verb: the argument, the notes on Stderr, then what the verb prints.
func escStatusVerb(w base.World, verb string, args []string, print func(run escStatusRun)) base.Result {
	if len(args) > 1 || len(args) == 1 && args[0] == "" {
		return base.Usage(w, verb)
	}
	pending := ""
	if len(args) == 1 {
		pending = args[0]
	}
	run := escStatus(w, w.Root, pending)
	for _, n := range run.Notes {
		fmt.Fprintf(w.Stderr, "%s: %s\n", verb, n)
	}
	if run.Result.Exit != 2 && run.Result.Status == "" && print != nil {
		print(run)
	}
	return run.Result
}

// EscStatus is the verb of the verdict. Exit 0 pass, or SKIP `empty` for an escalation file that is not
// there or is blank; 1 a finding; 2 the set, the file or a ledger could not be read.
func EscStatus(w base.World, args []string) base.Result {
	return escStatusVerb(w, EscStatusVerb, args, nil)
}

// EscOpen is the verdict with the open report on Stdout. The report is whole at exit 0 and at exit 1.
func EscOpen(w base.World, args []string) base.Result {
	return escStatusVerb(w, EscOpenVerb, args, func(run escStatusRun) { escPrint(w, run.Report) })
}

// EscEntries is the verdict with one row per entry on Stdout: its lines, status, class and heading, tabs
// between. The rows are every entry at exit 0 and at exit 1.
func EscEntries(w base.World, args []string) base.Result {
	return escStatusVerb(w, EscEntriesVerb, args, func(run escStatusRun) {
		for _, r := range run.Read.Entries {
			fmt.Fprintln(w.Stdout, escEntryLine(r))
		}
	})
}

// EscRows is the entries of an escalation file as data, with the open report's counts and the verdict. The
// rows and counts are complete when the Result's Exit is 0 or 1. pending "" is the escalation file of the
// work tree the caller stands in. An inline id gives one row per line it is written on and counts once: a
// caller counting from the rows keeps the last row of each inline id.
func EscRows(w base.World, pending string) ([]EscRow, EscCounts, base.Result) {
	run := escStatus(w, w.Root, pending)
	return run.Read.Entries, run.Counts, run.Result
}

// EscScan is the status rule's findings over an escalation file, judged by the set and the ledgers of the
// root given, which need not be this program's own project. The int is the rule's exit: 0 none, 1 the
// findings returned, 2 the question could not be answered. Nothing is printed.
func EscScan(w base.World, root, pending string) ([]EscFinding, int) {
	run := escStatus(w, root, pending)
	return run.Findings, run.Result.Exit
}
