package update

import (
	"reflect"
	"testing"

	"ai-dlc/internal/basetest"
)

const pullTestSha2 = "89abcdef0123456789abcdef0123456789abcdef"

func pullTestRow(xy, index, path, pair string) pullStatusRow {
	return pullStatusRow{XY: xy, Index: index, Work: "-", Path: path, Pair: pair}
}

func TestPullSelect(t *testing.T) {
	basetest.Beside(t)
	a, b := pullTestSha, pullTestSha2
	ovr := ".claude/skills/ai-dlc/overrides/x.md"
	state := []string{classifyOut + "hook-log"}
	for _, c := range []struct {
		name string
		in   pullSelectIn
		take []string
		ign  []string
		novr []string
	}{
		{"clean before: the pull's", pullSelectIn{Now: []pullStatusRow{pullTestRow(" M", a, "f", "-")}}, []string{"f"}, nil, nil},
		{"dirty before, same index: the project's", pullSelectIn{Before: []pullStatusRow{pullTestRow(" M", a, "f", "-")}, Now: []pullStatusRow{pullTestRow(" M", a, "f", "-")}}, nil, nil, nil},
		{"staged before, still staged", pullSelectIn{Before: []pullStatusRow{pullTestRow("M ", a, "f", "-")}, Now: []pullStatusRow{pullTestRow("M ", a, "f", "-")}}, nil, nil, nil},
		{"dirty before, index moved", pullSelectIn{Before: []pullStatusRow{pullTestRow(" M", a, "f", "-")}, Now: []pullStatusRow{pullTestRow("M ", b, "f", "-")}}, []string{"f"}, nil, nil},
		{"dirty before, named", pullSelectIn{Before: []pullStatusRow{pullTestRow(" M", a, "f", "-")}, Now: []pullStatusRow{pullTestRow(" M", a, "f", "-")}, Keep: pullSet([]string{"f"})}, []string{"f"}, nil, nil},
		{"held though named", pullSelectIn{Now: []pullStatusRow{pullTestRow(" M", a, "f", "-")}, Keep: pullSet([]string{"f"}), Hold: pullSet([]string{"f"})}, nil, nil, nil},
		{"state", pullSelectIn{Now: []pullStatusRow{pullTestRow(" M", a, classifyOut+"hook-log", "-"), pullTestRow("??", "-", classifyOut+"hook-log/x", "-")}, State: state}, nil, nil, nil},
		{"beside state", pullSelectIn{Now: []pullStatusRow{pullTestRow(" M", a, classifyOut+"hook-log2", "-")}, State: state}, []string{classifyOut + "hook-log2"}, nil, nil},
		{"state, named", pullSelectIn{Now: []pullStatusRow{pullTestRow(" M", a, classifyOut+"hook-log", "-")}, State: state, Keep: pullSet([]string{classifyOut + "hook-log"})}, []string{classifyOut + "hook-log"}, nil, nil},
		{"was ignored", pullSelectIn{Now: []pullStatusRow{pullTestRow("??", "-", "d/e/f", "-"), pullTestRow("??", "-", "g", "-"), pullTestRow("??", "-", "gg", "-")}, Ignored: []string{"d/", "g"}}, []string{"gg"}, []string{"d/e/f", "g"}, nil},
		{"was ignored, tracked now", pullSelectIn{Now: []pullStatusRow{pullTestRow("A ", a, "d/f", "-")}, Ignored: []string{"d/"}}, []string{"d/f"}, nil, nil},
		{"was ignored, tracked since and out of the index", pullSelectIn{Now: []pullStatusRow{pullTestRow("D ", "-", "d/f", "-"), pullTestRow("??", "-", "d/f", "-")}, Ignored: []string{"d/"}}, []string{"d/f", "d/f"}, nil, nil},
		{"was ignored, named", pullSelectIn{Now: []pullStatusRow{pullTestRow("??", "-", "d/f", "-")}, Ignored: []string{"d/"}, Keep: pullSet([]string{"d/f"})}, []string{"d/f"}, nil, nil},
		{"rename, one half named", pullSelectIn{Before: []pullStatusRow{pullTestRow("R ", a, "new", "1"), pullTestRow("R ", "-", "old", "1o")}, Now: []pullStatusRow{pullTestRow("R ", a, "new", "3"), pullTestRow("R ", "-", "old", "3o"), pullTestRow(" M", a, "x", "-")}, Keep: pullSet([]string{"old"})}, []string{"new", "old", "x"}, nil, nil},
		{"rename before, split now", pullSelectIn{Before: []pullStatusRow{pullTestRow("R ", a, "new", "1"), pullTestRow("R ", "-", "old", "1o")}, Now: []pullStatusRow{pullTestRow("A ", b, "new", "-"), pullTestRow("D ", "-", "old", "-")}}, []string{"new", "old"}, nil, nil},
		{"rename now, the new half changed before", pullSelectIn{Before: []pullStatusRow{pullTestRow(" M", a, "new", "-")}, Now: []pullStatusRow{pullTestRow("R ", a, "new", "1"), pullTestRow("R ", "-", "old", "1o")}}, []string{"new", "old"}, nil, nil},
		{"new override, named", pullSelectIn{Before: []pullStatusRow{pullTestRow("??", "-", ovr, "-")}, Now: []pullStatusRow{pullTestRow("A ", a, ovr, "-")}, Keep: pullSet([]string{ovr})}, nil, nil, []string{ovr}},
		{"new override, not named", pullSelectIn{Before: []pullStatusRow{pullTestRow("A ", a, ovr, "-")}, Now: []pullStatusRow{pullTestRow("A ", b, ovr, "-")}}, nil, nil, nil},
		{"override committed before", pullSelectIn{Before: []pullStatusRow{pullTestRow(" M", a, ovr, "-")}, Now: []pullStatusRow{pullTestRow(" M", a, ovr, "-")}, Keep: pullSet([]string{ovr})}, []string{ovr}, nil, nil},
		{"left by an interrupted apply", pullSelectIn{Now: []pullStatusRow{pullTestRow("??", "-", "scripts/ai-dlc/go.new/x", "-"), pullTestRow("??", "-", "scripts/ai-dlc/go/x", "-")}, Leftover: []string{"scripts/ai-dlc/go.new"}, Keep: pullSet([]string{"scripts/ai-dlc/go.new/x"})}, []string{"scripts/ai-dlc/go/x"}, nil, nil},
	} {
		got := pullSelect(c.in)
		var take []string
		for _, r := range got.Take {
			take = append(take, r.Path)
		}
		if !reflect.DeepEqual(take, c.take) || !reflect.DeepEqual(got.WasIgnored, c.ign) || !reflect.DeepEqual(got.NewOverrides, c.novr) {
			t.Errorf("%s: took %q, was ignored %q, new overrides %q", c.name, take, got.WasIgnored, got.NewOverrides)
		}
	}
}

