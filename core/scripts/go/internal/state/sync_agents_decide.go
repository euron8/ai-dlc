package state

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"ai-dlc/internal/record"
)

// SyncAgentsMarker is the text every generated agent definition carries: what a reader looks for to tell
// a generated definition from one a person wrote.
const SyncAgentsMarker = "AI/DLC GENERATED:"

// SyncAgentsPrefix is what the marker line of a generated agent definition starts with in every release so far. The
// text after it is each release's own.
const SyncAgentsPrefix = "<!-- " + SyncAgentsMarker + " rendered by scripts/ai-dlc/"

// SyncRoleContractEnd is the line that closes a role contract embedded in an agent definition.
const SyncRoleContractEnd = "<!-- ROLE-CONTRACT END -->"

// SyncRoleContractBegin is the line that opens the copy of a role's contract embedded in an agent definition.
func SyncRoleContractBegin(role string) string {
	return "<!-- ROLE-CONTRACT BEGIN .claude/team-roles/" + role + ".md -->"
}

// SyncRoleContractLine is the first body line of a role's agent definition.
func SyncRoleContractLine(role string) string {
	return "Your operating contract is `.claude/team-roles/" + role + ".md`. Read it and follow it as your"
}

// The body lines that depend on a role file being there: the first two are alternatives (a role file,
// none), the third introduces the base contract.
const (
	syncAgentsEmbedLine = "contract: its text follows below, between the ROLE-CONTRACT BEGIN and END markers, so you hold it without a Read. If your brief tells you to Read that file, Read that file in consecutive `offset`/`limit` chunks of at most 16 KB through its last line (when a chunk is refused for size, halve its limit): the file is then newer than the copy below. Read an appendix only when a pointer in the contract tells you to."
	syncAgentsReadLine  = "FIRST action before any other work, reading it with native Read in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`."
	syncAgentsBaseLine  = "The next region is a copy of the base contract. Use it only as the contract above says."
	syncAgentsTailOne   = "Never create documentation or report files unless your brief names the path; return findings"
	syncAgentsTailTwo   = "as text. Do not re-delegate your assignment to another agent."
	syncAgentsTailThree = "A path the write-protect hook protects is read with the native Read tool, never with a context-mode tool (ctx_*): the hook denies those calls."
)

// syncAgentsRoleName reports whether a name is a role name: a lower-case ASCII letter, then lower-case
// ASCII letters and hyphens. A role name becomes a file name, so nothing else is one.
func syncAgentsRoleName(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; (c < 'a' || c > 'z') && c != '-' {
			return false
		}
	}
	return true
}

// syncAgentsEffort reports whether a value is one of the effort levels.
func syncAgentsEffort(s string) bool {
	for _, l := range record.EffortLevels() {
		if s == l {
			return true
		}
	}
	return false
}

// syncAgentsTool reports whether a value is one tool name: an ASCII letter, then ASCII letters, digits,
// "_", "*" and "-".
func syncAgentsTool(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
		if letter || (i > 0 && ((c >= '0' && c <= '9') || c == '_' || c == '*' || c == '-')) {
			continue
		}
		return false
	}
	return true
}

// syncAgentsTools reports whether a value is one or more tool names joined by exactly ", ".
func syncAgentsTools(s string) bool {
	for _, name := range strings.Split(s, ", ") {
		if !syncAgentsTool(name) {
			return false
		}
	}
	return true
}

// syncAgentsRole is one declared role and what its definition is rendered from.
type syncAgentsRole struct {
	Name   string
	Model  string // the settings key of its model; "" when the role renders no definition
	Effort string // "" for none
	Omit   bool   // the definition says to leave the project rulebook out
	Tools  string // "" for none
	Why    string // why the role renders no definition; "" when it renders one
}

// syncAgentsPlan is every declared role in name order, and what was left out of a definition or of the
// set, each as "<role>(<value>)".
type syncAgentsPlan struct {
	Roles      []syncAgentsRole
	NoModel    int
	BadNames   []string
	BadPinned  []string // keys outside the role-name grammar that pin a model: no definition can ever stand for one
	BadEffort  []string
	BadOmit    []string
	BadTools   []string
	Unresolved []string
}

// errSyncAgentsNone: the settings pin no roles.
var errSyncAgentsNone = errors.New("the settings declare no aiDlcRoles")

const (
	syncAgentsWhyName    = "name outside the role-name grammar"
	syncAgentsWhyNoModel = "no model"
)

// syncAgentsShow is a settings value as a report names it.
func syncAgentsShow(v syncJSON) string {
	switch v.Kind {
	case syncJSONString, syncJSONNumber:
		return v.Text
	case syncJSONTrue:
		return "true"
	case syncJSONFalse:
		return "false"
	case syncJSONNull:
		return "null"
	}
	return "(" + v.kindName() + ")"
}

