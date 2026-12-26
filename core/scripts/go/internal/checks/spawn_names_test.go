package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A remedy that names its target by name clears nothing when another violating row's name cannot be told from
// it, and it names its target in plain ASCII.
func TestSpawnRemedyNames(t *testing.T) {
	basetest.Beside(t)
	bad := func(name, id string) string {
		return `{"name":"` + name + `","role":"qa","tool_use_id":"` + id + `","shard":"invalid-exception"}`
	}
	fix := func(target string) string {
		return `{"role":"qa","tool_use_id":"R","shard":"1/1 a","remediates":"` + target + `"}`
	}
	for _, c := range []struct {
		label, one, two, target string
		done                    bool
	}{
		{"two names", "u1", "u2", "u1", true},
		{"two numbers", "7", "8", "7", true},
		{"one number written twice", "7", "07", "7", false},
		{"one number with a point", "7", "7.0", "7", false},
		{"one number with an exponent", "10", "1e1", "10", false},
		{"one number in base sixteen", "16", "0x10", "16", false},
		{"a number written another way", "07", "x", "7", false},
		{"a word that opens with a number", "7", "7a", "7", true},
		{"a no-break space after", "u1", "u1\u00a0", "u1", false},
		{"U+0085 after", "u1", "u1\u0085", "u1", false},
		{"U+200B after", "u1", "u1\u200b", "u1", false},
		{"U+2028 after", "u1", "u1\u2028", "u1", false},
		{"a full-width digit after", "u1", "u1\uff12", "u1", false},
		{"a character that stands for no text", "u1", "u1\ufffd", "u1", false},
		{"one infinity written twice", "-inf", "-INF", "-inf", false},
		{"two infinities", "-inf", "+inf", "-inf", true},
		{"one NaN written twice", "+nan", "+NAN", "+nan", false},
		{"a NaN beside a number", "+nan", "7", "7", false},
		{"two words with no sign", "inf", "INF", "inf", true},
		{"a NaN with no sign beside a number", "nan", "7", "7", false},
		{"a NaN with a tail beside a number", "nan(1)", "7", "7", false},
		{"a word that opens with a NaN and no sign", "nano", "7", "7", true},
		{"a word that opens with a NaN", "+nano", "7", "7", true},
		{"one number in base sixteen with an exponent", "0x1p3", "8", "8", false},
		{"another number in base sixteen with an exponent", "0x1p3", "9", "9", true},
		{"a target outside ASCII", "Zo\u00eb", "u2", "Zo\u00eb", false},
		{"a name outside ASCII, by its id", "Zo\u00eb", "u2", "V1", true},
		{"a name outside ASCII beside", "u1", "Zo\u00eb", "u1", true},
	} {
		var lines []string
		for _, l := range []string{bad(c.one, "V1"), bad(c.two, "V2"), fix(c.target)} {
			lines = append(lines, `{"v":1,"sprint":7,"role_contract_cited":true,`+l[1:])
		}
		w, _ := spawnWorld(t)
		spawnPut(t, w, "state/ledger.jsonl", strings.Join(lines, "\n")+"\n")
		spawnPut(t, w, "state/ended.jsonl", `{"v":3,"tool_use_id":"R"}`+"\n")
		got, err := SpawnRemediated(w, spawnTestOpts)
		if err != nil || (len(got) == 1) != c.done {
			t.Errorf("%s: %+v, %v; want cleared %v", c.label, got, err, c.done)
		}
	}
}

func TestSpawnShardNear(t *testing.T) {
	for shard, want := range map[string]int{"invalid-exception": 1, "1/1 invalid-exception": 0, "none (4)": 0, "1/1 \u00e9": 0,
		"invalid-exception\u00a0": 2, "\u00a0invalid-exception": 2, "invalid\u200b-exception": 2, "invalid-exception 5": 2} {
		w, _ := spawnWorld(t, spawnGood, `{"name":"x","role":"qa","tool_use_id":"V","role_contract_cited":true,"model_bound":"sonnet","shard":"`+shard+`"}`)
		if got := Spawn(w, spawnTestArgs); got.Exit != want {
			t.Errorf("shard %q: %+v; want %d", shard, got, want)
		}
	}
}

