package gate

import "ai-dlc/internal/base"

// replacedRows is what unit G1 replaces: each use of the five files, their names built from parts.
func replacedRows() []base.Replacement {
	const dir, sh = "core/scripts/", ".sh"
	run, rule := dir+"gate-run"+sh, dir+"verdict"+sh
	return []base.Replacement{
		{Old: run, Form: "arms", Verb: "ai-dlc " + ArmsVerb},
		{Old: run, Form: "close", Verb: "ai-dlc " + CloseVerb},
		{Old: run, Form: "--self-probe", Note: "not built: now Go tests"},
		{Old: dir + "gate_run" + ".py", Note: "library; no command: inside ai-dlc gate"},
		{Old: dir + "gate-transition" + sh, Verb: "ai-dlc " + TransitionVerb},
		{Old: dir + "rotate-gate-adjudication" + sh, Verb: "ai-dlc " + RotateVerb},
		{Old: rule, Verb: "ai-dlc " + VerdictVerb},
		{Old: rule, Form: "--all", Note: "not built: nothing runs it"},
	}
}

func init() {
	for _, r := range replacedRows() {
		base.AddReplaced(r)
	}
}
