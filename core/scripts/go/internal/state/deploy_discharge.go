package state

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// The verbs over the gate log's discharge rows and the checkpoint built from the sprint's records.
const (
	DeployDischargeVerb           = "deploy discharge"
	DeployDischargeCheckpointVerb = "deploy discharge-checkpoint"
	DeployPvcVerb                 = "deploy pvc"
)

func init() {
	base.Register(base.Verb{Name: DeployDischargeVerb, Usage: "<N>", Run: DeployDischarge})
	base.Register(base.Verb{Name: DeployDischargeCheckpointVerb, Usage: "<N>", Run: DeployDischargeCheckpoint})
	base.Register(base.Verb{Name: DeployPvcVerb, Usage: "<N>", Run: DeployPvc})
}

// DeployDischarge judges the discharge rows while the deferred criteria are being worked off.
func DeployDischarge(w base.World, args []string) base.Result {
	return deployDischarge(w, DeployDischargeVerb, args, false)
}

// DeployDischargeCheckpoint judges them before the checkpoint is presented: nothing may be left for later, and
// no delivered clause may rest on a waiver.
func DeployDischargeCheckpoint(w base.World, args []string) base.Result {
	return deployDischarge(w, DeployDischargeCheckpointVerb, args, true)
}

func deployDischarge(w base.World, verb string, args []string, atCheckpoint bool) base.Result {
	if len(args) != 1 || !retroSprintOK(args[0]) {
		return base.Usage(w, verb)
	}
	w = retroWorld(w)
	n := args[0]
	text, found, err := deployGatelog(w)
	if err == nil && !found {
		err = errors.New("the gate log is absent")
	}
	if err != nil {
		return retroCannot(w, verb, err)
	}
	d := deployLogParse(text, n)
	if len(d.rows) == 0 && len(d.skeleton) == 0 {
		fmt.Fprintf(w.Stdout, "SKIP discharge: 0 rows in grammar, %d unparsed\n", len(d.loose))
		return base.Result{Status: "SKIP", Reason: "empty", Values: map[string]string{"outcome": "none"}}
	}
	rows := d.latest()
	var texts, paths []string
	for _, p := range record.DecPendingPaths(w) {
		data, there, err := retroReadText(w, p)
		if err != nil {
			return retroCannot(w, verb, err)
		}
		if !there {
			continue
		}
		if _, err := record.SuppressEntriesParse(data); err != nil {
			return base.Refuse(w, "%s: the entries of %s could not be read: %v", verb, base.ShownName(p), retroSaid(err))
		}
		texts, paths = append(texts, string(data)), append(paths, p)
	}
	waivers, badText, badLine := deployWaivers(texts, rows)
	if badText > 0 {
		return base.Refuse(w, "%s: line %d of %s: a blank or a letter outside the plain set decides what this line says; write it with plain ones", verb, badLine, base.ShownName(paths[badText-1]))
	}
	released, notes := map[deployAsk]bool{}, []string{}
	for _, ask := range deployAsks(rows, waivers) {
		r := retroCall(w, record.DecVerify, ask.decision, "--release", "WAIVE", ask.story, ask.ac)
		if released[ask] = r.Exit == 0; r.Exit != 0 {
			first := ""
			if said := retroLines(string(r.Printed) + string(r.PrintedErr)); len(said) > 0 {
				first = said[0]
			}
			notes = append(notes, fmt.Sprintf("  timed decision %s does not release WAIVE %s %s: %s", ask.decision, ask.story, ask.ac, first))
		}
		if r.Exit == 2 {
			retroShow(w, r)
			return base.Refuse(w, "%s: timed decision %s could not be read", verb, ask.decision)
		}
	}
	fails := deployDischargeFails(d, n, waivers, released, atCheckpoint)
	if atCheckpoint && len(d.rows) > 0 {
		rel := deployCheckpointRel(n)
		data, there, err := retroReadText(w, retroAt(w, rel))
		if err != nil {
			return retroCannot(w, verb, err)
		}
		if there {
			fails = append(deployCovered(string(data), d.rows), fails...)
		} else {
			fails = append(fails, "FAIL discharge checkpoint - - line=0: "+rel+" is absent; it is written there before it is presented")
		}
	}
	if len(d.rows) > 0 {
		fmt.Fprintf(w.Stdout, "rows=%d distinct=%d\n", len(d.rows), len(rows))
		for _, r := range rows {
			fmt.Fprintf(w.Stdout, "KEY %s %s %s line=%d\n", r.story, r.ac, r.verdict, r.line)
		}
		green, fail, notYet, waived := deployTally(rows)
		fmt.Fprintf(w.Stdout, "GREEN=%d FAIL=%d NOT-YET-DUE=%d WAIVED-BY-RULING=%d\n", green, fail, notYet, waived)
	}
	for _, l := range append(fails, notes...) {
		fmt.Fprintln(w.Stdout, l)
	}
	if len(fails) > 0 {
		return retroAnswer(1, "failed")
	}
	return retroAnswer(0, "passed")
}

