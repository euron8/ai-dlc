package hooks

import (
	"slices"
	"sort"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/steer"
)

const agentDispatchHook = "ai-dlc-dispatch-guard"

const (
	agentRolesDir      = "/.claude/team-roles"
	agentDefsDir       = "/.claude/agents"
	agentSettingsFile  = "/.claude/settings.json"
	agentStepsDir      = "/.claude/skills/ai-dlc/steps/"
	agentProceduresDoc = "_gate-procedures.md"
	agentPendingDoc    = "/docs/escalations/pending.md"
)

// agentEraSentence is in the gate procedures of a project whose In-Flight rows a hook writes.
const agentEraSentence = "rows are written by the ai-dlc-inflight-row hook"

// agentDecision is what the first phase settled about a call. The second phase carries it out and reads nothing.
type agentDecision struct {
	Row   record.SpawnRow
	Bind  agentBinding
	Call  agentCall
	Notes []string
}

// agentKept holds the decision of a call between the two phases, which run in one process.
var agentKept = struct {
	sync.Mutex
	byCall map[string]agentDecision
}{byCall: map[string]agentDecision{}}

func agentKeptKey(w base.World, p Payload) string { return w.Root + "\x00" + p.ToolUseID }

// agentDispatchJudgeRow is the first phase: it refuses a dispatch that the gate, a join or a merge would refuse
// after its work was done.
func agentDispatchJudgeRow(w base.World, p Payload) Answer {
	g := &agentGuard{w: w}
	d, deny, ours := g.judge(p)
	out := Answer{Message: strings.Join(g.unjudged, "\n")}
	if deny != "" {
		out.Deny = deny
		return out
	}
	if ours {
		agentKept.Lock()
		agentKept.byCall[agentKeptKey(w, p)] = d
		agentKept.Unlock()
	}
	return out
}

// agentDispatchApplyRow is the second phase: it corrects the call and records it. The record is written last,
// and also for a call whose correction could not be made: it runs as it stands.
func agentDispatchApplyRow(w base.World, p Payload) Answer {
	key := agentKeptKey(w, p)
	agentKept.Lock()
	d, ok := agentKept.byCall[key]
	delete(agentKept.byCall, key)
	agentKept.Unlock()
	if !ok {
		return Answer{}
	}
	var out Answer
	var say string
	in, isObject := agentInputOf(p.ToolInput)
	switch {
	case d.Bind.Edits.none():
	case !isObject:
		out.Message = agentNotJudged("the correction of the call", "its input is no JSON object")
	default:
		rewrite, ok := d.Bind.Edits.apply(in)
		if !ok {
			out.Message = agentNotJudged("the correction of the call", "its prompt is no text")
			break
		}
		out.Rewrite = rewrite
		out.Allow, say = agentRewriteText(d.Bind, d.Call.Model)
	}
	if notes := strings.Join(d.Notes, agentJoin); notes != "" {
		if say == "" {
			say = agentSayOpening + notes
		} else {
			say += agentJoin + notes
		}
	}
	if say != "" {
		out.Context = writeContext(w, agentDispatchHook, evPre, say)
		if agentChars(out.Context) > p.ContextLeft {
			out.Context = ""
			out.Message = agentLinesOf(out.Message, say)
		}
	}
	if err := record.SpawnAppend(w, d.Row); err != nil {
		out.Message = agentLinesOf(out.Message, agentNotJudged("the record of this dispatch in the spawn ledger", base.ShownName(err.Error())))
	}
	return out
}

func agentLinesOf(a, b string) string {
	if a == "" {
		return b
	}
	return a + "\n" + b
}

func agentNotJudged(what, why string) string {
	return "AI/DLC dispatch guard: " + what + " was not done: " + why + "."
}

// agentGuard judges one dispatch. unjudged names each part that could not be judged, and why.
type agentGuard struct {
	w        base.World
	unjudged []string
	roles    []string // the role files' names, read once
	listed   bool
}

func (g *agentGuard) skip(what string, err error) {
	if say := agentNotJudged("the check of "+what, base.ShownName(err.Error())); !slices.Contains(g.unjudged, say) {
		g.unjudged = append(g.unjudged, say)
	}
}

// read is a file under the project's root; nil for one that is not there, and for one that cannot be read, which
// is then named.
func (g *agentGuard) read(rel, what string) []byte { return g.readAt(g.w.Root+rel, what) }

