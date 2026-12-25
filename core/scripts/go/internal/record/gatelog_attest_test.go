package record_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	gatelogSpan  = "H2_ATTESTED v1 sprint=7 digest=@D at=2030-01-02T03:04:05Z items=1,2,3 mechanical=check-17-bypass:PASS"
	gatelogTable = "| Check | Result | Evidence |\n|---|---|---|\n"
)

// gatelogAttestLogs is one log per shape, "@S" standing for the span and "@O" for one at another digest, with
// the answer: the state, and the line it names.
var gatelogAttestLogs = []struct {
	label, log string
	state      record.GatelogAttestState
	line       int
}{
	{"empty", "", record.GatelogAttestNone, 0},
	{"another sprint's", "H2_ATTESTED v1 sprint=70 digest=@D\n", record.GatelogAttestNone, 0},
	{"alone on its line", "# Gate Log\n@S\n", record.GatelogAttested, 2},
	{"decorated", "- **`@S`**. \r\n", record.GatelogAttested, 1},
	{"only the identity", "H2_ATTESTED v1 sprint=7 digest=@D\n", record.GatelogAttested, 1},
	{"another digest", "@O\n", record.GatelogAttestChanged, 0},
	{"words after it", "@S FAILED, do not cite\n", record.GatelogAttestLocated, 1},
	{"words before it", "H2 FAILED, re-drive owed: @S\n", record.GatelogAttestLocated, 1},
	{"part of a longer word", "XH2_ATTESTED v1 sprint=7 digest=@D\n", record.GatelogAttestNone, 0},
	{"a mechanical item that failed", "H2_ATTESTED v1 sprint=7 digest=@D mechanical=check-17-bypass:FAIL\n", record.GatelogAttestLocated, 1},
	{"struck out", "~~@S~~\n", record.GatelogAttestLocated, 1},
	{"a passing row", gatelogTable + "| H2 | **PASS (attested, cite)** | `@S`. |\n", record.GatelogAttested, 3},
	{"a failing row", gatelogTable + "| H2 | FAIL | @S |\n", record.GatelogAttestLocated, 3},
	{"a row that passed and then failed", gatelogTable + "| H2 | PASS (FAILED on re-drive) | @S |\n", record.GatelogAttestLocated, 3},
	{"brackets with no blank before them", gatelogTable + "| H2 | PASS(x) | @S |\n", record.GatelogAttestLocated, 3},
	{"a second result column that fails", "| Check | Result | Status | E |\n|---|---|---|---|\n| H2 | PASS | FAIL | @S |\n", record.GatelogAttestLocated, 3},
	{"a row that is short of a result", "| Check | E | Outcome |\n|---|---|---|\n| H2 | @S |\n", record.GatelogAttestLocated, 3},
	{"no result column", "| Check | Notes |\n|---|---|\n| PASS | @S |\n", record.GatelogAttestLocated, 3},
	{"no header", "| H2 | PASS | @S |\n", record.GatelogAttestLocated, 1},
	{"a row after a blank line has no header", gatelogTable + "| 1 | PASS | x |\n\n| H2 | PASS | @S |\n", record.GatelogAttestLocated, 5},
	{"prose in the span's cell", gatelogTable + "| H2 | PASS | see @S |\n", record.GatelogAttestLocated, 3},
	{"a bar in a code span that hides a FAIL", gatelogTable + "| `a| PASS` | FAIL | @S |\n", record.GatelogAttestLocated, 3},
	{"a bar in a code span that shows a PASS", gatelogTable + "| `a| FAIL |b` | PASS | @S |\n", record.GatelogAttestLocated, 3},
	{"an escaped bar", gatelogTable + "| a \\| b | PASS | @S |\n", record.GatelogAttested, 3},
	{"in a fence", "```\n@S\n```\n", record.GatelogAttestLocated, 2},
	{"after a fence", "~~~\n```\n~~~\n@S\n", record.GatelogAttested, 4},
	{"in a comment", "<!-- a\n@S\n-->\n", record.GatelogAttestLocated, 2},
	{"after a comment on one line", "<!-- a -->\n@S\n", record.GatelogAttested, 2},
	{"indented as code", "    @S\n", record.GatelogAttestLocated, 1},
	{"voided", "@S\nVOID: @S\n", record.GatelogAttestRevoked, 2},
	{"voided in words", "@S\nThe attestation above is void.\n", record.GatelogAttestRevoked, 2},
	{"talk of voiding", "@S\na changed fixture voids the attestation by design\n", record.GatelogAttested, 1},
	{"voided and given again", "@S\nVOID: @S\n@S\n", record.GatelogAttested, 3},
	{"voided before it was given", "VOID: @S\n@S\n", record.GatelogAttested, 2},
	{"quoted after it was given", "@S\nsee @S for this\n", record.GatelogAttested, 1},
	{"another digest and a refused one", "@O\nsee @S\n", record.GatelogAttestChanged, 0},
	{"a NUL byte", gatelogTable + "| H2 | FAIL\x00 | @S |\n", record.GatelogAttestLocated, 3},
}

