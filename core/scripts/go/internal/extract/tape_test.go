package extract

import (
	"encoding/json"
	"fmt"
	"hash/crc32"
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// t0 is the start of every seed: 2030-01-02T00:00:00Z.
const t0 = int64(1893542400000)

var always = window{0, t0 + 1000*3600*1000}

const originSchema = "core/schemas/harness-origin.json"

// spoken is how the real declaration says that text the operator did not type begins.
var spoken = readSpoken()

func readSpoken() heads {
	data, err := os.ReadFile("../../../../../" + originSchema)
	if err != nil {
		panic(err)
	}
	o, err := record.StatefileOriginParse(data)
	if err != nil {
		panic(err)
	}
	h, err := headsOf(o)
	if err != nil {
		panic(err)
	}
	return h
}

// Package testing logs what a test reads, and not what is read before the tests begin, as spoken is.
func TestSpokenIsReadInATestToo(t *testing.T) {
	if again := readSpoken(); !reflect.DeepEqual(again, spoken) {
		t.Errorf("%+v, and at the start %+v", again, spoken)
	}
}

// tape writes a transcript by hand. Times are seconds after t0.
type tape struct {
	lines []string
	n     int
}

func (p *tape) row(sec int, kind string, fields map[string]any) *tape {
	p.n++
	if fields["cwd"] == nil {
		fields["cwd"] = "/w"
	}
	fields["type"], fields["timestamp"] = kind, isoTime(t0+int64(sec)*1000)
	b, err := json.Marshal(fields)
	if fields["uuid"] == nil && err == nil { // the same record in two files is a copy, another at its time is not
		fields["uuid"] = fmt.Sprintf("u%d-%d-%08x", sec, p.n, crc32.ChecksumIEEE(b))
		b, err = json.Marshal(fields)
	}
	if err != nil {
		panic(err)
	}
	p.lines = append(p.lines, string(b))
	return p
}

type obj = map[string]any

func (p *tape) say(sec int, msg, model string, use obj, blocks ...any) *tape {
	m := obj{"id": msg, "model": model, "content": blocks}
	if use != nil {
		m["usage"] = use
	}
	return p.row(sec, "assistant", obj{"message": m})
}

func (p *tape) use(sec int, id, tool string, input obj) *tape {
	return p.say(sec, "m-"+id, "claude-opus-5-6", nil, obj{"type": "tool_use", "id": id, "name": tool, "input": input})
}

func (p *tape) result(sec int, id, text string, bad bool) *tape {
	return p.row(sec, "user", obj{"message": obj{"content": []any{obj{"type": "tool_result", "tool_use_id": id, "content": text, "is_error": bad}}}, "toolUseResult": obj{}})
}

// run is one Bash call and its result a second later.
func (p *tape) run(sec int, command, text string, bad bool) *tape {
	id := fmt.Sprintf("b%d", sec)
	return p.use(sec, id, "Bash", obj{"command": command}).result(sec+1, id, text, bad)
}

func (p *tape) human(sec int, text string) *tape {
	return p.row(sec, "user", obj{"message": obj{"content": text}})
}

func (p *tape) read(sec int, step string) *tape {
	id := fmt.Sprintf("r%d", sec)
	return p.use(sec, id, "Read", obj{"file_path": "/p/.claude/skills/ai-dlc/steps/" + step + ".md"}).result(sec+1, id, "text", false)
}

func (p *tape) over(sec int) *tape {
	return p.row(sec, "system", obj{"subtype": "turn_duration"})
}

func (p *tape) notice(sec int, task, status, summary, file string) *tape {
	return p.human(sec, spoken.task+">\n<task-id>"+task+"</task-id>\n<output-file>"+file+"</output-file>\n<status>"+status+"</status>\n<summary>"+summary+"</summary>\n</"+spoken.task[1:]+">")
}

func (p *tape) background(sec int, id, command, task, text string) *tape {
	p.use(sec, id, "Bash", obj{"command": command, "run_in_background": true})
	return p.row(sec+1, "user", obj{"message": obj{"content": []any{obj{"type": "tool_result", "tool_use_id": id, "content": text}}},
		"toolUseResult": obj{"backgroundTaskId": task}})
}

func (p *tape) bytes() []byte { return []byte(strings.Join(p.lines, "\n") + "\n") }

func (p *tape) lead(session string) *transcript {
	return reduce(session, "", p.bytes(), always, spoken)
}

func at(sec int) int64 { return t0 + int64(sec)*1000 }

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	g, w := fmt.Sprintf("%v", got), fmt.Sprintf("%v", want)
	if g != w {
		t.Errorf("%s:\n got %s\nwant %s", what, g, w)
	}
}

// deeds is a transcript's facts, one short word each.
func deeds(all []fact) (out []string) {
	names := map[factKind]string{factStep: "step", factOpen: "open", factClose: "close", factDropGate: "drop", factPause: "pause",
		factUnpause: "unpause", factStart: "start", factEnd: "end"}
	for _, f := range all {
		s := fmt.Sprintf("%d:%s", (f.T-t0)/1000, names[f.Kind])
		for _, v := range []string{f.Step, f.Gate, f.Nonce} {
			if v != "" {
				s += ":" + v
			}
		}
		if f.Sprint != 0 {
			s += ":" + itoa(f.Sprint)
		}
		out = append(out, s)
	}
	return out
}

// boundary and summary are the two records a compaction leaves.
func (p *tape) boundary(sec int) *tape {
	return p.row(sec, "system", obj{"subtype": "compact_boundary"})
}

func (p *tape) summary(sec int) *tape {
	return p.row(sec, "user", obj{"isCompactSummary": true, "isVisibleInTranscriptOnly": true, "message": obj{"content": "so far"}})
}
