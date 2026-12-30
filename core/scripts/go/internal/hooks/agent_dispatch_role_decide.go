package hooks

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

// agentCall is what a dispatch's payload says.
type agentCall struct {
	Input       agentInput
	Prompt      string // the prompt as text, without NUL bytes
	Type        string // subagent_type
	Model       string
	Description string
	Background  string // run_in_background as written
	AgentID     string // the teammate that dispatches; "" is the lead
	ToolUseID   string
	SessionID   string
	Transcript  string
}

func agentCallOf(p Payload) agentCall {
	in, _ := agentInputOf(p.ToolInput)
	return agentCall{Input: in, Prompt: agentScalar(in.get("prompt")), Type: agentScalar(in.get("subagent_type")),
		Model: agentScalar(in.get("model")), Description: agentScalar(in.get("description")),
		Background: strings.Trim(string(in.get("run_in_background")), `"`), AgentID: p.AgentID,
		ToolUseID: p.ToolUseID, SessionID: p.SessionID, Transcript: p.TranscriptPath}
}

// agentInput is a tool's input with its keys in their order and every value as written.
type agentInput struct {
	keys   []string
	values map[string]json.RawMessage
}

// agentInputOf reads a tool's input; ok is false for anything but one JSON object.
func agentInputOf(raw json.RawMessage) (in agentInput, ok bool) {
	in.values = agentObject(raw)
	if in.values == nil {
		return agentInput{values: map[string]json.RawMessage{}}, false
	}
	dec, seen := json.NewDecoder(bytes.NewReader(raw)), map[string]bool{}
	_, _ = dec.Token()
	for dec.More() {
		t, _ := dec.Token()
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return agentInput{values: map[string]json.RawMessage{}}, false
		}
		if key, _ := t.(string); !seen[key] {
			seen[key] = true
			in.keys = append(in.keys, key)
		}
	}
	return in, true
}

func (in agentInput) get(key string) json.RawMessage { return in.values[key] }

func (in agentInput) has(key string) bool { _, ok := in.values[key]; return ok }

// with is the input with one key's text set.
func (in agentInput) with(key, text string) agentInput {
	out := in.without(func(string) bool { return false })
	if !in.has(key) {
		out.keys = append(out.keys, key)
	}
	out.values[key] = agentQuote(text)
	return out
}

func (in agentInput) without(drop func(key string) bool) agentInput {
	out := agentInput{values: map[string]json.RawMessage{}}
	for _, k := range in.keys {
		if !drop(k) {
			out.keys = append(out.keys, k)
			out.values[k] = in.values[k]
		}
	}
	return out
}

func (in agentInput) raw() json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range in.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(agentQuote(k))
		b.WriteByte(':')
		b.Write(in.values[k])
	}
	b.WriteByte('}')
	return b.Bytes()
}

// agentQuote is a text as a JSON string, with no character escaped for a web page.
func agentQuote(s string) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

var agentRoleNameRE = regexp.MustCompile(`^[a-z][a-z-]*$`)

// agentRoleOf is the role a dispatch names and whether its prompt names the role's file: the first role file in
// the prompt, else the first line `role: <name>` outside a fence, else the subagent type.
// The dispatch guard takes the escalated form instead where agentEscalatedOf gives one the project has.
func agentRoleOf(c agentCall) (role string, cited bool) {
	if role, cited = record.DispatchPromptRole(c.Prompt); role != "" {
		return role, cited
	}
	for _, l := range strings.Split(c.Type, "\n") {
		if agentRoleNameRE.MatchString(l) {
			return l, false
		}
	}
	return "", false
}

// agentEscalatedOf is the escalated form of a resolved role when the dispatch's subagent type or name is exactly
// that form, else "". A brief often names only the file of the role the escalated one is built on.
func agentEscalatedOf(c agentCall, role string) string {
	up := role + agentEscalated
	if role == "" || c.Type != up && agentScalar(c.Input.get("name")) != up {
		return ""
	}
	return up
}

// agentCites says whether a prompt names a role's own file, anywhere in it.
func agentCites(prompt, role string) bool {
	for _, m := range record.DispatchRolePathRE.FindAllStringSubmatch(prompt, -1) {
		if m[1] == role {
			return true
		}
	}
	return false
}

