package record

import "testing"

func TestAgentStepNames(t *testing.T) {
	const head = "## Pipeline Position\n"
	for _, c := range []struct{ name, text, inC, inUTF8 string }{
		{"one plain step", head + "- current_step_file: steps/plan.md\n", "plan.md", "plan.md"},
		{"a remark with a slash behind a wide space", head + "- current_step_file: plan.md\u00a0\u2014docs/x.md\n", "x.md", "plan.md"},
		{"a wide space inside the path", head + "- current_step_file: steps/\u00a0plan.md\n", "\u00a0plan.md", "\u00a0plan.md"},
		{"a bullet behind a wide space", head + "\u2003- current_step_file: plan.md\n", "", "plan.md"},
		{"the same step twice", head + "- current_step_file: plan.md\n- current_step: plan.md\n", "plan.md", "plan.md"},
		{"two steps", head + "- current_step_file: plan.md\n- current_step: route.md\n", "", ""},
		{"a step of the past", head + "- prior current_step: plan.md\n", "", ""},
		{"a step outside the section", "## Notes\n- current_step_file: plan.md\n", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			inC, inUTF8 := AgentStepNames(SnapshotParse([]byte(c.text)))
			if inC != c.inC || inUTF8 != c.inUTF8 {
				t.Errorf("got %q and %q, want %q and %q", inC, inUTF8, c.inC, c.inUTF8)
			}
		})
	}
}
