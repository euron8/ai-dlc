package gate

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// transitionSpawn is the rule of check 22's script half.
var transitionSpawn ruleFunc = checks.Spawn

// transitionRow is a row of the ledger, decided before there is a nonce to record it at.
type transitionRow struct{ Verdict, Note string }

// ledger runs check 22's script half and decides row 22: PASS; SKIP when nothing was compared; and, when entries
// name every violation, WAIVED if each of them stood already at a gate 3 of this sprint that closed, else SKIP.
// Check 22r, the adjudicator's, judges a waiver that is new.
func (t *transitionRun) ledger() (row transitionRow) {
	const check = "check-22"
	args := []string{"--ledger", record.SpawnLedgerPath(t.w), "--sprint", t.ask.Sprint, "--probe", record.SpawnStoppedPath(t.w), "--settings", ".claude/settings.json"}
	pending, err := transitionFile(t.w, t.w.Root+"/"+pendingFile)
	if err != nil {
		t.cannotRun(check, "mend what it names, then "+t.again(), "%v", err)
		return row
	}
	if pending {
		args = append(args, "--escalations", pendingFile)
	}
	r := runRule(t.w, transitionSpawn, args)
	headings, loose := transitionViolations(r.Result.Values["violation-rows"])
	log := func(word, line string) {
		t.log("%s: %s", word, line)
		if counts := transitionLine(r, "COUNTS:"); counts != "" {
			t.log("Check 22 %s", counts)
		}
	}
	switch found := transitionLedgerOf(r); {
	case found == ledgerPass:
		return transitionRow{record.CheckpointPass, checks.SpawnVerb + " --sprint " + t.ask.Sprint + " exit 0"}
	case found == ledgerNothing:
		log("Check 22 SKIP", transitionFirst(r))
		return transitionRow{record.CheckpointSkip, "reason=pre-ledger " + transitionFirst(r)}
	case found == ledgerRecorded && len(headings) > 0 && len(loose) == 0:
		log(transitionRecorded, strings.TrimPrefix(transitionLine(r, "RECORDED: "), "RECORDED: "))
		return t.waivers(check, headings)
	case found == ledgerFindings:
		named := strings.Join(loose, " ")
		if named == "" {
			named = "each violation above"
		}
		t.refuse(check, "write an OVERRIDDEN entry of this sprint that names "+named+" in "+pendingFile+" by the four arms of Check 22 in the gate-validation step (or, for cite, shard or cover, re-dispatch with `remediates:`), then "+t.again(),
			"%s --sprint %s found:\n%s", checks.SpawnVerb, t.ask.Sprint, transitionSaid(r))
	default:
		t.cannotRun(check, "mend what it names, then "+t.again(), "%s --sprint %s gave no answer it can act on:\n%s", checks.SpawnVerb, t.ask.Sprint, transitionSaid(r))
	}
	return row
}

// waivers records each entry that names a violation, with its digest, and decides row 22 by them.
func (t *transitionRun) waivers(check string, headings []string) (row transitionRow) {
	cannot := func(err error) transitionRow {
		t.cannotRun(check, "mend what it names, then "+t.again(), "%v", err)
		return row
	}
	text, err := t.w.FS.ReadFile(t.w.Root + "/" + pendingFile)
	if err != nil {
		return cannot(fmt.Errorf("%s cannot be read: %w", pendingFile, err))
	}
	standing, err := t.standing()
	if err != nil {
		return cannot(err)
	}
	var fresh []string
	for _, h := range headings {
		digest, err := transitionDigestOf(t.w, transitionEntry(text, h))
		if err != nil {
			return cannot(err)
		}
		line := h
		if digest != "" {
			line += transitionDigest + digest
		}
		t.plan.Add(record.GatePlanWaiver, line)
		if !standing.has(h, digest) {
			fresh = append(fresh, h)
		}
	}
	if len(fresh) > 0 {
		return transitionRow{record.CheckpointSkip, "reason=new-waiver " + strings.Join(fresh, " ; ")}
	}
	all := strings.Join(headings, " ; ")
	t.log("Check 22 WAIVED: every heading stands (a closed gate 3 of sprint %s recorded it with the same entry digest): %s", t.ask.Sprint, all)
	return transitionRow{record.CheckpointWaived, all}
}

// transitionDigestOf is the name git gives an entry's text as an object, "" for no text.
func transitionDigestOf(w base.World, entry string) (string, error) {
	if entry == "" {
		return "", nil
	}
	out := transitionGit(w, w.Root, []byte(entry), "hash-object", "--stdin")
	digest := strings.TrimSuffix(string(out.Stdout), "\n")
	if out.Err != nil || out.Exit != 0 || !transitionHex.MatchString(digest) {
		return "", fmt.Errorf("git cannot name the text of an escalation entry%s", transitionGitSaid(out))
	}
	return digest, nil
}

// standing reads every gate-3 plan, aside and close plan of the sprint, whichever story they are of.
func (t *transitionRun) standing() (transitionStanding, error) {
	plans, err := record.MergePlanList(t.w, t.ask.Sprint)
	if err != nil {
		return nil, err
	}
	asides, err := record.GatePlanAsides(t.w, t.ask.Sprint)
	if err != nil {
		return nil, err
	}
	var threes, closes []record.GatePlan
	read := func(path string) (record.GatePlan, error) {
		p, there, err := record.GatePlanRead(t.w, path)
		if err == nil && !there {
			err = fmt.Errorf("%s went away while it was read", base.ShownName(path))
		}
		return p, err
	}
	for _, m := range plans {
		if m.Gate != transitionThree && m.Gate != transitionClose {
			continue
		}
		p, err := read(m.Path)
		if err != nil {
			return nil, err
		}
		if m.Gate == transitionClose {
			closes = append(closes, p)
		} else {
			threes = append(threes, p)
		}
	}
	for _, a := range asides {
		p, err := read(a.Path)
		if err != nil {
			return nil, err
		}
		if p.Nonce == a.Nonce {
			threes = append(threes, p)
		}
	}
	return transitionStandingOf(threes, closes), nil
}
