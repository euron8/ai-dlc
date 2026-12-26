package checks

import (
	"encoding/json"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func spawnTestSettings(t *testing.T, text string) SpawnSettings {
	t.Helper()
	s, err := SpawnParseSettings([]byte(text))
	if err != nil {
		t.Fatalf("settings %s: %v", text, err)
	}
	return s
}

func TestSpawnParseSettings(t *testing.T) {
	for _, bad := range []string{"", "null", "[]", "{", `{"a":1} {}`, `{"aiDlcRoles":[]}`, `{"aiDlcRoles":"dev"}`,
		`{"aiDlcRoles":false}`, `{"aiDlcModels":3}`, `{"aiDlcRoles":{"dev\n":{}}}`,
		`{"aiDlcRoles":{"qa":{},"big seat":{}}}`, `{"aiDlcRoles":{"big\\seat":{}}}`} {
		if _, err := SpawnParseSettings([]byte(bad)); err == nil {
			t.Errorf("%q was read as settings", bad)
		}
	}
	for text, want := range map[string]string{`{}`: "", `{"aiDlcRoles":null}`: "", `{"aiDlcRoles":{"qa":{},"dev":{}}}`: "dev qa", `{"aiDlcRoles":{"qa":{},"big-seat":{}}}`: "big-seat qa"} {
		if got := strings.Join(spawnTestSettings(t, text).Declared(), " "); got != want {
			t.Errorf("%s declares %q, want %q", text, got, want)
		}
	}
}

func TestSpawnPinKey(t *testing.T) {
	s := spawnTestSettings(t, `{"aiDlcRoles":{"dev":{"model":"opus"},"ux":{},"cis":{"model":null},"lost":{"model":"gone"},
		"num":{"model":5},"flag":{"model":false},"list":[],"line":{"model":"opus\n"},"void":{"model":"empty"},"odd":{"model":"n"},"none":{"model":""}},
		"aiDlcModels":{"opus":"claude-opus-5[1m]","empty":"","n":7}}`)
	for role, want := range map[string]string{"dev": "opus", "ux": "", "cis": "", "lost": "", "void": "", "none": "", "Dev": "", "": "", "nobody": ""} {
		if got, err := SpawnPinKey(s, role); got != want || err != nil {
			t.Errorf("pin of %q is %q, %v; want %q", role, got, err, want)
		}
	}
	for _, role := range []string{"num", "flag", "list", "line", "odd"} {
		if got, err := SpawnPinKey(s, role); err == nil {
			t.Errorf("pin of %q is %q with no error", role, got)
		}
	}
}

func TestSpawnMatchesPin(t *testing.T) {
	for _, c := range []struct {
		value, pin string
		want       bool
	}{{"opus", "opus", true}, {"claude-opus-5[1m]", "opus", true}, {"claude-sonnet-5", "opus", false}, {"Opus", "opus", false},
		{"", "opus", false}, {"opus", "", false}, {"", "", false}, {"opus", "o*s", false}, {"ópus", "opus", false}} {
		if got := SpawnMatchesPin(c.value, c.pin); got != c.want {
			t.Errorf("%q against pin %q: %v", c.value, c.pin, got)
		}
	}
}

func TestSpawnRowInScope(t *testing.T) {
	for _, c := range []struct {
		role  string
		cited bool
		want  bool
	}{{"dev", false, true}, {"fork", false, false}, {"fork", true, true}, {"", false, false}, {"", true, true}, {"DEV", false, false}, {"de", false, false}} {
		if got := SpawnRowInScope([]string{"dev", "qa"}, c.role, c.cited); got != c.want {
			t.Errorf("role %q cited %v: %v", c.role, c.cited, got)
		}
	}
	if SpawnRowInScope(nil, "", false) || SpawnRowInScope([]string{""}, "", false) {
		t.Error("an empty role is in scope")
	}
}

func TestSpawnCoverMissing(t *testing.T) {
	for shard, want := range map[string]string{
		"cross/3 g1/1 1,2,3": "", "cross/3 g1/1 1,3": "2", "cross/3 g1/1 01, 2,\t003": "", "cross/3 g1/1 3,2,1 (the one)": "",
		"cross/3 g1/1 1,2,3,": "1,2,3", "cross/3 g1/1 1,2,3rd": "", "cross/4 g1/1 1,2,3rd": "4", "cross/2 g1/1 all": "1,2",
		"cross/2 g1/1 1,2 3": "1,2", "cross/2 g1/1 0,1,2": "1,2", "cross/2 g1/1 1,２": "1,2", "cross/2 g1/1 1,\u00a02": "1,2",
		"cross/2 g1/2 1": "", "cross/2 cross": "", "1/2 a": "", "cross/2 g1/1": "", "": "", " cross/2 g1/1 1": "",
		"Cross/2 g1/1 1": "", "cross/0 g1/1 1": "0", "cross/10 g1/1 1,2,3,4,5,6,7,8,9,10": "", "cross/12 g1/1 1,2,3,4,5,6,7,8,9,10": "11,12",
	} {
		if got := SpawnCoverMissing(shard); got != want {
			t.Errorf("%q misses %q, want %q", shard, got, want)
		}
	}
	for _, k := range []string{"4000", "9223372036854775807", "99999999999999999999999"} {
		if got := SpawnCoverMissing("cross/" + k + " g1/1 1"); !strings.HasPrefix(got, "2,3,") || !strings.HasSuffix(got, ",1001,...") {
			t.Errorf("K of %s: %.20s", k, got)
		}
	}
}

// spawnTestRows reads rows written one a line; each gets the guard's mark and sprint 7 unless it says else.
func spawnTestRows(t *testing.T, lines ...string) []record.SpawnRow {
	t.Helper()
	rows, skipped := record.SpawnParse([]byte(strings.Join(spawnTestLines(t, lines...), "\n")))
	if skipped != 0 || len(rows) != len(lines) {
		t.Fatalf("%d rows, %d skipped of %d", len(rows), skipped, len(lines))
	}
	return rows
}

func spawnTestLines(t *testing.T, lines ...string) []string {
	t.Helper()
	var out []string
	for _, l := range lines {
		m := map[string]any{"v": 1, "sprint": 7, "role_file_readable": true}
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("%s: %v", l, err)
		}
		if m["v"] == "none" {
			delete(m, "v")
		}
		b, _ := json.Marshal(m)
		out = append(out, string(b))
	}
	return out
}

