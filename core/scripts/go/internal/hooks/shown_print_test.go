package hooks

import (
	"strings"
	"testing"
)

// An event's name with a line end in it is printed on one line.
func TestFramePrintsTheEventOnOneLine(t *testing.T) {
	w, c, _ := frameWorld(t)
	c.SetStdin([]byte(`{"hook_event_name":"X\nai-dlc-hook: forged"}`))
	if exit := frameMain(w, []string{evPre}); exit != 2 {
		t.Errorf("exit %d", exit)
	}
	if said := c.Stderr(); !strings.Contains(said, `X\nai-dlc-hook: forged`) || strings.Count(said, "\n") != 1 {
		t.Errorf("printed:\n%s", said)
	}
}
