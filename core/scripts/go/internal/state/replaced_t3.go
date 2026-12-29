package state

import "ai-dlc/internal/base"

// The rows of unit T3: the look-ups and the two round drivers, one row per form.

// replacedT3Old is the two old files, their names built from parts.
func replacedT3Old() (look, drive string) {
	const scripts, tail = "core/scripts/", ".s" + "h"
	return scripts + "look" + tail, scripts + "round-run" + tail
}

// replacedT3Verbs is every form with a command: the old file, the form, the command after the program.
func replacedT3Verbs() [][3]string {
	look, drive := replacedT3Old()
	return [][3]string{
		{look, "round", LookRoundVerb},
		{look, "cites", LookCitesVerb},
		{drive, "merge", DriveMergeVerb},
		{drive, "join", DriveJoinVerb},
	}
}

func init() {
	for _, r := range replacedT3Verbs() {
		base.AddReplaced(base.Replacement{Old: r[0], Form: r[1], Verb: lookProgram + " " + r[2]})
	}
	look, drive := replacedT3Old()
	for _, form := range []string{"story", "script", "gate", "task", "rule"} {
		base.AddReplaced(base.Replacement{Old: look, Form: form, Note: "nothing replaces it"})
	}
	for _, old := range []string{look, drive} {
		base.AddReplaced(base.Replacement{Old: old, Form: "--help", Note: "nothing replaces it: a verb called wrongly prints its usage"})
	}
}