// syncAgentsControl reports whether a string holds a control character.
func syncAgentsControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// syncAgentsModelKey is the key a role's model value names in aiDlcModels. none: the role sets no model.
// bad: the value names no key a definition can carry.
func syncAgentsModelKey(v syncJSON, has bool) (key string, none, bad bool) {
	if !has {
		return "", true, false
	}
	switch v.Kind {
	case syncJSONNull, syncJSONFalse:
		return "", true, false
	case syncJSONTrue:
		return "true", false, false
	case syncJSONString:
		if v.Text == "" {
			return "", true, false
		}
		return v.Text, false, syncAgentsControl(v.Text)
	case syncJSONNumber:
		return v.Text, false, !syncJSONPlainInt(v.Text) || len(v.Text) > 15
	}
	return syncAgentsShow(v), false, true
}

// syncAgentsResolves reports whether aiDlcModels gives the key a model: a value that is there and is not
// null, false or a string with nothing in it.
func syncAgentsResolves(models syncJSON, key string) bool {
	v, ok := models.get(key)
	if !ok {
		return false
	}
	switch v.Kind {
	case syncJSONNull, syncJSONFalse:
		return false
	case syncJSONString:
		s := v.Text
		if z := strings.IndexByte(s, 0); z >= 0 {
			s = s[:z]
		}
		return strings.TrimRight(s, "\n") != ""
	}
	return true
}

// syncAgentsPlanOf reads the settings. errSyncAgentsNone: they pin no roles. Any other error: they cannot
// be read as settings, and nothing is known about any role.
func syncAgentsPlanOf(settings []byte) (syncAgentsPlan, error) {
	top, err := syncJSONParse(settings)
	if err != nil {
		return syncAgentsPlan{}, fmt.Errorf("not parseable JSON: %v", err)
	}
	if top.Kind != syncJSONObject {
		return syncAgentsPlan{}, fmt.Errorf("not a JSON object but a %s", top.kindName())
	}
	roles, has := top.get("aiDlcRoles")
	if !has {
		return syncAgentsPlan{}, errSyncAgentsNone
	}
	if roles.Kind != syncJSONObject {
		return syncAgentsPlan{}, fmt.Errorf("aiDlcRoles is not an object but a %s", roles.kindName())
	}
	models, _ := top.get("aiDlcModels")
	names := map[string]bool{}
	for _, k := range roles.Keys {
		names[k] = true
	}
	sorted := make([]string, 0, len(names))
	for k := range names {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)

	var p syncAgentsPlan
	for _, name := range sorted {
		if !syncAgentsRoleName(name) {
			p.BadNames = append(p.BadNames, fmt.Sprintf("%q", name))
			entry, _ := roles.get(name)
			mv, hasModel := entry.get("model")
			if _, none, _ := syncAgentsModelKey(mv, hasModel); !none {
				p.BadPinned = append(p.BadPinned, fmt.Sprintf("%q", name))
			}
			p.Roles = append(p.Roles, syncAgentsRole{Name: name, Why: syncAgentsWhyName})
			continue
		}
		entry, _ := roles.get(name)
		mv, hasModel := entry.get("model")
		key, none, bad := syncAgentsModelKey(mv, hasModel)
		if none {
			p.NoModel++
			p.Roles = append(p.Roles, syncAgentsRole{Name: name, Why: syncAgentsWhyNoModel})
			continue
		}
		if bad || !syncAgentsResolves(models, key) {
			p.Unresolved = append(p.Unresolved, name+"("+key+")")
			p.Roles = append(p.Roles, syncAgentsRole{Name: name, Why: "model key " + key + " does not resolve"})
			continue
		}
		r := syncAgentsRole{Name: name, Model: key}
		if v, ok := entry.get("effort"); ok && v.Kind != syncJSONNull && v.Kind != syncJSONFalse && !(v.Kind == syncJSONString && v.Text == "") {
			if v.Kind == syncJSONString && syncAgentsEffort(v.Text) {
				r.Effort = v.Text
			} else {
				p.BadEffort = append(p.BadEffort, name+"("+syncAgentsShow(v)+")")
			}
		}
		if v, ok := entry.get("omitClaudeMd"); ok && v.Kind != syncJSONNull && !(v.Kind == syncJSONString && v.Text == "") {
			switch {
			case v.Kind == syncJSONTrue, v.Kind == syncJSONString && v.Text == "true":
				r.Omit = true
			case v.Kind == syncJSONFalse, v.Kind == syncJSONString && v.Text == "false":
			default:
				p.BadOmit = append(p.BadOmit, name+"("+syncAgentsShow(v)+")")
			}
		}
		if v, ok := entry.get("disallowedTools"); ok && v.Kind != syncJSONNull && !(v.Kind == syncJSONString && v.Text == "") {
			if v.Kind == syncJSONString && syncAgentsTools(v.Text) {
				r.Tools = v.Text
			} else {
				p.BadTools = append(p.BadTools, name+"("+syncAgentsShow(v)+")")
			}
		}
		p.Roles = append(p.Roles, r)
	}
	return p, nil
}

