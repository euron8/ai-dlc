package checks

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"ai-dlc/internal/record"
)

type adjudWrite struct {
	TS      string `json:"ts"`
	Stem    string `json:"stem"`
	AgentID string `json:"agent_id"`
}

type adjudSpawn struct {
	TS   string `json:"ts"`
	Role string `json:"role"`
}

// adjudCases is the case table of the decisions the adjudication rule and the gate-repair hook both call.
// It is a data file so that another package's test can run the same rows.
type adjudCases struct {
	Binding []struct {
		Name   string       `json:"name"`
		Stem   string       `json:"stem"`
		Writes []adjudWrite `json:"writes"`
		Spawns []adjudSpawn `json:"spawns"`
		Want   string       `json:"want"`
	} `json:"binding"`
	Newest []struct {
		Name   string       `json:"name"`
		Stems  []string     `json:"stems"`
		Writes []adjudWrite `json:"writes"`
		Spawns []adjudSpawn `json:"spawns"`
		Want   string       `json:"want"`
	} `json:"newest"`
	WaiverKey []struct {
		In   string `json:"in"`
		Want string `json:"want"`
	} `json:"waiver_key"`
	Sprint []struct {
		Series string `json:"series"`
		Want   string `json:"want"`
		OK     bool   `json:"ok"`
	} `json:"sprint"`
	Covers []struct {
		Name string `json:"name"`
		Row  struct {
			Status  string `json:"status"`
			Catalog string `json:"catalog"`
			Check   string `json:"check"`
			Key     string `json:"key"`
		} `json:"row"`
		Found    bool   `json:"found"`
		WaiverID string `json:"waiver_id"`
		Sprint   string `json:"sprint"`
		SprintOK bool   `json:"sprint_ok"`
		Catalog  string `json:"catalog"`
		Check    string `json:"check"`
		Want     bool   `json:"want"`
	} `json:"covers"`
}

func adjudLoad(t *testing.T) adjudCases {
	t.Helper()
	data, err := os.ReadFile("testdata/adjud_decisions.json")
	if err != nil {
		t.Fatal(err)
	}
	var c adjudCases
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields() // a misspelt key is an error, not a dropped case
	if err := dec.Decode(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func adjudLedgers(writes []adjudWrite, spawns []adjudSpawn) ([]record.StatefileVerdictWrite, []record.SpawnRow) {
	var w []record.StatefileVerdictWrite
	for _, r := range writes {
		w = append(w, record.StatefileVerdictWrite{TS: r.TS, Stem: r.Stem, AgentID: r.AgentID})
	}
	var s []record.SpawnRow
	for _, r := range spawns {
		s = append(s, record.SpawnRow{TS: r.TS, Role: r.Role})
	}
	return w, s
}

func TestAdjudDecisionTable(t *testing.T) {
	c := adjudLoad(t)
	if len(c.Binding) < 20 || len(c.Newest) < 4 || len(c.WaiverKey) < 7 || len(c.Sprint) < 6 || len(c.Covers) < 10 {
		t.Fatalf("the case table is short: %d %d %d %d %d", len(c.Binding), len(c.Newest), len(c.WaiverKey), len(c.Sprint), len(c.Covers))
	}
	seen := map[AdjudBindingStatus]bool{}
	for _, b := range c.Binding {
		w, s := adjudLedgers(b.Writes, b.Spawns)
		got := AdjudBinding(b.Stem, w, s)
		seen[got] = true
		if string(got) != b.Want {
			t.Errorf("binding, %s: %q, want %q", b.Name, got, b.Want)
		}
		if got.Unbound() != (b.Want == "unbound" || b.Want == "unbound-malformed") {
			t.Errorf("binding, %s: Unbound() is %v for %q", b.Name, got.Unbound(), got)
		}
	}
	for _, st := range []AdjudBindingStatus{AdjudBoundWrite, AdjudBoundDispatch, AdjudExempt, AdjudNoCorpus, AdjudUnbound, AdjudUnboundMalformed} {
		if !seen[st] {
			t.Errorf("no case answers %q", st)
		}
	}
	for _, n := range c.Newest {
		w, s := adjudLedgers(n.Writes, n.Spawns)
		if got := AdjudNewestBound(n.Stems, w, s); got != n.Want {
			t.Errorf("newest, %s: %q, want %q", n.Name, got, n.Want)
		}
	}
	for _, k := range c.WaiverKey {
		if got := AdjudWaiverKey(k.In); got != k.Want {
			t.Errorf("waiver key of %q: %q, want %q", k.In, got, k.Want)
		}
	}
	for _, s := range c.Sprint {
		if got, ok := AdjudVerdictSprint(s.Series); got != s.Want || ok != s.OK {
			t.Errorf("sprint of %q: %q %v, want %q %v", s.Series, got, ok, s.Want, s.OK)
		}
	}
	for _, k := range c.Covers {
		row := SuppressWaiverRow{Status: k.Row.Status, Catalog: k.Row.Catalog, Check: k.Row.Check, Key: k.Row.Key}
		if got := AdjudWaiverCovers(row, k.Found, k.WaiverID, k.Sprint, k.SprintOK, k.Catalog, k.Check); got != k.Want {
			t.Errorf("covers, %s: %v, want %v", k.Name, got, k.Want)
		}
	}
}

// A waiver id finds the first row whose key equals it once both are stripped of trailing blanks.
func TestAdjudWaiverFind(t *testing.T) {
	rows := []SuppressWaiverRow{
		{Status: "SUPPRESSED", Key: "S4 one \t"},
		{Status: "OVERRIDDEN", Key: "S4 one"},
		{Status: "OVERRIDDEN", Key: "S4 two\u00a0"},
	}
	if w, ok := AdjudWaiverFind(rows, "S4 one\r\n"); !ok || w.Status != "SUPPRESSED" {
		t.Errorf("first row does not win: %+v %v", w, ok)
	}
	if w, ok := AdjudWaiverFind(rows, "S4 two"); !ok || w.Status != "OVERRIDDEN" {
		t.Errorf("a key ending in a no-break space: %+v %v", w, ok)
	}
	for _, id := range []string{"S4 on", " S4 one", "s4 one", "S4  one", ""} {
		if _, ok := AdjudWaiverFind(rows, id); ok {
			t.Errorf("%q names a row", id)
		}
	}
}

// The agent id of a write row names an agent or it does not.
func TestAdjudNamesAgent(t *testing.T) {
	for id, want := range map[string]bool{
		"a1": true, "0a": true, "5": true, "[1]": true, "true": true, "False": true,
		"": false, " ": false, "\u00a0": false, "false": false, "0": false, "-0": false, "0.0": false, "0e3": false,
		"[]": false, "[ ]": false, "{}": false, "{ }": false,
	} {
		if got := adjudNamesAgent(id); got != want {
			t.Errorf("%q names an agent: %v, want %v", id, got, want)
		}
	}
}
