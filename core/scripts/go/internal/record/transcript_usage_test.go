package record

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

const (
	transcriptPlainUsage   = `{"input_tokens":3,"cache_creation_input_tokens":20,"cache_read_input_tokens":100,"output_tokens":5000}`
	transcriptAdvisorUsage = `{"input_tokens":30,"cache_creation_input_tokens":200,"cache_read_input_tokens":1000,"output_tokens":7,"iterations":[` +
		`{"type":"message","input_tokens":10,"cache_read_input_tokens":400},{"type":"advisor_message","input_tokens":9000},` +
		`{"type":"message","input_tokens":20,"cache_creation_input_tokens":5,"cache_read_input_tokens":600,"output_tokens":9},{"type":"advisor_message","input_tokens":8000}]}`
)

var transcriptUsageCases = []struct {
	label, usage string
	want         int64
	ok           bool
}{
	{"a plain turn", transcriptPlainUsage, 123, true},
	{"an advisor turn: the last message iteration", transcriptAdvisorUsage, 625, true},
	{"iterations with no message", `{"input_tokens":7,"iterations":[{"type":"advisor_message","input_tokens":9000}]}`, 7, true},
	{"iterations empty", `{"input_tokens":7,"iterations":[]}`, 7, true},
	{"iterations null", `{"input_tokens":7,"iterations":null}`, 7, true},
	{"a null figure", `{"input_tokens":null,"cache_read_input_tokens":4}`, 4, true},
	{"no figures", `{}`, 0, true},
	{"a figure that is text", `{"input_tokens":"7"}`, 0, false},
	{"not an object", `"7"`, 0, false},
}

func TestTranscriptContextTokens(t *testing.T) {
	for _, c := range transcriptUsageCases {
		if got, ok := TranscriptContextTokens(json.RawMessage(c.usage)); got != c.want || ok != c.ok {
			t.Errorf("%s: %d, %v; want %d, %v", c.label, got, ok, c.want, c.ok)
		}
	}
}

// TestTranscriptUsageAgainstShell runs the shell library's own jq definition on the same usages.
func TestTranscriptUsageAgainstShell(t *testing.T) {
	w, _ := basetest.World(t)
	lib := transcriptShell(t, w, "hooks", "ai-dlc-usage-tokens")
	ran := 0
	for _, c := range transcriptUsageCases {
		if !c.ok {
			continue // jq adds text to text, or stops; Go says it cannot read the figure
		}
		got := transcriptBash(t, w, `. "$1"; [ -n "$CTX_TOKENS_DEF" ] || exit 9; printf %s "$2" | jq "${CTX_TOKENS_DEF} ctx_tokens"`, nil, lib, c.usage)
		if strings.TrimSpace(got) != strconv.FormatInt(c.want, 10) {
			t.Errorf("%s: the shell reads %q, Go %d", c.label, got, c.want)
		}
		ran++
	}
	if ran < 5 {
		t.Fatalf("only %d usages were compared", ran)
	}
}

func transcriptTurn(extra, usage string) string {
	return `{"type":"assistant"` + extra + `,"message":{"model":"claude-x","usage":` + usage + `}}`
}

func TestTranscriptUsageNewest(t *testing.T) {
	const boundary = `{"type":"system","subtype":"compact_boundary"}`
	small := `{"input_tokens":1}`
	cases := []struct {
		label     string
		lines     []string
		opt       TranscriptOptions
		tokens    int64
		ok, stale bool
	}{
		{"the newest of two", []string{transcriptTurn("", small), transcriptTurn("", transcriptPlainUsage)}, TranscriptOptions{}, 123, true, false},
		{"a newer turn with no usage is passed over", []string{transcriptTurn("", transcriptPlainUsage), transcriptTurn("", "null"), `{"type":"user","message":{"usage":{"input_tokens":9}}}`}, TranscriptOptions{}, 123, true, false},
		{"a sidechain dropped", []string{transcriptTurn("", transcriptPlainUsage), transcriptTurn(`,"isSidechain":true`, small)}, TranscriptOptions{DropSidechain: true}, 123, true, false},
		{"a sidechain kept", []string{transcriptTurn("", transcriptPlainUsage), transcriptTurn(`,"isSidechain":true`, small)}, TranscriptOptions{}, 1, true, false},
		{"a compaction after it", []string{transcriptTurn("", transcriptPlainUsage), boundary}, TranscriptOptions{}, 123, true, true},
		{"a compaction before it", []string{transcriptTurn("", small), boundary, transcriptTurn("", transcriptPlainUsage)}, TranscriptOptions{}, 123, true, false},
		{"the newest cannot be read", []string{transcriptTurn("", small), transcriptTurn("", `{"input_tokens":"x"}`)}, TranscriptOptions{}, 0, false, false},
		{"none", []string{boundary}, TranscriptOptions{}, 0, false, false},
	}
	for _, c := range cases {
		lines, _ := TranscriptParse([]byte(strings.Join(c.lines, "\n")), c.opt)
		u, ok := TranscriptUsageNewest(lines)
		if u.Tokens != c.tokens || ok != c.ok || u.Compacted != c.stale {
			t.Errorf("%s: %+v, %v", c.label, u, ok)
		}
		if ok && u.Model != "claude-x" {
			t.Errorf("%s: model %q", c.label, u.Model)
		}
	}
}
