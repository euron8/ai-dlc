package gate

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// The kinds of a row.
const (
	KindScript   = "script"   // a rule answers it
	KindMulti    = "multi"    // the rule of another row answers it too
	KindJudgment = "judgment" // the adjudicator answers it
	KindLead     = "lead"     // the lead answers it
)

// Row is one check a gate runs or waits for.
type Row struct {
	ID   string
	Kind string
	// Of a script row. Rule is the verb of the rule; empty for the row close answers itself. Args is its
	// arguments, each a word that may hold {PLACEHOLDER}s (see words_decide.go).
	Rule string
	Args []string
	// Of a multi row: the script row whose rule answers it.
	From string
	// Skips is every reason a rule may give for judging nothing. A skip for any other reason is a FAIL.
	Skips []string
}

// atClose says whether the row is answered at close, by the adjudication rule.
func (r Row) atClose() bool { return r.Kind == KindScript && r.Rule == "" }

// GateRows is one gate: its id, the gate type its nonce and its manifest set go by, and its rows in the order
// they run and print. A gate whose id is its gate type holds every check of the type.
type GateRows struct {
	ID, Type string
	Rows     []Row
	// Beside is the core checks that the caller of the gate records itself, at the gate's nonce: they are no rows here,
	// and their numbers are taken all the same.
	Beside []string
}

// The reasons a row may skip for, besides those its rule's own unit names.
const (
	skipEmpty       = "empty"
	skipNotAuthored = "not-yet-authored"
	skipNotJudged   = "not-judged"
	skipNoStories   = "no-stories"
	skipPreAdoption = "pre-adoption"
)

// The rules a row names, each by its own package's name for it.
const (
	ruleEscalations   = base.EscalationResolutionVerb
	ruleEscalationSet = checks.EscStatusVerb
	ruleDraftStamps   = checks.DraftsVerb
	ruleSpecAdoption  = checks.AdoptVerdictVerb
	ruleSpecShape     = checks.SpecShapeSprintVerb
	ruleRequests      = checks.CoverageVerb
	ruleScope         = checks.ScopeVerb
	ruleLockedAnchor  = checks.AnchorVerb
	ruleSpecJoin      = checks.SpecJoinVerb
	ruleFalsifiable   = checks.FalsifyVerb
	ruleInvocations   = checks.CloseBmadInvocationsVerb
	ruleTrunkAudit    = checks.CloseTrunkAuditVerb
	ruleRetroEvidence = checks.CloseRetroEvidenceVerb
	ruleAuditEntries  = checks.CloseAuditEntriesVerb
	ruleConservation  = checks.ConserveVerb
	ruleBudget        = checks.ArtifactBudgetVerb
	ruleConverge      = steer.VerbRoundConverge
	ruleRetroGate     = state.RetroGateVerb
	ruleSeatsOwed     = round.OwedVerb
	// ruleLogEvidence is a function with no verb: the evidence of a gate log's newest entry.
	ruleLogEvidence = "ArtifactBudgetEvidence"
)

// outDir is the project's output directory from its root, and pendingFile the escalations file.
var (
	outDir      = "_bmad" + "-output"
	planDir     = outDir + "/planning-artifacts"
	pendingFile = "docs/escalations/" + "pending" + ".md"
)

func judgment(ids ...string) (rows []Row) {
	for _, id := range ids {
		rows = append(rows, Row{ID: id, Kind: KindJudgment})
	}
	return rows
}

func lead(ids ...string) (rows []Row) {
	for _, id := range ids {
		rows = append(rows, Row{ID: id, Kind: KindLead})
	}
	return rows
}

// script is a row a rule answers. args is cut at blanks: no argument of a rule holds one.
func script(id, rule, args string, skips ...string) []Row {
	return []Row{{ID: id, Kind: KindScript, Rule: rule, Args: strings.FieldsFunc(args, func(r rune) bool { return r == ' ' }), Skips: skips}}
}

func joinRows(parts ...[]Row) (rows []Row) {
	for _, p := range parts {
		rows = append(rows, p...)
	}
	return rows
}