func (g *agentGuard) readAt(path, what string) []byte {
	data, _ := g.readWhy(path, what)
	return data
}

// readWhy is readAt with the error of a file that is there, or may be, and cannot be read.
func (g *agentGuard) readWhy(path, what string) ([]byte, error) {
	st, err := g.w.FS.Stat(path)
	if err == nil && !st.IsRegular {
		err = errAgentNoFile
	}
	var data []byte
	if err == nil {
		data, err = g.w.FS.ReadFile(path)
	}
	if err != nil {
		if base.NothingThere(err) {
			return nil, nil
		}
		g.skip(what, err)
		return nil, err
	}
	if data == nil {
		data = []byte{}
	}
	return data, nil
}

// installed says whether the project is stamped and has role files.
func (g *agentGuard) installed() bool {
	stamp, err := g.w.FS.Stat(g.w.Root + "/.claude/.ai-dlc-version")
	if err == nil && stamp.IsRegular {
		var dir base.Info
		if dir, err = g.w.FS.Stat(g.w.Root + agentRolesDir); err == nil {
			return dir.IsDir
		}
	}
	if err != nil && !base.NothingThere(err) {
		g.skip("this dispatch", err)
	}
	return false
}

// judge is the whole decision. ours is false for a dispatch that is not judged and leaves no record.
func (g *agentGuard) judge(p Payload) (d agentDecision, deny string, ours bool) {
	if p.ToolName != "Agent" && p.ToolName != "Task" || !g.installed() {
		return d, "", false
	}
	c := agentCallOf(p)
	role, cited := agentRoleOf(c)
	if up := agentEscalatedOf(c, role); up != "" && g.hasRole(up) {
		role, cited = up, agentCites(c.Prompt, up)
	}
	if role == "" && c.AgentID == "" {
		return d, "", false
	}
	brief, expanded, err := agentBrief(g.w, c.Prompt)
	if err != nil {
		return d, agentRefused(role) + "because the brief its prompt names could not be read, so nothing in it could be judged: " + base.ShownName(err.Error()) + ". Nothing was launched. Make the file readable and send the same dispatch again.", false
	}
	text := c.Prompt
	if expanded && len(brief) > 0 {
		text = agentPlain(text + "\n" + string(brief))
	}
	expanded = len(text) > len(c.Prompt)

	b := agentBind(c, role, cited, g.pins(role), g.files(c, role))
	snapshot := g.snapshot()
	sprint := ""
	if snapshot != nil {
		sprint, _ = record.SnapshotSprintID(record.SnapshotParse(snapshot))
	}
	l := agentReadLines(text)
	engine := record.EngineDir(g.w)
	m := agentMarkScan(engine, text, l.Shard)
	gate := agentGateType(text)
	d = agentDecision{Bind: b, Call: c}

	for _, arm := range []func() string{
		func() string { return g.held(c) },
		func() string { return g.waiver(role, gate, sprint) },
		func() string { return g.shard(role, l) },
		func() string { return g.shardDirs(role, text) },
		func() string { return agentCitationRefusal(b) },
		func() string { return g.cover(role, l) },
		func() string {
			why, note := g.plan(role, l, gate, snapshot)
			if note != "" {
				d.Notes = append(d.Notes, note)
			}
			return why
		},
		func() string { return agentMarkRefusal(engine, m) },
		func() string { return g.seat(c, role, text, expanded, l, m, sprint) },
		func() string { return g.deliverable(c, b, m, text, snapshot) },
		func() string { return g.engine(role, text) },
	} {
		if deny = arm(); deny != "" {
			return agentDecision{}, deny, false
		}
	}
	d.Row = agentRow(c, b, l, m, sprint)
	if len(snapshot) > 0 && d.Row.Sprint == nil {
		d.Notes = append(d.Notes, agentSprintNote())
	}
	if pass := agentSerialSeal(role, l.Shard, m); pass != "" {
		d.Notes = append(d.Notes, agentSerialNote(engine, m.File, pass))
	}
	return d, "", true
}

func (g *agentGuard) snapshot() []byte {
	return g.readAt(record.SnapshotPath(g.w), "what the pipeline's snapshot decides")
}

