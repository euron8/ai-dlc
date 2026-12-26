package hooks

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

// The adjudication rule's own case table, run through this check: one pass is bound for both or for neither, and one
// waiver holds for both or for neither.
func TestRemedAdjudicationTable(t *testing.T) {
	data, err := os.ReadFile("../checks/testdata/adjud_decisions.json")
	if err != nil {
		t.Fatal(err)
	}
	type ledgers struct {
		Writes, Spawns []json.RawMessage
	}
	var table struct {
		Binding []struct {
			Name, Stem, Want string
			ledgers
		}
		Newest []struct {
			Name, Want string
			Stems      []string
			ledgers
		}
		Covers []struct {
			Name     string
			Row      struct{ Status, Catalog, Check, Key string }
			Found    bool
			WaiverID string `json:"waiver_id"`
			Sprint   string
			SprintOK bool `json:"sprint_ok"`
			Catalog  string
			Check    string
			Want     bool
		}
	}
	if err := json.Unmarshal(data, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Binding) < 20 || len(table.Newest) < 4 || len(table.Covers) < 12 {
		t.Fatalf("the table is short: %d %d %d", len(table.Binding), len(table.Newest), len(table.Covers))
	}
	lines := func(rows []json.RawMessage) string {
		s := ""
		for _, r := range rows {
			s += string(r) + "\n"
		}
		return s
	}
	put := func(b *remedBox, l ledgers) {
		b.put(record.StatefileVerdictPath(b.w), lines(l.Writes))
		b.put(record.SpawnLedgerPath(b.w), lines(l.Spawns))
	}
	// A clean newest pass over an older failing one: refused exactly when the newest is unbound.
	for _, c := range table.Binding {
		b := remedNew(t)
		put(b, c.ledgers)
		b.put(remedState+remedGateDir+"a-00000101T000000Z"+remedVerdictSuffix, remedFail("core", "3a"))
		b.put(remedState+remedGateDir+c.Stem+remedVerdictSuffix, remedFail("core"))
		if got, want := b.call(remedArch).Deny != "", strings.HasPrefix(c.Want, "unbound"); got != want {
			t.Errorf("binding, %s: refused %v, want %v", c.Name, got, want)
		}
	}
	for _, c := range table.Newest {
		b := remedNew(t)
		put(b, c.ledgers)
		if got := remedUnboundSet(b.w, remedLedgersRead(b.w), c.Stems, "x", remedLiveRead{}).Bound; got != c.Want {
			t.Errorf("newest, %s: %q, want %q", c.Name, got, c.Want)
		}
	}
	for _, c := range table.Covers {
		series := "planning-7"
		if c.SprintOK {
			series = "planning-s" + c.Sprint + "-20260715T140322Z"
		}
		doc, _ := json.Marshal(map[string]any{"catalog": c.Catalog, "gate_series_id": series, "verdicts": []map[string]string{
			{"check_id": c.Check, "verdict": "FAIL_WAIVED", "waiver_id": c.WaiverID}}})
		l, ok := remedLive(doc)
		if !ok {
			t.Fatalf("covers, %s: the verdict is not read", c.Name)
		}
		var cover remedCover
		if c.Found {
			cover.Waivers = []checks.SuppressWaiverRow{{Status: c.Row.Status, Catalog: c.Row.Catalog, Check: c.Row.Check, Key: c.Row.Key}}
		}
		if got := len(remedSplitLive("x", l, cover).Owed) == 0; got != c.Want {
			t.Errorf("covers, %s: covered %v, want %v", c.Name, got, c.Want)
		}
	}
}
