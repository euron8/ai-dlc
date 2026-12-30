package release

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestBacklogCantMeasure(t *testing.T) {
	const n = "rcpt"
	cases := []struct {
		name   string
		exit   int
		stderr string
		want   string
	}{
		{"command not found, exit 127", 127, n + ": line 1: foo: command not found\n", "its own shell reported 'line 1: foo: command not found'"},
		{"command not found, no line number", 127, n + ": foo: command not found\n", "its own shell reported 'foo: command not found'"},
		{"no such file, no line number", 127, n + ": ./x: No such file or directory\n", "its own shell reported './x: No such file or directory'"},
		{"the name with no space after its colon", 127, n + ":foo: command not found\n", ""},
		{"command not found inside eval", 127, n + ": eval: line 3: foo: command not found\n", "its own shell reported 'eval: line 3: foo: command not found'"},
		{"syntax error, exit 2", 2, n + ": eval: line 1: syntax error near unexpected token `)'\n", "its own shell reported 'eval: line 1: syntax error near unexpected token `)''"},
		{"no such file, exit 1", 1, "noise\n" + n + ": line 2: ./x: No such file or directory\n", "its own shell reported 'line 2: ./x: No such file or directory'"},
		{"a tab in the message becomes a space", 1, n + ": line 2: a\tb: command not found\n", "its own shell reported 'line 2: a b: command not found'"},
		{"exit 3 is not read", 3, n + ": line 1: foo: command not found\n", ""},
		{"exit 126 is not read", 126, n + ": line 1: foo: command not found\n", ""},
		{"exit 0 is not read", 0, n + ": line 1: foo: command not found\n", ""},
		{"another program's message", 127, "bash: line 1: foo: command not found\n", ""},
		{"a subject's own script", 1, "./x: line 1: foo: command not found\n", ""},
		{"the name inside a longer name", 127, "x" + n + ": line 1: foo: command not found\n", ""},
		{"words after the message", 127, n + ": line 1: foo: command not found here\n", ""},
		{"unbound variable is not one of the three", 1, n + ": line 1: X: unbound variable\n", ""},
		{"a last line with no newline is not a line", 127, n + ": line 1: foo: command not found", ""},
		{"capital letters are other words", 127, n + ": line 1: foo: Command Not Found\n", ""},
		{"a no-break space is not a space", 127, n + ":\u00a0line 1: foo: command not found\n", ""},
		{"a carriage return ends the match", 127, n + ": line 1: foo: command not found\r\n", ""},
		{"nothing written", 127, "", ""},
	}
	for _, c := range cases {
		if got := BacklogCantMeasure(c.exit, []byte(c.stderr), n); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	long := BacklogCantMeasure(127, []byte(n+": line 1: "+strings.Repeat("\u00e9", 300)+": command not found\n"), n)
	if !strings.HasSuffix(long, strings.Repeat("\u00e9", 190)+"'") || strings.Contains(long, "command") {
		t.Errorf("a long message is cut at 200 characters: %q", long)
	}
}

func TestBacklogReceiptRead(t *testing.T) {
	cases := []struct {
		receipt             string
		kind                backlogReceiptKind
		class, text, anchor string
	}{
		{"manual", backlogReceiptDone, BacklogHandReview, "", ""},
		{"manual because x", backlogReceiptDone, BacklogHandReview, "", ""},
		{"Manual", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"manual\r", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"manual\tx", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"manual\u00a0x", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"sh", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"sh ", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"sh true", backlogReceiptShell, "", "true", ""},
		{"sh  a  b ", backlogReceiptShell, "", " a  b ", ""},
		{"has core/x.go \"tok en\"", backlogReceiptHas, "", "core/x.go", "tok en"},
		{"lacks core/x.go 'tok'", backlogReceiptLacks, "", "core/x.go", "tok"},
		{"has core/x.go tok", backlogReceiptHas, "", "core/x.go", "tok"},
		{"has core/x.go \"tok'", backlogReceiptHas, "", "core/x.go", "\"tok'"},
		{"has core/x.go", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"has", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"has core/x.go \"\"", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"lacks core/x.go \"a\\\"b\"", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"has " + ledgerRel + " \"x\"", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"lacks " + archiveRel + " \"x\"", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"has ../x \"y\"", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"has /etc/hosts \"y\"", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"theirs_has x \"y\"", backlogReceiptDone, BacklogNeedsReview, "", ""},
		{"HAS x \"y\"", backlogReceiptDone, BacklogNeedsReview, "", ""},
	}
	for _, c := range cases {
		p := backlogReceiptRead(backlogEntry{Label: "BL-1", HasReceipt: true, Receipt: c.receipt})
		if p.Kind != c.kind || p.Row.Class != c.class {
			t.Errorf("%q: kind %d class %q, want %d %q", c.receipt, p.Kind, p.Row.Class, c.kind, c.class)
			continue
		}
		switch p.Kind {
		case backlogReceiptShell:
			if p.Text != c.text {
				t.Errorf("%q: text %q, want %q", c.receipt, p.Text, c.text)
			}
		case backlogReceiptHas, backlogReceiptLacks:
			if p.Path != c.text || p.Anchor != c.anchor {
				t.Errorf("%q: path %q anchor %q, want %q %q", c.receipt, p.Path, p.Anchor, c.text, c.anchor)
			}
		}
	}
	if p := backlogReceiptRead(backlogEntry{Label: "BL-1"}); p.Row.Class != BacklogNeedsReview {
		t.Errorf("no receipt: %+v", p)
	}
	if p := backlogReceiptRead(backlogEntry{Label: "BL-1", HasReceipt: true, Receipt: "manual", ReceiptShadowed: true}); p.Row.Class != BacklogNeedsReview {
		t.Errorf("shadowed receipt: %+v", p)
	}
}

func TestBacklogReverify(t *testing.T) {
	w, ctl, first := rotWorldToChange(t)
	ctl.SetEnv(goTestCacheEnv, "/the/cache")
	put(t, w, "core/x.txt", "alpha\nbeta gamma\n")
	git(t, w, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "next")
	head := strings.TrimSpace(git(t, w, "rev-parse", "HEAD"))
	body := map[string]string{
		"1":  "verify: manual",
		"2":  "verify: sh true",
		"3":  "verify: sh false",
		"4":  "verify: sh exit 9",
		"5":  "verify: sh no-such-command-zz9",
		"6":  "verify: sh echo 'unclosed",
		"7":  "verify: sh true \\",
		"8":  "verify: sh cat missing-file-zz9",
		"9":  "verify: sh ./missing-script-zz9",
		"10": "verify: sh bash -c 'exit 127'",
		"11": "verify: has core/x.txt \"beta gamma\"",
		"12": "verify: has core/x.txt \"alpha beta\"",
		"13": "verify: lacks core/x.txt \"delta\"",
		"14": "verify: lacks core/x.txt \"alpha\"",
		"15": "verify: has core/none.txt \"alpha\"",
		"16": "verify: sh test \"$(pwd -P)\" = \"$(git rev-parse --show-toplevel)\"",
		"17": "verify: sh ! read -r line",
		"18": "verify: sh test -z \"${GIT_DIR:-}\"",
		"19": "verify: manual\n**LANDED (v1.5.0).**",
		"20": "verify: sh false\n**LANDED (v1.6.0).**",
		"21": "no receipt here",
		"22": "verify: sh echo out; echo err >&2; exit 4",
		"23": "verify: sh test \"$(git rev-parse HEAD)\" = " + head,
		"24": `verify: sh test "$AI_DLC_GO_CACHE $GOFLAGS" = "/the/cache -trimpath"`,
	}
	want := map[string]string{
		"1": BacklogHandReview, "2": BacklogCloseCandidate, "3": BacklogStillLive, "4": BacklogNeedsReview,
		"5": BacklogNeedsReview, "6": BacklogNeedsReview, "7": BacklogNeedsReview, "8": BacklogStillLive,
		"9": BacklogNeedsReview, "10": BacklogStillLive, "11": BacklogCloseCandidate, "12": BacklogStillLive,
		"13": BacklogCloseCandidate, "14": BacklogStillLive, "15": BacklogNeedsReview, "16": BacklogCloseCandidate,
		"17": BacklogCloseCandidate, "18": BacklogCloseCandidate, "19": BacklogAlreadyClosed, "20": BacklogPending,
		"21": BacklogNeedsReview, "22": BacklogStillLive, "23": BacklogCloseCandidate, "24": BacklogCloseCandidate,
	}
	var doc strings.Builder
	doc.WriteString(pre)
	for i := 1; i <= len(body); i++ {
		n := itoa(i)
		doc.WriteString(entry(n, body[n]))
	}
	put(t, w, ledgerRel, doc.String())
	// The receipts run in the ledger's tree wherever the caller stands, and read its refs whatever the caller's name.
	c := basetest.Inherit(w, "GIT_REFERENCE_BACKEND", basetest.Refs(t, w, w.Root+"/.git", first))
	c.Cwd = w.Root + "/core"
	rows, err := BacklogReverify(c, w.Root+"/"+ledgerRel, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != len(body) {
		t.Fatalf("%d rows, want %d", len(rows), len(body))
	}
	for i, r := range rows {
		n := itoa(i + 1)
		if r.Label != "BL-"+n || r.Class != want[n] {
			t.Errorf("row %d: %s %s (%s), want BL-%s %s", i, r.Label, r.Class, r.Detail, n, want[n])
		}
	}
	rows, err = BacklogReverify(w, "", true)
	if err != nil {
		t.Fatal(err)
	}
	if rows[18].Class != BacklogHandReview || rows[19].Class != BacklogStillLive {
		t.Errorf("with closed entries run too: %+v %+v", rows[18], rows[19])
	}
	if get(t, w, ledgerRel) != doc.String() {
		t.Error("the ledger changed")
	}

	put(t, w, ledgerRel, "# Backlog\n\n"+BacklogEmptyMarker+"\n")
	if rows, err := BacklogReverify(w, "", false); err != nil || len(rows) != 0 {
		t.Errorf("declared empty: %v %v", rows, err)
	}
	put(t, w, ledgerRel, "# Backlog\n")
	if _, err := BacklogReverify(w, "", false); err == nil {
		t.Error("a ledger with no entry and no marker must be an error")
	}
	if _, err := BacklogReverify(w, "nowhere"+backlogMD, false); err == nil {
		t.Error("a missing ledger must be an error")
	}
}

func itoa(i int) string {
	s := ""
	for ; i > 0; i /= 10 {
		s = string(rune('0'+i%10)) + s
	}
	return s
}