// The rows more than one gate runs with the same arguments.
func rowsEscalations() []Row {
	return joinRows(
		script("2a", ruleEscalations, "sprint {SPRINT} --escalations "+pendingFile+" --dir {TRANSCRIPT_DIR}", skipEmpty),
		script("2c", ruleEscalationSet, pendingFile, skipEmpty))
}

func rowsSuppressions() []Row {
	return script(checkSuppressions, checks.SuppressVerb, "--escalations "+pendingFile, skipEmpty)
}

func rowsSteering() []Row {
	return script("25", steer.VerbAudit, "--transcript {TRANSCRIPT} --count", skipEmpty)
}

// rowSeatsOwed derives the seat files the step's party rounds owe.
func rowSeatsOwed() []Row {
	return script("20a", ruleSeatsOwed, "--sprint {SPRINT} --step {STEP}", round.OwedSkipNoParty,
		round.OwedSkipLightweight, round.OwedSkipFastTrack, round.OwedSkipPreAdoption)
}

func rowsLead() []Row { return lead("12", "13", "14", "15") }

// rowsClosing is the end of every gate's universal part: the row close answers, the attestation, the failure.
func rowsClosing() []Row {
	return joinRows(
		[]Row{{ID: "26", Kind: KindScript}},
		lead("H1"),
		script("H2", checks.AttestVerifyVerb, "--sprint {SPRINT}"),
		lead("failure"))
}

// rowsUniversal is the universal part of the four gates that judge documents.
func rowsUniversal() []Row {
	return joinRows(judgment("1", "2"), rowsEscalations(), rowsSuppressions(), judgment("3", "4", "7"),
		rowsLead(), judgment("16"), rowsSteering(), rowsClosing())
}

func rowConverge() []Row {
	return script("24", ruleConverge, "--series {SERIES} --transcript {TRANSCRIPT} --transcript-dir {TRANSCRIPT_DIR}")
}

func rowsPlanning() []Row {
	slot := planDir + "/s{SPRINT}/"
	return joinRows(rowsUniversal(), judgment("1c"),
		script("17", prov.StraysVerb, ""),
		judgment("20"),
		rowSeatsOwed(),
		script("23", ruleDraftStamps, ""),
		rowConverge(),
		judgment("27"),
		script("28", ruleSpecAdoption, "{SPRINT}", skipPreAdoption),
		judgment("29"),
		script("29a", ruleSpecShape, "{SPRINT} {STEP}", skipPreAdoption, skipNotAuthored),
		script("32", ruleInvocations, ""),
		script("33", ruleRequests, "--requests "+outDir+"/operator-requests-history.md --brief "+slot+
			"locked-requirements.md --sprint {SPRINT} --gate-step {STEP} --snapshot "+outDir+"/pipeline-snapshot.md",
			skipEmpty, skipNotAuthored),
		script("34", ruleScope, "--snapshot "+outDir+"/pipeline-snapshot.md --answers "+outDir+
			"/operator-answers-history.md --backlog "+planDir+"/carry-over-backlog.md"),
		script("35", ruleConservation, "", skipEmpty),
		script("36", ruleTrunkAudit, "--sprint {SPRINT}", skipEmpty, skipNotJudged),
		script("37", derive.OwedVerb, ""))
}

func rowsStory() []Row {
	slot := planDir + "/s{SPRINT}/"
	return joinRows(rowsUniversal(), judgment("3a"),
		script("3b", ruleLockedAnchor, "{STORY}", skipNoStories),
		judgment("5"),
		script("17", prov.StraysVerb, ""),
		rowSeatsOwed(),
		rowConverge(),
		script("30", ruleSpecJoin, "--spec "+outDir+"/specs/s{SPRINT}/* --prd "+planDir+"/prd.md {STORIES:--story} --spine "+
			slot+"architecture-spine/ARCHITECTURE-SPINE.md --spine-lint "+slot+"architecture-spine-lint.json --locked-requirements "+
			slot+"locked-requirements.md", skipNoStories, skipPreAdoption),
		script("31", ruleFalsifiable, "{STORIES}", skipNoStories, skipPreAdoption))
}

