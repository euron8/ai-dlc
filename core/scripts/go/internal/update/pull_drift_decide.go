package update

// What `pull register-drift` answers.

// pullDriftExit is the exit for what a registration answered with no error. A refusal of the project's file is 1.
// Success needs the override and the reverted core file named: an outcome alone writes nothing, and a word this
// program does not know is not success.
func pullDriftExit(r ClassifyRegistered) int {
	switch r.Outcome {
	case "no-difference", "no-layer-grain", "not-conserved", "layer-exists", "absent":
		return 1
	case "would-register", "":
		return 2
	}
	if r.Reverted == "" || r.Override == "" && r.Extension == "" {
		return 2
	}
	return 0
}