func (g *agentGuard) pins(role string) agentPins {
	data, err := g.readWhy(g.w.Root+agentSettingsFile, "the project's settings")
	if data == nil {
		return agentPins{Refused: err}
	}
	p := agentPinsOf(data, role)
	if !p.Read {
		g.skip("the project's settings", errAgentSettings)
	}
	if p.Fault != nil {
		g.skip("the model the role is pinned to", p.Fault)
	}
	return p
}

// hasRole says whether the project has the role's file or its settings declare the role. A file that cannot be
// looked at counts as there, so that the dispatch is not run as the plain role.
func (g *agentGuard) hasRole(role string) bool {
	_, err := g.w.FS.Stat(g.w.Root + agentRolesDir + "/" + role + ".md")
	return err == nil || !base.NothingThere(err) || g.pins(role).Declared
}

// files reads the texts a role's binding is judged from; those only a generated definition needs are read only for
// one.
func (g *agentGuard) files(c agentCall, role string) (f agentRoleFiles) {
	if role == "" {
		return f
	}
	f.Role = g.read(agentRolesDir+"/"+role+".md", "the role file")
	f.Definition = g.read(agentDefsDir+"/"+role+".md", "the role's definition")
	if !agentIsGenerated(f.Definition) {
		return f
	}
	if from := agentBaseRole(role); from != "" {
		f.Base = g.read(agentRolesDir+"/"+from+".md", "the base role's file")
	}
	body, found, err := record.AgentDefSnapRead(g.w, c.SessionID, role)
	if err != nil {
		g.skip("the definition this session loaded", err)
	}
	f.Snapshot, f.HasSnap = body, found && err == nil
	for _, other := range g.roleNames() {
		if other != role {
			if data := g.read(agentRolesDir+"/"+other+".md", "another role's file"); data != nil {
				f.Others = append(f.Others, data)
			}
		}
	}
	return f
}

// roleNames are the names of the role files.
func (g *agentGuard) roleNames() []string {
	if g.listed {
		return g.roles
	}
	g.listed = true
	names, err := g.w.FS.ReadDir(g.w.Root + agentRolesDir)
	if err != nil {
		g.skip("the role files", err)
	}
	for _, n := range names {
		if role, ok := strings.CutSuffix(n, ".md"); ok && !strings.HasPrefix(n, ".") {
			g.roles = append(g.roles, role)
		}
	}
	return g.roles
}

// shardable says whether a dispatch of the role owes a shard line: one of the fixed roles, or a party seat.
func (g *agentGuard) shardable(role string) bool {
	for _, r := range checks.SpawnShardRoles() {
		if r == role {
			return true
		}
	}
	for _, r := range g.roleNames() {
		if r == role {
			return checks.AgentIsPartySeat(string(g.read(agentRolesDir+"/"+role+".md", "whether the role is a party seat")))
		}
	}
	return false
}

// held refuses a re-send of a dispatch that the limit on running agents refused while no slot has come free.
func (g *agentGuard) held(c agentCall) string {
	if c.AgentID != "" || c.Description == "" || c.Transcript == "" {
		return ""
	}
	data, err := g.w.FS.ReadTail(c.Transcript, agentHoldTail)
	if err != nil {
		if !base.NothingThere(err) {
			g.skip("a re-send after the agent limit", err)
		}
		return ""
	}
	if !strings.Contains(string(data), agentHoldText) {
		return ""
	}
	lines, _ := record.TranscriptParse(data, record.TranscriptOptions{})
	if !agentHeld(lines, c.Description) {
		return ""
	}
	return agentHeldText(c.Description)
}

