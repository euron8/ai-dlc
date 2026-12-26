package checks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"ai-dlc/internal/record"
)

// The table is a data file so that another package's test can run the same rows.
type adjudWaivedCases struct {
	Waivers []struct {
		Status  string `json:"status"`
		Catalog string `json:"catalog"`
		Check   string `json:"check"`
		Key     string `json:"key"`
	} `json:"waivers"`
	Waived []struct {
		Name     string          `json:"name"`
		Series   any             `json:"series"`
		Catalog  json.RawMessage `json:"catalog"`
		Verdicts json.RawMessage `json:"verdicts"`
		Want     []string        `json:"want"`
	} `json:"waived"`
}

func TestAdjudWaivedChecks(t *testing.T) {
	data, err := os.ReadFile("testdata/adjud_waived.json")
	if err != nil {
		t.Fatal(err)
	}
	var c adjudWaivedCases
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		t.Fatal(err)
	}
	if len(c.Waived) < 25 || len(c.Waivers) < 7 {
		t.Fatalf("the case table is short: %d %d", len(c.Waived), len(c.Waivers))
	}
	var rows []SuppressWaiverRow
	for _, r := range c.Waivers {
		rows = append(rows, SuppressWaiverRow{Status: r.Status, Catalog: r.Catalog, Check: r.Check, Key: r.Key})
	}
	for _, k := range c.Waived {
		if k.Series == nil {
			k.Series = "planning-s4-20300102T030000Z"
		}
		if k.Catalog == nil {
			k.Catalog = json.RawMessage(`"core"`)
		}
		series, _ := json.Marshal(k.Series)
		v, err := record.AdjudVerdictParse(fmt.Appendf(nil, `{"gate_series_id":%s,"catalog":%s,"verdicts":%s}`, series, k.Catalog, k.Verdicts))
		if err != nil {
			t.Fatalf("%s: %v", k.Name, err)
		}
		if got := AdjudWaivedChecks(v, rows); !slices.Equal(got, k.Want) {
			t.Errorf("%s: %q, want %q", k.Name, got, k.Want)
		}
	}
}

// A suppression that is malformed, has expired or is dated in the future is not in force, so a failure waived under
// it is excused by nothing; one that is in force excuses it.
func TestAdjudWaivedNotInForce(t *testing.T) {
	const fresh, future = "2030-01-01T00:00:00Z", "2031-01-01T00:00:00Z"
	for name, k := range map[string]struct {
		entry string
		want  []string
	}{
		"in force":           {suppressEntry("S4 over", "[core] 5", "1", fresh), []string{"5"}},
		"too long a life":    {suppressEntry("S4 over", "[core] 5", "9", fresh), nil},
		"no life":            {suppressEntry("S4 over", "[core] 5", "soon", fresh), nil},
		"no time":            {suppressEntry("S4 over", "[core] 5", "1", "today"), nil},
		"in the future":      {suppressEntry("S4 over", "[core] 5", "1", future), nil},
		"its life ran out":   {suppressEntry("S4 over", "[core] 5", "1", "2029-01-01T00:00:00Z"), nil},
		"a check of no name": {suppressEntry("S4 over", "[core] 55", "1", fresh), nil},
	} {
		w, c := suppressWorld(t)
		c.SetNow(time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC))
		stubPut(t, w, suppressEsc, k.entry)
		stubPut(t, w, suppressLedger, suppressLine("2029-06-01T00:00:00Z", "core", "5", "FAIL", "")+
			suppressLine("2029-07-01T00:00:00Z", "core", "5", "FAIL", "")+suppressLine("2029-08-01T00:00:00Z", "core", "5", "FAIL", ""))
		rows, err := SuppressWaivers(w, SuppressOptions{Escalations: suppressEsc})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		v, err := record.AdjudVerdictParse([]byte(`{"gate_series_id":"planning-s4-20300102T030000Z","catalog":"core","verdicts":[{"check_id":"5","verdict":"FAIL_WAIVED","waiver_id":"S4 over"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		if got := AdjudWaivedChecks(v, rows); !slices.Equal(got, k.want) {
			t.Errorf("%s: %q, want %q from %+v", name, got, k.want, rows)
		}
	}
}
