package record

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestOwedParse(t *testing.T) {
	owed := "OWED\tdocs/a.md:12\tgrep -c x f\t3\t\taaa..bbb\tlog.md"
	shifted := "SHIFTED\tdocs/a.md:12\tgrep -n x f\t0a1b\tffee\taaa..bbb\tlog.md"
	repointed := "REPOINTED\tdocs/a.md:12\tdocs/b.md:4\t$ grep -c y f"
	rows, err := OwedParse(owed + "\n\n" + shifted + "\n \t\n" + repointed)
	want := []OwedRow{
		{Kind: OwedKindOwed, At: 1, Key: "docs/a.md:12", Command: "grep -c x f", Recorded: "3", Range: "aaa..bbb", Log: "log.md"},
		{Kind: OwedKindShifted, At: 3, Key: "docs/a.md:12", Command: "grep -n x f", Recorded: "0a1b", Actual: "ffee", Range: "aaa..bbb", Log: "log.md"},
		{Kind: OwedKindRepointed, At: 5, Key: "docs/a.md:12", NewKey: "docs/b.md:4", Command: "grep -c y f"},
	}
	if err != nil || !reflect.DeepEqual(rows, want) {
		t.Fatalf("rows %+v (%v)\nwant %+v", rows, err, want)
	}
	// Each row's text is its line again.
	for i, l := range []string{owed, shifted, repointed} {
		if got := rows[i].Text(); got != l {
			t.Errorf("Text: %q, want %q", got, l)
		}
	}
	// A tab or a newline inside a field would make another field or row.
	r := OwedRow{Kind: OwedKindOwed, Key: "a.md:1", Command: "grep\tx\nf", Recorded: "a\tb", Actual: "c", Range: "r", Log: "l"}
	if back, err := OwedParse(r.Text()); err != nil || len(back) != 1 || back[0].Command != "grep x f" || back[0].Recorded != "a b" {
		t.Errorf("a field with a tab: %+v %v", back, err)
	}
	if rows, err := OwedParse(""); err != nil || rows != nil {
		t.Errorf("an empty record: %v %v", rows, err)
	}
	bad := map[string]string{
		"an unknown kind":             "DONE\ta.md:1\tc\t\t\tr\tl",
		"owed, six fields":            "OWED\ta.md:1\tc\t3\t4\tr",
		"owed, eight fields":          owed + "\textra",
		"owed, no line in the key":    "OWED\ta.md\tc\t3\t4\tr\tl",
		"owed, no command":            "OWED\ta.md:1\t\t3\t4\tr\tl",
		"owed, no range":              "OWED\ta.md:1\tc\t3\t4\t\tl",
		"owed, no log":                "OWED\ta.md:1\tc\t3\t4\tr\t",
		"shifted, a digest not hex":   "SHIFTED\ta.md:1\tc\tzz\tffee\tr\tl",
		"shifted, an empty digest":    "SHIFTED\ta.md:1\tc\t0a\t\tr\tl",
		"repointed, no dollar":        "REPOINTED\ta.md:1\tb.md:2\tgrep x",
		"repointed, an empty command": "REPOINTED\ta.md:1\tb.md:2\t$ ",
		"repointed, a bad new key":    "REPOINTED\ta.md:1\tb.md\t$ c",
		"repointed, five fields":      repointed + "\tx",
		"a lower-case kind":           strings.ToLower(owed),
		"spaces for tabs":             strings.ReplaceAll(owed, "\t", " "),
	}
	for label, line := range bad {
		if rows, err := OwedParse(owed + "\n" + line + "\n"); err == nil || rows != nil || !strings.Contains(err.Error(), "line 2") {
			t.Errorf("%s: %v %v", label, rows, err)
		}
		// The loose reader keeps the rows around a damaged line.
		if rows := OwedParseLoose(line + "\n" + owed + "\n"); len(rows) != 1 || rows[0].At != 2 {
			t.Errorf("%s, loose: %+v", label, rows)
		}
	}
}

func TestOwedRead(t *testing.T) {
	for name, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		t.Run(name, func(t *testing.T) {
			x := newWorld(t, opts...)
			p := OwedPath(x.w)
			if want := x.abs(OutputName + "/" + owedRel); p != want {
				t.Fatalf("OwedPath %s, want %s", p, want)
			}
			if rows, err := OwedRead(x.w, p); !errors.Is(err, ErrOwedAbsent) || rows != nil {
				t.Fatalf("no record: %v %v", rows, err)
			}
			x.put(p, "OWED\ta.md:1\tc\t3\t4\tr\tl\n")
			if rows, err := OwedRead(x.w, p); err != nil || len(rows) != 1 || rows[0].Key != "a.md:1" {
				t.Fatalf("one row: %v %v", rows, err)
			}
			x.put(p, "OWED\ta.md:1\tc\n")
			if _, err := OwedRead(x.w, p); err == nil || errors.Is(err, ErrOwedAbsent) || !strings.Contains(err.Error(), p) {
				t.Fatalf("a malformed record: %v", err)
			}
			// Something that is there and is no readable file is not an absent record.
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := OwedRead(x.w, p); err == nil || errors.Is(err, ErrOwedAbsent) {
				t.Fatalf("a directory: %v", err)
			}
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(x.abs("nowhere"), p); err != nil {
				t.Fatal(err)
			}
			if _, err := OwedRead(x.w, p); err == nil || errors.Is(err, ErrOwedAbsent) {
				t.Fatalf("a link to nothing: %v", err)
			}
		})
	}
}