// agentBaseRole is the role an escalated role is built on, "" for any other role.
func agentBaseRole(role string) string {
	if b, ok := strings.CutSuffix(role, agentEscalated); ok {
		return b
	}
	return ""
}

const agentEscalated = "-escalated"

// agentPins is what the project's settings say of one role.
type agentPins struct {
	Read     bool // the settings are JSON to their end
	Declared bool
	Key      string // the key of the model the role is pinned to
	Model    string // the model that key names
	Fault    error  // why the model could not be told

	// What a render writes into the role's definition, each "" where it writes none. A definition is judged by these
	// alone; Key and Model are what the call and the ledger carry.
	DefModel, DefEffort string
	Refused             error // why a render refuses the settings whole, or why they cannot be read; the two above are then what was read here, if anything
}

// agentPinsOf reads one role's settings. The role is judged on its own entry: another role's entry that is damaged
// neither hides that this one is declared nor what it is pinned to. A file of several JSON values is read as all of
// them, and one that goes on as something else declares no role. What a definition carries is the render's to say; of
// settings that a render refuses whole it is the key and the effort read here.
func agentPinsOf(settings []byte, role string) (p agentPins) {
	effort := ""
	dec := json.NewDecoder(bytes.NewReader(bytes.ReplaceAll(settings, []byte{0}, []byte(" "))))
	declared := false
	for {
		var one json.RawMessage
		if err := dec.Decode(&one); err != nil {
			p.Read = err == io.EOF
			break
		}
		top := agentObject(one)
		if top == nil && string(one) != "null" {
			break
		}
		entry, has := agentObject(top["aiDlcRoles"])[role]
		if role == "" || !has || declared {
			continue
		}
		declared = checks.SpawnRowInScope([]string{role}, role, false)
		effort = p.pin(role, entry, top["aiDlcModels"])
	}
	p.Declared = declared && p.Read
	if p.DefModel, p.DefEffort, p.Refused = state.SyncAgentsPin(settings, role); p.Refused != nil {
		p.DefModel, p.DefEffort = p.Key, effort
	}
	p.DefModel = agentDefValue([]string{"---", "model: " + p.DefModel}, "model") // as it is read from a definition
	return p
}

// pin reads one role's entry, and gives its effort: one of the effort levels, or "".
func (p *agentPins) pin(role string, entry, models json.RawMessage) (effort string) {
	one := agentInput{}.withRaw("aiDlcRoles", agentInput{}.withRaw(role, entry).raw())
	if models != nil {
		one = one.withRaw("aiDlcModels", models)
	}
	s, err := checks.SpawnParseSettings(one.raw())
	if err == nil {
		p.Key, err = checks.SpawnPinKey(s, role)
	}
	if err == nil && p.Key != "" {
		p.Model, err = s.Model(p.Key)
	}
	if err != nil {
		p.Key, p.Model, p.Fault = "", "", err
	}
	if effort = agentScalar(agentObject(entry)["effort"]); !slices.Contains(record.EffortLevels(), effort) {
		return ""
	}
	return effort
}

func (in agentInput) withRaw(key string, raw json.RawMessage) agentInput {
	out := in.with(key, "")
	out.values[key] = raw
	return out
}

// agentFileLines are a file's lines, without their line ends.
func agentFileLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// agentDefValue is a definition's own value of a key: the first line of that key in its front matter.
func agentDefValue(lines []string, key string) string {
	if len(lines) == 0 || lines[0] != "---" {
		return ""
	}
	for _, l := range lines[1:] {
		if l == "---" {
			return ""
		}
		if v, ok := strings.CutPrefix(l, key+":"); ok && v != "" && base.IsSpaceC(v[0]) {
			return agentPlain(base.TrimLeftSpaceC(v))
		}
	}
	return ""
}

// agentRoleFiles are the texts the binding of a role is judged from. nil is a file that is not there or could not
// be read.
type agentRoleFiles struct {
	Role, Base []byte // the role's file, and that of the role it is built on
	Definition []byte // the definition on disk
	Snapshot   []byte // the definition as this session loaded it
	HasSnap    bool
	Others     [][]byte // every other role's file
}

