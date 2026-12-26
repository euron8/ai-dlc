package round

import "ai-dlc/internal/base"

// The rows of unit D2: the convergence check, one row per form.

// convReplacedOld is the old file, its name built from parts.
func convReplacedOld() string {
	return "core/scripts/" + "validate-adversarial-convergence" + ".sh"
}

// convReplacedVerbs is every form with a command: the form, the command after the program.
func convReplacedVerbs() [][2]string {
	return [][2]string{
		{"--series <prefix> | <pass file>...", ConvergeVerb},
		{"--cycle-state", ConvergeStateVerb},
		{"--kind-check", ConvergeKindsVerb},
	}
}

// convReplacedNoCommand is every form with no command: the form, the note.
func convReplacedNoCommand() [][2]string {
	return [][2]string{
		{"--arms", "not built: a seam for the old tests; a Go test calls the arm's function"},
		{"vac_main (sourced)", "library; no command: Converge"},
		{"repair_field (read out of the file)", "library; no command: ConvRepairField"},
	}
}

func init() {
	old := convReplacedOld()
	for _, r := range convReplacedVerbs() {
		base.AddReplaced(base.Replacement{Old: old, Form: r[0], Verb: "ai-dlc " + r[1]})
	}
	for _, r := range convReplacedNoCommand() {
		base.AddReplaced(base.Replacement{Old: old, Form: r[0], Note: r[1]})
	}
}
