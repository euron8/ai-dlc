package checks

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ManifestRow is one row of the gate table: which gate it belongs to, the gate type that gate declares, the
// check it names and how that check is judged.
type ManifestRow struct {
	Gate     string // the gate's id; it equals GateType for a gate that holds the type's whole set
	GateType string
	ID       string
	Kind     string // script, rule, multi, judgment or lead
	Line     int
}

// ManifestCarryInput is what a carry declaration is judged from.
type ManifestCarryInput struct {
	Rows     []ManifestRow // the gate table; without a row there is no gate to carry at, which is an error
	Map      AdjudMap
	Roots    []byte // extensions/gate-read-roots.json; nil when the project has none
	GateText string // the gate file, every line end a newline
	// Plan is the gate file's read plan for a gate type, less the checks named done.
	Plan func(gateType string, done []string) (record.GateslicePlanResult, error)
}

var errManifestNoRows = errors.New("the gate table holds no row, so there is nothing to compare")

var manifestCarryTypes = []string{"planning", "story", "sprint-review"}

const (
	manifestRootsName = "extensions/gate-read-roots.json"
	manifestMapName   = "enforcement-map.yaml"
)

// ManifestCarryFindings judges every carry_by_gate: declaration of the map and the read roots it is judged
// over (GM4). A check carries only at planning, story and sprint-review, only where its class is llm, never as
// Check 3 or 3a, and never when its own text names a file the gate itself writes (carry_exclude).
func ManifestCarryFindings(in ManifestCarryInput) ([]base.Finding, error) {
	switch {
	case len(in.Rows) == 0:
		return nil, errManifestNoRows
	case len(in.Map.Checks) == 0:
		return nil, errors.New("the enforcement map lists no check")
	case in.Plan == nil:
		return nil, errors.New("there is no read plan to find a check's text with")
	}
	var out []base.Finding
	find := func(path string, line int, format string, a ...any) {
		out = append(out, base.Finding{Rule: ManifestRuleGM4, Path: path, Line: line, Text: fmt.Sprintf(format, a...)})
	}
	mapPath := in.Map.Path
	if mapPath == "" {
		mapPath = manifestMapName
	}

	roots := map[string][]string{}
	if n, ok := in.Map.Top["read_roots"]; ok {
		if n.Kind != AdjudMapMap {
			return nil, adjudMapErr(n.Line, "read_roots is a %s, not a map", n.Kind)
		}
		r := &adjudMapRow{fields: n.Map}
		for _, gateType := range n.Keys {
			roots[gateType] = r.texts(gateType)
		}
		if r.err != nil {
			return nil, r.err
		}
	}
	if in.Roots != nil {
		own, ok := manifestReadRoots(in.Roots)
		if !ok {
			find(manifestRootsName, 0, "it is not an object of string lists keyed by gate type")
		}
		for gateType, list := range own {
			roots[gateType] = list
		}
	}
	for _, gateType := range manifestSorted(roots) {
		if !slices.Contains(manifestCarryTypes, gateType) {
			find(mapPath, 0, "read_roots names %s; only planning, story and sprint-review carry", gateType)
		}
		if len(roots[gateType]) == 0 {
			find(mapPath, 0, "read_roots lists no root for %s", gateType)
		}
		for _, root := range roots[gateType] {
			rest := strings.ReplaceAll(root, "{sprint}", "")
			if strings.HasPrefix(root, "/") || slices.Contains(strings.Split(root, "/"), "..") || strings.ContainsAny(rest, "{}") {
				find(mapPath, 0, "the read_roots root %q for %s is not a path from the project root with only {sprint} as a token", root, gateType)
			} else if strings.Contains(strings.TrimSuffix(root, "/**"), "**") {
				find(mapPath, 0, "the read_roots root %q for %s uses ** other than as a last /**", root, gateType)
			}
		}
	}

	tokens := map[string]string{}
	var order []string
	for _, member := range in.Map.CarryExclude {
		token := manifestExcludeToken(member)
		if token == "" {
			find(mapPath, in.Map.Top["carry_exclude"].Line, "the carry_exclude member %q has no literal name to search a check's text for", member)
			continue
		}
		if _, has := tokens[token]; !has {
			tokens[token], order = member, append(order, token)
		}
	}

	rows := map[string]AdjudMapCheck{}
	for _, c := range in.Map.Checks {
		rows[c.ID] = c
	}
	for _, u := range in.Map.NonCatalogUnits {
		f := &adjudMapRow{fields: u.Fields}
		rows[u.ID] = AdjudMapCheck{ID: u.ID, Line: u.Line, Adjudication: u.Adjudication, Fields: u.Fields,
			AdjudicationByGate: f.textMap("adjudication_by_gate"), Carry: f.text("carry"), CarryByGate: f.texts("carry_by_gate")}
		if f.err != nil {
			return nil, f.err
		}
	}
	for _, id := range manifestSorted(rows) {
		c := rows[id]
		if _, declares := c.Fields["carry_by_gate"]; !declares {
			continue
		}
		if id == "3" || id == "3a" {
			find(mapPath, c.Line, "check %s declares carry_by_gate; it is never carried", id)
		}
		if c.Carry == "never" {
			find(mapPath, c.Line, "check %s is marked `carry: never` and declares carry_by_gate", id)
		}
		if len(c.CarryByGate) == 0 {
			find(mapPath, c.Line, "check %s: carry_by_gate names no gate type", id)
			continue
		}
		for _, gateType := range c.CarryByGate {
			class := c.AdjudicationByGate[gateType]
			if class == "" {
				class = c.Adjudication
			}
			if class != "llm" {
				find(mapPath, c.Line, "check %s: carry_by_gate names %s, where its class is %q, not llm", id, gateType, class)
			}
			if !slices.Contains(manifestCarryTypes, gateType) {
				find(mapPath, c.Line, "check %s: carry_by_gate names %s; only planning, story and sprint-review carry", id, gateType)
			}
		}
		text, err := manifestCheckText(in, c.CarryByGate[0], id)
		if err != nil {
			find(mapPath, c.Line, "check %s: its text in the gate file cannot be located at %s: %v", id, c.CarryByGate[0], err)
			continue
		}
		for _, token := range order {
			if strings.Contains(text, token) {
				find(mapPath, c.Line, "check %s declares carry_by_gate and its text names %s (carry_exclude %s)", id, token, tokens[token])
				break
			}
		}
	}
	return out, nil
}