// agentBinding is how a dispatch is bound to its role.
type agentBinding struct {
	Role         string
	RoleReadable bool
	Pins         agentPins
	Pin          string // the model key the role is pinned to; "" also beside a bound definition, when it could not be told
	PinModel     string
	Bound        bool // a generated definition that carries what a render writes is selected
	Stale        bool // a generated definition carries something else
	DefModel     string
	DefEffort    string
	Mention      bool   // the prompt names the role's file and orders no read of it
	Cited        bool   // the line that sends the teammate to its contract reaches it
	Via          string // "prompt" or "definition"
	Edits        agentEdits
}

// modelBound is the model the teammate runs on, as far as the call says.
func (b agentBinding) modelBound(requested string) string {
	switch {
	case b.Bound:
		return b.DefModel
	case b.Pin != "" && !checks.SpawnMatchesPin(requested, b.Pin):
		return b.Pin
	case requested != "":
		return requested
	}
	return "inherit"
}

// agentDefinition reads the definition on disk: bound when it is a generated one whose model and effort are exactly
// those a render writes, stale when it is a generated one and they are not. One that names no model binds nothing.
func (b *agentBinding) definition(def []byte) {
	if b.Role == "" || !agentIsGenerated(def) {
		return
	}
	lines := agentFileLines(def)
	b.DefModel, b.DefEffort = agentDefValue(lines, "model"), agentDefValue(lines, "effort")
	agree := b.DefModel == b.Pins.DefModel && b.DefEffort == b.Pins.DefEffort
	b.Bound, b.Stale = agree && b.DefModel != "", !agree
}

// agentBind judges the binding of a dispatch.
func agentBind(c agentCall, role string, cited bool, pins agentPins, f agentRoleFiles) agentBinding {
	b := agentBinding{Role: role, RoleReadable: role != "" && f.Role != nil, Pins: pins, Pin: pins.Key,
		PinModel: pins.Model, Cited: cited}
	if cited {
		b.Via = agentViaPrompt
	}
	b.definition(f.Definition)
	if b.Bound && cited && b.RoleReadable && !strings.Contains(c.Prompt, agentContractOpening(role)+agentReadIt) {
		b.Mention = agentMentionOnly(role, c.Prompt) && (c.Type == "" || c.Type == role)
	}
	b.carry(c, f)
	b.base(c, f)
	b.params(c)
	return b
}

const (
	agentViaPrompt     = "prompt"
	agentViaDefinition = "definition"
)

// carry settles by which way the contract line reaches the teammate: the prompt, the selected definition as this
// session loaded it, or a line this check puts at the head of the prompt.
func (b *agentBinding) carry(c agentCall, f agentRoleFiles) {
	if !b.Bound || b.Cited && !b.Mention || !b.RoleReadable {
		return
	}
	body := f.Definition
	if f.HasSnap {
		body = f.Snapshot
	}
	switch agentCarries(b.Role, body, f.Role, f.Others) {
	case agentBodyCurrent:
		if f.HasSnap {
			if !b.Mention {
				b.Via = agentViaDefinition
			}
			b.Cited = true
			return
		}
	case agentBodyForeign:
		return
	}
	e := b.Edits
	e.Cite = b.Role
	if _, ok := e.apply(c.Input); ok {
		b.Edits, b.Cited, b.Via = e, true, agentViaPrompt
	}
}

// What a definition's body says of the role it is selected for.
const (
	agentBodyOther   = iota // no contract line, or a copy of the contract that is not the role file as it stands
	agentBodyCurrent        // the role's own contract line and a copy equal to its role file
	agentBodyForeign        // another role's contract
)

// agentContractOpening is the contract line of a role up to the end of the file's name, and what follows it.
func agentContractOpening(role string) string {
	line, _, _ := strings.Cut(state.SyncRoleContractLine(role), agentReadIt)
	return line
}

// agentReadIt is how the contract line goes on after the file's name.
const agentReadIt = ". Read it"