// A name that is the role's own, however its number is written, names no violation.
func TestSpawnNameIsRole(t *testing.T) {
	for _, c := range [][3]string{{"7", "07", SpawnOutcomeFindings}, {"07", "07", SpawnOutcomeFindings}, {"8", "07", SpawnOutcomeRecorded},
		{"0x1p3", "8", SpawnOutcomeFindings}, {"0x1p3", "9", SpawnOutcomeRecorded}, {"-inf", "-INF", SpawnOutcomeFindings}, {"-inf", "dev", SpawnOutcomeRecorded}} {
		name, role := c[0], c[1]
		w, _ := spawnWorld(t, `{"name":"`+name+`","role":"`+role+`"}`)
		spawnPut(t, w, "conf/settings.json", `{"aiDlcRoles":{"`+role+`":{}}}`)
		spawnPut(t, w, "esc.md", "## S7 a\n\n**Status:** OVERRIDDEN\n\n"+name+"\n")
		spawnWant(t, name+" as "+role, Spawn(w, append(append([]string{}, spawnTestArgs...), "--escalations", "esc.md")), 1, c[2])
	}
}

// A ledger, a file of ended teammates or a settings file with a byte that is not UTF-8 is not judged: two
// different ids or roles would read as one.
func TestSpawnNotText(t *testing.T) {
	const row, ended = `{"name":"d1","role":"qa","tool_use_id":"V","shard":"1/1 a"}`, `{"v":3,"tool_use_id":"R"}`
	const fix = `{"role":"qa","role_contract_cited":true,"tool_use_id":"R","shard":"1/1 a","model_bound":"sonnet","remediates":"V"}`
	for _, c := range []struct {
		label, at, old, with string
		fails                bool
	}{
		{"as it was", "state/ledger.jsonl", "d1", "d1", false},
		{"a name outside ASCII", "state/ledger.jsonl", "d1", "Zo\u00eb", false},
		{"a cut character in a name", "state/ledger.jsonl", "d1", "a\xe2\x82", true},
		{"a byte in a remedy's id", "state/ledger.jsonl", `"R"`, "\"R\xff\xff\"", true},
		{"a cut character in an ended id", "state/ended.jsonl", `"R"`, "\"R\xe2\x80\"", true},
		{"a byte in a declared role", "conf/settings.json", `"ux"`, "\"q\xff\"", true},
		{"a declared role outside ASCII", "conf/settings.json", `"ux"`, "\"q\u00e9\"", false},
	} {
		w, _ := spawnWorld(t)
		files := map[string]string{"conf/settings.json": spawnTestSettingsText, "state/ended.jsonl": ended + "\n",
			"state/ledger.jsonl": strings.Join(spawnTestLines(t, row, fix), "\n") + "\n"}
		files[c.at] = strings.Replace(files[c.at], c.old, c.with, 1)
		for at, text := range files {
			spawnPut(t, w, at, text)
		}
		got, err := SpawnRemediated(w, spawnTestOpts)
		if (err != nil) != c.fails || (len(got) == 1) == c.fails {
			t.Errorf("%s: %+v, %v; want an error %v", c.label, got, err, c.fails)
		}
		if r := Spawn(w, append(append([]string{}, spawnTestArgs...), "--probe", "state/ended.jsonl")); (r.Exit == 2) != c.fails {
			t.Errorf("%s: the verb: %+v; want exit 2 %v", c.label, r, c.fails)
		}
	}
}

