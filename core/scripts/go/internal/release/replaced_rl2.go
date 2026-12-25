package release

import "ai-dlc/internal/base"

// replacedRL2 lists what replaces each old backlog and plan program, form by form.
func replacedRL2() []base.Replacement {
	const program = "ai-dlc-release "
	const library = "library; no command: "
	old := func(name string) string { return "scripts/" + name + "." + "sh" }
	rotate, reverify, receipts := old("backlog-rotate"), old("backlog-reverify"), old("validate-backlog-receipts")
	planRotate := old("plan-rotate")
	return []base.Replacement{
		{Old: rotate, Form: "", Verb: program + VerbBacklogRotate},
		{Old: rotate, Form: "--apply", Verb: program + VerbBacklogRotateApply},
		{Old: rotate, Form: "--check", Note: "nothing replaces it: both rotate verbs check that every line is accounted for once"},
		{Old: reverify, Form: "", Verb: program + VerbBacklogReverify},
		{Old: reverify, Form: "--closed-receipts", Note: library + "BacklogReverify with closedToo"},
		{Old: reverify, Form: "--declared-empty", Note: library + "BacklogDeclaredEmpty"},
		{Old: reverify, Form: "--marker-last", Note: library + "BacklogMarkerLast"},
		{Old: reverify, Form: "--print-marker", Note: library + "BacklogEmptyMarker"},
		{Old: old("validate-backlog-size"), Form: "", Verb: program + VerbBacklogSize},
		{Old: receipts, Form: "", Verb: program + VerbBacklogReceipts},
		{Old: receipts, Form: "--archive", Verb: program + VerbBacklogCloses},
		{Old: receipts, Form: "--efficiency-only", Note: "nothing replaces it: the efficiency rules run inside " + VerbBacklogReceipts},
		{Old: old("validate-plan-shape"), Form: "", Verb: program + planVerbShape},
		{Old: old("validate-efficiency-report-coverage"), Form: "", Verb: program + planVerbCoverage},
		{Old: planRotate, Form: "", Verb: program + planVerbRotate},
		{Old: planRotate, Form: "--check", Verb: program + planVerbRotate},
		{Old: planRotate, Form: "--apply", Verb: program + planVerbApply},
		{Old: old("cite-grammar"), Form: "", Note: library + "the BacklogCite functions"},
		{Old: old("backlog-receipt-lib"), Form: "", Note: library + "BacklogCantMeasure"},
	}
}

func init() {
	for _, r := range replacedRL2() {
		base.AddReplaced(r)
	}
}