// SyncAgentsPin is the model key and the effort that a render writes into one role's definition, each "" where it writes
// none; with no model it writes no definition. An error means that a render refuses the settings whole.
func SyncAgentsPin(settings []byte, role string) (model, effort string, err error) {
	p, err := syncAgentsPlanOf(settings)
	if err != nil && !errors.Is(err, errSyncAgentsNone) {
		return "", "", err
	}
	for _, r := range p.Roles {
		if r.Name == role {
			model, effort = r.Model, r.Effort
		}
	}
	return model, effort, nil
}

// syncAgentsLines is a file as the lines a definition embeds and is compared by: cut at each line feed, a
// last line with no line feed kept when it holds anything, and a line ending at its first NUL byte.
func syncAgentsLines(data []byte) []string {
	var out []string
	for len(data) > 0 {
		line := data
		i := bytes.IndexByte(data, '\n')
		last := i < 0
		if last {
			data = nil
		} else {
			line, data = data[:i], data[i+1:]
		}
		if z := bytes.IndexByte(line, 0); z >= 0 {
			line = line[:z]
		}
		if last && len(line) == 0 {
			break
		}
		out = append(out, string(line))
	}
	return out
}

// syncAgentsBaseRole is the base role an escalated role's definition embeds beside its own contract, or
// "": the role is "<r>-escalated" and its own role file has a line that starts with the sentence telling
// the teammate when it may use the copy.
func syncAgentsBaseRole(role string, own []byte, hasOwn bool) string {
	r, ok := strings.CutSuffix(role, "-escalated")
	if !ok || r == "" || !hasOwn {
		return ""
	}
	sentence := "Read `.claude/team-roles/" + r + ".md` unless your task prompt opens with the line `base-contract-current: " + r + "`"
	for _, l := range syncAgentsLines(own) {
		if strings.HasPrefix(l, sentence) {
			return r
		}
	}
	return ""
}

// syncAgentsFiles is the role files one definition embeds.
type syncAgentsFiles struct {
	Own      []byte
	HasOwn   bool   // the role has a role file
	Base     string // the base role, "" for none
	BaseData []byte // the base role's file; no line in it embeds no copy
}

// syncAgentsBaseHeld reports whether the base file holds a first line.
func syncAgentsBaseHeld(f syncAgentsFiles) bool {
	return f.Base != "" && len(syncAgentsLines(f.BaseData)) > 0
}

// syncAgentsRender is the definition of one role: the frontmatter from its settings entry, the marker
// line, and the role's contract (with the base contract after it where owed) copied line for line, a final
// line feed added only where the file lacks one.
func syncAgentsRender(r syncAgentsRole, f syncAgentsFiles) []byte {
	var b strings.Builder
	line := func(s string) { b.WriteString(s); b.WriteByte('\n') }
	line("---")
	line("name: " + r.Name)
	line("description: AI/DLC role " + r.Name + " — rendered from aiDlcRoles." + r.Name + "; do not edit by hand")
	line("model: " + r.Model)
	if r.Effort != "" {
		line("effort: " + r.Effort)
	}
	if r.Omit {
		line("omitClaudeMd: true")
	}
	if r.Tools != "" {
		line("disallowedTools: " + r.Tools)
	}
	line("---")
	line(SyncAgentsPrefix + "go/ai-dlc " + SyncAgentsVerb + " from .claude/settings.json aiDlcRoles." + r.Name + ". Edit the settings entry, then run it again. -->")
	line(SyncRoleContractLine(r.Name))
	if f.HasOwn {
		line(syncAgentsEmbedLine)
		line(SyncRoleContractBegin(r.Name))
		for _, l := range syncAgentsLines(f.Own) {
			line(l)
		}
		line(SyncRoleContractEnd)
		if syncAgentsBaseHeld(f) {
			line(syncAgentsBaseLine)
			line(SyncRoleContractBegin(f.Base))
			for _, l := range syncAgentsLines(f.BaseData) {
				line(l)
			}
			line(SyncRoleContractEnd)
		}
	} else {
		line(syncAgentsReadLine)
	}
	line(syncAgentsTailOne)
	line(syncAgentsTailTwo)
	line(syncAgentsTailThree)
	return []byte(b.String())
}

