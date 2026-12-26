package record

import (
	"encoding/json"
	"sort"
	"strings"
)

// The words a verdict row holds.
const (
	AdjudPass   = "PASS"
	AdjudFail   = "FAIL"
	AdjudWaived = "FAIL_WAIVED"
)

// The endings of a verdict file's name; what stands before them is its stem, the gate nonce.
const (
	AdjudVerdictSuffix = ".verdict.json"
	adjudPlainSuffix   = ".json"
)

// AdjudVerdictRow is one entry of a verdict's list. Each value says whether it was there and what it was, so
// that a rule can refuse a number where text belongs.
type AdjudVerdictRow struct {
	IsObject bool // false: the entry is not a JSON object, and every value below is absent
	CheckID  AdjudValue
	Verdict  AdjudValue
	WaiverID AdjudValue
	Evidence AdjudValue
	Raw      json.RawMessage
}

// AdjudCarried is the verdict's record of the checks it carried from an earlier pass.
type AdjudCarried struct {
	Kind    AdjudKind // AdjudAbsent when nothing was carried
	Checks  []string  // the check ids, shorter first, then in byte order
	Origins map[string]AdjudValue
}

// AdjudVerdict is a gate adjudication verdict. Nothing in it has been judged: a value of the wrong kind, a row
// that is no object and an unknown verdict word are all here to be refused.
type AdjudVerdict struct {
	Path string // the file it was read from; "" for one parsed from bytes
	Stem string // that file's name without its ending

	SchemaID           AdjudValue
	GateType           AdjudValue
	GateSeriesID       AdjudValue
	GateNonce          AdjudValue
	GeneratedAt        AdjudValue
	AdjudicatorAgentID AdjudValue
	Catalog            AdjudValue
	Carried            AdjudCarried
	VerdictsKind       AdjudKind // AdjudList when the verdict has its list
	Verdicts           []AdjudVerdictRow

	Data []byte // the file's bytes
}

// AdjudVerdictParse reads a verdict's bytes. The error is ErrAdjudNotJSON for bytes that are not one JSON
// document, a file that holds two included, and ErrAdjudNotObject for a document that is not an object. Keys are
// matched exactly as spelled; of a key written twice the last counts.
func AdjudVerdictParse(data []byte) (AdjudVerdict, error) {
	f, err := adjudObject(data)
	if err != nil {
		return AdjudVerdict{}, err
	}
	v := AdjudVerdict{SchemaID: f.get("schema_id"), GateType: f.get("gate_type"), GateSeriesID: f.get("gate_series_id"),
		GateNonce: f.get("gate_nonce"), GeneratedAt: f.get("generated_at"),
		AdjudicatorAgentID: f.get("adjudicator_agent_id"), Catalog: f.get("catalog"), Data: data}

	carried := f.get("carried")
	v.Carried.Kind = carried.Kind
	if carried.Kind == AdjudObject {
		var m adjudFields
		if err := json.Unmarshal(carried.Raw, &m); err != nil {
			return AdjudVerdict{}, ErrAdjudNotJSON
		}
		v.Carried.Origins = map[string]AdjudValue{}
		for c := range m {
			v.Carried.Checks = append(v.Carried.Checks, c)
			v.Carried.Origins[c] = m.get(c)
		}
		AdjudSortIDs(v.Carried.Checks)
	}

	list := f.get("verdicts")
	v.VerdictsKind = list.Kind
	if list.Kind == AdjudList {
		var raws []json.RawMessage
		if err := json.Unmarshal(list.Raw, &raws); err != nil {
			return AdjudVerdict{}, ErrAdjudNotJSON
		}
		for _, raw := range raws {
			v.Verdicts = append(v.Verdicts, adjudVerdictRow(raw))
		}
	}
	return v, nil
}

func adjudVerdictRow(raw json.RawMessage) AdjudVerdictRow {
	r := AdjudVerdictRow{Raw: raw}
	f, err := adjudObject(raw)
	if err != nil {
		return r
	}
	r.IsObject = true
	r.CheckID, r.Verdict = f.get("check_id"), f.get("verdict")
	r.WaiverID, r.Evidence = f.get("waiver_id"), f.get("evidence")
	return r
}

// AdjudVerdictEncode is the verdict file's bytes, in the form the merge writes: two-space indents, the keys in
// a fixed order, everything outside printable ASCII escaped. The values written are the texts; a row's
// waiver id and the carried map are written only when they are there.
func AdjudVerdictEncode(v AdjudVerdict) []byte {
	var b strings.Builder
	pair := func(indent, key, text, tail string) {
		b.WriteString(indent + statefileQuote(key, true) + ": " + statefileQuote(text, true) + tail + "\n")
	}
	b.WriteString("{\n")
	pair("  ", "schema_id", v.SchemaID.Text, ",")
	pair("  ", "gate_type", v.GateType.Text, ",")
	pair("  ", "gate_series_id", v.GateSeriesID.Text, ",")
	pair("  ", "gate_nonce", v.GateNonce.Text, ",")
	pair("  ", "generated_at", v.GeneratedAt.Text, ",")
	pair("  ", "adjudicator_agent_id", v.AdjudicatorAgentID.Text, ",")
	pair("  ", "catalog", v.Catalog.Text, ",")
	comma := func(i, n int) string {
		if i < n-1 {
			return ","
		}
		return ""
	}
	after := ""
	if v.Carried.Kind == AdjudObject {
		after = ","
	}
	if len(v.Verdicts) == 0 {
		b.WriteString("  \"verdicts\": []" + after + "\n")
	} else {
		b.WriteString("  \"verdicts\": [\n")
		for i, r := range v.Verdicts {
			b.WriteString("    {\n")
			pair("      ", "check_id", r.CheckID.Text, ",")
			pair("      ", "verdict", r.Verdict.Text, ",")
			if r.WaiverID.Has() {
				pair("      ", "waiver_id", r.WaiverID.Text, ",")
			}
			pair("      ", "evidence", r.Evidence.Text, "")
			b.WriteString("    }" + comma(i, len(v.Verdicts)) + "\n")
		}
		b.WriteString("  ]" + after + "\n")
	}
	if v.Carried.Kind == AdjudObject {
		b.WriteString("  \"carried\": {\n")
		for i, c := range v.Carried.Checks {
			pair("    ", c, v.Carried.Origins[c].Text, comma(i, len(v.Carried.Checks)))
		}
		b.WriteString("  }\n")
	}
	b.WriteString("}\n")
	return []byte(b.String())
}

// AdjudSortIDs puts check ids in the order lists of them are given in: the shorter first, then byte order.
func AdjudSortIDs(ids []string) {
	sort.SliceStable(ids, func(i, j int) bool {
		a, b := len([]rune(ids[i])), len([]rune(ids[j]))
		if a != b {
			return a < b
		}
		return ids[i] < ids[j]
	})
}

// AdjudVerdictStem is a verdict file's name without its directory and its ending.
func AdjudVerdictStem(path string) string {
	name := path[strings.LastIndexByte(path, '/')+1:]
	for _, end := range []string{AdjudVerdictSuffix, adjudPlainSuffix} {
		if strings.HasSuffix(name, end) {
			return name[:len(name)-len(end)]
		}
	}
	return name
}
