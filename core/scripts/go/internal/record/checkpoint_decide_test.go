package record

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestCheckpointNonceRefusals(t *testing.T) {
	for _, c := range []struct {
		nonce       string
		token, open bool // accepted as a ledger's name; accepted by open
	}{
		{"planning-20260715T140322Z", true, true},
		{"story-20260715T140322Z", true, true},
		{"implementation-20260715T140322Z", true, true},
		{"sprint-review-20260715T140322Z", true, true},
		{"retro-20260715T140322Z", true, true},
		{"universal-20260715T140322Z", true, false},
		{"deploy-validate-s304-20260822T005500Z", true, false},
		{"implementation-2026-10-11T083048Z", true, false},
		{"planning-20260715T140322", true, false},
		{"planning-20260715T1403220Z", true, false},
		{"xplanning-20260715T140322Z", true, false},
		{"planning-20260715T140322Z\n", false, false},
		{"free-form", true, false},
		{"", false, false},
		{".hidden", false, false},
		{"../x", false, false},
		{"a/b", false, false},
		{"a b", false, false},
	} {
		if got := checkpointNonceRefusal(c.nonce) == ""; got != c.token {
			t.Errorf("token %q: accepted %v, want %v", c.nonce, got, c.token)
		}
		if got := checkpointOpenRefusal(c.nonce) == ""; got != c.open {
			t.Errorf("open %q: accepted %v, want %v", c.nonce, got, c.open)
		}
	}
}

func TestCheckpointRowRefusals(t *testing.T) {
	for _, v := range []string{"PASS", "FAIL", "SKIP", "PENDING", "WAIVED"} {
		if r := checkpointRowRefusal("2a", v); r != "" {
			t.Errorf("%s: %s", v, r)
		}
	}
	for _, c := range [][2]string{{"3", ""}, {"3", "PROBABLY"}, {"3", "pass"}, {"3", "PASS "}, {"3", "FAIL_WAIVED"}, {"", "PASS"}, {"a b", "PASS"}, {"a\tb", "PASS"}, {"a/b", "PASS"}} {
		if checkpointRowRefusal(c[0], c[1]) == "" {
			t.Errorf("id %q verdict %q was accepted", c[0], c[1])
		}
	}
}

func TestCheckpointOnlySettledVerdictsNarrow(t *testing.T) {
	rows := []CheckpointRow{{ID: "1", Verdict: "PASS"}, {ID: "2", Verdict: "FAIL"}, {ID: "3", Verdict: "SKIP"},
		{ID: "4", Verdict: "PENDING"}, {ID: "5", Verdict: "WAIVED"}, {ID: "6"}, {ID: "7", Verdict: "MAYBE"}}
	if got := strings.Join(CheckpointSettledIDs(rows), ","); got != "1,3,5" {
		t.Errorf("got %s", got)
	}
}

func TestCheckpointLedgerWith(t *testing.T) {
	row := func(id, v string) CheckpointRow { return CheckpointRow{ID: id, Verdict: v, At: "T9", Note: "n"} }
	for _, c := range []struct {
		label, old string
		row        CheckpointRow
		want       string
	}{
		{"the first row", "", row("1", "PASS"), "1\tPASS\tT9\tn\n"},
		{"another id is kept as it was", "1\tPASS\tT1\ta\n", row("2", "FAIL"), "1\tPASS\tT1\ta\n2\tFAIL\tT9\tn\n"},
		{"a re-recorded id is replaced", "7\tPASS\tT1\t\n8\tPASS\tT1\t\n", row("7", "FAIL"), "8\tPASS\tT1\t\n7\tFAIL\tT9\tn\n"},
		{"1 and 1.0 and 01 are different ids", "1\tPASS\tT1\t\n01\tPASS\tT1\t\n", row("1.0", "FAIL"), "1\tPASS\tT1\t\n01\tPASS\tT1\t\n1.0\tFAIL\tT9\tn\n"},
		{"2 is not 2a or 22", "2a\tPASS\tT1\t\n22\tPASS\tT1\t\n", row("2", "FAIL"), "2a\tPASS\tT1\t\n22\tPASS\tT1\t\n2\tFAIL\tT9\tn\n"},
		{"rows of another id already doubled on disk become its last", "26\tPASS\tT1\t\n26\tFAIL\tT2\t\n", row("1", "PASS"), "26\tFAIL\tT2\t\n1\tPASS\tT9\tn\n"},
		{"a last line with no line end stays a line of its own", "1\tPASS\tT1\t", row("2", "PASS"), "1\tPASS\tT1\t\n2\tPASS\tT9\tn\n"},
	} {
		if got := string(checkpointLedgerWith([]byte(c.old), c.row)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.label, got, c.want)
		}
	}
}