// SyncAgentsGenerated reports whether a file is a generated definition: one of its lines starts with the
// marker prefix. A file that only quotes the prefix inside a line is somebody's own.
func SyncAgentsGenerated(data []byte) bool {
	return syncAgentsLineStarts(data, SyncAgentsPrefix)
}

// SyncAgentsMarked reports whether some release rendered a file, also a later one that words its marker line in another way: one of its
// lines starts with the marker. An update asks this, for a definition that the release it brings has rendered can meet the program before it.
func SyncAgentsMarked(data []byte) bool {
	return syncAgentsLineStarts(data, "<!-- "+SyncAgentsMarker)
}

func syncAgentsLineStarts(data []byte, start string) bool {
	return slices.ContainsFunc(syncAgentsLines(data), func(l string) bool { return strings.HasPrefix(l, start) })
}

// syncAgentsRegion is the lines of a definition between a role's own contract BEGIN line and the END line
// that closes it.
func syncAgentsRegion(lines []string, role string) []string {
	out := []string{}
	begin, in := SyncRoleContractBegin(role), false
	for _, l := range lines {
		switch {
		case l == begin:
			in = true
		case l == SyncRoleContractEnd:
			in = false
		case in:
			out = append(out, l)
		}
	}
	return out
}

// syncAgentsRemainder is every line of a definition that no role file decides: the definition without the
// region of the role, the region of its base when the role is "<r>-escalated", and the line that
// introduces the base. Each of the two alternative lines (a role file, none) reads as the same word, so a
// swap of the two compares equal and a deleted one is a difference.
func syncAgentsRemainder(lines []string, role string) []string {
	out := []string{}
	base := ""
	if r, ok := strings.CutSuffix(role, "-escalated"); ok && r != "" {
		base = r
	}
	own, other, in := SyncRoleContractBegin(role), SyncRoleContractBegin(base), false
	for _, l := range lines {
		if in {
			if l == SyncRoleContractEnd {
				in = false
			}
			continue
		}
		switch l {
		case own, other:
			in = true
		case syncAgentsEmbedLine, syncAgentsReadLine:
			out = append(out, "PAIR")
		case syncAgentsBaseLine:
		default:
			out = append(out, l)
		}
	}
	return out
}

func syncAgentsSame(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// syncAgentsDiff is why a generated definition is not the one a render writes now.
type syncAgentsDiff struct {
	Current  bool // it is, byte for byte but for the marker line's text after SyncAgentsPrefix
	OwnFile  bool // the copy of the role's own contract is not the role file's lines, or a role file came or went
	BaseFile bool // the copy of the base contract is not the base file's lines
	Drifted  bool // the rest of it differs: a settings change or a hand edit
}

// syncAgentsSameMarker is have with its first marker line that follows a line feed written as want's is: that line is
// judged by SyncAgentsPrefix alone, so another release's wording of it is no difference. A line with no line feed at its
// end is left as it is.
func syncAgentsSameMarker(want, have []byte) []byte {
	mark := []byte("\n" + SyncAgentsPrefix)
	w, h := bytes.Index(want, mark), bytes.Index(have, mark)
	if w < 0 || h < 0 {
		return have
	}
	w, h = w+1, h+1
	wn, hn := bytes.IndexByte(want[w:], '\n'), bytes.IndexByte(have[h:], '\n')
	if wn < 0 || hn < 0 {
		return have
	}
	return slices.Concat(have[:h], want[w:w+wn], have[h+hn:])
}

// syncAgentsCompare compares a generated definition with the one a render writes now. A definition that differs
// anywhere but in the marker line's text after SyncAgentsPrefix is always named for at least one cause: a
// difference there that no comparison sees is a drift.
func syncAgentsCompare(role string, want, have []byte, f syncAgentsFiles) syncAgentsDiff {
	have = syncAgentsSameMarker(want, have)
	if bytes.Equal(want, have) {
		return syncAgentsDiff{Current: true}
	}
	w, h := syncAgentsLines(want), syncAgentsLines(have)
	other := syncAgentsEmbedLine
	if f.HasOwn {
		other = syncAgentsReadLine
	}
	var d syncAgentsDiff
	if f.HasOwn && !syncAgentsSame(syncAgentsRegion(w, role), syncAgentsRegion(h, role)) {
		d.OwnFile = true
	}
	for _, l := range h {
		if l == other {
			d.OwnFile = true
		}
	}
	if f.Base != "" && !syncAgentsSame(syncAgentsRegion(w, f.Base), syncAgentsRegion(h, f.Base)) {
		d.BaseFile = true
	}
	if !syncAgentsSame(syncAgentsRemainder(w, role), syncAgentsRemainder(h, role)) {
		d.Drifted = true
	}
	if !d.OwnFile && !d.BaseFile {
		d.Drifted = true
	}
	return d
}