func gatelogAttestLog(log, digest string) string {
	s := strings.ReplaceAll(gatelogSpan, "@D", digest)
	o := strings.ReplaceAll(gatelogSpan, "@D", "0123456789abcdef")
	return strings.NewReplacer("@S", s, "@O", o, "@D", digest).Replace(log)
}

func TestGatelogAttest(t *testing.T) {
	const digest = "fedcba9876543210"
	for _, c := range gatelogAttestLogs {
		got := record.GatelogAttest([]byte(gatelogAttestLog(c.log, digest)), 7, digest)
		if got.State != c.state || got.Line != c.line {
			t.Errorf("%s: %+v, want %s at %d", c.label, got, c.state, c.line)
		}
		if (got.State == record.GatelogAttested) != (got.Span != "") || (got.State == record.GatelogAttestLocated) != (got.Why != "") {
			t.Errorf("%s: %+v", c.label, got)
		}
	}
}

// The same logs through today's reader, where it is still in the tree: the same answer, line, reason and span.
func TestGatelogAttestAsTheOldReader(t *testing.T) {
	name := "validate-h2-attestation" + gatelogSh
	old := statefileUp(t, "core/scripts/"+name, "scripts/ai-dlc/"+name)
	if old == "" {
		replacedOldGone(t, "the old attestation reader")
	}
	w, _ := basetest.World(t)
	root := filepath.Dir(filepath.Dir(filepath.Dir(old)))
	run := func(args ...string) string {
		out := w.Run(base.Cmd{Dir: root, Argv: append([]string{"bash", old}, args...)})
		if out.Err != nil || out.Exit > 1 || len(out.Stderr) > 0 {
			t.Fatalf("the old reader: %+v %s", out, out.Stderr)
		}
		return string(out.Stdout)
	}
	digest := strings.TrimSpace(run("--digest"))
	log := filepath.Join(w.Root, "log.md")
	for _, c := range gatelogAttestLogs {
		text := gatelogAttestLog(c.log, digest)
		statefilePut(t, log, text)
		said := run("--verify", "--sprint", "7", "--gate-log", log)
		got := record.GatelogAttest([]byte(text), 7, digest)
		want := map[record.GatelogAttestState]string{
			record.GatelogAttested:      "\n" + got.Span + "\n",
			record.GatelogAttestRevoked: fmt.Sprintf(":%d REVOKES the H2 attestation for sprint 7 accepted at line %d.", got.Line, got.Granted),
			record.GatelogAttestChanged: "but the fixture set CHANGED.",
			record.GatelogAttestLocated: fmt.Sprintf(":%d QUOTES an H2_ATTESTED span for sprint 7 %s,", got.Line, got.Why),
			record.GatelogAttestNone:    "this is the sprint's first gate.",
		}[got.State]
		if !strings.Contains(said, want) {
			t.Errorf("%s: we say %+v, the old reader:\n%s", c.label, got, said)
		}
	}
}