// agentCarries reads a definition's body, the lines under its front matter, as bytes.
func agentCarries(role string, body, roleFile []byte, others [][]byte) int {
	const mark = "\x00"
	linePre, lineSuf, _ := strings.Cut(state.SyncRoleContractLine(mark), mark)
	beginPre, _, _ := strings.Cut(state.SyncRoleContractBegin(mark), mark)
	want, begin := state.SyncRoleContractLine(role), state.SyncRoleContractBegin(role)
	lines := agentFileLines(body)
	bad, cited, foreign := len(lines) == 0 || lines[0] != "---", false, false
	at := 1
	for at < len(lines) && lines[at] != "---" {
		at++
	}
	region, in, closed := []string{}, false, false
	for i := at + 1; i < len(lines); i++ {
		l := lines[i]
		if in {
			if l == state.SyncRoleContractEnd {
				in, closed = false, true
			} else {
				region = append(region, l)
			}
			continue
		}
		if l == want {
			cited = true
			continue
		}
		foreign = foreign || strings.HasPrefix(l, linePre) && strings.HasSuffix(l, lineSuf)
		if !closed && strings.HasPrefix(l, beginPre) {
			in = true
			foreign = foreign || l != begin
		}
	}
	if foreign {
		return agentBodyForeign
	}
	if !closed {
		return agentBodyOther
	}
	if !bad && agentSameLines(region, agentFileLines(roleFile)) {
		if cited {
			return agentBodyCurrent
		}
		return agentBodyOther
	}
	for _, o := range others {
		if agentSameLines(region, agentFileLines(o)) {
			return agentBodyForeign
		}
	}
	return agentBodyOther
}

