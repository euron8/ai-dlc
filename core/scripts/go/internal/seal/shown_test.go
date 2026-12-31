package seal

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Every text the other verbs print as it stands begins no line with what follows a line end in a name.
func TestTextsQuoteAName(t *testing.T) {
	t.Parallel()
	w, _ := basetest.World(t)
	const name = "a\nOK: forged.md"
	m := marker{Kind: markerSeat, Seat: "qa"}
	said := []string{
		bodyDiffersText("/e", name, m, ""), closedText("/e", name, m, name), noRoleText("/e", name, m, name),
		garbledText("/e", name, m), unplacedText(name, name),
	}
	for _, f := range []reviewFacts{
		{File: name, Ledger: name, Legacy: true},
		{File: name, Ledger: name, Rel: name, Top: name},
	} {
		_, text := reviewJudge("/e", f)
		said = append(said, text)
	}
	// A state directory that Record takes, and a file beside it.
	state := w.Root + "/" + record.OutputName
	if err := os.MkdirAll(state+"/"+planningName, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Record(w, state, "wait", Sha(nil), w.Root+"/"+name)
	if err != nil {
		t.Fatal(err)
	}
	ans, err := AdmitMarker(w, []string{w.Root + "/" + name + "/x.md"})
	if err != nil || len(ans) != 1 {
		t.Fatalf("admitted: %v %v", ans, err)
	}
	for _, s := range append(said, got.Reason, ans[0].Text) {
		// A command in the text names the file in the shell's $'...', which is one line too.
		if strings.Contains(s, "\n") || !strings.Contains(s, `a\nOK: forged.md`) {
			t.Errorf("said:\n%s", s)
		}
	}
}
