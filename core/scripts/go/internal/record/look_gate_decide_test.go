package record_test

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// Must-not 2, 3: a line somebody has to act on is shown, and its nearest neighbour is not.
func TestLookGateLine(t *testing.T) {
	for line, want := range map[string]bool{
		"GATE-RESULT 7 FAIL examined=1":        true,
		"GATE-RESULT 7 PENDING examined=-":     true,
		"GATE-RESULT 7 FAIL_WAIVED examined=1": true,
		"GATE-RESULT EXT-1.a FAIL examined=1":  true,
		"GATE-RESULT 7 PASS examined=1 FAIL":   false,
		"GATE-RESULT 7 SKIP examined=1":        false,
		"GATE-RESULT 7  FAIL examined=1":       false, // two blanks: the result is empty
		"GATE-RESULT  FAIL examined=1":         false, // no id
		"GATE-RESULT FAIL":                     false,
		"GATE-RESULT 7 FAI":                    false,
		"GATE-RESULT 7 fail examined=1":        false,
		"GATE-RESULT\t7 FAIL":                  false,
		" GATE-RESULT 7 FAIL":                  false,
		"GATE-RUN story arms PASS nonce=n":     true,
		"GATE-RUN":                             false,
		"GATE-RUNS story":                      false,
		"x GATE-RUN story":                     false,
		"REMEDY 7 mend it":                     true,
		"REMEDY: mend it":                      false,
		"ADJUDICATE none":                      true,
		"ADJUDICATED none":                     false,
		"GATE-RESULT 7 \u00a0FAIL examined=1":  false,
		"GATE-RESULT \u00a07 FAIL examined=1":  true, // the id is what stands before the blank
		"GATE-RESULT \xff FAIL examined=1":     true,
		"":                                     false,
	} {
		if got := record.LookGateLine(line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
	// The words themselves, as the gate prints them.
	for word, want := range map[string]string{record.LookGateResult: "GATE-RESULT ", record.LookGateRun: "GATE-RUN ",
		record.LookGateRemedy: "REMEDY ", record.LookGateAdjudicate: "ADJUDICATE "} {
		if word != want {
			t.Errorf("%q, want %q", word, want)
		}
	}
}

// The keys, in the order they are shown; the lines that are counted are not among them.
func TestLookPlanKeys(t *testing.T) {
	want := "story gate pass sha base route worktree story-file captures prior shard-dir manifest lead-rows"
	got := record.LookPlanKeys()
	if strings.Join(got, " ") != want {
		t.Errorf("%v", got)
	}
	if record.LookPlanGateLog != "gate-log" || slices.Contains(got, record.LookPlanGateLog) || slices.Contains(got, record.MergePlanNonce) {
		t.Errorf("%q among %v", record.LookPlanGateLog, got)
	}
	got[0] = "changed"
	if record.LookPlanKeys()[0] != record.LookPlanStory {
		t.Error("one caller's change reached the next")
	}
}

func TestLookWorklistBothWays(t *testing.T) {
	rows := []record.LookWorklistRow{
		{Check: "7", Offset: 12, Limit: 40},
		{Check: "H2"},
		{Check: "EXT-1.a", Entry: "extensions/my entry.md"},
		{Check: "9", Offset: 1, Limit: 1, Entry: "\u00e9\u00a0x.md"},
	}
	const text = "7\t12:40\t-\nH2\t-\t-\nEXT-1.a\t-\textensions/my entry.md\n9\t1:1\t\u00e9\u00a0x.md\n"
	data, err := record.LookWorklistEncode(rows)
	if err != nil || string(data) != text {
		t.Fatalf("%q %v", data, err)
	}
	got, err := record.LookWorklistParse(data)
	if err != nil || !slices.Equal(got, rows) {
		t.Errorf("%v %v", got, err)
	}
}

// Must-not 15: a damaged worklist is an error, never a shorter one.
func TestLookWorklistParseRefuses(t *testing.T) {
	big := strconv.FormatUint(math.MaxUint64, 10)
	for text, why := range map[string]string{
		"":                              "at least one",
		"7\t-\t-":                       "line 1 is cut short",
		"7\t-\t-\n8\t-\t-":              "line 2 is cut short",
		"7\t-\t-\n\n":                   "line 2: a row has three fields",
		"\n7\t-\t-\n":                   "line 1: a row has three fields",
		"7\t-\n":                        "and this has 2",
		"7\t-\t-\t-\n":                  "and this has 4",
		"7 - -\n":                       "and this has 1",
		"\t-\t-\n":                      "check id",
		"-\t-\t-\n8\t-\t-\n-\t-\t-\n":   "twice",
		" 7\t-\t-\n":                    "check id",
		"7\u00a0\t-\t-\n":               "check id",
		"\u00e9\t-\t-\n":                "check id",
		"7\xff\t-\t-\n":                 "check id",
		"7\x00\t-\t-\n":                 "check id",
		"7\t\t-\n":                      "no <offset>:<limit>",
		"7\t0:4\t-\n":                   "no <offset>:<limit>",
		"7\t4:0\t-\n":                   "no <offset>:<limit>",
		"7\t04:4\t-\n":                  "no <offset>:<limit>",
		"7\t4\t-\n":                     "no <offset>:<limit>",
		"7\t4:4 \t-\n":                  "no <offset>:<limit>",
		"7\t-4:4\t-\n":                  "no <offset>:<limit>",
		"7\t" + big + ":4\t-\n":         "too large",
		"7\t4:" + big + "\t-\n":         "too large",
		"7\t-\t\n":                      "the entry is empty",
		"7\t-\t-\r\n":                   "no one field of text",
		"7\t-\ta\xffb\n":                "no one field of text",
		"7\t-\ta\x00b\n":                "no one field of text",
		"7\t-\t-\n8\t-\t-\n7\t1:2\t-\n": "check 7 stands on the worklist twice",
	} {
		rows, err := record.LookWorklistParse([]byte(text))
		if err == nil || !strings.Contains(err.Error(), why) || rows != nil {
			t.Errorf("%q: %v %v, want %q", text, rows, err, why)
		}
	}
	// The nearest that pass: ids that differ by a letter's case or a zero are different checks.
	if rows, err := record.LookWorklistParse([]byte("h2\t-\t-\nH2\t-\t-\n02\t-\t-\n2\t10:9\t-x\n")); err != nil || len(rows) != 4 {
		t.Errorf("%v %v", rows, err)
	}
}

func TestLookWorklistEncodeRefuses(t *testing.T) {
	ok := record.LookWorklistRow{Check: "7"}
	for name, c := range map[string]struct {
		rows []record.LookWorklistRow
		why  string
	}{
		"none":         {nil, "at least one"},
		"twice":        {[]record.LookWorklistRow{ok, {Check: "8"}, ok}, "twice"},
		"no id":        {[]record.LookWorklistRow{ok, {}}, "check id"},
		"a blank id":   {[]record.LookWorklistRow{{Check: "7 8"}}, "check id"},
		"an id's end":  {[]record.LookWorklistRow{{Check: "7\n"}}, "check id"},
		"no limit":     {[]record.LookWorklistRow{{Check: "7", Offset: 3}}, "no span"},
		"no offset":    {[]record.LookWorklistRow{{Check: "7", Limit: 3}}, "no span"},
		"below":        {[]record.LookWorklistRow{{Check: "7", Offset: -1, Limit: 3}}, "no span"},
		"limit below":  {[]record.LookWorklistRow{{Check: "7", Offset: 1, Limit: -3}}, "no span"},
		"a none entry": {[]record.LookWorklistRow{{Check: "7", Entry: "-"}}, "means none"},
		"a tab":        {[]record.LookWorklistRow{{Check: "7", Entry: "a\tb"}}, "no one field"},
		"a line end":   {[]record.LookWorklistRow{{Check: "7", Entry: "a\nb"}}, "no one field"},
		"a return":     {[]record.LookWorklistRow{{Check: "7", Entry: "a\r"}}, "no one field"},
		"a NUL":        {[]record.LookWorklistRow{{Check: "7", Entry: "a\x00"}}, "no one field"},
		"no such text": {[]record.LookWorklistRow{{Check: "7", Entry: "a\xff"}}, "no one field"},
	} {
		data, err := record.LookWorklistEncode(c.rows)
		if err == nil || !strings.Contains(err.Error(), c.why) || data != nil {
			t.Errorf("%s: %q %v, want %q", name, data, err, c.why)
		}
	}
}
