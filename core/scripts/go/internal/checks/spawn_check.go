package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// SpawnVerb is the rule on dispatches: every teammate of a sprint ran under its role's contract, on the
// model and at the effort its role was given, and split its work as its brief had to say.
const SpawnVerb = "check spawn-ledger"

func init() {
	base.Register(base.Verb{
		Name:  SpawnVerb,
		Usage: "--ledger f --sprint N --settings f [--probe f] [--escalations f]",
		Run:   Spawn,
	})
}

// spawnArgs reads `--flag value` pairs, each flag at most once and with a value, and the words between them.
func spawnArgs(args []string, flags ...string) (vals map[string]string, words []string, err error) {
	vals = map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case !strings.HasPrefix(a, "-"):
			words = append(words, a)
		case !spawnHas(flags, a):
			return nil, nil, checksErrorf("unknown argument: %s", a)
		case i+1 >= len(args) || args[i+1] == "":
			return nil, nil, checksErrorf("%s needs a value", a)
		case vals[a] != "":
			return nil, nil, checksErrorf("%s is given twice", a)
		default:
			i++
			vals[a] = args[i]
		}
	}
	return vals, words, nil
}

var spawnSprintArg = regexp.MustCompile(`^[Ss]?(0|[1-9][0-9]{0,14})$`)

// spawnSprint reads a sprint number, with or without its letter.
func spawnSprint(s string) (int64, error) {
	m := spawnSprintArg.FindStringSubmatch(s)
	if m == nil {
		return 0, checksErrorf("%q is no sprint number", s)
	}
	return strconv.ParseInt(m[1], 10, 64)
}

// Spawn is the verb. Exit 0 every row passes; 0 with SKIP pre-adoption when the ledger holds no row of the
// sprint, and with SKIP empty when no row of it is bound to a role contract; 1 a violation, also when an
// escalation entry names every one of them (outcome "recorded"); 2 it could not be decided.
func Spawn(w base.World, args []string) base.Result {
	refuse := func(err error) base.Result { return checksRefuse(w, "%s: %v", SpawnVerb, err) }
	vals, words, err := spawnArgs(args, "--ledger", "--sprint", "--settings", "--probe", "--context", "--escalations")
	if err != nil {
		return refuse(err)
	}
	if len(words) > 0 {
		return refuse(checksErrorf("unknown argument: %s", words[0]))
	}
	if vals["--ledger"] == "" || vals["--sprint"] == "" || vals["--settings"] == "" {
		return base.Usage(w, SpawnVerb)
	}
	opts := SpawnOptions{Ledger: vals["--ledger"], Probe: vals["--probe"], Settings: vals["--settings"], Escalations: vals["--escalations"]}
	if c := vals["--context"]; c != "" { // another name for --probe
		if opts.Probe != "" && opts.Probe != c {
			return refuse(errors.New("--probe and --context name one file and were given two"))
		}
		opts.Probe = c
	}
	if opts.Sprint, err = spawnSprint(vals["--sprint"]); err != nil {
		return refuse(checksErrorf("--sprint: %v", err))
	}
	in := spawnInputs{Sprint: opts.Sprint}
	if opts.Escalations != "" {
		doc, err := record.SuppressEntriesRead(w, opts.Escalations)
		if err != nil {
			return refuse(checksErrorf("--escalations: %v", err))
		}
		in.Entries = &doc
	}
	if in.Settings, err = spawnSettings(w, opts.Settings); err != nil {
		return refuse(err)
	}
	seatDir := spawnSeatDir(opts.Settings)
	if in.Seats, err = SpawnPartySeats(w, seatDir); err != nil {
		return refuse(err)
	}
	if in.Rows, _, err = spawnLedger(w, opts.Ledger); err != nil {
		return refuse(err)
	}
	if opts.Probe != "" {
		absent := false
		if in.Stopped, absent, err = spawnStopped(w, opts.Probe); err != nil {
			return refuse(err)
		}
		in.Probed = !absent
	}
	r, err := spawnJudge(in)
	if err != nil {
		return refuse(checksErrorf("the ledger %s: %v", opts.Ledger, err))
	}
	sprint := "S" + strconv.FormatInt(opts.Sprint, 10)
	outcome := r.outcome()
	if outcome == SpawnOutcomePreLedger {
		checksSay(w.Stdout, "PRE-LEDGER: %d row(s) in %s, none of them %s's. This is not a pass: nothing was compared. The verdict rests on the gate log's own spawn table; say so there.\n", r.Total, opts.Ledger, sprint)
		return base.Result{Status: "SKIP", Reason: "pre-adoption", Values: r.values(nil, spawnPasses{})}
	}
	passes, err := spawnReadPasses(w, spawnDir(opts.Ledger)+"/planning-artifacts/s"+strconv.FormatInt(opts.Sprint, 10), in.Rows)
	if err != nil {
		return refuse(err)
	}
	for _, n := range append(r.Notes, passes.Notes...) {
		checksSay(w.Stdout, "%s", n)
	}
	r.print(w, opts, in, passes, sprint, seatDir)
	res := base.Result{Values: r.values(in.Seats, passes)}
	for _, v := range r.Violations {
		res.Findings = append(res.Findings, base.Finding{Rule: "spawn-" + v.Class, Path: opts.Ledger, Line: in.Rows[v.Row].Line, Text: v.Text})
		if in.Entries != nil {
			fmt.Fprintf(w.Stdout, "VIOLATION\t%s\t%s\t%s\n", base.ShownName(v.Key), v.Class, base.ShownLine(v.Header))
		}
	}
	switch outcome {
	case SpawnOutcomeFindings:
		res.Exit = 1
		if in.Entries != nil {
			var loose []string
			for _, v := range r.Violations {
				if v.Header == "-" {
					loose = append(loose, v.Key)
				}
			}
			checksSay(w.Stderr, "%s: no OVERRIDDEN entry of %s in %s names: %s\n", SpawnVerb, sprint, opts.Escalations, strings.Join(loose, " "))
		}
	case SpawnOutcomeRecorded:
		res.Exit = 1
		checksSay(w.Stdout, "RECORDED: every one of the %d violation(s) is named by an OVERRIDDEN entry of %s in %s. Not a pass: the adjudicator grades it, with that entry's heading as the waiver.\n", len(r.Violations), sprint, opts.Escalations)
	case SpawnOutcomeNoRole:
		res.Status, res.Reason = "SKIP", "empty"
		fmt.Fprintf(w.Stdout, "NO ROLE-BOUND ROWS: %d %s row(s) and none was judged: %d out of scope, %d not written by the dispatch guard. This is not a pass. A team role among the out-of-scope ones is a role the settings lost.\n", r.InSprint, sprint, r.Outscope, r.Foreign)
	case SpawnOutcomeNoPin:
		checksSay(w.Stdout, "OK WITH NO PIN COMPARED: all %d %s row(s) have a role file and a role contract, and no role of them pins a model in %s. If that file is meant to pin one, a key was lost or renamed.\n", r.Checked, sprint, opts.Settings)
	default:
		checksSay(w.Stdout, "OK: all %d %s row(s) have a role file, a role contract and no model against their pin (%d pin none; %d await a transcript model and %d a transcript effort, and are not verified).\n", r.Checked, sprint, r.Unpinned, r.TierPending, r.EffortPending+r.EffortRefused)
	}
	return res
}