func agentSameLines(a, b []string) bool {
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

var (
	agentSpaceRunRE  = regexp.MustCompile(`[ \t\r\f\v]+`)
	agentSentenceRE  = regexp.MustCompile(`[.!?] `)
	agentReadWordRE  = regexp.MustCompile(`[^a-z0-9_]read[^a-z0-9_]`)
	agentContractRE  = regexp.MustCompile(`[A-Za-z0-9_./-]+\.md`)
	agentContractSay = "Your operating contract is "
)

// agentMentionOnly says whether a prompt names the role's file and orders no read of it. It is not so when a
// sentence that names the file has the word read, or the one after it opens with "Read it"; nor when it is not
// clear whose contract is meant: another role's file, a contract sentence with another file, or a role line with
// another role.
func agentMentionOnly(role, prompt string) bool {
	other := false
	record.DispatchUnfenced(prompt, func(l string) {
		if m := record.DispatchRoleLineRE.FindStringSubmatch(l); m != nil && m[1] != role {
			other = true
		}
	})
	if other {
		return false
	}
	path := "team-roles/" + role + ".md"
	text := agentSpaceRunRE.ReplaceAllString(strings.ReplaceAll(prompt, "\n", " "), " ")
	seen, named := false, false
	for _, s := range strings.Split(agentSentenceRE.ReplaceAllString(strings.TrimPrefix(text, " "), "$0\n"), "\n") {
		if named && strings.HasPrefix(s, "Read it") {
			return false
		}
		named = false
		for _, p := range record.DispatchRolePathRE.FindAllString(s, -1) {
			if p != path {
				return false
			}
			named = true
		}
		if named {
			seen = true
			if agentReadWordRE.MatchString(" " + base.LowerASCII(s) + " ") {
				return false
			}
		}
		for _, after := range strings.Split(s, agentContractSay)[1:] {
			if f := agentContractRE.FindString(after); f != "" && !strings.HasSuffix(f, path) {
				return false
			}
		}
	}
	return seen
}

// base settles the line that tells an escalated role that its copy of the base contract is current. Only this check
// writes it, so one that the prompt brings is taken out first.
func (b *agentBinding) base(c agentCall, f agentRoleFiles) {
	from := agentBaseRole(b.Role)
	current := from != "" && b.Bound && b.RoleReadable && agentBaseCurrent(from, f.Snapshot, f.Base)
	if !current && !(from != "" || strings.HasSuffix(c.Type, agentEscalated)) {
		return
	}
	e := b.Edits
	e.Strip = true
	if current {
		e.Base = from
	}
	before, _ := b.Edits.apply(c.Input)
	if after, ok := e.apply(c.Input); ok && !bytes.Equal(after, before) {
		b.Edits = e
	}
}

// agentBaseCurrent says whether a definition holds exactly one copy of the base role's contract, equal to the
// base's file as it stands.
func agentBaseCurrent(from string, snapshot, file []byte) bool {
	want, begin := agentFileLines(file), state.SyncRoleContractBegin(from)
	if len(want) == 0 {
		return false
	}
	lines, count, ok := agentFileLines(snapshot), 0, false
	for i, l := range lines {
		if l != begin {
			continue
		}
		count++
		end := i + 1 + len(want)
		ok = end < len(lines) && lines[end] == state.SyncRoleContractEnd && agentSameLines(lines[i+1:end], want)
	}
	return count == 1 && ok
}

// params settles the parameters a correct dispatch of the role carries. A selected definition carries the model and
// the effort, so there the name and the model go and the type is the role; else the model is the pinned key.
func (b *agentBinding) params(c agentCall) {
	if !b.RoleReadable {
		return
	}
	if b.Bound {
		if c.Type != b.Role || c.Input.has("name") || c.Input.has("model") {
			b.Edits.Type = b.Role
		}
		return
	}
	if b.Pin != "" && !checks.SpawnMatchesPin(c.Model, b.Pin) {
		b.Edits.Model = b.Pin
	}
}

// agentEdits are the changes to a dispatch's input. The zero value changes nothing.
type agentEdits struct {
	Cite  string // the role whose contract line goes to the head of the prompt
	Strip bool   // take out the lines that say a base contract is current
	Base  string // the base role whose copy is current; its line then opens the prompt
	Type  string // the subagent type to set; the name and the model are then deleted
	Model string // the model key to set
}

func (e agentEdits) none() bool { return e == agentEdits{} }

const agentBaseKey = "base-contract-current:"

var (
	agentBaseLineRE  = regexp.MustCompile(`^[^A-Za-z0-9]*` + agentBaseKey)
	agentQuotedNilRE = regexp.MustCompile(`^[ \t\r>]*$`)
)

// apply makes the changes to the input it is handed, and to nothing else in it. ok is false when they cannot be
// made: the input is no object, or its prompt is no text.
func (e agentEdits) apply(in agentInput) (json.RawMessage, bool) {
	if in.keys == nil && len(in.values) == 0 && !e.none() && e.Cite == "" {
		return nil, false
	}
	if e.Cite != "" || e.Strip {
		raw := in.get("prompt")
		if raw != nil && string(raw) != "null" && !strings.HasPrefix(string(raw), `"`) {
			return nil, false
		}
		prompt := agentText(raw)
		now := prompt
		if e.Strip {
			now = agentStripBase(now)
		}
		if e.Cite != "" {
			now = agentContractOrder(e.Cite) + "\n\n" + now
		}
		if e.Base != "" {
			now = agentBaseKey + " " + e.Base + "\n\n" + now
		}
		if now != prompt {
			in = in.with("prompt", now)
		}
	}
	if e.Model != "" {
		in = in.with("model", e.Model)
	}
	if e.Type != "" {
		in = in.with("subagent_type", e.Type).without(func(k string) bool { return k == "name" || k == "model" })
	}
	return in.raw(), true
}

// agentContractOrder is the whole line put at the head of a prompt.
func agentContractOrder(role string) string {
	return state.SyncRoleContractLine(role) + " FIRST action before any other work, reading it with native Read in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`."
}

// agentStripBase takes out each line that says a base contract is current, decorated or not, and the blank line
// after it. One inside a sentence stays.
func agentStripBase(prompt string) string {
	var keep []string
	after := false
	for _, l := range strings.Split(prompt, "\n") {
		if agentBaseLineRE.MatchString(l) {
			after = true
			continue
		}
		if !after || !agentQuotedNilRE.MatchString(l) {
			keep = append(keep, l)
		}
		after = false
	}
	return strings.Join(keep, "\n")
}
