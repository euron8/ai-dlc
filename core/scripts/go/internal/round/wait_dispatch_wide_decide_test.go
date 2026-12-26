package round

import "testing"

func TestWaitDispatchLastValue(t *testing.T) {
	for in, want := range map[string]string{
		`{"ts":"a"}`:             "a",
		`{"ts":"a","ts":"b"}`:    "b",
		`{"ts":"a","ts":"b`:      "a",
		`{"ts": "a"}`:            "",
		`{"ts":""}`:              "",
		`{"TS":"a"}`:             "",
		"{\"ts\":\"\u00e9\tx\"}": "\u00e9\tx",
		"":                       "",
	} {
		if got := waitDispatchLastValue([]byte(in), "ts"); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestWaitDispatchSpellable(t *testing.T) {
	for id, want := range map[string]bool{"a1": true, "A.b-c_d@e": true, "@": true, "": false, "a b": false, "a/b": false,
		"a\x00": false, "\u00e1": false, "a\u00a0": false, "a*": false, "a\n": false, "a\t": false} {
		if waitDispatchSpellable(id) != want {
			t.Errorf("%q: want %v", id, want)
		}
	}
}

func TestWaitDispatchMetaValue(t *testing.T) {
	for in, want := range map[string]string{
		`{"toolUseId":"a"}`:                        "a",
		"{\n\"toolUseId\":\"a\"\n}":                "a",
		"\"toolUseId\":\"a\"\n\"toolUseId\":\"b\"": "",
		`{"toolUseId":""}`:                         "",
		`{"tooluseid":"a"}`:                        "",
	} {
		if got := waitDispatchMetaValue([]byte(in)); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

// Every cause that is not absent stays as it is, whatever the second reading gives.
func TestWaitDispatchSettle(t *testing.T) {
	good, bad, none := waitDispatchWide{TS: waitDispatchTS1}, waitDispatchWide{TS: waitDispatchTS1, Bad: "x"}, waitDispatchWide{Stop: waitDispatchNoAgent()}
	for _, c := range []struct {
		what, cause string
		wide        []waitDispatchWide
		ts, want    string
	}{
		{"absent and a time", WaitDispatchCauseNoAgent, []waitDispatchWide{good}, waitDispatchTS1, ""},
		{"absent and a damaged record", WaitDispatchCauseNoRow, []waitDispatchWide{bad}, "", WaitDispatchCauseUnsure},
		{"absent and nothing", WaitDispatchCauseManyRows, []waitDispatchWide{none}, "", WaitDispatchCauseManyRows},
		{"absent and no place", WaitDispatchCauseNoAgent, nil, "", WaitDispatchCauseNoAgent},
		{"absent and two places, one with a time", WaitDispatchCauseNoAgent, []waitDispatchWide{none, good}, "", WaitDispatchCauseTranscript},
		{"absent and two places with none", WaitDispatchCauseNoAgent, []waitDispatchWide{none, none}, "", WaitDispatchCauseNoAgent},
		{"unread and nothing", WaitDispatchCauseTranscript, []waitDispatchWide{none}, "", WaitDispatchCauseNoAgent},
		{"unread and no place", WaitDispatchCauseTranscript, nil, "", WaitDispatchCauseNoSession},
		{"a damaged row", WaitDispatchCauseDamagedRow, []waitDispatchWide{good}, "", WaitDispatchCauseDamagedRow},
		{"no stamp", WaitDispatchCauseTime, []waitDispatchWide{good}, "", WaitDispatchCauseTime},
		{"a damaged meta file", WaitDispatchCauseMetaFile, []waitDispatchWide{good}, "", WaitDispatchCauseMetaFile},
	} {
		ts, stop := waitDispatchSettle(waitDispatchStopAt(c.cause, false, "w", "r"), c.wide)
		if got := ""; ts != c.ts || (stop == nil) != (c.want == "") {
			t.Errorf("%s: %q %+v", c.what, ts, stop)
		} else if stop != nil {
			if got = stop.Cause; got != c.want {
				t.Errorf("%s: %s, want %s", c.what, got, c.want)
			}
		}
	}
}