func TestSpawnRowBad(t *testing.T) {
	for _, bad := range []string{`{"role":5}`, `{"name":["a"]}`, `{"shard":false}`, `{"tier_pinned":"__ABSENT__"}`, `{"role":"a b"}`,
		`{"tool_use_id":"a\tb"}`, `{"tool_use_id":"a\\b"}`, `{"shard":"cross/2 g1/1 1,\t2"}`, `{"role_contract_cited":"true"}`, `{"role_file_readable":"false"}`, `{"definition_bound":1}`} {
		if spawnRowBad(spawnTestRows(t, bad)[0]) == "" {
			t.Errorf("%s can be judged", bad)
		}
	}
	for _, good := range []string{`{}`, `{"role":null,"shard":null,"role_file_readable":null}`, `{"name":"Zoë dev","role":"dev","remediates":5}`,
		`{"name":"a\\b","tool_use_id":"toolu_01-a.b","shard":"1/1 a\\b"}`} {
		if why := spawnRowBad(spawnTestRows(t, good)[0]); why != "" {
			t.Errorf("%s: %s", good, why)
		}
	}
	if err := spawnCheckRows(spawnTestRows(t, `{"role":5,"sprint":6}`, `{"role":5,"v":"none"}`), 7); err != nil {
		t.Errorf("another sprint's row, or one the guard did not write: %v", err)
	}
	if spawnCheckRows(spawnTestRows(t, `{"role":5}`), 7) == nil {
		t.Error("a row of the sprint with a number for a role was let through")
	}
}

func TestSpawnOfSprint(t *testing.T) {
	for raw, want := range map[string]bool{"7": true, "7.0": false, "7.00000000000000000001": false, "7e0": false, "7.5": false, `"7"`: false, "70": false, "null": false, "": false, "-7": false} {
		if got := spawnOfSprint(map[string]json.RawMessage{"sprint": json.RawMessage(raw)}, 7); got != want {
			t.Errorf("sprint %s: %v", raw, got)
		}
	}
}

