package update

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/state"
)

// pullAgentStart is how the marker line of a rendered definition starts, whichever release rendered it.
const pullAgentStart = "<!-- " + state.SyncAgentsMarker

// A rendered definition has the marker at the start of a line, in the words of any release. One that quotes it inside a line is the project's own.
func TestPullAgentMark(t *testing.T) {
	g := openPullRig(t)
	const later = pullAgentStart + " by a later program -->"
	texts := map[string]struct {
		text   string
		marked bool
	}{
		"rendered.md": {"---\n" + state.SyncAgentsPrefix + "go/ai-dlc sync agents from x -->\n", true},
		"later.md":    {"---\n" + later + "\n", true},
		"quotes.md":   {"---\nLeave a file with " + later + " alone.\n", false},
		"own.md":      {"---\n", false},
	}
	for name, c := range texts {
		put(t, g.r, applyAgentsAt+name, c.text)
	}
	g.commitAll()
	head, err := pullTree(g.p, "HEAD")
	must(t, err)
	d := &pullDelivery{pullRun: &pullRun{Proj: g.p}}
	for name, c := range texts {
		at := applyAgentsAt + name
		if head[at].Mode == "" {
			t.Fatalf("%s is not in the commit", at)
		}
		if got, err := pullAgentMade(g.p, pullEdited{Path: at, Came: true}, pullEntry{}); err != nil || got != c.marked {
			t.Errorf("%s, new: made %v %v, want %v", name, got, err, c.marked)
		}
		if got, err := d.agentNow(pullStatusRow{Path: at, Work: "-", Index: "-"}); err != nil || got != c.marked {
			t.Errorf("%s, changed since the pull began: %v %v, want %v", name, got, err, c.marked)
		}
		must(t, os.Remove(filepath.Join(g.r, at)))
		if got, err := pullAgentMade(g.p, pullEdited{Path: at, Came: true}, head[at]); err != nil || got != c.marked {
			t.Errorf("%s, gone: made %v %v, want %v", name, got, err, c.marked)
		}
	}
	for text, want := range map[string]string{
		"---\n" + state.SyncAgentsPrefix + "x -->\n": oldNamesRendered,
		state.SyncAgentsPrefix + "x -->\n":           oldNamesRendered,
		"see " + state.SyncAgentsPrefix + "x -->\n":  "",
		"---\n" + later + "\n":                       "",
	} {
		if got := oldNamesKind(applyAgentsAt+"dev.md", text); got != want {
			t.Errorf("%q: counted under %q, want %q", text, got, want)
		}
	}
}