// manifestReadRoots reads the project's own read roots: an object of lists of text, none of it empty text.
func manifestReadRoots(data []byte) (map[string][]string, bool) {
	var raw any
	if json.Unmarshal([]byte(manifestText(data)), &raw) != nil {
		return nil, false
	}
	object, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}
	out := map[string][]string{}
	for gateType, v := range object {
		list, ok := v.([]any)
		if !ok {
			return nil, false
		}
		out[gateType] = []string{}
		for _, item := range list {
			s, ok := item.(string)
			if !ok || s == "" {
				return nil, false
			}
			out[gateType] = append(out[gateType], s)
		}
	}
	return out, true
}

// manifestExcludeToken is what a check's text would spell of a carry_exclude member: the longest run of its
// file name, less the last extension, that holds no pattern character; for a `/**` member its last directory's
// name and a slash. "" when there is no such run.
func manifestExcludeToken(member string) string {
	dir, tree := strings.CutSuffix(member, "/**")
	if tree {
		dir = strings.TrimRight(dir, "/")
	}
	stem := dir[strings.LastIndexByte(dir, '/')+1:]
	if i := strings.LastIndexByte(stem, '.'); !tree && i >= 0 && strings.Trim(stem[:i], ".") != "" {
		stem = stem[:i]
	}
	best, run := "", ""
	end := func() {
		if utf8.RuneCountInString(run) > utf8.RuneCountInString(best) {
			best = run
		}
		run = ""
	}
	for i := 0; i < len(stem); i++ {
		switch stem[i] {
		case '[':
			end()
			if n := strings.IndexByte(stem[i:], ']'); n >= 0 {
				i += n
			} else {
				i = len(stem)
			}
		case '*', '?':
			end()
		default:
			run += stem[i : i+1]
		}
	}
	end()
	if tree && best != "" {
		best += "/"
	}
	return best
}

// manifestCheckText is one check's own lines of the gate file: those the read plan gives for it alone, less
// those the plan gives for no check.
func manifestCheckText(in ManifestCarryInput, gateType, id string) (string, error) {
	whole, err := in.Plan(gateType, nil)
	if err != nil {
		return "", err
	}
	others := slices.DeleteFunc(slices.Clone(whole.Required), func(c string) bool { return c == id })
	one, err := in.Plan(gateType, others)
	if err != nil {
		return "", err
	}
	bare, err := in.Plan(gateType, whole.Required)
	if err != nil {
		return "", err
	}
	preamble := map[int]bool{}
	for _, r := range bare.Reads {
		for n := r.Offset; n < r.Offset+r.Limit; n++ {
			preamble[n] = true
		}
	}
	lines := strings.Split(in.GateText, "\n")
	var own []string
	for _, r := range one.Reads {
		if !slices.Contains(r.Checks, id) {
			continue
		}
		for n := max(r.Offset, 1); n < r.Offset+r.Limit && n <= len(lines); n++ {
			if !preamble[n] {
				own = append(own, lines[n-1])
			}
		}
	}
	if len(own) == 0 {
		return "", errors.New("the read plan gives it no line")
	}
	return strings.Join(own, "\n"), nil
}

