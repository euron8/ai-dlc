package checks

import (
	"reflect"
	"testing"

	"ai-dlc/internal/record"
)

// A lifted check is given every verified SUPPRESSED entry it stands on, and no other entry.
func TestAdjudLiftCovers(t *testing.T) {
	in := func(catalog, check, key string) SuppressInForceRow {
		return SuppressInForceRow{Catalog: catalog, Check: check, Expires: "2", Short: "## cut", Key: key, At: "t-" + key, Auth: "line"}
	}
	was := func(keys ...string) map[string][]record.GatelogCover {
		out := map[string][]record.GatelogCover{}
		for _, k := range keys {
			out["5"] = append(out["5"], record.GatelogCover{Heading: k, Expires: "2", Authorized: "t-" + k})
		}
		return out
	}
	cover := adjudCover{
		inForce: []SuppressInForceRow{in("", "6", "six"), in("ext", "5", "ext"), in("", "5", "a"), in("core", "5", "b")},
		waivers: []SuppressWaiverRow{
			{Status: "OVERRIDDEN", Key: "S4 o"},
			{Status: "SUPPRESSED", Check: "5", Expires: "1", Key: "S4 other", At: "x"},
			{Status: "SUPPRESSED", Check: "5", Expires: "2", Key: "S4 w", At: "t-S4 w"},
		},
	}
	for _, k := range []struct {
		name, row string
		waived    bool
		want      map[string][]record.GatelogCover
	}{
		{"every entry that covers", adjudRowText("5", "FAIL", ""), false, was("a", "b")},
		{"a waiver that is a suppression", adjudRowText("5", "FAIL_WAIVED", "S4 w"), true, was("S4 w")},
		{"a waiver that overrides", adjudRowText("5", "FAIL_WAIVED", "S4 o"), true, was()},
	} {
		v, err := record.AdjudVerdictParse([]byte(adjudVerdictText(adjudNow, adjudSeries4, map[string]string{"5": k.row})))
		if err != nil {
			t.Fatal(err)
		}
		j := adjudLift(v, []string{"5"}, cover)
		if len(j.blocking) != 0 || (len(j.waived) == 1) != k.waived || !reflect.DeepEqual(j.covers, k.want) {
			t.Errorf("%s: %+v", k.name, j)
		}
	}
}
