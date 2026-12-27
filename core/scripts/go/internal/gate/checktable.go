package gate

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
)

const tableStep = "/steps/gate-validation.md"

// CheckTable is the verb: it holds the gate table to the project's own gate file, its extensions and overrides
// read in, and to the enforcement map beside it. Exit 0 when they agree, 1 with a finding for each place they
// do not, 2 when one of them cannot be read.
func CheckTable(w base.World, args []string) base.Result {
	if len(args) > 1 || len(args) == 1 && (args[0] == "" || args[0][0] == '-') {
		return base.Usage(w, CheckTableVerb)
	}
	named := ""
	if len(args) == 1 {
		p, err := base.PhysicalFile(w.FS, w.Cwd, args[0])
		if err != nil {
			return base.Refuse(w, "%s: %s does not resolve: %v", CheckTableVerb, base.ShownName(args[0]), err)
		}
		named = p
	}
	at := atRoot(w, w.Root)
	found, n, err := tableJudge(at, named, GateTable())
	if err != nil {
		return base.Refuse(w, "%s: %v", CheckTableVerb, err)
	}
	carry, err := checks.ManifestCarry(at, named, ManifestRows())
	if err != nil {
		return base.Refuse(w, "%s: %v", CheckTableVerb, err)
	}
	res := base.Result{Findings: append(found, carry...), Values: map[string]string{"examined": fmt.Sprint(n)}}
	if len(res.Findings) > 0 {
		res.Exit = 1
		return res
	}
	fmt.Fprintf(w.Stdout, "%s: PASS %d row(s) of %d gate(s) agree with the manifest and the enforcement map\n", CheckTableVerb, n, len(GateTable()))
	return res
}

// tableJudge holds each gate to the project's files. rows is how many rows were judged.
func tableJudge(w base.World, gateFile string, gates []GateRows) (found []base.Finding, rows int, err error) {
	var m checks.AdjudMap
	for i, g := range gates {
		plan, err := record.GateslicePlan(w, record.GatesliceRequest{Type: g.Type, Root: w.Root, File: gateFile})
		if err != nil {
			return nil, 0, err
		}
		if i == 0 {
			skill, ok := strings.CutSuffix(plan.File, tableStep)
			if !ok {
				return nil, 0, fmt.Errorf("%s is not <...>%s, so the map beside it cannot be found", base.ShownName(plan.File), tableStep)
			}
			if m, err = checks.AdjudReadMap(w, skill+"/enforcement-map.yaml"); err != nil {
				return nil, 0, err
			}
			if len(m.Checks) == 0 {
				return nil, 0, errors.New("the enforcement map lists no check")
			}
		}
		found, rows = append(found, tableFindings(g, plan.Required, m)...), rows+len(g.Rows)
	}
	return found, rows, nil
}