func TestSpawnRemedyJoin(t *testing.T) {
	const (
		bad   = `{"name":"a1","role":"analyst","tool_use_id":"V","role_contract_cited":true,"shard":"invalid-exception"}`
		clean = `"name":"a2","role":"analyst","role_contract_cited":true,"shard":"1/2 x"`
		fix   = `{` + clean + `,"tool_use_id":"R","remediates":"V"}`
	)
	for _, c := range []struct {
		label string
		rows  []string
		want  string // the cleared classes, "pending", or a part of the reason
	}{
		{"cleared", []string{bad, fix}, "shard"},
		{"a remedy above its target", []string{fix, bad}, "not an earlier"},
		{"another role", []string{bad, strings.Replace(fix, `"analyst"`, `"qa"`, 1)}, "another role"},
		{"another sprint's target", []string{strings.Replace(bad, `{`, `{"sprint":6,`, 1), fix}, "no violation"},
		{"a remedy with a bad shard", []string{bad, strings.Replace(fix, "1/2 x", "none (4)", 1)}, "not clean"},
		{"a remedy with no shard", []string{bad, strings.Replace(fix, `"1/2 x"`, "null", 1)}, "not clean"},
		{"a remedy not seen to end", []string{bad, strings.Replace(fix, `"R"`, `"R2"`, 1)}, "pending"},
		{"a remedy with no id", []string{bad, strings.Replace(fix, `"R"`, `null`, 1)}, "no tool_use_id"},
		{"a target that violates nothing", []string{strings.Replace(bad, "invalid-exception", "1/1 k", 1), fix}, "no violation"},
		{"by a name one row has", []string{bad, strings.Replace(fix, `"V"`, `"a1"`, 1)}, "shard"},
		{"by a name two violating rows have", []string{bad, strings.Replace(bad, `"V"`, `"V2"`, 1), strings.Replace(fix, `"V"`, `"a1"`, 1)}, "more than one"},
		{"by a name a clean row shares", []string{strings.Replace(bad, "invalid-exception", "1/1 k", 1), bad, strings.Replace(fix, `"V"`, `"a1"`, 1)}, "shard"},
		{"two targets", []string{bad, strings.Replace(fix, `"remediates":"V"`, `"remediates_invalid":"V W"`, 1)}, "invalid"},
		{"a target that is no text", []string{bad, strings.Replace(fix, `"remediates":"V"`, `"remediates":["V"]`, 1)}, "invalid"},
		{"a row the guard did not write", []string{bad, strings.Replace(fix, `{`, `{"v":"none",`, 1)}, ""},
		{"an uncited row", []string{`{"role":"dev","tool_use_id":"V"}`, `{"role":"dev","tool_use_id":"R","role_contract_cited":true,"remediates":"V"}`}, "cite"},
		{"an uncited row of a role not declared", []string{`{"role":"fork","tool_use_id":"V"}`, `{"role":"fork","tool_use_id":"R","role_contract_cited":true,"remediates":"V"}`}, "no violation"},
		{"a citing remedy with no role file", []string{`{"role":"dev","tool_use_id":"V"}`, `{"role":"dev","tool_use_id":"R","role_contract_cited":true,"role_file_readable":false,"remediates":"V"}`}, "not clean"},
		{"a part left out", []string{`{"role":"qa","tool_use_id":"V","role_contract_cited":true,"shard":"cross/2 g1/1 1"}`,
			`{"role":"qa","tool_use_id":"R","role_contract_cited":true,"shard":"cross/2 g1/1 1,2","remediates":"V"}`}, "cover"},
		{"a part left out, cleared by one shard", []string{`{"role":"qa","tool_use_id":"V","role_contract_cited":true,"shard":"cross/2 g1/1 1"}`,
			`{"role":"qa","tool_use_id":"R","role_contract_cited":true,"shard":"1/2 x","remediates":"V"}`}, "not clean"},
		{"only the clean class of two", []string{`{"role":"qa","tool_use_id":"V","shard":"invalid-exception"}`,
			`{"role":"qa","tool_use_id":"R","shard":"1/1 x","remediates":"V"}`}, "shard"},
	} {
		got := spawnRemedyJoin(spawnTestRows(t, c.rows...), 7, []string{"analyst", "dev", "qa"}, SpawnShardRoles(), map[string]bool{"R": true, "V": true})
		var said []string
		for _, d := range got.Done {
			said = append(said, d.Class)
		}
		for range got.Pending {
			said = append(said, "pending")
		}
		for _, r := range got.Refused {
			said = append(said, r.Reason)
		}
		if len(said) > 1 || c.want == "" && len(said) != 0 || c.want != "" && (len(said) != 1 || !strings.Contains(said[0], c.want)) {
			t.Errorf("%s: %q, want %q", c.label, said, c.want)
		}
		if (c.want == "shard" || c.want == "cite" || c.want == "cover") != (len(got.Done) == 1) {
			t.Errorf("%s: cleared %+v", c.label, got.Done)
		}
	}
}

func TestSpawnIsSeat(t *testing.T) {
	for text, want := range map[string]bool{spawnSeatLine + ".": true, "# UX\n" + spawnSeatLine: true, "# UX\n  " + spawnSeatLine: false, "": false, "the lead" + spawnSeatLine[8:]: false} {
		if got := spawnIsSeat(text); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}
