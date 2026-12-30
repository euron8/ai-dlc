package checks

import (
	"fmt"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

// The words Values["outcome"] takes for the spawn-ledger rule.
const (
	SpawnOutcomePass      = "pass"
	SpawnOutcomeNoPin     = "no-pin-compared"    // every row passed and no row's role pins a model
	SpawnOutcomeFindings  = "findings"           // a violation nothing clears
	SpawnOutcomeRecorded  = "recorded"           // every violation is named by an OVERRIDDEN entry of the sprint
	SpawnOutcomePreLedger = "pre-ledger"         // the ledger holds no row of the sprint
	SpawnOutcomeNoRole    = "no-role-bound-rows" // no row of the sprint is bound to a role contract
)

// spawnInputs is everything the rule judges.
type spawnInputs struct {
	Sprint   int64
	Rows     []record.SpawnRow
	Stopped  []record.SpawnStoppedRow
	Probed   bool // a ledger of ended teammates was there
	Settings SpawnSettings
	Seats    []string
	Entries  *record.SuppressEntryDoc // nil when no escalation file was named
}

// spawnViolation is one violation that was counted.
type spawnViolation struct {
	Class, Text string
	Row         int    // its place in the rows
	Key         string // the word an entry names it by; "-" when it has none
	Header      string // the entry that names it; "-" when none does
}

// spawnReport is what the rule found.
type spawnReport struct {
	Total, InSprint, Checked                                int
	Unreadable, Uncited, Mismatch, Corrected, Unpinned      int
	Outscope, Suspect, Foreign                              int
	OutscopeRoles, ForeignRoles                             []string
	TierRows, TierOK, TierPending, TierRepinned, TierLegacy int
	EffortOK, EffortPending, EffortRefused, EffortMismatch  int
	EffortUndeclared                                        int
	ShardOK, ShardWarn, ShardPending, ShardViol, ShardCov   int
	Remediated, PendingRemedy                               int
	Notes                                                   []string
	Violations                                              []spawnViolation
}

func (r *spawnReport) note(format string, a ...any) {
	r.Notes = append(r.Notes, fmt.Sprintf(format, a...))
}

// outcome is the rule's answer in one word.
func (r *spawnReport) outcome() string {
	switch {
	case r.InSprint == 0:
		return SpawnOutcomePreLedger
	case len(r.Violations) > 0:
		for _, v := range r.Violations {
			if v.Header == "-" {
				return SpawnOutcomeFindings
			}
		}
		return SpawnOutcomeRecorded
	case r.Checked == 0:
		return SpawnOutcomeNoRole
	case r.Unpinned == r.Checked:
		return SpawnOutcomeNoPin
	}
	return SpawnOutcomePass
}

// spawnShown is a text as a message prints it.
func spawnShown(s string) string {
	if s == "" {
		return "<none>"
	}
	if spawnOdd(s) != "" {
		return strconv.Quote(s)
	}
	return s
}

func spawnAdd(list []string, v string) []string {
	if spawnHas(list, v) {
		return list
	}
	return append(list, v)
}

// spawnNameRole is the longest declared role a dispatch name is, or opens with before a hyphen.
func spawnNameRole(declared []string, name string) string {
	best := ""
	for _, role := range declared {
		if role != "" && len(role) > len(best) && (name == role || strings.HasPrefix(name, role+"-")) {
			best = role
		}
	}
	return best
}

// spawnSynthetic is the model a transcript records for a turn no model produced.
const spawnSynthetic = "<synthetic>"

// spawnTierMatches says whether a transcript's model is the one a pin names: it holds the key, or the model
// string the key resolved to, with or without that string's closing bracketed suffix.
func spawnTierMatches(observed, key, resolved string) bool {
	if SpawnMatchesPin(observed, key) || SpawnMatchesPin(observed, resolved) {
		return true
	}
	if i := strings.LastIndexByte(resolved, '['); i >= 0 && strings.HasSuffix(resolved, "]") {
		return SpawnMatchesPin(observed, resolved[:i])
	}
	return false
}

var (
	spawnPinnedEffort = regexp.MustCompile(`opus-4-7|opus-4-8|fable-5`)
	spawnVersionText  = regexp.MustCompile(`^([0-9]+(\.[0-9]+)*)?$`)
)

// spawnEffortEvidence says whether the effort a transcript recorded says what applied: on a model whose
// launch effort is fixed it does only from version 2.1.267 on. No version is no evidence there, and one that
// is not numbers between dots is an error.
func spawnEffortEvidence(model, version string) (bool, error) {
	if !spawnPinnedEffort.MatchString(model) {
		return true, nil
	}
	if !spawnVersionText.MatchString(version) {
		return false, checksErrorf("transcript_version %q is no version", version)
	}
	parts := strings.Split(version, ".")
	for i, floor := range []float64{2, 1, 267} {
		if version == "" || i >= len(parts) {
			return false, nil
		}
		if n, _ := strconv.ParseFloat(parts[i], 64); n != floor {
			return n > floor, nil
		}
	}
	return true, nil
}

// spawnJudge is the rule. An error means a row or the settings are in a shape nothing can be compared with.
func spawnJudge(in spawnInputs) (*spawnReport, error) {
	r := &spawnReport{Total: len(in.Rows)}
	if err := spawnCheckRows(in.Rows, in.Sprint); err != nil {
		return nil, err
	}
	last := map[string]record.SpawnStoppedRow{}
	for _, s := range in.Stopped {
		if s.ToolUseID != "" {
			last[s.ToolUseID] = s
		}
	}
	declared := in.Settings.Declared()
	shardable := append(SpawnShardRoles(), in.Seats...)
	rem := spawnRemedyJoin(in.Rows, in.Sprint, declared, shardable, spawnRan(in.Stopped))
	var later []spawnViolation // the shard arms are reported after the role arms
	for i, row := range in.Rows {
		if !spawnOfSprint(row.Fields, in.Sprint) {
			continue
		}
		r.InSprint++
		if !spawnGuard(row) {
			r.Foreign++
			r.ForeignRoles = spawnAdd(r.ForeignRoles, spawnShown(row.Role))
			continue
		}
		id := "tool_use_id " + spawnShown(row.ToolUseID)
		name := row.Name
		if name == "" {
			name = "<unnamed>"
		}
		later = append(later, r.shard(row, i, name, id, shardable, rem)...)
		if !SpawnRowInScope(declared, row.Role, row.RoleContractCited) {
			r.Outscope++
			r.OutscopeRoles = spawnAdd(r.OutscopeRoles, spawnShown(row.Role))
			if as := spawnNameRole(declared, name); as != "" {
				r.Suspect++
				r.note("NOTE: [%s] (%s) is out of scope with role %s, and its name is that of the declared role %s: if it was that role, it cited no role contract. Disposition it in the gate log.", name, id, spawnShown(row.Role), as)
			}
			continue
		}
		r.Checked++
		viol := func(class, format string, a ...any) {
			r.Violations = append(r.Violations, spawnViolation{Class: class, Row: i,
				Text: fmt.Sprintf("[%s] (%s) ", name, id) + fmt.Sprintf(format, a...)})
		}
		if string(row.Fields["role_file_readable"]) == "false" {
			r.Unreadable++
			viol(SpawnClassUnread, "role %s resolved to no readable role file: the teammate ran with no contract", spawnShown(row.Role))
		}
		if !row.RoleContractCited && !rem.cleared(SpawnClassCite, i) {
			r.Uncited++
			viol(SpawnClassCite, "role %s: the role-contract line was in neither the prompt nor the definition. %s", row.Role, spawnRemedyLine(row, "a brief that carries the line"))
		}
		if err := r.tier(in, row, name, last, viol); err != nil {
			return nil, checksErrorf("line %d cannot be judged: %v", row.Line, err)
		}
		if err := r.effort(row, name, last, viol); err != nil {
			return nil, checksErrorf("line %d cannot be judged: %v", row.Line, err)
		}
	}
	r.Violations = append(r.Violations, later...)
	r.remedies(in.Rows, rem)
	for i := range r.Violations {
		r.Violations[i].Key, r.Violations[i].Header = "-", "-"
	}
	spawnNameViolations(in, r.Violations)
	return r, nil
}

// spawnRemedyLine says how a violation is cleared without the operator.
func spawnRemedyLine(row record.SpawnRow, how string) string {
	target := row.ToolUseID
	if target == "" {
		target = spawnShown(row.Name) + " (it has no tool_use_id: the name serves only when one violating row has it)"
	}
	return fmt.Sprintf("Repair: dispatch the role again with %s and the line 'remediates: %s', and run this again once it has ended; otherwise only the escalation entry clears it", how, target)
}

// tier compares the model a teammate ran on with its role's pin: the pin in force at its dispatch when the row
// recorded one, a null one included, and today's when the row has no such field.
func (r *spawnReport) tier(in spawnInputs, row record.SpawnRow, name string, last map[string]record.SpawnStoppedRow, viol func(class, format string, a ...any)) error {
	now, err := SpawnPinKey(in.Settings, row.Role)
	if err != nil {
		return err
	}
	pin := now
	if row.Has("tier_pinned") {
		r.TierRows++
		pin = row.TierPinned
		if now != pin {
			r.TierRepinned++
			r.note("NOTE: [%s] was dispatched with role %s pinned to %s; the settings pin %s now. It is judged by the pin at its dispatch.", name, row.Role, spawnShown(pin), spawnShown(now))
		}
	} else {
		r.TierLegacy++
	}
	if pin == "" {
		r.Unpinned++
		return nil
	}
	if !row.Has("tier_pinned") && !SpawnMatchesPin(row.ModelBound, pin) {
		r.Mismatch++
		viol(SpawnClassTier, "role %s is pinned to %s and the teammate was bound to model %s", row.Role, pin, spawnShown(row.ModelBound))
		return nil
	}
	if row.ModelRequested != "" && !SpawnMatchesPin(row.ModelRequested, pin) {
		r.Corrected++
		r.note("NOTE: [%s] asked for model %s against the pin %s; the dispatch guard bound %s. Recorded, not a failure.", name, row.ModelRequested, pin, spawnShown(row.ModelBound))
	}
	if !row.Has("tier_pinned") {
		return nil
	}
	ended, joined := last[row.ToolUseID]
	observed := ""
	if joined && row.ToolUseID != "" {
		if observed, err = spawnJSONText(ended.Fields["model"]); err != nil {
			return checksErrorf("its ended-teammate row: model %v", err)
		}
	}
	if observed == "" || observed == spawnSynthetic {
		r.TierPending++
		return nil
	}
	resolved := row.ModelPinned
	if resolved == "" && !SpawnMatchesPin(observed, pin) {
		if resolved, err = in.Settings.Model(pin); err != nil {
			return err
		}
	}
	if spawnTierMatches(observed, pin, resolved) {
		r.TierOK++
		return nil
	}
	r.Mismatch++
	viol(SpawnClassTier, "role %s was pinned to %s at dispatch and the teammate's own transcript records model %s", row.Role, pin, observed)
	return nil
}

// effort compares the effort a dispatch bound with the one the teammate's own transcript recorded.
func (r *spawnReport) effort(row record.SpawnRow, name string, last map[string]record.SpawnStoppedRow, viol func(class, format string, a ...any)) error {
	if row.EffortBound == "" || !row.DefinitionBound {
		r.EffortUndeclared++
		return nil
	}
	if !spawnHas(record.EffortLevels(), row.EffortBound) {
		return checksErrorf("effort_bound %s is no effort level", row.EffortBound)
	}
	ended, joined := last[row.ToolUseID]
	if !joined || row.ToolUseID == "" {
		r.EffortPending++
		return nil
	}
	var err error
	got := map[string]string{}
	for _, k := range []string{"model", "effort", "transcript_version"} {
		if got[k], err = spawnJSONText(ended.Fields[k]); err != nil {
			return checksErrorf("its ended-teammate row: %s %v", k, err)
		}
	}
	evidence, err := spawnEffortEvidence(got["model"], got["transcript_version"])
	if err != nil {
		return checksErrorf("its ended-teammate row: %v", err)
	}
	switch {
	case !evidence:
		r.EffortRefused++
		r.note("PENDING: [%s] ran on %s under transcript version %s, below 2.1.267: the effort recorded there is no evidence. Not scored, and not a pass.", name, got["model"], spawnShown(got["transcript_version"]))
	case got["effort"] == "":
		r.EffortPending++
	case got["effort"] == row.EffortBound:
		r.EffortOK++
	default:
		r.EffortMismatch++
		viol(SpawnClassEffort, "its definition bound effort %s and the teammate's own transcript records %s: re-render the definition of role %s, and dispatch it without a name", row.EffortBound, got["effort"], row.Role)
	}
	return nil
}

// shard judges a row's shard value. It is asked of every row the guard wrote, whether or not a role contract
// binds it.
func (r *spawnReport) shard(row record.SpawnRow, i int, name, id string, shardable []string, rem spawnRemedies) []spawnViolation {
	if row.Role == "" {
		by := row.ParentAgentID
		if by == "" {
			by = "the lead"
		}
		r.note("NOTE: [%s] was dispatched with no role by %s; no shard line is owed.", name, spawnShown(by))
		return nil
	}
	if !spawnHas(shardable, row.Role) {
		return nil
	}
	of := func(class, format string, a ...any) []spawnViolation {
		if rem.cleared(class, i) {
			return nil
		}
		if class == SpawnClassShard {
			r.ShardViol++
		} else {
			r.ShardCov++
		}
		return []spawnViolation{{Class: class, Row: i, Text: fmt.Sprintf("[%s] (%s) role %s ", name, id, row.Role) + fmt.Sprintf(format, a...)}}
	}
	missing := SpawnCoverMissing(row.Shard)
	switch {
	case !row.Has("shard"):
		r.ShardPending++
	case row.Shard == "":
		r.ShardWarn++
		r.note("WARN: [%s] (%s) role %s owes a shard line and its brief carried none that parses: one agent per independent part, `shard: 1/1 <key>` for one part, or `shard: none (<1-4>)` naming the serial exception. Not a failure.", name, id, row.Role)
	case row.Shard == spawnInvalidShard:
		return of(SpawnClassShard, "declared a serial exception that is not one of the four (data-dependency, pass-repair-pass, authoring-chain, serial-document): %s. %s", spawnShown(row.ShardRaw), spawnRemedyLine(row, "a real `shard: <i>/<N> <key>` line"))
	case missing != "":
		return of(SpawnClassCover, "is the one cross reviewer of its dispatch and its brief `shard: %s` leaves out part(s) %s. %s", row.Shard, missing, spawnRemedyLine(row, "a `shard: cross/<K> g1/1 <ordinals>` line that names every ordinal"))
	default:
		r.ShardOK++
	}
	return nil
}

// remedies reports what the remedy join decided.
func (r *spawnReport) remedies(rows []record.SpawnRow, rem spawnRemedies) {
	for _, d := range rem.Done {
		r.Remediated++
		r.note("REMEDIATED: %s by %s (%s)", spawnShown(d.Key), rows[d.R].ToolUseID, d.Class)
	}
	for _, p := range rem.Pending {
		r.PendingRemedy++
		r.note("PENDING-REMEDY: [%s] (tool_use_id %s) names %s and is not among the ended teammates: it clears nothing yet", spawnShown(rows[p.R].Name), rows[p.R].ToolUseID, spawnShown(p.Key))
	}
	for _, f := range rem.Refused {
		r.note("WARN: [%s] (tool_use_id %s) names a remedy target and clears nothing: %s", spawnShown(rows[f.R].Name), spawnShown(rows[f.R].ToolUseID), f.Reason)
	}
}

// spawnNameText is a row's name as it was written, whatever kind of value it is.
func spawnNameText(r record.SpawnRow) string {
	if r.Name != "" {
		return r.Name
	}
	return string(r.Fields["name"])
}

// SpawnNameTells gives, for the rows of a ledger, whether a row can be named by its name: it has one that is not its role,
// and no other row of the sprint has the same.
func SpawnNameTells(rows []record.SpawnRow, sprint int64) func(record.SpawnRow) bool {
	names := map[string]int{}
	for _, r := range rows {
		if spawnOfSprint(r.Fields, sprint) {
			names[spawnNameText(r)]++
		}
	}
	return func(r record.SpawnRow) bool {
		return r.Name != "" && r.Name != "<unnamed>" && !spawnSameWord(r.Name, r.Role) && names[r.Name] == 1
	}
}

// spawnNameViolations gives each violation the words it can be named by (its tool use id; the ids of the
// agents that ran under it; its name, when that is not its role and no other row of the sprint has it) and
// looks for the first of them that an OVERRIDDEN entry of the sprint names.
func spawnNameViolations(in spawnInputs, all []spawnViolation) {
	if len(all) == 0 {
		return
	}
	tells := SpawnNameTells(in.Rows, in.Sprint)
	agents := map[string][]string{}
	for _, s := range in.Stopped {
		if s.ToolUseID != "" && s.AgentID != "" && spawnOfSprint(s.Fields, in.Sprint) {
			agents[s.ToolUseID] = append(agents[s.ToolUseID], s.AgentID)
		}
	}
	var named map[string]string
	if in.Entries != nil {
		named = spawnNamed(*in.Entries, in.Sprint)
	}
	for i := range all {
		row := in.Rows[all[i].Row]
		var keys []string
		if row.ToolUseID != "" {
			keys = append(append(keys, row.ToolUseID), agents[row.ToolUseID]...)
		}
		if tells(row) {
			keys = append(keys, row.Name)
		}
		if len(keys) > 0 {
			all[i].Key = keys[0]
		}
		for _, k := range keys {
			if header, ok := named[k]; ok {
				all[i].Key, all[i].Header = k, header
				break
			}
		}
	}
}

const spawnOverridden = "OVERRIDDEN"

// SpawnWaives says whether an entry, read under SuppressGroupLineStart, can waive a row of the spawn ledger: its status is
// OVERRIDDEN, no line of it gives two statuses, and its heading holds no tab.
func SpawnWaives(e record.SuppressEntry) bool {
	return e.Status == spawnOverridden && !strings.Contains(e.Key, "\t") && !EscTwoStatuses(e.Body)
}

// spawnNamed is every word of every OVERRIDDEN entry of the sprint, with the heading of the first entry that
// holds it. A word is a run of letters, digits, `_`, `.` and `-`, its closing dots off.
func spawnNamed(d record.SuppressEntryDoc, sprint int64) map[string]string {
	ours := regexp.MustCompile(`[Ss]` + strconv.FormatInt(sprint, 10) + `([^0-9]|$)`)
	named := map[string]string{}
	for _, e := range d.Group(record.SuppressGroupLineStart) {
		if !SpawnWaives(e) || !ours.MatchString(e.Header) {
			continue
		}
		for _, word := range SpawnWords(e.Header + "\n" + strings.Join(e.Body, "\n")) {
			if _, seen := named[word]; !seen {
				named[word] = e.Key
			}
		}
	}
	return named
}

// EscTwoStatuses says whether a line that opens with the status label holds the label again: such a line
// gives two statuses, and its entry waives nothing.
func EscTwoStatuses(body []string) bool {
	labels := []string{"**S" + "tatus:**", "**s" + "tatus:**"}
	for _, line := range body {
		n := 0
		for _, l := range labels {
			n += strings.Count(line, l)
		}
		if n > 1 && (strings.HasPrefix(line, labels[0]) || strings.HasPrefix(line, labels[1])) {
			return true
		}
	}
	return false
}

func spawnWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '.' || c == '-'
}

// SpawnWords is every word of a text, in order: a run of letters, digits, `_`, `.` and `-`, its closing dots off.
func SpawnWords(text string) []string {
	var out []string
	for i := 0; i < len(text); {
		if !spawnWordByte(text[i]) {
			i++
			continue
		}
		j := i
		for j < len(text) && spawnWordByte(text[j]) {
			j++
		}
		if word := strings.TrimRight(text[i:j], "."); word != "" {
			out = append(out, word)
		}
		i = j
	}
	return out
}
