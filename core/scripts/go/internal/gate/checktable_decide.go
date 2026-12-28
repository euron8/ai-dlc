package gate

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// CheckTableRule is the rule of a finding on the gate table: the code of clause LC-E21 of the layer contract.
const CheckTableRule = "GM3"

// tableClass is a check of the enforcement map as the gate table is held to it.
type tableClass struct {
	Class     string // who judges it at the gate type
	GateTypes []string
	Unit      bool // it has no text in the gate file
	Line      int
}

// tableKinds is the kinds of row that may answer a check of each class.
var tableKinds = map[string][]string{
	"llm":     {KindJudgment},
	"script":  {KindScript, KindMulti},
	"project": {KindScript, KindMulti},
	"lead":    {KindLead},
}

// tableClasses is the map's checks and units by id, with the class each has at one gate type.
func tableClasses(m checks.AdjudMap, gateType string) map[string]tableClass {
	out := map[string]tableClass{}
	for _, c := range m.Checks {
		class := c.Adjudication
		if by := c.AdjudicationByGate[gateType]; by != "" {
			class = by
		}
		out[c.ID] = tableClass{Class: class, GateTypes: c.GateTypes, Line: c.Line}
	}
	for _, u := range m.NonCatalogUnits {
		out[u.ID] = tableClass{Class: u.Adjudication, GateTypes: u.GateTypes, Unit: true, Line: u.Line}
	}
	return out
}

// tableFindings is where one gate's rows disagree with the checks the project's manifest names at its gate
// type, and with the enforcement map: a check with no row, a row that is no check of the gate type, a row the
// map does not know, and a row whose kind cannot answer the check's class.
func tableFindings(g GateRows, required []string, m checks.AdjudMap) (out []base.Finding) {
	find := func(line int, format string, a ...any) {
		out = append(out, base.Finding{Rule: CheckTableRule, Path: m.Path, Line: line, Text: "gate " + g.ID + ": " + fmt.Sprintf(format, a...)})
	}
	class, have := tableClasses(m, g.Type), map[string]bool{}
	for _, r := range g.Rows {
		have[r.ID] = true
	}
	if g.ID == g.Type {
		for _, id := range required {
			if !have[id] {
				find(class[id].Line, "check %s of the manifest has no row", id)
			}
		}
		for _, u := range m.NonCatalogUnits {
			if contains(u.GateTypes, g.Type) && !have[u.ID] && !contains(required, u.ID) {
				find(u.Line, "unit %s names gate type %s and has no row", u.ID, g.Type)
			}
		}
	}
	for _, r := range g.Rows {
		c, known := class[r.ID]
		if !contains(required, r.ID) && !(c.Unit && contains(c.GateTypes, g.Type)) {
			find(c.Line, "row %s is no check the manifest names at %s", r.ID, g.Type)
		}
		if !known {
			find(0, "row %s is not in the enforcement map", r.ID)
		} else if want := tableKinds[c.Class]; !contains(want, r.Kind) {
			find(c.Line, "row %s is of kind %s and its class at %s is %q, which takes %s", r.ID, r.Kind, g.Type, c.Class, tableTakes(want))
		}
	}
	return out
}

// tableTakes is the kinds of row a class takes, in words.
func tableTakes(kinds []string) string {
	if len(kinds) == 0 {
		return "no row"
	}
	return strings.Join(kinds, " or ")
}