const (
	manifestState   = "_bmad-" + "output/"
	manifestBuilt   = manifestState + "implementation-" + "artifacts/"
	manifestPlanned = manifestState + "planning-" + "artifacts/"
)

// The transient paths carry_exclude leaves out and the members that are no transient path, each with its
// reason. One that names no difference is itself a finding, so neither list outlives its cause.
var (
	manifestNotExcluded = map[string]string{
		manifestState + "retro-artifacts/**": "the retro step writes these files, so a change to one changes what a check judges",
	}
	manifestNotTransient = map[string]string{
		manifestState + "gate-adjudication/**":     "durable: the verdicts the gate itself writes",
		manifestBuilt + "gate-log.md":              "durable: the gate appends its own result",
		manifestBuilt + "gate-metrics.jsonl":       "durable: the gate appends its own metrics",
		manifestBuilt + "sprint-status.yaml":       "durable: the pipeline's own status record moves between passes",
		manifestState + "pipeline-snapshot.md":     "durable: the session's own position record moves at every step",
		manifestPlanned + ".artifact-writes.jsonl": "durable: a hook appends a row for each artifact written",
		manifestPlanned + "sprint-status.yaml":     "durable: the pipeline's own status record moves between passes",
		manifestState + "spawn-ledger.jsonl":       "durable: a hook appends a row for each dispatch",
		manifestState + "step-changes.jsonl":       "durable: the snapshot writer appends a row for each step change",
		manifestState + "subagent-context.jsonl":   "durable: a hook appends a row for each teammate's stop",
	}
)

// ManifestCarryBind holds the map's carry_exclude to the transient paths of the state-path schema, both ways,
// less the exceptions above. schema is that file's bytes and path its name in the findings. A table with no
// row is an error.
func ManifestCarryBind(rows []ManifestRow, carryExclude []string, path string, schema []byte) ([]base.Finding, error) {
	if len(rows) == 0 {
		return nil, errManifestNoRows
	}
	var out []base.Finding
	find := func(format string, a ...any) {
		out = append(out, base.Finding{Rule: ManifestRuleCarryBind, Path: path, Text: fmt.Sprintf(format, a...)})
	}
	var doc map[string]json.RawMessage
	var entries []map[string]any
	bad := json.Unmarshal([]byte(manifestText(schema)), &doc) != nil || json.Unmarshal(doc["paths"], &entries) != nil
	patterns, transient := map[string]bool{}, 0
	for _, e := range entries {
		if e == nil {
			bad = true
		}
		if is, _ := e["transient"].(bool); !is {
			continue
		}
		transient++
		pattern, _ := e["ignore"].(string)
		switch {
		case pattern == "":
			find("the transient path %v declares no ignore pattern", e["name"])
		case strings.HasSuffix(pattern, "/"):
			patterns[pattern+"**"] = true
		default:
			patterns[pattern] = true
		}
	}
	if bad || transient == 0 {
		return []base.Finding{{Rule: ManifestRuleCarryBind, Path: path, Text: "it does not parse as a path schema with a transient entry"}}, nil
	}
	members := map[string]bool{}
	for _, m := range carryExclude {
		members[m] = true
	}
	for _, p := range manifestSorted(patterns) {
		if _, excepted := manifestNotExcluded[p]; !members[p] && !excepted {
			find("the transient path %s is not a carry_exclude member", p)
		}
	}
	for _, m := range manifestSorted(members) {
		if _, excepted := manifestNotTransient[m]; !patterns[m] && !excepted {
			find("the carry_exclude member %s is no transient path", m)
		}
	}
	for _, p := range manifestSorted(manifestNotExcluded) {
		if !patterns[p] || members[p] {
			find("the exception %s (transient, not a member) names no difference", p)
		}
	}
	for _, m := range manifestSorted(manifestNotTransient) {
		if !members[m] || patterns[m] {
			find("the exception %s (a member, not transient) names no difference", m)
		}
	}
	return out, nil
}
