package record_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// pathLineSaid fails unless said shows the name quoted and no line of it begins with what follows the line end.
func pathLineSaid(t *testing.T, said, quoted string) {
	t.Helper()
	if !strings.Contains(said, quoted) {
		t.Errorf("%q does not hold %s", said, quoted)
	}
	for _, line := range strings.Split(said, "\n") {
		if strings.HasPrefix(line, "TAIL") {
			t.Errorf("a line is begun by a file's name: %q", said)
		}
	}
}

// One row for each kind of print that carries a path.
func TestPathsInRecordErrorsBeginNoLine(t *testing.T) {
	t.Run("a refusal of several lines", func(t *testing.T) {
		w, _ := basetest.World(t)
		gate := filepath.Join(w.Root, "a\nTAIL", "steps", "g.md")
		if err := os.MkdirAll(filepath.Dir(gate), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gate, []byte("no anchor\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		got := base.Call(w, record.GatesliceVerb, "--type", "story", "--file", gate)
		if got.Exit != 2 {
			t.Fatalf("exit %d: %s", got.Exit, got.PrintedErr)
		}
		pathLineSaid(t, string(got.PrintedErr), strconv.Quote(gate))
	})
	t.Run("a fault's text", func(t *testing.T) {
		_, faults := record.JoinPartitionValidate("a\nTAIL/route", []byte("no header\n"))
		if len(faults) != 1 {
			t.Fatalf("%+v", faults)
		}
		pathLineSaid(t, faults[0].Text, strconv.Quote("a\nTAIL/route")+": line 1")
	})
	t.Run("what git said", func(t *testing.T) {
		w, _ := basetest.World(t)
		w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128, Stderr: []byte("fatal: a\nTAIL\n")} }
		_, err := record.GitCommonDir(w, "")
		if err == nil {
			t.Fatal("no error")
		}
		pathLineSaid(t, err.Error(), strconv.Quote("fatal: a\nTAIL"))
	})
	t.Run("a sprint error read outside the package", func(t *testing.T) {
		w, _ := basetest.World(t)
		w.Root += "/a\nTAIL"
		_, err := record.SprintLoadSchema(w)
		if err == nil {
			t.Fatal("no error")
		}
		pathLineSaid(t, err.Error(), `a\nTAIL`)
	})
}