func TestPullStatusParse(t *testing.T) {
	basetest.Beside(t)
	index := "100644 " + pullTestSha + " 0\ta\tb\x00100644 " + pullTestSha + " 1\tc\x00100644 " + pullTestSha2 + " 0\tnew\x00"
	rows, err := pullStatusParse([]byte(" M a\tb\x00UU c\x00R  new\x00old\nname\x00?? :x \x00"), []byte(index))
	want := []pullStatusRow{pullTestRow(" M", pullTestSha, "a\tb", "-"), pullTestRow("UU", "-", "c", "-"), pullTestRow("R ", pullTestSha2, "new", "1"), pullTestRow("R ", "-", "old\nname", "1o"), pullTestRow("??", "-", ":x ", "-")}
	if err != nil || !reflect.DeepEqual(rows, want) {
		t.Errorf("%v\n%+v", err, rows)
	}
	if pullUnmerged(rows) != "c" || pullUnmerged(rows[2:]) != "" {
		t.Error("the unmerged path is not found, or found where there is none")
	}
	for name, in := range map[string][2]string{"cut status": {" M a", ""}, "short": {"M\x00", ""}, "no old name": {"R  new\x00", ""}, "cut index": {"", "100644 " + pullTestSha + " 0\ta"}, "no id": {"", "100644 x 0\ta\x00"}} {
		if rows, err := pullStatusParse([]byte(in[0]), []byte(in[1])); err == nil {
			t.Errorf("%s: read as %+v", name, rows)
		}
	}
	if rows, err := pullStatusParse(nil, nil); err != nil || rows != nil {
		t.Errorf("nothing changed: %v %+v", err, rows)
	}
}