// waiver refuses the adjudicator of an implementation gate while an escalation entry, or its absence, would make
// the gate discard the pass.
func (g *agentGuard) waiver(role, gate, sprint string) string {
	if role != agentRoleAdjudicator || gate != agentGateImplementation || sprint == "" {
		return ""
	}
	const what = "the spawn waivers of this sprint"
	pending := g.read(agentPendingDoc, what)
	ledger, err := record.SpawnRead(g.w)
	if err != nil {
		g.skip(what, err)
	}
	if err != nil || pending == nil || ledger.Absent {
		return ""
	}
	n := agentProbeSprint(sprint, true)
	if n == nil {
		g.skip(what, errAgentSprint)
		return ""
	}
	stopped, err := record.SpawnStoppedRead(g.w)
	if err != nil {
		g.skip(what, err)
		return ""
	}
	keys := agentWaiverKeysOf(ledger.Rows, stopped.Rows, *n, g.shardable)
	doc, untold := record.SuppressEntriesParse(pending)
	unnamed, left := agentWaivers(doc, sprint, keys)
	failed := ""
	if len(left) > 0 {
		done, err := checks.SpawnRemediated(g.w, checks.SpawnOptions{Ledger: record.SpawnLedgerPath(g.w),
			Probe: record.SpawnStoppedPath(g.w), Settings: g.w.Root + agentSettingsFile, Sprint: *n})
		if err != nil {
			failed = base.ShownName(err.Error())
		} else {
			left = agentWaiverLeft(left, done)
		}
	}
	say := agentWaiverRefusal(sprint, unnamed, left, failed)
	if untold != nil && len(keys.Names) > 0 {
		if say == "" {
			say = agentRefused(role) + "because the gate would discard its pass."
		}
		say += "\ndocs/escalations/pending.md cannot be read as entries, so none of them is taken for a waiver: " + base.ShownName(untold.Error()) + ". Repair that line, then dispatch again."
	}
	return say
}

func agentWaiverLeft(rows []agentWaiverRow, done []checks.SpawnRemediation) (left []agentWaiverRow) {
	cleared := map[string]bool{}
	for _, r := range done {
		if r.Class == checks.SpawnClassShard {
			cleared[r.Key] = true
		}
	}
	for _, r := range rows {
		if !cleared[r.key()] {
			left = append(left, r)
		}
	}
	return left
}

// shard refuses an invented serial exception on a role that owes a shard line.
func (g *agentGuard) shard(role string, l agentLines) string {
	if l.Shard != agentShardInvalid || !g.shardable(role) {
		return ""
	}
	return agentShardText(role, l.ShardRaw)
}

var agentShardDirRE = regexp.MustCompile("planning-artifacts/s[0-9]+/shards/[^\\]\\[/ \\t\\n\\v\\f\\r`\"'()<>{},;:*?|]+")