func rowsSprintReview() []Row {
	return joinRows(rowsUniversal(),
		script("18", ruleAuditEntries, outDir+"/audit-anchors.md"),
		judgment("20"),
		rowSeatsOwed(),
		judgment("21"),
		script("17", prov.StraysVerb, ""))
}

func rowsRetro() []Row {
	rows := joinRows(rowsUniversal(), judgment("8", "9"),
		script("17", ruleRetroEvidence, "ai-dlc/retro/sprint-{SPRINT} {SPRINT}"),
		judgment("core-layer-immutability"),
		script("retro-2", ruleRetroGate, "--sprint {SPRINT}", skipEmpty))
	for _, id := range []string{"retro-3", "retro-4", "retro-5", "retro-artifact-paths"} {
		rows = append(rows, Row{ID: id, Kind: KindMulti, From: "retro-2", Skips: []string{skipEmpty}})
	}
	return rows
}

func rowsBugInvestigation() []Row {
	return joinRows(judgment("1", "2"), rowsEscalations(), rowsSuppressions(),
		judgment("3", "5j", "6", "8", "9", "10", "11", "11a"), rowsLead(), judgment("22r"), rowsSteering(), rowsClosing())
}

func rowsImplementation3() []Row {
	const table = "{STORIES:--story-file} --base {BASE} --sha {SHA} --root {WORKTREE}"
	return joinRows(judgment("1", "2"), rowsEscalations(), judgment("3"),
		script("4", checks.TablesVerb, "4 "+table),
		script("5", record.SprintCheckVerb, "--root {WORKTREE} --sprint {SPRINT} --story {STORY} --lead-root {ROOT}",
			record.SprintOutcomeStoryAbsent),
		judgment("5j", "6"),
		script("7", checks.TablesVerb, "7 "+table+" --sprint {SPRINT} --lead-root {ROOT}"),
		judgment("8", "9", "10", "11", "11a"),
		rowsLead(),
		script("16", checks.StubAuditVerb, "--root {WORKTREE} --changed-from {BASE} {SHA}", skipEmpty),
		script("19m", checks.TablesVerb, "19m --review {REVIEW}", "no-review-file", "no-map-heading", "multi-index", "map-not-applicable"),
		judgment("22r"),
		script("25", steer.VerbAudit, "--count", skipEmpty),
		rowsClosing())
}

// GateImplementation3 is implementation gate 3, which the gate transition runs.
const GateImplementation3 = "implementation-g3"

// checkSpawnLedger is the core check that the transition answers at gate 3 and records beside the gate's rows.
const checkSpawnLedger = "22"

// GateTable is every gate.
func GateTable() []GateRows {
	return []GateRows{
		{ID: "planning", Type: "planning", Rows: rowsPlanning()},
		{ID: "story", Type: "story", Rows: rowsStory()},
		{ID: "sprint-review", Type: "sprint-review", Rows: rowsSprintReview()},
		{ID: "retro", Type: "retro", Rows: rowsRetro()},
		{ID: GateImplementation3, Type: "implementation", Rows: rowsImplementation3(), Beside: []string{checkSpawnLedger}},
		{ID: "bug-investigation", Type: "implementation", Rows: rowsBugInvestigation()},
	}
}

// Table is the gate with this id.
func Table(id string) (g GateRows, ok bool) {
	for _, g := range GateTable() {
		if g.ID == id {
			return g, true
		}
	}
	return GateRows{}, false
}

// ManifestRows is the whole table as the manifest rules read it.
func ManifestRows() (rows []checks.ManifestRow) {
	for _, g := range GateTable() {
		for i, r := range g.Rows {
			rows = append(rows, checks.ManifestRow{Gate: g.ID, GateType: g.Type, ID: r.ID, Kind: r.Kind, Line: i + 1})
		}
	}
	return rows
}