// DeployPvc prints the checkpoint's skeleton from the sprint's records; what only the lead can say is marked.
// It writes nothing, and prints only once it has read everything.
func DeployPvc(w base.World, args []string) base.Result {
	if len(args) != 1 || !retroSprintOK(args[0]) {
		return base.Usage(w, DeployPvcVerb)
	}
	w, no := retroOwn(w, DeployPvcVerb)
	if no != nil {
		return *no
	}
	n := args[0]
	deployment, err := deployFacts(w, n)
	if err != nil {
		return retroCannot(w, DeployPvcVerb, err)
	}
	cluster, err := DeployCluster(w, n)
	if err != nil {
		return retroCannot(w, DeployPvcVerb, err)
	}
	counts, err := DeployEscalationCounts(w)
	if err != nil {
		return retroCannot(w, DeployPvcVerb, err)
	}
	coverage, err := DeployCoverage(w, n)
	if err != nil {
		return retroCannot(w, DeployPvcVerb, err)
	}
	const lead = "<<LEAD WRITES>>\n"
	fmt.Fprint(w.Stdout, "## Production Validation Checkpoint\n\n### What Was Built\n"+lead+
		"\n### Deployment\n"+deployment+
		"\n### Fix-Forward Cluster\n"+cluster+
		"\n### Escalation Log\n"+counts+
		"\n### Locked-Requirement Coverage\n"+coverage+
		"\n### Decisions for You\n"+lead+
		"\n### Next Steps\n"+
		"<<LEAD WRITES: multi-sprint \"Sprint 1 of N complete. Awaiting your validation before proceeding to Sprint 2.\" or single sprint \"Sprint complete. Retro will run next.\">>\n"+
		"Operator action: <<LEAD WRITES: the exact reply that validates the sprint, or the fixes to name first, and an answer to each item under Decisions for You>>\n")
	return retroAnswer(0, "printed")
}

func deployFacts(w base.World, n string) (string, error) {
	out := ""
	smoke, found, err := retroReadText(w, retroAt(w, deploySmokeRel(n)))
	if err != nil {
		return "", err
	}
	if !found {
		out = "- smoke record absent: run `ai-dlc " + DeploySmokeVerb + "`\n"
	}
	for _, l := range retroLines(string(smoke)) {
		out += "- " + l + "\n"
	}
	audit, found, err := retroReadText(w, retroAt(w, retroStateRel(retroImpl, "s"+n, "layer-entry-audit"+".txt")))
	if err != nil {
		return "", err
	}
	if !found || len(audit) == 0 {
		out += "- Layer-entry audit: not run\n"
	} else {
		out += "- Layer-entry audit: " + strings.Join(retroLines(string(audit)), " | ") + "\n"
	}
	log, found, err := deployGatelog(w)
	if err != nil {
		return "", err
	}
	if !found {
		return out + "- Deferred-AC discharge: gate log absent\n", nil
	}
	d := deployLogParse(log, n)
	rows := d.latest()
	green, fail, notYet, waived := deployTally(rows)
	return out + fmt.Sprintf("- Deferred-AC discharge: rows=%d distinct=%d; GREEN %d / FAIL %d / NOT-YET-DUE %d / WAIVED-BY-RULING %d\n",
		len(d.rows), len(rows), green, fail, notYet, waived), nil
}

