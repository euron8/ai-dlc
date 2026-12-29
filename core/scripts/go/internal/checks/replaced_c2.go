package checks

import "ai-dlc/internal/base"

// The rows of unit C2: the two escalation check scripts, one row per form.

// escReplacedOld is an old file's path from the distribution's root, built from its short name.
func escReplacedOld(name string) string {
	return "core/scripts/validate-escalation-" + name + ".s" + "h"
}

// escReplacedRows is every form: the old file's short name, the form, and the command after the program, or
// for a form with no command an empty one and a note.
func escReplacedRows() [][4]string {
	const res, voc = "resolution", "status-vocabulary"
	return [][4]string{
		{res, "--escalations", EscResolutionVerb + " sprint", ""},
		{res, "--any-authorized", EscResolutionVerb + " accepted", ""},
		{res, "--any-authorized --timed-release CORE-EDIT", EscResolutionVerb + " releases CORE-EDIT", ""},
		{res, "--any-authorized --timed-release AUDIT-PAST", "", "Go function EscAuditPast; no command"},
		{voc, "", EscStatusVerb, ""},
		{voc, "--open", EscOpenVerb, ""},
		{voc, "--open-entries", "", "Go function EscRows; no command"},
	}
}

func init() {
	for _, r := range escReplacedRows() {
		row := base.Replacement{Old: escReplacedOld(r[0]), Form: r[1], Note: r[3]}
		if r[2] != "" {
			row.Verb = "ai-dlc " + r[2]
		}
		base.AddReplaced(row)
	}
}