// shardDirs refuses an adversary whose brief names a shard directory that the merge will not take.
func (g *agentGuard) shardDirs(role, text string) string {
	if role != "adversary" {
		return ""
	}
	seen := map[string]bool{}
	var dirs []string
	for _, dir := range agentShardDirRE.FindAllString(text, -1) {
		if dir = strings.TrimRight(dir, "."); !strings.HasSuffix(dir, "/shards/") && !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	if len(dirs) == 0 {
		return ""
	}
	sort.Strings(dirs)
	rows, err := round.MergeAdvCheckShardDirs(g.w, dirs)
	if err != nil {
		g.skip("the shard directories the brief names", err)
		return ""
	}
	var said []string
	for _, r := range rows {
		if r.State == round.MergeAdvDirRefused {
			said = append(said, "`"+base.ShownName(r.Dir)+"`: "+r.Text)
		}
	}
	if said == nil {
		return ""
	}
	return agentShardDirText(strings.Join(said, " "))
}

// seat refuses a party seat whose row the party join will not take. What the row would carry is not known when the
// prompt names a brief whose text could not be added to it; the check is then named as not made.
func (g *agentGuard) seat(c agentCall, role, text string, expanded bool, l agentLines, m agentMark, sprint string) string {
	seat := agentPartySeat(role, text)
	if seat == "" || agentSeatJoins(m, role, l.Shard, sprint) {
		return ""
	}
	if !expanded && strings.Contains("\n"+c.Prompt, "\n"+record.BriefPromptKey) {
		g.skip("the party seat", errAgentBrief)
		return ""
	}
	return agentSeatText(record.EngineDir(g.w), role, seat, l, m)
}

// cover refuses the one cross reviewer whose brief leaves out a part.
func (g *agentGuard) cover(role string, l agentLines) string {
	missing := checks.SpawnCoverMissing(l.Shard)
	if missing == "" || !g.shardable(role) {
		return ""
	}
	return agentCoverText(role, l.Shard, missing)
}

// plan judges a gate dispatch against the plan its gate transition wrote, in a project whose implementation step
// asks for one. note says that it was not judged, for a snapshot that names no single step.
func (g *agentGuard) plan(role string, l agentLines, gate string, snapshot []byte) (deny, note string) {
	if !agentPlanSubject(role, l, gate) ||
		!agentHasLine(g.read(agentStepsDir+agentStepImplementation, "the gate plan"), agentPlanSentinel) {
		return "", ""
	}
	doc := record.SnapshotParse(snapshot)
	step := agentStepNow(doc)
	if record.SnapshotPosition(doc).NotText {
		// Another reader may see a gate's step in such a snapshot, so the dispatch is judged as in one.
		step = agentStepGate
	}
	switch step {
	case "":
		return "", "gate-plan check inactive: the Pipeline Position of " + record.OutputName + "/" + record.SnapshotName + " names no single current_step_file, so this `" + role + "` dispatch is not judged against a gate plan."
	case agentStepImplementation, agentStepGate:
	default:
		return "", ""
	}
	a := agentPlanAsk{Role: role, Step: step, Lines: l}
	if rel := agentPlanPath(g.w.Root, l.Plan); rel != "" {
		data := g.read("/"+rel, "the gate plan")
		a.There = data != nil
		a.File = agentPlanParse(data)
	}
	if !a.There {
		return agentPlanRefusal(a), ""
	}
	if m := a.File.Manifest; m != "" && m != "none" {
		if !strings.HasPrefix(m, "/") {
			m = g.w.Root + "/" + m
		}
		a.ManifestSha = agentManifestSha(g.readAt(m, "the partition's manifest"))
	}
	if open, err := record.CheckpointOpenNonce(g.w); err != nil {
		g.skip("the open gate", err)
	} else if open.Present {
		a.Open = open.Nonce
	}
	if n := a.File.Nonce; n != "" && !strings.Contains(n, "/") {
		if st, err := g.w.FS.Stat(record.CheckpointLedgerPath(g.w, n)); err == nil && st.IsRegular {
			rows, err := record.CheckpointRows(g.w, n)
			a.Ledger = err == nil
			for _, r := range rows {
				a.Check26 = a.Check26 || r.ID == "26" && r.Verdict == record.CheckpointPass
			}
		}
	}
	return agentPlanRefusal(a), ""
}

func agentHasLine(data []byte, line string) bool {
	for _, l := range agentFileLines(data) {
		if l == line {
			return true
		}
	}
	return false
}

// deliverable refuses a background dispatch by the lead whose In-Flight row could name no file.
func (g *agentGuard) deliverable(c agentCall, b agentBinding, m agentMark, text string, snapshot []byte) string {
	if c.AgentID != "" || !b.RoleReadable || m.File != "" || c.Background == "false" {
		return ""
	}
	if _, ok := record.BriefDeliverable([]byte(text)); ok {
		return ""
	}
	if snapshot == nil && !agentIsFile(g.w, record.SnapshotPath(g.w)) {
		return ""
	}
	if !strings.Contains(string(g.read(agentStepsDir+agentProceduresDoc, "the deliverable line")), agentEraSentence) {
		return ""
	}
	if c.Transcript != "" {
		facts, err := steer.SessionKind(g.w, c.Transcript)
		if err == nil && facts.Marker == steer.MarkerUpdater {
			return ""
		}
		if err != nil && !base.NothingThere(err) {
			g.skip("whether this session is an update", err)
		}
	}
	return agentDeliverableText(b.Role)
}

// engine refuses a dispatch into a worktree that does not give the teammate this engine by its whole path: in a
// worktree a relative path names that tree's own programs.
func (g *agentGuard) engine(role, text string) string {
	if !strings.Contains("\n"+text, "\n"+agentWorktreeKey) {
		return ""
	}
	own := record.EngineDir(g.w)
	given, named := record.BriefEngine(text)
	if named && strings.HasPrefix(given, "/") {
		is, err := base.PhysicalPath(g.w.FS, g.w.Cwd, given)
		if err == nil {
			var want string
			if want, err = base.PhysicalPath(g.w.FS, g.w.Cwd, own); err == nil && is == want {
				return ""
			}
		}
		if err != nil {
			g.skip("the engine the brief names", err)
		}
	}
	return agentEngineText(role, given, named, own)
}

func agentIsFile(w base.World, path string) bool {
	st, err := w.FS.Stat(path)
	return err == nil && st.IsRegular
}

// agentBrief is the brief a prompt names. A path with a slash behind it names the same file, as in the script.
func agentBrief(w base.World, prompt string) (text []byte, ok bool, err error) {
	if p, named := record.BriefPromptPath(prompt); named && strings.HasSuffix(p, "/") {
		prompt = record.BriefPromptKey + strings.TrimRight(p, "/")
	}
	return record.BriefExpand(w, prompt)
}
