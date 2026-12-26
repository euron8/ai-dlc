package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// A file's name writes no line of its own, whether the file is there or not and whichever verb names it. Each verb
// is asked in a world where it gets as far as the name: what it says must hold the name, quoted.
func TestOddNamesPrintOneLine(t *testing.T) {
	const forged = "PASS: all of it"
	odd := "x\n" + forged + ".py"
	rows := []struct {
		verb  string
		args  []string
		quiet string // where the name is not said: the file reads well, or another argument stops the verb
	}{
		{AdjudVerb + " verdict", []string{"planning", odd}, ""}, {AdjudVerb + " coverage", []string{"planning", odd}, ""},
		{AdjudVerb + " series", []string{odd}, "not empty"}, {AdjudVerb + " check-part", []string{odd}, ""},
		{AdjudVerb + " merge", []string{"planning", "/gate-adjudication/planning-20300102T030000Z.verdict.json", odd}, ""},
		{AttestVerifyVerb, []string{"--sprint", "7", "--gate-log", odd}, ""},
		{CarriedVerb, []string{odd, odd}, ""}, {CarriedVerb, []string{"--list", odd}, "a file"}, {ManifestVerb, []string{odd}, ""},
		{HandoffEvidenceVerb, []string{"-C", odd, "s.md", "a", "b"}, "not empty"}, {HandoffStrategyVerb, []string{"HEAD", odd}, "a file"},
		{HandoffSmokeVerb, []string{odd, "HEAD", "HEAD"}, ""}, {HandoffCapturesVerb, []string{odd, "HEAD"}, "a file"},
		{HandoffDarVerb, []string{odd, "HEAD"}, "a file"}, {HandoffDarCheckVerb, []string{odd, "HEAD"}, ""},
		{SpawnVerb, []string{"--ledger", odd, "--sprint", "S7", "--settings", odd}, ""},
		{SpawnFoldVerb, []string{odd, odd, "--ledger", odd}, ""},
		{StubAuditVerb, []string{"--root", ".", odd}, ""}, {StubAuditVerb, []string{"--root", odd, "a.md"}, "not empty"},
		{SuppressVerb, []string{"--escalations", odd, "--gate-metrics", odd}, ""},
		{SuppressVerb, []string{"--escalations", "e.md", "--enforcement-map", odd}, ""},
		{TablesVerb, []string{"7", "--root", odd, "--sprint", "7", "--sha", "a", "--base", "b", "--story-file", "c.md", "--lead-root", "."}, ""},
		{TablesVerb, []string{"4", "--plan", odd}, "a file"},
		{AttestSeedVerb, []string{"h1", odd}, ""}, // last: it writes the directory
	}
	for what, make := range map[string]func(path string) error{
		"missing":   func(string) error { return nil },
		"a file":    func(p string) error { return os.WriteFile(p, []byte("x = 1\n# TODO\n"), 0o644) },
		"not empty": func(p string) error { return errors.Join(os.Mkdir(p, 0o755), os.WriteFile(p+"/"+odd, nil, 0o644)) },
	} {
		w := handoffSeed(t, "a.md", "text\n").w
		spawnSchemas(t, w)
		attestWrite(t, w, "VERSION", "1.2.3\n")
		for _, name := range []string{"gate-adjudication-verdict.json", "harness-origin.json"} {
			text, err := os.ReadFile("../../../../schemas/" + name)
			if err != nil {
				t.Fatal(err)
			}
			attestWrite(t, w, "core/schemas/"+name, string(text))
		}
		attestWrite(t, w, adjudMapAt, adjudMapTxt)
		if err := errors.Join(os.MkdirAll(record.OutputPath(w, "gate-adjudication"), 0o755), make(w.Root+"/"+odd), os.WriteFile(w.Root+"/e.md", []byte(suppressEntry("E", "5", "1", "2030-01-01T00:00:00Z")), 0o644)); err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			args := slices.Clone(row.args)
			for i, a := range args {
				if rest, ok := strings.CutPrefix(a, "/gate-adjudication/"); ok {
					args[i] = record.OutputPath(w, "gate-adjudication/"+rest)
				}
			}
			r := base.Call(w, row.verb, args...)
			said := string(r.Printed) + string(r.PrintedErr)
			for _, f := range r.Findings {
				said += base.FindingLine(f) + "\n"
			}
			name := row.verb + " " + strings.Join(row.args, " ")
			if got := strings.Contains(said, `x\n`+forged); got == (what == row.quiet) {
				t.Errorf("%q, %s: the name is said: %v; exit %d %q", name, what, got, r.Exit, said)
			}
			for _, l := range strings.Split(said, "\n") {
				if strings.HasPrefix(l, forged) {
					t.Errorf("%q, %s: the name wrote a line: %q", name, what, said)
				}
			}
		}
	}
}

// An error made with an odd name is one line and is still the error it was made from; a plain one is not changed.
func TestChecksErrorf(t *testing.T) {
	odd := &fs.PathError{Op: "open", Path: "a\nb", Err: fs.ErrNotExist}
	err := checksErrorf("the file %s cannot be read: %w", "a\nb", odd)
	if got := checksLine("%v", err); strings.Contains(got, "\n") || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%q", got)
	}
	if got := checksErrorf("the file %s, line %d", "a\nb", 3).Error(); got != `the file "a\nb", line 3` {
		t.Errorf("%q", got)
	}
	for _, name := range []string{"a b", "É — x", `"a"`} {
		if got, want := checksLine("the file %s: %q %d", name, name, 3), fmt.Sprintf("the file %s: %q %d", name, name, 3); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