func TestCheckpointParseRows(t *testing.T) {
	got := checkpointParseRows([]byte("1\tPASS\tT1\tnote\textra\n26\tPASS\tT1\t\n9\n26\tFAIL\tT2\t\n"))
	want := []CheckpointRow{{"1", "PASS", "T1", "note\textra"}, {ID: "9"}, {ID: "26", Verdict: "FAIL", At: "T2"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if got := checkpointParseRows(nil); got != nil {
		t.Errorf("an empty ledger: %+v", got)
	}
}

func TestCheckpointNewRow(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 6, time.FixedZone("x", 3600))
	got := checkpointNewRow("1", "PASS", "a\tb\nc\n", at)
	if want := (CheckpointRow{"1", "PASS", "2026-01-02T02:04:05Z", "a b c"}); got != want {
		t.Errorf("got %+v", got)
	}
}

func TestCheckpointParseMarkers(t *testing.T) {
	if got := checkpointParseOpen([]byte(" n1\r\nn2\n")); got != (CheckpointOpenMark{true, "n1"}) {
		t.Errorf("OPEN: %+v", got)
	}
	if got := checkpointParseOpen(nil); got != (CheckpointOpenMark{true, ""}) {
		t.Errorf("an empty OPEN: %+v", got)
	}
	for in, want := range map[string]CheckpointLeftMark{
		"n\tto\tgate\n":          {true, "n", "to", "gate", false},
		"n\tto\tgate\tnoted\n":   {true, "n", "to", "gate", true},
		"n\tto\t-\tnoted\nx\ty":  {true, "n", "to", "-", true},
		"n\n":                    {Present: true, Nonce: "n"},
		"":                       {Present: true},
		"n\tto\tgate\tnotedly\n": {true, "n", "to", "gate", false},
	} {
		if got := checkpointParseLeft([]byte(in)); got != want {
			t.Errorf("LEFT %q: %+v", in, got)
		}
	}
	for in, want := range map[string]CheckpointStepMark{
		"stories\ts1\n": {true, "stories", "s1"},
		"stories":       {true, "stories", ""},
		"stories\t\n":   {true, "stories", ""},
		"":              {true, "", ""},
	} {
		if got := checkpointParseStep([]byte(in)); got != want {
			t.Errorf("STEP %q: %+v", in, got)
		}
	}
}

func TestCheckpointReopens(t *testing.T) {
	leftN := CheckpointLeftMark{Present: true, Nonce: "n"}
	for _, c := range []struct {
		label string
		open  CheckpointOpenMark
		left  CheckpointLeftMark
		want  bool
	}{
		{"left at this nonce, none open", CheckpointOpenMark{}, leftN, true},
		{"left at another nonce", CheckpointOpenMark{}, CheckpointLeftMark{Present: true, Nonce: "m"}, false},
		{"left at a nonce this one begins", CheckpointOpenMark{}, CheckpointLeftMark{Present: true, Nonce: "nn"}, false},
		{"nothing left", CheckpointOpenMark{}, CheckpointLeftMark{}, false},
		{"a fresh gate is open", CheckpointOpenMark{true, "m"}, leftN, false},
		{"this gate is open", CheckpointOpenMark{true, "n"}, leftN, false},
		{"an open marker that names nothing", CheckpointOpenMark{true, ""}, leftN, false},
	} {
		if got := checkpointReopens(c.open, c.left, "n"); got != c.want {
			t.Errorf("%s: %v", c.label, got)
		}
	}
	if checkpointReopens(CheckpointOpenMark{}, CheckpointLeftMark{Present: true}, "") {
		t.Error("an empty LEFT re-opened an empty nonce")
	}
}

func TestCheckpointReopenStep(t *testing.T) {
	step := CheckpointStepMark{true, "dev-story", "s1"}
	for _, c := range []struct {
		gate string
		step CheckpointStepMark
		want string
	}{
		{"create-story", step, "create-story\ts1\n"},
		{"", step, ""}, {"-", step, ""}, {"noted", step, ""},
		{"create-story", CheckpointStepMark{}, ""},
		{"create-story", CheckpointStepMark{true, "dev-story", ""}, ""},
	} {
		got, write := checkpointReopenStep(CheckpointLeftMark{GateStep: c.gate}, c.step)
		if got != c.want || write != (c.want != "") {
			t.Errorf("%q %+v: %q %v", c.gate, c.step, got, write)
		}
	}
}

func TestCheckpointCloseDecide(t *testing.T) {
	open := func(n string) CheckpointOpenMark { return CheckpointOpenMark{true, n} }
	left := func(n string) CheckpointLeftMark { return CheckpointLeftMark{Present: true, Nonce: n} }
	for _, c := range []struct {
		label                 string
		open                  CheckpointOpenMark
		left                  CheckpointLeftMark
		rmOpen, rmLeft, refus bool
	}{
		{"the open gate", open("n"), CheckpointLeftMark{}, true, false, false},
		{"the open gate, also left", open("n"), left("n"), true, true, false},
		{"the open gate, another left", open("n"), left("m"), true, false, false},
		{"another gate is open", open("m"), left("n"), false, false, true},
		{"an open marker that names nothing", open(""), CheckpointLeftMark{}, false, false, true},
		{"none open, left at this nonce", CheckpointOpenMark{}, left("n"), false, true, false},
		{"none open, left at another", CheckpointOpenMark{}, left("m"), false, false, false},
		{"none open", CheckpointOpenMark{}, CheckpointLeftMark{}, false, false, false},
	} {
		m := checkpointCloseDecide(c.open, c.left, "n")
		if m.RemoveOpen != c.rmOpen || m.RemoveLeft != c.rmLeft || (m.Refusal != "") != c.refus {
			t.Errorf("%s: %+v", c.label, m)
		}
	}
}

func TestCheckpointLeaveDecide(t *testing.T) {
	open := CheckpointOpenMark{true, "n"}
	for _, c := range []struct {
		label string
		open  CheckpointOpenMark
		in    CheckpointLeaving
		want  checkpointLeaveMove
	}{
		{"the step-entry hook", open, CheckpointLeaving{Nonce: "n", LeftTo: "b", GateStep: "a", Session: "s"}, checkpointLeaveMove{Leave: true, Left: "n\tb\ta\n", Step: "b\ts\n"}},
		{"the recovery hook", open, CheckpointLeaving{Nonce: "n", LeftTo: "b", GateStep: "a", Noted: true}, checkpointLeaveMove{Leave: true, Left: "n\tb\ta\tnoted\n"}},
		{"the gate's step is not known", open, CheckpointLeaving{Nonce: "n", LeftTo: "b", Noted: true}, checkpointLeaveMove{Leave: true, Left: "n\tb\t-\tnoted\n"}},
		{"another gate is open", CheckpointOpenMark{true, "m"}, CheckpointLeaving{Nonce: "n", LeftTo: "b"}, checkpointLeaveMove{}},
		{"closed since", CheckpointOpenMark{}, CheckpointLeaving{Nonce: "n", LeftTo: "b"}, checkpointLeaveMove{}},
	} {
		if got := checkpointLeaveDecide(c.open, c.in); got != c.want {
			t.Errorf("%s: %+v", c.label, got)
		}
	}
	for _, in := range []CheckpointLeaving{{LeftTo: "b"}, {Nonce: "n"}, {Nonce: "n", LeftTo: "b\tc"}, {Nonce: "n", LeftTo: "b", Session: "s\n"}} {
		if m := checkpointLeaveDecide(open, in); m.Malformed == "" || m.Leave {
			t.Errorf("%+v was accepted: %+v", in, m)
		}
	}
}

func TestCheckpointParseArgs(t *testing.T) {
	plain, row, bare := checkpointForm{Nonce: true}, checkpointForm{Nonce: true, Row: true}, checkpointForm{}
	for _, c := range []struct {
		label, line string // words split at "|"
		form        checkpointForm
		want        checkpointArgs
	}{
		{"options first", "--root|r|--nonce|n|7|PASS|a|b", row, checkpointArgs{"n", "r", []string{"7", "PASS", "a", "b"}}},
		{"options last", "7|PASS|--nonce|n|--root|r", row, checkpointArgs{"n", "r", []string{"7", "PASS"}}},
		{"options between", "7|--nonce|n|PASS|note", row, checkpointArgs{"n", "", []string{"7", "PASS", "note"}}},
		{"a note word that looks like an option", "--nonce|n|7|PASS|--staged|-", row, checkpointArgs{"n", "", []string{"7", "PASS", "--staged", "-"}}},
		{"a nonce alone", "--nonce|n", plain, checkpointArgs{Nonce: "n"}},
		{"current", "--root|r", bare, checkpointArgs{Root: "r"}},
	} {
		got, refusal := checkpointParseArgs(strings.Split(c.line, "|"), c.form)
		if refusal != "" || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v %q", c.label, got, refusal)
		}
	}
	for _, c := range []struct {
		label, line string
		form        checkpointForm
	}{
		{"no nonce", "7|PASS", row},
		{"--nonce with no value", "--nonce", plain},
		{"--nonce with an empty value", "--nonce|", plain},
		{"--nonce followed by an option", "--nonce|--root|r", plain},
		{"--nonce twice", "--nonce|n|7|PASS|--nonce|m", row},
		{"--root with an empty value", "--nonce|n|--root|", plain},
		{"an unknown option", "--nonce|n|--all", plain},
		{"an unknown option before the verdict", "--nonce|n|7|--all|PASS", row},
		{"a word too many", "--nonce|n|extra", plain},
		{"a nonce for current", "--nonce|n", bare},
		{"a nonce that leaves the directory", "--nonce|../n", plain},
	} {
		if got, refusal := checkpointParseArgs(strings.Split(c.line, "|"), c.form); refusal == "" {
			t.Errorf("%s was accepted: %+v", c.label, got)
		}
	}
}
