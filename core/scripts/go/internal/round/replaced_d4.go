package round

import "ai-dlc/internal/base"

// The rows of unit D4: one for each verb of the wait and of the mark.

// waitReplacedOld is the path every row of this unit is filed under, built from parts.
func waitReplacedOld() string {
	return "core/scripts/" + "wait-for-deliverable" + ".sh"
}

// waitReplacedRows is every form: the form, the command after the program.
func waitReplacedRows() [][2]string {
	return [][2]string{
		{"", WaitVerb},
		{"--status", WaitStatusVerb},
		{"--dispatch-ts", WaitDispatchTsVerb},
		{"--mark", WaitMarkVerb},
		{"--mark-repair", WaitMarkRepairVerb},
	}
}

func init() {
	for _, r := range waitReplacedRows() {
		base.AddReplaced(base.Replacement{Old: waitReplacedOld(), Form: r[0], Verb: "ai-dlc " + r[1]})
	}
}