// spawnPasses is what the merged review passes of a sprint credit.
type spawnPasses struct {
	Joined, Orphan, Unread int
	Notes                  []string
}

// spawnReadPasses joins the shard ids each merged pass credits to the ledger's rows. It warns and never
// fails: a pass that cannot be read is named. Only a schema that cannot be read is an error.
func spawnReadPasses(w base.World, dir string, rows []record.SpawnRow) (spawnPasses, error) {
	var p spawnPasses
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			p.Unread++
			p.Notes = append(p.Notes, fmt.Sprintf("WARN: %s cannot be listed, so no merged pass was joined: %v", dir, err))
		}
		return p, nil
	}
	known := map[string]bool{}
	for _, r := range rows {
		if spawnGuard(r) && r.ToolUseID != "" {
			known[r.ToolUseID] = true
		}
	}
	var schema prov.Schema
	loaded := false
	for _, n := range names {
		stem, md := strings.CutSuffix(n, ".md")
		if !md || strings.HasPrefix(n, ".") || !strings.Contains(stem, "-adversarial-p") {
			continue
		}
		if !loaded {
			if schema, err = prov.LoadSchema(w); err != nil {
				return p, err
			}
			loaded = true
		}
		data, there, err := spawnFile(w, dir+"/"+n)
		if err == nil && !there {
			continue
		}
		text, utf8 := prov.Text(data)
		if err != nil || !utf8 {
			p.Unread++
			p.Notes = append(p.Notes, fmt.Sprintf("WARN: %s cannot be read, so its shard_tool_use_ids: were not joined", n))
			continue
		}
		for _, id := range spawnCredited(schema, prov.LooseBlocks(schema, text)) {
			if known[id] {
				p.Joined++
				continue
			}
			p.Orphan++
			p.Notes = append(p.Notes, fmt.Sprintf("WARN: %s credits shard %s, and no dispatch in the ledger carries that tool_use_id", n, spawnShown(id)))
		}
	}
	return p, nil
}

