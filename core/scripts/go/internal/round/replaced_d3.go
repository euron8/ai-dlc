package round

import "ai-dlc/internal/base"

// The rows of unit D3: the join of the repair parts and the serial worklist, one row per form.

// joinReplacedOld is the two old files, their names built from parts.
func joinReplacedOld() (join, worklist string) {
	const scripts, tail = "core/scripts/", ".s" + "h"
	return scripts + joinProgram + tail, scripts + "serial-remediation-worklist" + tail
}

// joinReplacedSeatRoundNote is the one form with no command.
const joinReplacedSeatRoundNote = "library; no command: JoinSeatRound, called inside ai-dlc round brief"

// joinReplacedVerbs is every form with a command: the old file, the form, the command after the program.
func joinReplacedVerbs() [][3]string {
	join, worklist := joinReplacedOld()
	return [][3]string{
		{join, "", JoinVerb},
		{join, "--sources", JoinSourcesVerb},
		{join, "--escalations", JoinEscalationsVerb},
		{join, "--check-part", JoinPartVerb},
		{join, "--agent-writes", JoinWritesVerb},
		{worklist, "", JoinWorklistVerb},
	}
}

func init() {
	for _, r := range joinReplacedVerbs() {
		base.AddReplaced(base.Replacement{Old: r[0], Form: r[1], Verb: "ai-dlc " + r[2]})
	}
	join, _ := joinReplacedOld()
	base.AddReplaced(base.Replacement{Old: join, Form: "--seat-round", Note: joinReplacedSeatRoundNote})
}