// A model or a pin key that holds a backslash is compared with nothing.
func TestSpawnModelBackslash(t *testing.T) {
	for _, c := range []struct {
		label, models, pinned, ran string
		exit                       int
	}{
		{"a model", `{"opus":"x/y.z"}`, "opus", "x/y.z", 0},
		{"a model with a backslash", `{"opus":"x\\y"}`, "opus", `x\\y`, 2},
		{"a key with a backslash", `{"opus":"m","k\\z":"x"}`, `k\\z`, "x", 2},
		{"another key with one", `{"opus":"m","k\\z":"x"}`, "opus", "m", 0},
	} {
		w, _ := spawnWorld(t, `{"name":"d1","role":"dev","tool_use_id":"A","role_contract_cited":true,"tier_pinned":"`+c.pinned+`"}`)
		spawnPut(t, w, "conf/settings.json", `{"aiDlcRoles":{"dev":{"model":"opus"}},"aiDlcModels":`+c.models+`}`)
		if got := Spawn(w, spawnEnded(t, w, `{"v":3,"tool_use_id":"A","model":"`+c.ran+`"}`)); got.Exit != c.exit {
			t.Errorf("%s: %+v; want %d", c.label, got, c.exit)
		}
	}
}

// A row whose sprint comes to the number asked for and is not written as that integer is not judged.
func TestSpawnSprintNear(t *testing.T) {
	for sprint, want := range map[string]int{"7": 0, "6.5": 0, "70": 0, "7.0": 2, "7e0": 2, "7.00000000000000000001": 2} {
		for _, v := range []string{`"v":1,`, ""} {
			w, _ := spawnWorld(t)
			spawnPut(t, w, "state/ledger.jsonl", strings.Join(spawnTestLines(t, spawnGood), "\n")+"\n{"+v+`"sprint":`+sprint+`,"role":"dev","role_contract_cited":true,"role_file_readable":true,"model_bound":"opus"}`+"\n")
			if got := Spawn(w, spawnTestArgs); got.Exit != want {
				t.Errorf("sprint %s, %q: %+v; want %d", sprint, v, got, want)
			}
		}
	}
	// An ended row near the sprint gives no agent's name to an entry.
	for sprint, want := range map[string]string{"7": SpawnOutcomeRecorded, "7.00000000000000000001": SpawnOutcomeFindings} {
		w, _ := spawnWorld(t, `{"role":"dev","tool_use_id":"T1","tier_pinned":"opus"}`)
		spawnPut(t, w, "esc.md", "## S7 a\n\n**Status:** OVERRIDDEN\n\nag9\n")
		args := append(spawnEnded(t, w, `{"v":3,"sprint":`+sprint+`,"tool_use_id":"T1","agent_id":"ag9"}`), "--escalations", "esc.md")
		spawnWant(t, "ended in sprint "+sprint, Spawn(w, args), 1, want)
	}
}

// spawnByteFS shows the role file ux.md under a name that is not UTF-8, which not every disk can hold.
type spawnByteFS struct{ base.FS }

func (s spawnByteFS) ReadDir(string) ([]string, error) { return []string{"u\xff.md"}, nil }
func (s spawnByteFS) Stat(p string) (base.Info, error) {
	return s.FS.Stat(strings.Replace(p, "\xff", "x", 1))
}
func (s spawnByteFS) ReadFile(p string) ([]byte, error) {
	return s.FS.ReadFile(strings.Replace(p, "\xff", "x", 1))
}

func TestSpawnSeatNames(t *testing.T) {
	for name, want := range map[string]bool{"big-seat.md": true, "big seat.md": false, "big\tseat.md": false, `big\seat.md`: false} {
		w, _ := spawnWorld(t)
		spawnPut(t, w, "conf/team-roles/"+name, spawnSeatLine+"\n")
		if got, err := SpawnPartySeats(w, "conf/team-roles"); (err == nil) != want {
			t.Errorf("%q: %q, %v", name, got, err)
		}
	}
	w, _ := spawnWorld(t)
	w.FS = spawnByteFS{w.FS}
	if got, err := SpawnPartySeats(w, "conf/team-roles"); err == nil {
		t.Errorf("a name that is no UTF-8: %q", got)
	}
	w, _ = spawnWorld(t)
	spawnPut(t, w, "conf/team-roles/some notes.md", "# Notes\n")
	if got, err := SpawnPartySeats(w, "conf/team-roles"); err != nil || strings.Join(got, " ") != "ux" {
		t.Errorf("a file that is no seat: %q, %v", got, err)
	}
}