// spawnCredited is every id the blocks' shard_tool_use_ids fields name, each without its `<label>=`.
func spawnCredited(schema prov.Schema, blocks []prov.Block) []string {
	var ids []string
	for _, b := range blocks {
		for _, list := range prov.FieldAll(schema, b.Body, "shard_tool_use_ids") {
			for _, item := range strings.FieldsFunc(list, func(r rune) bool { return r == ' ' || r == '\t' }) {
				ids = append(ids, item[strings.IndexByte(item, '=')+1:])
			}
		}
	}
	return ids
}

func (r *spawnReport) print(w base.World, opts SpawnOptions, in spawnInputs, p spawnPasses, sprint, seatDir string) {
	probe := "no --probe was given"
	if opts.Probe != "" {
		if probe = "probe: " + opts.Probe; !in.Probed {
			probe += ", which is not there"
		}
	}
	list := func(roles []string) string {
		if len(roles) == 0 {
			return ""
		}
		return " (roles: " + strings.Join(roles, " ") + ")"
	}
	out := func(format string, a ...any) { checksSay(w.Stdout, format, a...) }
	out("COUNTS: examined %d %s spawn row(s) of %d in %s;", r.Checked, sprint, r.Total, opts.Ledger)
	out("  %d unreadable role file(s), %d missing role-contract citation(s), %d tier mismatch(es), %d guard-corrected request(s), %d row(s) whose role pins no model;", r.Unreadable, r.Uncited, r.Mismatch, r.Corrected, r.Unpinned)
	out("  tier: %d row(s) carry the pin at dispatch, %d verified by transcript, %d pending (%s), %d since repinned, %d judged by today's pin;", r.TierRows, r.TierOK, r.TierPending, probe, r.TierRepinned, r.TierLegacy)
	out("  effort: %d verified by transcript, %d mismatch(es), %d pending, %d refused as evidence, %d bound none;", r.EffortOK, r.EffortMismatch, r.EffortPending, r.EffortRefused, r.EffortUndeclared)
	out("  %d row(s) out of scope%s, %d of them named after a declared role; %d row(s) the dispatch guard did not write%s;", r.Outscope, list(r.OutscopeRoles), r.Suspect, r.Foreign, list(r.ForeignRoles))
	out("  shard: %d carry a line, %d invented exception(s), %d without one, %d from before the field; %d one-cross brief(s) leave out a part; merged-pass ids: %d joined, %d with no row, %d pass(es) unread;", r.ShardOK, r.ShardViol, r.ShardWarn, r.ShardPending, r.ShardCov, p.Joined, p.Orphan, p.Unread)
	out("  remediated=%d pending-remedy=%d violations=%d", r.Remediated, r.PendingRemedy, len(r.Violations))
	if len(in.Seats) > 0 {
		out("  party seats judged as shardable: %s (from %s)", strings.Join(in.Seats, " "), seatDir)
	} else {
		out("WARN: no role file in %s declares a party seat, so no seat's shard line was judged", seatDir)
	}
}

func (r *spawnReport) values(seats []string, p spawnPasses) map[string]string {
	v := map[string]string{
		"outcome":        r.outcome(),
		"outscope-roles": strings.Join(r.OutscopeRoles, "\n"),
		"foreign-roles":  strings.Join(r.ForeignRoles, "\n"),
		"party-seats":    strings.Join(seats, "\n"),
	}
	for k, n := range map[string]int{
		"total": r.Total, "insprint": r.InSprint, "checked": r.Checked, "violations": len(r.Violations),
		"unreadable": r.Unreadable, "uncited": r.Uncited, "mismatch": r.Mismatch, "corrected": r.Corrected, "unpinned": r.Unpinned,
		"outscope": r.Outscope, "suspect": r.Suspect, "foreign": r.Foreign,
		"tier-rows": r.TierRows, "tier-ok": r.TierOK, "tier-pending": r.TierPending, "tier-repinned": r.TierRepinned, "tier-legacy": r.TierLegacy,
		"effort-ok": r.EffortOK, "effort-pending": r.EffortPending, "effort-refused": r.EffortRefused, "effort-mismatch": r.EffortMismatch, "effort-undeclared": r.EffortUndeclared,
		"shard-ok": r.ShardOK, "shard-warn": r.ShardWarn, "shard-pending": r.ShardPending, "shard-viol": r.ShardViol, "shard-cov": r.ShardCov,
		"shard-joined": p.Joined, "shard-orphan": p.Orphan, "shard-unread": p.Unread,
		"remediated": r.Remediated, "pending-remedy": r.PendingRemedy,
	} {
		v[k] = strconv.Itoa(n)
	}
	var rows []string
	for _, x := range r.Violations {
		rows = append(rows, base.ShownName(x.Key)+"\t"+x.Class+"\t"+x.Header)
	}
	v["violation-rows"] = strings.Join(rows, "\n")
	return v
}