// DeployCluster is the commits that came onto the trunk after the sprint's own.
func DeployCluster(w base.World, n string) (string, error) {
	rel := deployMergeRel(n)
	text, found, err := retroReadText(w, retroAt(w, rel))
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("%s is absent; run `ai-dlc %s` first", rel, DeployRecordMergeVerb)
	}
	lines := retroLines(string(text))
	f := []string{}
	if len(lines) == 1 {
		f = base.FieldsBlank(lines[0])
	}
	if len(f) != 3 || !retroHex40Re.MatchString(f[2]) {
		return "", fmt.Errorf("%s is not one line of three fields that ends in a full commit name", rel)
	}
	if _, err := retroGit(w, "fetch", "-q", "origin", "main"); err != nil {
		return "", err
	}
	if have, err := retroIsCommit(w, f[2]); err != nil {
		return "", err
	} else if !have {
		return "", fmt.Errorf("squash %s is not a local commit", f[2])
	}
	log, err := retroGit(w, "log", "--no-color", "--no-show-signature", "--no-merges", "--format=- %h %s", f[2]+".."+retroTrunk)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Cluster members (commit subjects after %s on origin/main, merges excluded):\n%sCluster count: %d (before the exclusions the lead records with PR and rationale)\n",
		f[2], log, len(retroLines(log))), nil
}

// DeployEscalationCounts counts the pending entries by their status.
func DeployEscalationCounts(w base.World) (string, error) {
	rel := "docs/escalations/pending" + ".md"
	text, found, err := retroReadText(w, retroAt(w, rel))
	if err != nil {
		return "", err
	}
	if !found {
		return "ESCALATIONS: " + rel + " absent: all counts 0\n", nil
	}
	out := ""
	for _, word := range []string{"DECIDED_AUTONOMOUSLY", "DEFERRAL_REQUEST", "OPERATOR_DECISION", "HARD" + "_BLOCK"} {
		count := 0
		for _, l := range retroLines(string(text)) {
			rest, ok := strings.CutPrefix(l, "**Status:** "+word)
			if ok && (rest == "" || (!base.IsUpperC(rest[0]) && rest[0] != '_')) {
				count++
			}
		}
		out += fmt.Sprintf("%s entries: %d\n", word, count)
	}
	return out, nil
}

// DeployCoverage is one line to fill in for each locked requirement.
func DeployCoverage(w base.World, n string) (string, error) {
	rel := retroStateRel(retroPlanning, "s"+n, "locked-requirements"+".md")
	if _, found, err := retroReadText(w, retroAt(w, rel)); err != nil {
		return "", err
	} else if !found {
		return "- no locked requirements file for this sprint: none recorded\n", nil
	}
	blocks, err := checks.AnchorBlocks(w, retroAt(w, rel))
	if err != nil {
		return "", fmt.Errorf("%s: the locked requirements could not be read: %w", rel, err)
	}
	out := ""
	for _, body := range blocks {
		for _, l := range retroLines(body) {
			if rest, ok := strings.CutPrefix(l, "- "); ok {
				out += "- " + rest + ": <kind>: <delivered|deferred|descoped|phased|partial> - <evidence>\n"
			}
		}
	}
	return out, nil
}

// deployGatelog is the gate log, whose lines the discharge is judged by; it must be text.
func deployGatelog(w base.World) (string, bool, error) {
	text, found, err := record.GatelogRead(w)
	if n := retroNoText(text); err == nil && n > 0 {
		err = fmt.Errorf("the gate log: line %d holds a NUL or bytes that are not UTF-8 text", n)
	}
	return string(text), found, err
}
