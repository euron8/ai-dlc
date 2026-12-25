package record_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func handoffWords() string { return "HANDOFF" + " " + "POINT" }

// Every shape of a record line, and the nearest lines that are not one.
func handoffRecordCases() (yes, no []string) {
	hp := handoffWords()
	yes = []string{
		"## " + hp,
		"###### " + hp + " (operator-requested)",
		"**" + hp + " (operator-requested, mid gate-3).**",
		hp + ": step 4",
		"  \t" + hp,
		"- " + hp + " at story 3",
		"-   ## **" + hp + "**",
		"##" + hp,
		"## " + strings.ToLower(hp),
		"- **Handoff Point** now",
	}
	no = []string{
		"see the " + hp + " section below",
		"####### " + hp,
		"* " + hp,
		"-" + hp,
		"## The " + hp,
		"> " + hp,
		"HANDOFF" + "  " + "POINT",
		"HANDOFF" + "-" + "POINT",
		"",
	}
	return yes, no
}

func TestHandoffRecordLine(t *testing.T) {
	yes, no := handoffRecordCases()
	for _, l := range yes {
		if !record.HandoffRecordLine(l) {
			t.Errorf("a record line was missed: %q", l)
		}
	}
	for _, l := range no {
		if record.HandoffRecordLine(l) {
			t.Errorf("not a record line: %q", l)
		}
	}
	snap := "# S\n" + yes[0] + "\nprose\n" + no[0] + "\n" + yes[2] + "\n" + yes[5]
	if got := record.HandoffRecordLines([]byte(snap)); !reflect.DeepEqual(got, []string{yes[0], yes[2], yes[5]}) {
		t.Errorf("lines, verbatim and in order, the last with no newline: %q", got)
	}
	if got := record.HandoffRecordLines([]byte("# S\nnothing\n")); got != nil {
		t.Errorf("no record: %q", got)
	}
}

// The pattern against the old library's own selector, on every case.
func TestHandoffRecordLinesAsTheOldLibrary(t *testing.T) {
	lib := inflightOldHook(t, "ai-dlc-handoff-pending"+".sh")
	w, _ := basetest.World(t)
	yes, no := handoffRecordCases()
	all := append(append([]string{}, yes...), no...)
	snap := strings.Join(all, "\n") + "\n"
	p := filepath.Join(w.Root, "snap.md")
	if err := os.WriteFile(p, []byte(snap), 0o644); err != nil {
		t.Fatal(err)
	}
	out := w.Run(base.Cmd{Argv: []string{"bash", "-c", `. "$1"; ai_dlc_handoff_records "$2"`, "x", lib, p}})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("the old selector: %+v", out)
	}
	want := strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
	if got := record.HandoffRecordLines([]byte(snap)); !reflect.DeepEqual(got, want) || len(got) != len(yes) {
		t.Errorf("got %q\nthe old selector %q", got, want)
	}
}
