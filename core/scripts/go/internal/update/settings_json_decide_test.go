package update

import (
	"testing"

	"ai-dlc/internal/basetest"
)

func TestSettingsParse(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		in, out string // out "": refused
	}{
		{`{"z":1.0,"a":1e3,"n":12345678901234567890}`, "{\n  \"z\": 1.0,\n  \"a\": 1e3,\n  \"n\": 12345678901234567890\n}\n"},
		{`{"\u0061":"<&>\u00e9\/é"}`, "{\n  \"\\u0061\": \"<&>\\u00e9\\/é\"\n}\n"},
		{"{\t\"a\":\t[ ],\r\n\"b\":{ }}\r\n", "{\n  \"a\": [],\n  \"b\": {}\n}\n"},
		{`{"a":[1,{"b":null}],"c":[true,false]}`, "{\n  \"a\": [\n    1,\n    {\n      \"b\": null\n    }\n  ],\n  \"c\": [\n    true,\n    false\n  ]\n}\n"},
		{`{"a":"\\ud83d","b":"\ud83d\ude00\"","c":"\u0000"}`, "{\n  \"a\": \"\\\\ud83d\",\n  \"b\": \"\\ud83d\\ude00\\\"\",\n  \"c\": \"\\u0000\"\n}\n"},
		{`{"a":{"x":1},"b":{"x":1}}`, "{\n  \"a\": {\n    \"x\": 1\n  },\n  \"b\": {\n    \"x\": 1\n  }\n}\n"},
		{`{"a":1,"a":2}`, ""},
		{`{"e":{"a":1,"\u0061":2}}`, ""},
		{`{} {}`, ""},
		{`{}x`, ""},
		{`[]`, ""},
		{`"\"{"`, ""},
		{`null`, ""},
		{``, ""},
		{" \n", ""},
		{"{\"a\":\"x\x00y\"}", ""},
		{"{}\x00", ""},
		{"{\"a\":\"\xff\"}", ""},
		{"\ufeff{}", ""},
		{"{\u00a0\"a\":1}", ""},
		{"{\u3000\"a\":1}", ""},
		{"{\"a\":\"x\ty\"}", ""},
		{`{"a":NaN}`, ""},
		{`{"a":1,}`, ""},
		{`{"a":"\ud83d"}`, ""},
		{`{"a":"\ude00"}`, ""},
		{`{"a":"\ud83d\ud83d"}`, ""},
	} {
		v, err := settingsParse([]byte(c.in))
		if c.out == "" {
			if err == nil {
				t.Errorf("%q was read as %q", c.in, v.bytes())
			}
			continue
		}
		if err != nil || string(v.bytes()) != c.out {
			t.Errorf("%q gives %q, %v; want %q", c.in, v.bytes(), err, c.out)
		}
	}
}

func TestSettingsEqual(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{`{"x":1,"y":["a"]}`, `{"y":["\u0061"],"x":1}`, true},
		{`{"x":1}`, `{"x":1.0}`, false},
		{`{"x":1}`, `{"y":1}`, false},
		{`{"x":[1,2]}`, `{"x":[2,1]}`, false},
		{`{"x":[1]}`, `{"x":[1,2]}`, false},
		{`{"x":true}`, `{"x":false}`, false},
		{`{"x":"1"}`, `{"x":1}`, false},
	} {
		a, errA := settingsParse([]byte(c.a))
		b, errB := settingsParse([]byte(c.b))
		if errA != nil || errB != nil || a.equal(b) != c.same || b.equal(a) != c.same {
			t.Errorf("%s and %s: equal is not %v (%v, %v)", c.a, c.b, c.same, errA, errB)
		}
	}
}
