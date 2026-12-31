package record

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// GatelogEvidence is a row's evidence from plain text.
func GatelogEvidence(s string) json.RawMessage { return json.RawMessage(statefileQuote(s, true)) }

// GatelogMetricsLines is the rows' bytes, one line each: no blanks, today's keys in today's order, everything
// outside printable ASCII as \uXXXX, and waiver_id only on a row that has one ("" included). suppressed_by follows it on a row that has any, then story on a row that has one. A row whose
// evidence is not JSON is an error and nothing is written.
func GatelogMetricsLines(rows []GatelogMetric) ([]byte, error) {
	q := func(s string) string { return statefileQuote(s, true) }
	var b strings.Builder
	for i, r := range rows {
		ev, err := gatelogASCII(r.Evidence)
		if err != nil {
			return nil, fmt.Errorf("gate metrics row %d (check %s): evidence: %w", i+1, r.Check, err)
		}
		class := "null"
		if r.DefectClass != nil {
			class = q(*r.DefectClass)
		}
		fmt.Fprintf(&b,
			`{"v":%d,"sprint":%d,"gate":%s,"phase":%s,"ts":%s,"sha":%s,"catalog":%s,"check":%s,"title":%s,"verdict":%s,"defect_class":%s,"evidence":%s,"tok_slice":%d`,
			r.V, r.Sprint, q(r.Gate), q(r.Phase), q(r.TS), q(r.SHA), q(r.Catalog), q(r.Check), q(r.Title), q(r.Verdict), class, ev, r.TokSlice)
		if r.WaiverID != nil {
			b.WriteString(`,"waiver_id":` + q(*r.WaiverID))
		}
		if len(r.SuppressedBy) > 0 {
			b.WriteString(`,"suppressed_by":` + gatelogCovers(r.SuppressedBy))
		}
		if r.Story != "" {
			b.WriteString(`,"story":` + q(r.Story))
		}
		b.WriteString("}\n")
	}
	return []byte(b.String()), nil
}

// gatelogASCII is a JSON value with no blanks between its parts and every string in it quoted anew.
func gatelogASCII(raw json.RawMessage) (string, error) {
	var c bytes.Buffer
	if err := json.Compact(&c, raw); err != nil {
		return "", err
	}
	var b strings.Builder
	s := c.Bytes()
	for i := 0; i < len(s); i++ {
		if s[i] != '"' {
			b.WriteByte(s[i])
			continue
		}
		end := i + 1
		for s[end] != '"' {
			if s[end] == '\\' {
				end++
			}
			end++
		}
		var text string
		if err := json.Unmarshal(s[i:end+1], &text); err != nil {
			return "", err
		}
		b.WriteString(statefileQuote(text, true))
		i = end
	}
	return b.String(), nil
}
