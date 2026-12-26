package record

import (
	"strings"
	"testing"
)

// A key of the schema counts as it is spelled, at every depth, and once.
func TestAdjudSchemaKeys(t *testing.T) {
	const good = `{"envelope":{"marker":"M"},"patterns":{"gate_nonce":"a","iso8601_utc":"b"},"derivation":{"adjudication_classes":["llm"],"escalated_class":"llm"},` +
		`"fields":[{"name":"verdicts","item_fields":[{"name":"check_id","required":false,"non_empty":true,"enum":["x"]}]}]}`
	for _, k := range []struct {
		old, new string
		ok       bool
	}{
		{"", "", true},
		{`"marker":"M"`, `"marker":"M","Marker":"N"`, true},
		{`"marker":"M"`, `"Marker":"N","marker":"M","$comment":["c"]`, true},
		{`"required":false`, `"required":false,"Required":true,"Non_Empty":false,"ENUM":["y"]`, true},
		{`"marker"`, `"Marker"`, false},
		{`"gate_nonce"`, `"Gate_Nonce"`, false},
		{`"escalated_class"`, `"escalated_Class"`, false},
		{`"item_fields"`, `"Item_Fields"`, false},
		{`"name":"check_id"`, `"Name":"check_id"`, false},
		{`"marker":"M"`, `"marker":"N","marker":"M"`, false},
		{`"marker":"M"`, `"m\u0061rker":"N","marker":"M"`, false},
		{`"escalated_class":"llm"`, `"escalated_class":"x","escalated_class":"llm"`, false},
		{`"required":false`, `"required":true,"required":false`, false},
		{`{"envelope"`, `{"envelope":{"marker":"N"},"envelope"`, false},
		{`["x"]`, `null`, false},
		{`["x"]`, `["x",null]`, false},
		{`"required":false`, `"required":"no"`, false},
	} {
		if !strings.Contains(good, k.old) {
			t.Fatalf("%q is not there", k.old)
		}
		s, err := AdjudSchemaParse([]byte(strings.Replace(good, k.old, k.new, 1)))
		if (err == nil) != k.ok {
			t.Errorf("%s: %v", k.new, err)
		}
		if err == nil && (s.Marker != "M" || len(s.Rows) != 1 || s.Rows[0].Required || !s.Rows[0].NonEmpty || len(s.Rows[0].Enum) != 1 || s.Rows[0].Enum[0] != "x") {
			t.Errorf("%s: read as %+v", k.new, s)
		}
	}
	s, err := AdjudSchemaParse([]byte(strings.Replace(good, `"required":false,"non_empty":true,"enum":["x"]`, `"doc":"d"`, 1)))
	if err != nil || !s.Rows[0].Required || s.Rows[0].NonEmpty || s.Rows[0].Enum != nil {
		t.Errorf("a field with a name alone: %+v %v", s.Rows, err)
	}
	s, err = AdjudSchemaParse([]byte(strings.Replace(good, `["x"]`, `[]`, 1)))
	if err != nil || s.Rows[0].Enum == nil {
		t.Errorf("a field that may hold no word reads as one that may hold any: %+v %v", s.Rows, err)
	}
}
