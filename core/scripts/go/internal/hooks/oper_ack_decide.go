package hooks

import (
	"encoding/json"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
	"ai-dlc/internal/state"
	"ai-dlc/internal/steer"
)

// operAckNeed names the facts a decision still lacks, one bit each.
type operAckNeed uint

const (
	operAckNeedSnapshot operAckNeed = 1 << iota
	operAckNeedSession
	operAckNeedConverge
	operAckNeedPause
	operAckNeedPaths
	operAckNeedStart
	operAckNeedShadow
)

// operAckInput is what the check reads of a call's own input.
type operAckInput struct {
	Skill       string
	SkillOK     bool     // the skill's name is text, and not empty
	Paths       []string // the files a write names, the one the call's own rows carry first
	PathOdd     bool     // a path is given that is no text
	Explore     bool     // the dispatch asks for exactly the built-in Explore
	ExploreFail string   // why such a dispatch is refused, "" for a sound one
}

// operAckPath is one file a write names: as written, and as the file system resolves it with the names as they
// are stored and as they were asked for. A resolved path under the state directory starts with that directory's name.
type operAckPath struct {
	Text, Held, Asked string
	Resolved          bool
}

// operConvergeSeen is the convergence rule's answer.
type operConvergeSeen struct {
	Series, State, Pass, Fix, Outcome, Why string
	Past                                   string // the pass right after Pass, the pass the stop is about, when it ran past that stop; else ""
	Last, Way, Record                      string // with Past: the last pass, how the stop is lifted, and the record that is about
	Unverifiable                           bool
	Unread                                 bool // a stop found with something taken as not there; Why says what
	Owes                                   bool // the stop waits on a pass that owes its artifact_sha: Fix goes into it, and not into the record
	Exit                                   int
}

// operAckFacts is all the decision rests on. Known says which of the later ones were read.
type operAckFacts struct {
	Tool, Agent string
	Input       operAckInput
	Planning    string // the planning directory, for the refusal's text
	Known       operAckNeed

	Snapshot   bool // a pipeline is active, or it cannot be told that none is
	Session    operSessionSeen
	Converge   operConvergeSeen
	Paused     bool
	PausedAt   time.Time
	PauseTimed bool // PausedAt can be relied on
	Paths      []operAckPath
	Started    time.Time
	StartKnown bool
	Shadowed   bool
}

// operAckLog is one row for the flow log. Once is the line that makes two rows the same; such a row is written
// only when the newest of its kind does not hold it.
type operAckLog struct {
	Kind string
	Once string
	Body []string
}

// operAckVerdict is the decision, or in Need the fact it cannot be made without.
type operAckVerdict struct {
	Need    operAckNeed
	Deny    string
	Context string
	Logs    []operAckLog
}

func operAckWrites(tool string) bool {
	switch tool {
	case "Write", "Edit", "MultiEdit", "NotebookEdit":
		return true
	}
	return false
}

func operAckAdvances(tool string) bool {
	switch tool {
	case "Agent", "Task", "Skill", "TaskCreate":
		return true
	}
	return false
}

// operAckDecide is the check, in its one order:
//  1. no snapshot: everything is allowed, and nothing more is read;
//  2. the router: a pipeline session's lead that never read the router step writes no file;
//  3. Rule 8: nothing is dispatched past a stopped series, or while a NUL byte leaves the sprint unread. This stands
//     before the pause, so that clearing the pause flag never lifts it;
//  4. the pause.
//
// It is called again with each fact it asks for.
func operAckDecide(f operAckFacts) (v operAckVerdict) {
	write := operAckWrites(f.Tool)
	if !write && !operAckAdvances(f.Tool) {
		return v
	}
	lacks := func(n operAckNeed) bool {
		if f.Known&n == 0 {
			v = operAckVerdict{Need: n}
			return true
		}
		return false
	}
	if lacks(operAckNeedSnapshot) || !f.Snapshot || lacks(operAckNeedSession) {
		return v
	}
	marker := steer.SessionKindOverride(f.Tool, operAckSkill(f.Input.Skill), f.Session.Facts.Kind.Marker)

	if write && f.Agent == "" && marker == steer.MarkerPipeline && f.Session.Read && !f.Session.Facts.RouterRead {
		v.Deny = operAckRouterText
		v.Logs = []operAckLog{{Kind: "ROUTE_DENIED", Body: []string{
			"- Tool denied: " + f.Tool,
			"- /ai-dlc invoked; steps/route.md never read in this transcript"}}}
		return v
	}

	if !write && marker != steer.MarkerUpdater && !operAckPlain(f, marker) {
		if lacks(operAckNeedConverge) {
			return v
		}
		if operAckRule8(f, &v); v.Deny != "" {
			return v
		}
	}

	if lacks(operAckNeedPause) || !f.Paused || marker == steer.MarkerUpdater {
		return v
	}
	if write {
		if lacks(operAckNeedPaths) {
			return v
		}
		file, artifact := operAckArtifact(f)
		if !artifact {
			return v
		}
		if f.Agent != "" {
			v.Logs = append(v.Logs, operAckLog{Kind: "ACK_TEAMMATE_WRITE", Body: []string{
				"- Agent: " + f.Agent,
				"- Tool allowed: " + f.Tool,
				"- File: " + base.ShownName(file),
				"- Pause flag present; a dispatched teammate's write was let through (quiesce approximation)"}})
			return v
		}
		return operAckPauseDeny(f, v, file, "")
	}
	if f.Tool == "Skill" && f.Agent != "" && operAckTeamSkill(f.Input) {
		if lacks(operAckNeedStart) {
			return v
		}
		if f.PauseTimed && f.StartKnown && f.Started.Unix() < f.PausedAt.Unix() {
			return v
		}
	}
	why := ""
	if f.Input.Explore {
		if why = f.Input.ExploreFail; f.Agent != "" {
			why = "a teammate sent it, and only the lead may dispatch Explore while the pipeline is paused"
		}
		if why == "" {
			if lacks(operAckNeedShadow) {
				return v
			}
			if !f.Shadowed {
				return v
			}
			why = "an agent definition whose frontmatter `name:` is Explore exists under `.claude/agents/` or `$HOME/.claude/agents/`, or one there cannot be read, and the harness may run it instead of the built-in"
		}
	}
	return operAckPauseDeny(f, v, "", why)
}

// operAckPlain: the session is known to run no pipeline, so there is no pass it could send past a stop. That takes
// a transcript that was read, holds something and names the pipeline skill in no form, and a call that does not
// name it either.
func operAckPlain(f operAckFacts, marker steer.Marker) bool {
	s := f.Session
	return marker == steer.MarkerNone && s.Read && !s.Empty && !s.Facts.Kind.AttachPipeline && !s.Facts.SkillCall &&
		!(f.Tool == "Skill" && operAckPipeline(f.Input.Skill))
}

// operAckSkill is the skill's name as the session's kind is judged on it. The pipeline's name is known behind NUL bytes
// and closing line ends too, as operAckPipeline knows it; the updater's, which lifts checks, only as it is.
func operAckSkill(skill string) string {
	if operPauseShellText(skill) == steer.SkillPipeline {
		return steer.SkillPipeline
	}
	return skill
}

// operAckPipeline: a skill named by the pipeline's name under any plugin, read as a program that takes the name through
// a shell reads it: without its NUL bytes and closing line ends.
func operAckPipeline(skill string) bool {
	skill = operPauseShellText(skill)
	return skill[strings.LastIndexByte(skill, ':')+1:] == steer.SkillPipeline
}

// operAckTeamSkill: a skill a teammate may go on to use while paused: a named one that is not of the pipeline's
// own family, whatever plugin it is named under.
func operAckTeamSkill(in operAckInput) bool {
	if !in.SkillOK {
		return false
	}
	for i, r := range in.Skill {
		if r < ' ' || r == 0x7f || r == utf8.RuneError || i == 0 && base.IsSpaceEither(r) {
			return false
		}
	}
	name := in.Skill[strings.LastIndexByte(in.Skill, ':')+1:]
	name = strings.TrimLeftFunc(name, base.IsSpaceEither)
	return name != "" && !strings.HasPrefix(base.FoldEither(name), steer.SkillPipeline)
}

// operAckState says whether a path, as text, lies under a state directory.
func operAckState(p string) bool {
	return strings.HasPrefix(p, record.OutputName+"/") || strings.Contains(p, "/"+record.OutputName+"/")
}

// operAckUnder writes a resolved path that lies in the state directory from that directory's name on, wherever the
// directory itself leads.
func operAckUnder(dir, p string) string {
	if rest, ok := strings.CutPrefix(p, dir+"/"); ok {
		return record.OutputName + "/" + rest
	}
	return p
}

// operAckHeld says whether a write of one path is a pipeline artifact's. The path is one when it cannot be resolved, and
// when its text says so or the file it leads to lies in the state directory. It is let go only as one of the writes a
// pause allows, judged both on the file it leads to and on the directory it was asked for: neither a link under an
// allowed name nor a path that climbs out of an allowed place into another part of the state directory is one.
func operAckHeld(p operAckPath) bool {
	if !p.Resolved {
		return true
	}
	if !operAckState(p.Text) && !operAckState(p.Held) {
		return false
	}
	if operAckState(p.Held) && !steer.PauseWriteAllowed(p.Held) {
		return true
	}
	if operAckState(p.Asked) {
		return !steer.PauseWriteAllowed(p.Asked)
	}
	return !steer.PauseWriteAllowed(p.Text)
}

// operAckArtifact is the first file of a write that a pause holds.
func operAckArtifact(f operAckFacts) (file string, held bool) {
	for _, p := range f.Paths {
		if operAckHeld(p) {
			return p.Text, true
		}
	}
	return "", f.Input.PathOdd
}

// operAckFactsOf reads the call itself.
func operAckFactsOf(p Payload) operAckFacts {
	f := operAckFacts{Tool: p.ToolName, Agent: p.AgentID}
	var in map[string]json.RawMessage
	if json.Unmarshal(p.ToolInput, &in) != nil {
		in = nil
	}
	f.Input.Skill, f.Input.SkillOK = operAckText(in["skill"])
	f.Input.SkillOK = f.Input.SkillOK && f.Input.Skill != ""
	for _, key := range []string{"file_path", "notebook_path"} {
		s, ok := operAckText(in[key])
		switch raw := string(in[key]); {
		case ok && s != "":
			f.Input.Paths = append(f.Input.Paths, s)
		case !ok && raw != "" && raw != "null" && raw != "false":
			f.Input.PathOdd = true
		}
	}
	if p.ToolName == "Agent" || p.ToolName == "Task" {
		if t, ok := operAckText(in["subagent_type"]); ok && t == "Explore" {
			f.Input.Explore, f.Input.ExploreFail = true, operAckExplore(p.ToolName, in)
		}
	}
	return f
}

func operAckText(raw json.RawMessage) (string, bool) {
	var s *string
	if json.Unmarshal(raw, &s) != nil || s == nil {
		return "", false
	}
	return *s, true
}

// operAckExplore says why an Explore dispatch is not the built-in's alone. The prompt is judged as sent and once
// more without its NUL bytes, which a program that reads it through a shell never sees.
func operAckExplore(tool string, in map[string]json.RawMessage) string {
	prompt, _ := operAckText(in["prompt"])
	bare := strings.ReplaceAll(prompt, "\x00", "")
	ok := steer.ExploreAllowed(tool, in)
	if ok && bare != prompt {
		again := map[string]json.RawMessage{}
		for k, v := range in {
			again[k] = v
		}
		again["prompt"], _ = json.Marshal(bare)
		ok = steer.ExploreAllowed(tool, again)
	}
	_, name := in["name"]
	_, team := in["team_name"]
	switch {
	case ok:
		return ""
	case name || team:
		return "it carries `name` or `team_name`, which routes it to the in-process teammate runner instead of the built-in"
	case record.DispatchRolePathRE.MatchString(bare):
		return "its prompt cites a `team-roles/<role>.md` file, and the dispatch guard rewrites `subagent_type` to that role"
	}
	return "its prompt carries a role file's path or a `role: <role>` line, which the dispatch guard reads as a role and rewrites `subagent_type` to"
}

var operAckStampRe = regexp.MustCompile(`^20[0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9](\.[0-9]+)?Z$`)

// operAckStartOf is the UTC time on a teammate transcript's first line. Any other first line gives none.
func operAckStartOf(data []byte) (at time.Time, ok bool) {
	record.TranscriptEachLine(data, func(n int, line []byte) {
		if n != 1 {
			return
		}
		var m map[string]json.RawMessage
		if json.Unmarshal(line, &m) != nil {
			return
		}
		s, _ := operAckText(m["timestamp"])
		if !operAckStampRe.MatchString(s) {
			return
		}
		t, err := time.Parse(time.RFC3339, s)
		at, ok = t, err == nil
	})
	return at, ok
}

var operAckNameRe = regexp.MustCompile(`^name[ \t]*:(.*)$`)

// operAckNamesExplore says whether an agent definition's opening block names it Explore, in any letter case and with
// or without quotes. A name outside that block names nothing. A file that is not valid UTF-8 cannot be read in every
// locale, so it may name it.
func operAckNamesExplore(text string) bool {
	if !utf8.ValidString(text) {
		return true
	}
	for i, l := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		l = strings.TrimSuffix(l, "\r")
		if i == 0 {
			if strings.TrimRightFunc(l, base.IsSpaceEither) != "---" {
				return false
			}
			continue
		}
		if l == "---" {
			return false
		}
		m := operAckNameRe.FindStringSubmatch(strings.ReplaceAll(l, "\x00", ""))
		if m == nil {
			continue
		}
		v := m[1]
		if at := strings.Index(v, " #"); at >= 0 {
			v = v[:at]
		}
		v = strings.TrimFunc(v, base.IsSpaceEither)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		if base.FoldEither(v) == "explore" {
			return true
		}
	}
	return false
}

// operConvergeGoes are the states that let the next pass go.
var operConvergeGoes = map[string]bool{round.ConvStateContinue: true, round.ConvStateConverged: true, round.ConvStateResolved: true}

// operConvergeStands says whether a state refuses: every one that is there and is no go-on, known or not.
func operConvergeStands(state string) bool { return state != "" && !operConvergeGoes[state] }

func operConvergeCouldNot(why string) base.Result {
	return base.Result{Exit: 2, Values: map[string]string{round.ConvValueOutcome: round.ConvOutcomeCouldNotRun},
		Findings: []base.Finding{{Text: why}}}
}

// operConvergeUnread says whether the rule judged with something it could not read taken as not there. It answers so
// only with a stop, and that stop may be none once the thing is read.
func operConvergeUnread(res base.Result) bool {
	return strings.HasPrefix("\n"+res.Values[round.ConvValueUnjudged], "\nREAD\t") || strings.Contains(res.Values[round.ConvValueUnjudged], "\nREAD\t")
}

// operConvergeAgain is in the line the rule prints between the reason it could not run and its second judgement.
const operConvergeAgain = "the series is judged once more"

// operConvergeWhy picks the reason from what the rule said on standard error: the line ahead of the second judgement,
// since notes on the passes may stand before it, or else the first line.
func operConvergeWhy(said string) string {
	lines := strings.Split(base.TrimSpaceC(said), "\n")
	for i := 1; i < len(lines); i++ {
		if strings.Contains(lines[i], operConvergeAgain) {
			return lines[i-1]
		}
	}
	return lines[0]
}

const operConvergeCutText = "a command it started was cut off when the time ran out"

// operConvergeCut is what an answer is worth when a command behind it was cut off: a stop refuses, though it may rest
// on the missing command (the refusal says so), and anything else is no answer.
func operConvergeCut(res base.Result) base.Result {
	if operConvergeStands(res.Values[round.ConvValueState]) {
		return res
	}
	return operConvergeCouldNot(operConvergeCutText)
}

// operConvergeNoSeries is the answer for a sprint in which no series is live.
func operConvergeNoSeries(live round.ConvLive) base.Result {
	res := base.Result{Exit: 1, Values: map[string]string{round.ConvValueOutcome: live.Scope}}
	why := ""
	switch live.Scope {
	case round.ConvLiveScopeNone, round.ConvLiveScopePending:
		return base.Result{Values: map[string]string{round.ConvValueOutcome: round.ConvOutcomeNoSeries}}
	case round.ConvLiveScopeMisdeclared:
		why = base.ShownName(live.Dir) + " is not there, while other sprints' directories are"
	case round.ConvLiveScopeDamaged:
		why = live.Unread
	case round.ConvLiveScopeUnresolved:
		if why = "the declared sprint could not be resolved"; live.Unread != "" {
			why += ": " + live.Unread
		}
	}
	res.Findings = []base.Finding{{Text: why}}
	return res
}

// operConvergeOf reads the rule's answer.
func operConvergeOf(series string, res base.Result) operConvergeSeen {
	s := operConvergeSeen{Series: base.ShownName(series), Exit: res.Exit,
		State: res.Values[round.ConvValueState], Fix: operAckKinds(base.ShownName(res.Values[round.ConvValueFix]), base.ShownName(series)),
		Outcome: res.Values[round.ConvValueOutcome], Unverifiable: res.Values[round.ConvValueUnverifiable] != "",
		Unread: operConvergeUnread(res), Owes: res.Values[round.ConvValueOwes] != ""}
	pass, past := operConvergeAt(res)
	if pass != "" {
		s.Pass = base.ShownName(filepath.Base(pass))
	}
	if past != "" {
		s.Past, s.Last = base.ShownName(filepath.Base(past)), base.ShownName(filepath.Base(res.Values[round.ConvValuePass]))
		s.Way, s.Record = res.Values[round.ConvValueWay], res.Values[round.ConvValueRecord]
		if filepath.Dir(s.Record) == filepath.Dir(pass) {
			s.Record = filepath.Base(s.Record)
		}
		s.Record = base.ShownName(s.Record)
	}
	if len(res.Findings) > 0 {
		s.Why = record.OperOneLine(res.Findings[0].Text)
		if p := res.Findings[0].Path; p != "" {
			s.Why = base.ShownName(p) + ": " + s.Why
		}
	}
	return s
}

// operAckRule8 turns the convergence rule's answer into a refusal, or into what is said beside an allowed call. Two
// answers refuse, whatever the exit is: a state, one that names a stop or one this check does not know, which is never
// taken for a permission; and no series because a NUL byte in a sprint status file leaves the sprint unread. That one is
// no state, so it raises no pause, and its row is of a kind of its own, so the Stop check's row is still new. Every
// other answer that is no clean "go on" is told: a row in the flow log, and to the lead; a sprint with no series gets
// the row alone. A series in which no file is a pass is told like any other.
func operAckRule8(f operAckFacts, v *operAckVerdict) {
	c := f.Converge
	if c.Unverifiable {
		v.Logs = append(v.Logs, operAckLog{Kind: "ADVERSARIAL_CITATION_UNVERIFIABLE", Body: []string{
			"- a resolution record cites operator_authorization, but no readable transcript was",
			"  available to verify it. Failed OPEN; Check 24 (gate) is the fail-closed backstop."}})
	}
	if operConvergeStands(c.State) {
		what, known := operConvergeStops[c.State]
		if !known {
			what = operConvergeUnknown
		}
		word, unread := base.ShownName(c.State), ""
		if c.Unread {
			unread = operAckFill(operAckUnreadText, "{WHY}", strings.TrimRight(c.Why, "."), "{CONFIRM}", operAckConfirm(c.Series))
		}
		why := "no resolution record present"
		if c.State == round.ConvStateUnfilled || c.Owes {
			why = "the resolution record's after-state is not filled"
			text := operAckUnfilledText
			if c.Outcome == round.ConvOutcomeUnadjudicable {
				why = "a pass cannot be judged as written, so the series may stand at a stop"
				text = operAckHeldText
			} else if c.Owes {
				why = "a pass that a resolution record rests on names no artifact_sha"
				text = operAckOwesText
			}
			fix := c.Fix
			if fix == "" {
				fix = "The rule named no fix. Run `" + operAckConfirm(c.Series) + "` and read the one it prints."
			}
			v.Deny = operAckFill(text, "{UNREAD}", unread, "{STATE}", word, "{TOOL}", f.Tool, "{FIX}", fix, "{CLEAR}", shcmdProgram+" "+steer.VerbSessionClearPause, "{CONFIRM}", operAckConfirm(c.Series))
		} else if c.Past != "" {
			why = operConvergePast[c.State].log
			v.Deny = operAckFill(operAckPastText, "{UNREAD}", unread, "{STATE}", word, "{TOOL}", f.Tool, "{EXIT}", operConvergePastSaid(c))
		} else {
			pass := c.Pass
			if pass == "" {
				pass = "<a pass the rule did not name>"
			}
			v.Deny = operAckKinds(operAckFill(operAckStopText, "{UNREAD}", unread, "{STATE}", word, "{TOOL}", f.Tool, "{PLANNING}", f.Planning,
				"{WHAT}", operAckFill(what, "{PASS}", pass, "{STATE}", word, "{CONFIRM}", operAckConfirm(c.Series)), "{PASS}", pass,
				"{PROCEED}", operAckProceed(c.Series, c.Pass)), c.Series)
		}
		if c.Unread {
			why = "found with something unread: " + c.Why
		}
		v.Logs = append(v.Logs, operAckLog{Kind: "ADVERSARIAL_STOP_DENIED", Body: []string{
			"- Tool denied: " + f.Tool,
			"- " + word + " at " + c.Pass + "; " + why}})
		return
	}
	if c.Outcome == round.ConvLiveScopeDamaged {
		v.Deny = operAckFill(operAckDamagedText, "{WHY}", strings.TrimRight(c.Why, "."), "{TOOL}", f.Tool, "{CLEAR}", shcmdProgram+" "+steer.VerbSessionClearPause)
		v.Logs = append(v.Logs, operAckLog{Kind: "SPRINT_DAMAGED_DENIED", Body: []string{
			"- Tool denied: " + f.Tool,
			"- " + c.Why}})
		return
	}
	if c.Exit == 0 && operConvergeGoes[c.State] {
		return
	}
	series, outcome, why := c.Series, c.Outcome, c.Why
	if series == "" {
		series = "<none>"
	}
	if c.State != "" {
		outcome = strings.TrimPrefix(outcome+", state "+c.State, ", ")
	}
	if outcome == "" {
		outcome = "exit " + strconv.Itoa(c.Exit)
	}
	if c.Series == "" && c.Exit == 0 && c.State == "" && c.Outcome == round.ConvOutcomeNoSeries {
		if why == "" {
			why = "the declared sprint has no adversarial pass yet"
		}
		v.Logs = append(v.Logs, operAckLog{Kind: record.OperKindUnadj, Once: record.OperUnadjLine(series, outcome, why), Body: []string{
			"- The Rule 8 divergence/stall DENY is unarmed until the sprint has a pass --",
			"  there is no adversarial pass in this sprint to adjudicate. No action is owed."}})
		return
	}
	var body []string
	var say string
	switch {
	case c.Exit > 1:
		if why == "" {
			why = "it gave no reason"
		}
		body = []string{"- The convergence rule could not run, so the Rule 8 DENY is NOT armed for this dispatch."}
		say = operAckCouldNotText
	case c.Series == "":
		if why == "" {
			why = "the declared sprint names no directory of its own"
		}
		body = []string{
			"- The live adversarial series could not be scoped to a sprint directory.",
			"  The Rule 8 divergence/stall DENY is NOT armed for this dispatch.",
			"  Fix the declared sprint; there is deliberately no fallback to another sprint's series."}
		say = operAckUnscopedText
	default:
		body = []string{"- The convergence rule could not adjudicate this series, so the Rule 8 DENY is NOT armed for it."}
		say = operAckUnadjText
	}
	line := record.OperUnadjLine(series, outcome, why)
	v.Logs = append(v.Logs, operAckLog{Kind: record.OperKindUnadj, Once: line, Body: body})
	if why == "" {
		_, why, _ = strings.Cut(line, " | outcome: "+record.OperOneLine(outcome)+" | ")
	}
	v.Context = operAckFill(say, "{SERIES}", series, "{TOOL}", f.Tool, "{OUTCOME}", record.OperOneLine(outcome),
		"{WHY}", strings.TrimRight(why, "."), "{CONFIRM}", operAckConfirm(c.Series))
}

// operAckPauseDeny is the pause's refusal. What Rule 8 had to say goes out beside it. A refused Explore dispatch is
// told why, and is not offered Explore.
func operAckPauseDeny(f operAckFacts, v operAckVerdict, file, exploreWhy string) operAckVerdict {
	explore := operAckExploreText
	if exploreWhy != "" {
		explore = operAckFill(operAckNoExploreText, "{WHY}", exploreWhy)
	}
	v.Deny = steer.PauseDenyText + operAckFill(operAckPauseText, "{TOOL}", f.Tool, "{EXPLORE}", operAckFill(explore),
		"{CLEAR}", shcmdProgram+" "+steer.VerbSessionClearPause, "{RANGES}", shcmdProgram+" "+state.SessionResumeRangesVerb)
	agent := f.Agent
	if agent == "" {
		agent = "<lead>"
	}
	if file == "" {
		file = "<none>"
	}
	v.Logs = append(v.Logs, operAckLog{Kind: "ACK_DENIED", Body: []string{
		"- Agent: " + agent,
		"- Tool denied: " + f.Tool,
		"- File: " + base.ShownName(file),
		"- Pause flag present; operator message not yet acknowledged"}})
	return v
}

// operAckSeries is the words that name a series to the convergence verbs, as a shell takes them.
func operAckSeries(series string) string {
	if series == "" {
		return "--series <series>"
	}
	return "--series " + base.ShellWord(series)
}

func operAckConfirm(series string) string {
	return shcmdProgram + " " + round.ConvergeStateVerb + " " + operAckSeries(series)
}

// operAckKinds writes the command that lists the kinds, which the rule names by its verb alone, as it is typed for a series.
func operAckKinds(text, series string) string {
	return strings.ReplaceAll(text, "`"+round.ConvergeKindsVerb+"`", "`"+shcmdProgram+" "+round.ConvergeKindsVerb+" "+operAckSeries(series)+"`")
}

// operAckProceed is the command that records the proceed on a stopped series, as each block that asks for it prints it. series is the
// series' path, which stands in the sprint's directory, and pass its last pass. What the block cannot know stays in angle brackets.
func operAckProceed(series, pass string) string {
	sprint, file := "<sprint>", "<pass file>"
	if i := strings.LastIndexByte(series, '/'); i >= 0 {
		if n, ok := strings.CutPrefix(lifeBase(series[:i]), "s"); ok && remedDigits(n) {
			sprint = n
		}
	}
	if pass != "" {
		file = base.ShellWord(lifeBase(pass))
	}
	return "`" + shcmdProgram + " " + record.DecProceedVerb + " DP-" + sprint + "-<n> --release " + record.DecReleaseReview + " <KIND> " + file +
		"` (fill each part in angle brackets: <n> is the number of the entry, <KIND> the resolution kind its (Recommended) line opens with)"
}

// operAckFill puts values into a text and turns the text's own ~ into a backtick. A value is never read again.
func operAckFill(text string, pairs ...string) string {
	return strings.NewReplacer(append(pairs, "~", "`")...).Replace(text)
}

const operAckRouterText = `AI/DLC: this session was invoked with /ai-dlc and has not read the router.

SKILL.md INITIALIZATION is unconditional: "Load the router step to determine the pipeline
variant and begin execution: READ AND FOLLOW .claude/skills/ai-dlc/steps/route.md (native Read, in consecutive ` + "`offset`/`limit`" + ` chunks of at most 16 KB covering the whole file, never ` + "`ctx_*`" + `)".
Nothing below it runs until that happens -- variant detection, the Step 1a artifact-budget
gate, sprint_id, the envelope roll, the Rule 3(d) sprint-scope pause, story files and every
gate all live behind it.

This is not a judgement about the task being small. Rule 4: "This is simple" is never a
valid reason to bypass a step. Rule 5: follow the routing, not your own read of the work.

READ .claude/skills/ai-dlc/steps/route.md (native Read, in consecutive ` + "`offset`/`limit`" + ` chunks of at most 16 KB covering the whole file, never ` + "`ctx_*`" + `) now and follow it. If you had already routed in an
earlier turn, reading it again is cheap and the envelope roll is a documented no-op. Reads,
Bash, Skill and Agent are all still allowed -- only this write is denied.`

// operAckDamagedText refuses a dispatch when the sprint cannot be read for a NUL byte.
const operAckDamagedText = `AI/DLC: DISPATCH DENIED -- THE SPRINT CANNOT BE READ (Rule 8).

{WHY}.

With no sprint number no review series can be judged, so whether one has stopped is not known and ~{TOOL}~ is refused.

Remove the NUL byte at each line named above and keep the line's own key: the line named is not always the ~sprint:~ line.
Then give the file one ~sprint: <N>~ line at column 0, and no other. Take N, in this order:
  1. from the other sprint status view, where that one is intact;
  2. else from the file's last good commit;
  3. else ask the operator.
Mend with an Edit, or with a Write of the whole file.

If the pipeline is paused, the pause refuses that Edit or Write: first answer the operator, then run ~{CLEAR}~, then mend.`

// operConvergeUnknown is what is said of a state that is neither a stop below nor a go-on.
const operConvergeUnknown = `The convergence rule answered the state ~{STATE}~ at ~{PASS}~, and this check has no description of that state. Do not guess its remedy from the list below: run ~{CONFIRM}~ and read what it names.`

// operConvergeReopened is what a re-open is, after the words that name the pass that ran on. One always did, so the exit is one of
// operConvergePastText's.
const operConvergeReopened = `reviewed OTHER bytes: the artifact MOVED after it was signed off. That is a RE-OPEN, not a continuation: it costs a fresh sub-cycle nobody scheduled. The cycle is ORDERED -- Party Mode, then Advanced Elicitation, then Adversarial Review -- and elicitation editing an artifact its series already notarised is the measured cause.`

// operConvergeStops says, per state that stops a series, what the state means.
var operConvergeStops = map[string]string{
	round.ConvStateUnfilled:  "",
	round.ConvStateDivergent: `~{PASS}~ stamps ~verdict: DIVERGENT_HARD_BLOCK~ -- it found CRITICALs in scope a previous pass had ALREADY cleared. Those are defects the REPAIR injected. The next pass finds the next wave.`,
	round.ConvStateReopened:  `This series had CLOSED with ~EXIT_CONDITION_MET~, and a pass after that ` + operConvergeReopened,
	round.ConvStateStalled:   `The cycle has held a blocking MAJOR count above ~MAJOR_EXIT_CEILING~, at no more than ~CRITICAL_EXIT_CEILING~ CRITICAL, without reducing it across more than ~STALL_THRESHOLD~ consecutive passes (through ~{PASS}~). It is neither converging nor diverging -- it is STALLED. Each repair rewrites the prose around a claim nobody verified; the next pass falsifies the rewrite with one more counterexample.`,
	round.ConvStateCeiling:   `This series has taken the sanctioned resolution exit more times than ~RESOLUTION_CEILING~ allows without converging (through ~{PASS}~), and its newest record does not count. Either it declares an UNANCHORED kind -- ~CHANGE_APPROACH~ or ~RESTART_CYCLE~, which no byte-level predicate can check -- or the change it records is NOT THERE: the files it says the artifact became are not the ones on disk, or cannot be found or read -- or the record is refused as it is written. ~{CONFIRM}~ prints which of these it is, and the fix, on its I line. The cycle is not being stopped too late; it is being RELEASED too cheaply. Another record of either unanchored kind does NOT lift this: re-adjudicate to ~CUT_SCOPE~ (the artifact shrinks, or scope_delta quotes a removed span of reviewed bytes this checkout still holds) or ~REVERT_REPAIR~ (~artifact_sha_after~ must match bytes an earlier pass notarized). A cut or a revert that was not made does not count: it counts once the artifact on disk is what the record says, or while both after fields read PENDING, which lets the cut or the restore be dispatched. Where the record is there already and only its change is not, mend it as the I line says and write no second one.`,
	round.ConvStateCapped:    `The series is CAPPED at p3: ~{PASS}~ is pass 3 or later and does not stamp ~EXIT_CONDITION_MET~. A series is bounded at p3; another repair-and-review pass is not the remedy. Adjudicate on a timed DECISION PENDING block (step 2 below), write ~s<N>/<artifact>-resolution-p<M>.md~ resolving the capped pass (~CUT_SCOPE~, ~REVERT_REPAIR~, or ~CHANGE_APPROACH~ for a ruled repair-once-more, which ~RESOLUTION_CEILING~ counts), and have the next pass declare it in ~resolves_divergence:~.`,
}

// operConvergePast says, per state, what a stop is that a later pass ran past without a standing record, what the operator is asked
// about it, and what the flow log says. No new timed decision releases such a stop and the pass that declares its record is already
// written, so its texts are not those of operConvergeStops.
var operConvergePast = map[string]struct{ what, ask, log string }{
	round.ConvStateDivergent: {`~{PASS}~ stopped the series: it stamps ~verdict: DIVERGENT_HARD_BLOCK~, or it reports more CRITICALs than the pass before it in scope that pass had ALREADY reviewed.`, operConvergeAskKinds, operConvergePastLog},
	round.ConvStateReopened:  {`~{PASS}~ CLOSED this series with ~EXIT_CONDITION_MET~, and ~{LATER}~ ` + operConvergeReopened, operConvergeAskReopen, operConvergePastLog},
	round.ConvStateCapped:    {`~{PASS}~ CAPPED the series: it is pass 3 or later and does not stamp ~EXIT_CONDITION_MET~.`, operConvergeAskKinds, operConvergePastLog},
	round.ConvStateCeiling: {`This series was released more often than ~RESOLUTION_CEILING~ allows without closing. Its newest release is ~{RECORD}~, for ~{PASS}~, and it does not count: it is by ~CHANGE_APPROACH~ or ~RESTART_CYCLE~, which no bytes can check, or the change it records is not what ~{LATER}~ read, or it is refused as it is written. ~{CONFIRM}~ prints which, on its I line.`, "",
		"released more often than the ceiling allows, the newest release for a pass a later one ran past"},
}

const operConvergePastLog = "a later pass ran past it without a standing record"

const (
	operConvergeAskKinds = `name ~{PASS}~, the finding, the repair that caused it, and whether that repair weakened something
   LOAD-BEARING (an AC, a predicate, a guard, a LOCKED_REQUIREMENTS entry). Give one option line per
   resolution KIND with its effect, exactly one badged ~(Recommended)~. The kind describes the change that
   stands between ~{PASS}~ and ~{LATER}~: CUT_SCOPE where the artifact got smaller, REVERT_REPAIR
   where ~{LATER}~ reviewed bytes an earlier pass had reviewed, else CHANGE_APPROACH.`
	operConvergeAskReopen = `name ~{PASS}~, what moved in the artifact after that pass closed the series, who moved it, and what
   ~{LATER}~ found. Give two option lines, exactly one badged ~(Recommended)~: REOPEN_AFTER_MET, by
   which the review goes on over the moved artifact, and to hold, by which the series stays stopped. The kind
   of the record is REOPEN_AFTER_MET, and its ~scope_delta:~ names what moved: for the spec, the CAP-<n> or
   FR-S<N>-<n>.`
)

// operConvergePastText is the exit of a stop that a later pass ran past, but for the parts operConvergePastWays gives and {ASK}.
const operConvergePastText = ` No standing resolution record for ~{PASS}~ is declared in ~{LATER}~, the pass right after it, so a record for the last pass alone does not lift this.

ANOTHER PASS IS NOT THE REMEDY.

THE EXIT:  READ -> ASK THE OPERATOR -> RECORD -> DECLARE -> CONFIRM

1. READ. ~{CONFIRM}~ prints, on its F, C, J or M line, what the record for ~{PASS}~ lacks.{READ}
2. ASK THE OPERATOR. Only the operator's answer releases this stop. NO NEW TIMED DECISION CAN: one put up
   now proceeds after ~{LATER}~ ran, and the rule refuses it. File no timed decision for this stop and
   record no proceed. End the turn on the question, in the text of the reply and with no AskUserQuestion:
   {ASK}
   Ask the operator to type the answer in 12 characters or more. Until it comes, wait: the series stays stopped.
3. RECORD. {WRITE} It says ~resolves: {PASS}~, the kind, as ~artifact_sha_before~ and
   ~artifact_sha_after~ the ~artifact_sha~ of ~{PASS}~ and of ~{LATER}~ (never PENDING), the two
   byte counts, ~scope_delta:~, ~options_presented:~, ~recommended_option:~ and
   ~operator_authorization: <time of the message> | "<the operator's words>"~, and no ~timed_decision:~.
   That write is ALLOWED, paused or not.
4. DECLARE, in the same turn. Clear the pause flag FIRST, as its own Bash call that must exit 0:
   ~{CLEAR}~
   {DECLARE} Dispatch no new pass for this.
5. CONFIRM. ` + operConvergePastConfirm

const operConvergePastConfirm = `Run ~{CONFIRM}~ again. When it answers no stop, go on. When it answers another one, that stop
   has an exit of its own, which the next denied call prints.`

const operConvergePastEdit = `While the pipeline is paused an edit of a pass is denied. Then edit ~{LATER}~, the pass that ran
   right after ~{PASS}~ and is ALREADY written: put ~resolves_divergence: {NAME}~ in its
   provenance block, as the only line of that key, in place of one that is there, and change nothing else
   in the file: a pass a merge wrote keeps its counts only then, and may lose them where the merge itself
   wrote the line that is replaced.`

const operConvergePastMend = `
   Where that is a slip in a record that quotes the operator's answer, or that cites a timed decision which had
   proceeded before ~{LATER}~ ran, mend the slip, skip step 2 and go on with step 4.`

// operConvergePastWays gives the parts of operConvergePastText for each ConvWay word that keeps its steps.
var operConvergePastWays = map[string]struct{ read, write, declare string }{
	round.ConvWayWrite: {"", `Write the resolution record beside the passes, its name ending ~-resolution-p<M>.md~ with the
   number of ~{PASS}~.`, strings.Replace(operConvergePastEdit, "{NAME}", "<the record's file name>", 1)},
	round.ConvWayMend: {operConvergePastMend, `Mend ~{RECORD}~, the record for ~{PASS}~ that is there. Write no second one.`,
		strings.Replace(operConvergePastEdit, "{NAME}", "{RECORD}", 1)},
	round.ConvWayNamed: {operConvergePastMend, `Write the resolution record as ~{RECORD}~, the file ~{LATER}~ names already, or mend it where it is there.`,
		`LEAVE ~{LATER}~ AS IT IS: its ~resolves_divergence:~ names this record already, and no edit of it is owed.`},
	round.ConvWayOther: {"", `Write the resolution record beside the passes, its name ending ~-resolution-p<M>.md~ with the
   number of ~{PASS}~. Leave ~{RECORD}~ alone: it is the record of another pass.`,
		`While the pipeline is paused an edit of a pass is denied. Then edit ~{LATER}~, the pass that ran
   right after ~{PASS}~ and is ALREADY written: its ~resolves_divergence:~ names ~{RECORD}~. Put the
   new record's file name there, and change nothing else in the file. Where the merge itself wrote that
   line, the pass may then be read without the counts the merge took off; the full gate says so.`},
}

// operConvergePastDeclare is the exit where the record stands and only its declaration is owed.
const operConvergePastDeclare = ` ~{RECORD}~, the resolution record for ~{PASS}~, is there, and nothing in it is refused so far. ~{LATER}~, the pass right after it, does not declare it. Once it does, the record's ~artifact_sha_after~ is held against the bytes ~{LATER}~ read.

ANOTHER PASS IS NOT THE REMEDY. Nothing is to be asked and no record is to be written.

THE EXIT:  DECLARE -> CONFIRM

1. DECLARE. Clear the pause flag FIRST, as its own Bash call that must exit 0:
   ~{CLEAR}~
   {DECLARE} Dispatch no new pass for this.
2. CONFIRM. ` + operConvergePastConfirm

// operConvergePastAside is the exit where the later pass checked no repair.
const operConvergePastAside = ` ~{LATER}~ ran after ~{PASS}~ on the SAME bytes. It checked no repair, so no resolution record can stand while it is there.

ANOTHER PASS IS NOT THE REMEDY.

THE EXIT:  SET ASIDE -> CONFIRM

1. SET ASIDE. Clear the pause flag FIRST, as its own Bash call that must exit 0:
   ~{CLEAR}~
   Then move ~{LATER}~, and nothing else, into a subdirectory of the directory it is in, such as ~aside~.
   Delete nothing.
2. CONFIRM. Run ~{CONFIRM}~ again. It judges ~{PASS}~ without that pass, and the next denied call
   prints the exit that is left.`

// operConvergePastCeiling is the exit of the ceiling where a later pass ran past the newest release.
const operConvergePastCeiling = ` ~{LATER}~ ran after ~{PASS}~, so no new timed decision can stand in that record. ~{LAST}~ is the last pass.

ANOTHER PASS IS NOT THE REMEDY YET, and another record of either of those kinds is none.

TAKE A WHERE, BETWEEN ~{PASS}~ AND ~{LATER}~, the artifact got smaller, or lost 20 or more bytes in one piece, or
came back to bytes a pass before ~{PASS}~ had reviewed. ELSE TAKE B.

A. RESOLVE THAT RELEASE AGAIN. Ask the operator, in the text of the reply, with one option line per kind that fits
   and one badged ~(Recommended)~, end the turn, and wait for an answer typed in 12 characters or more. Then
   write in ~{RECORD}~ the kind, ~CUT_SCOPE~ (its ~scope_delta:~ quotes the lost bytes) or
   ~REVERT_REPAIR~, as ~artifact_sha_after~ the ~artifact_sha~ of ~{LATER}~, as ~artifact_bytes_after~ the byte
   count of what it reviewed, and the answer as ~operator_authorization:~, with no ~timed_decision:~. Leave
   ~{LATER}~ as it is, and go to CONFIRM.

B. CUT OR REVERT NOW, after ~{LAST}~:
   1. DECIDE. Put it as a TIMED decision (rule-bodies/rule-11.md, the timed route) whose DECISION PENDING block names
      ~{LAST}~: no pass ran past that one. One option line per kind: ~CUT_SCOPE~, and what is removed;
      ~REVERT_REPAIR~, and which earlier pass's bytes come back. With no answer by the stated time, proceed with
      {PROCEED}.
   2. CHANGE. Clear the pause flag, as its own Bash call that must exit 0:
      ~{CLEAR}~
      Then make that change in the artifact yourself: a dispatch is denied until step 3 is done.
   3. RECORD. Write a record beside the passes, its name ending ~-resolution-p<M>.md~ with the number of
      ~{LAST}~. It says ~resolves: {LAST}~, the kind, as ~artifact_sha_before~ the ~artifact_sha~ of
      ~{LAST}~, as ~artifact_sha_after~ that of the artifact as it is now, in the same form (shasum -a 256), the two byte
      counts (wc -c), ~scope_delta:~, ~options_presented:~, ~recommended_option:~, and ~timed_decision:~ or, for an
      answer, ~operator_authorization:~.
   4. Go to CONFIRM. Then dispatch ONE verification pass on the changed artifact, under the next pass number of this
      series, declaring that record in ~resolves_divergence:~. The gate passes only once such a pass has closed the
      series.

CONFIRM. ` + operConvergePastConfirm

// operConvergePastSaid is what both checks say of a stop that a later pass ran past, and its exit.
func operConvergePastSaid(c operConvergeSeen) string {
	said, way := operConvergePast[c.State], operConvergePastWays[c.Way]
	text := operConvergePastText
	switch {
	case c.State == round.ConvStateCeiling:
		text = operConvergePastCeiling
	case c.Way == round.ConvWayAside:
		text = operConvergePastAside
	case c.Way == round.ConvWayDeclare:
		text, way = operConvergePastDeclare, operConvergePastWays[round.ConvWayMend]
	case way.write == "":
		way = operConvergePastWays[round.ConvWayWrite]
	}
	text = strings.NewReplacer("{ASK}", said.ask, "{READ}", way.read, "{WRITE}", way.write, "{DECLARE}", way.declare).Replace(text)
	return operAckFill(said.what+text, "{PASS}", c.Pass, "{LATER}", c.Past, "{LAST}", c.Last, "{RECORD}", c.Record, "{CONFIRM}", operAckConfirm(c.Series),
		"{PROCEED}", operAckProceed(c.Series, c.Last), "{CLEAR}", shcmdProgram+" "+steer.VerbSessionClearPause)
}

// operConvergeAt is the pass a stop is about, with its directory: the last one, or the first that a later pass ran past, and then past
// is the pass right after it.
func operConvergeAt(res base.Result) (pass, past string) {
	if at := res.Values[round.ConvValueEarlier]; at != "" && operConvergePast[res.Values[round.ConvValueState]].what != "" {
		return at, res.Values[round.ConvValueAfter]
	}
	return res.Values[round.ConvValuePass], ""
}

const operAckPastText = `AI/DLC Rule 8: THE ADVERSARIAL CYCLE HAS STOPPED ({STATE}). ~{TOOL}~ would dispatch another pass, so it is DENIED.

{UNREAD}{EXIT}

Clearing the pause flag alone does NOT lift this. It is not a stall and Rule 3 does not override it.`

// operAckUnreadText stands ahead of the remedy when the stop was found with something unread.
const operAckUnreadText = `FIRST: THIS STOP WAS FOUND WITH SOMETHING UNREAD: {WHY}. The rule took it as not there, so the stop, or what is said here of its resolution record, may not hold. Do not adjudicate and do not write a record yet: mend what is named, if it is a file or a setting, and run ~{CONFIRM}~, which has no time limit. When that lets the series go on, retry the call. Do what follows only when it still names a stop with that mended, or when it cannot be mended.

`

var operAckStopText = strings.ReplaceAll(`AI/DLC Rule 8: THE ADVERSARIAL CYCLE HAS STOPPED ({STATE}). ~{TOOL}~ would dispatch another pass, so it is DENIED.

{UNREAD}{WHAT}

ANOTHER PASS IS NOT THE REMEDY. Running one is what produced this state.

THE EXIT:  STOP -> ADJUDICATE -> RESOLVE -> VERIFY

1. STOP. You are here. Nothing further runs on the artifact as it stands.
2. ADJUDICATE. Put this as a TIMED decision (rule-bodies/rule-11.md, the timed route): file it as
   DP-<sprint>-<n> with its ~**Proceeds at:**~ and its beat, and end the turn on its DECISION
   PENDING block, naming ~{PASS}~ above the heading. With no answer by the
   stated time, proceed on your recommendation with {PROCEED} and record it as ~timed_decision:~; an answer is
   quoted in ~operator_authorization:~ instead. Present the finding, the repair that caused it,
   whether that repair weakened something LOAD-BEARING (an AC, a predicate, a guard, a
   LOCKED_REQUIREMENTS entry -- test: after the edit, can the check still FAIL?), and your
   recommended resolution KIND, badged ~(Recommended)~ on exactly one option line, which opens
   with that kind, an option that
   touches a LOCKED_REQUIREMENTS entry included: state each option's effect on that entry,
   including the value it leaves in force, badge the one you recommend, and record it as
   recommended_option: <that option>.
3. RESOLVE. A repair edits the artifact to close findings on UNCHANGED scope. That is what
   diverged; doing it again is not a resolution. A resolution changes WHAT IS UNDER REVIEW:
     REVERT_REPAIR    put the artifact back to a state an earlier pass actually reviewed
     CUT_SCOPE        remove the contested scope; the artifact gets SMALLER, or scope_delta quotes
                      20 or more removed bytes (this checkout must still hold the reviewed
                      text: the pass's snapshot, or a commit)
     CHANGE_APPROACH  a different approach entirely, on the operator's authority
     RESTART_CYCLE    abandon the series, archive it, start over
   Write the record: {PLANNING}/<sprint>-<artifact>-resolution-p<N>.md
   That write is ALLOWED right now, paused or not. It is the one write this pause is
   waiting for, and it is what lifts this denial.
   Once the record is written, and before dispatching the repair, clear the pause flag, as its
   own Bash call that must exit 0:
   {CLEAR}
   For CHANGE_APPROACH, CUT_SCOPE and REVERT_REPAIR, artifact_sha_after and
   artifact_bytes_after may read the literal PENDING while the repair or the restore runs; a
   REVERT_REPAIR filled in before its restore is held. Fill both from disk BEFORE dispatching
   the verification pass; no other kind accepts PENDING.
   `+round.ConvRevertStill+`.
   (FREEZE is deliberately NOT on the list. A hard block means CRITICALs rose in text that
   is ALREADY frozen -- freezing it again removes nothing, and no gate can pass over it.)
4. VERIFY. Dispatch ONE pass on the resolved artifact, as the NEXT PASS NUMBER IN THIS SAME
   SERIES, declaring ~resolves_divergence: <the record>~. That is the terminal clean pass
   Check 24 requires. Do not open a new series: the glob spans both, the pass numbers
   collide, and the gate then fails on a cycle that did nothing wrong.

Clearing the pause flag does NOT lift this. It is not a stall and Rule 3 does not override it.`,
	"{CLEAR}", shcmdProgram+" "+steer.VerbSessionClearPause)

const operAckUnfilledText = `AI/DLC Rule 8: A RESOLUTION RECORD IS NOT FILLED IN (UNFILLED). ~{TOOL}~ is DENIED until it is.

{UNREAD}{FIX}

What the fix above names is the only thing wrong with it. NO OPERATOR DECISION IS OWED for filling
the fields: do not escalate that, and do not write a second record;
` + round.ConvKindChosen + `. Make the fix above
(editing the record is allowed, paused or not), confirm that
~{CONFIRM}~ no longer
answers UNFILLED, and retry.

Clearing the pause flag does NOT lift this.`

// operAckOwesWords is what the denial of a dispatch and the Stop check both say where a pass owes its artifact_sha: {CONFIRM} and {CLEAR} are commands.
const operAckOwesWords = "What is missing is the `artifact_sha:` line of the pass named above, not a field of the record. You write it into that pass; " +
	"write no second record. NO OPERATOR DECISION IS OWED where the condition of one of the values above holds. Where none holds, put none in and ask the operator. " +
	"`{CONFIRM}` says where the series stands then: what else is to be done for the stop, if anything, is said once the line is in. While the pipeline is paused the lead's own edit of a pass is held as well: deal with " +
	"the operator's message first, then clear the pause with `{CLEAR}` as its own Bash call, which must exit 0."

const operAckOwesText = `AI/DLC Rule 8: A REVIEW PASS DOES NOT NAME THE BYTES IT REVIEWED ({STATE}). ~{TOOL}~ is DENIED until it does, because a resolution record rests on them.

{UNREAD}{FIX}

` + operAckOwesWords + ` Then retry.

Clearing the pause flag alone does NOT lift this.`

const operAckHeldText = `AI/DLC Rule 8: A REVIEW PASS CANNOT BE JUDGED AS WRITTEN (UNFILLED). ~{TOOL}~ is DENIED, because the series may stand at a stop that nobody can name until the pass is repaired.

{UNREAD}{FIX}

This is not a resolution record that waits to be filled in, and no resolution record lifts it. Repair the pass
named above, confirm that ~{CONFIRM}~ no longer
answers UNFILLED, and retry. While the pipeline is paused the lead's own edit of a pass is held as well: deal with
the operator's message first, then clear the pause with
~{CLEAR}~ as its own Bash call, which must exit 0.

Clearing the pause flag alone does NOT lift this.`

const operAckUnadjText = `AI/DLC Rule 8: the adversarial series ~{SERIES}~ could not be adjudicated, so the divergence/stall DENY is NOT armed and Rule 8 did not check this ~{TOOL}~. The convergence rule answered {OUTCOME}: {WHY}. Repair the file it names, then confirm with ~{CONFIRM}~ before dispatching another adversarial pass.`

const operAckCouldNotText = `AI/DLC Rule 8: the convergence rule could not run, so the divergence/stall DENY is NOT armed and Rule 8 did not check this ~{TOOL}~. It answered {OUTCOME}: {WHY}. Before dispatching another adversarial pass, read the last pass of its series yourself: a stopped cycle is adjudicated, not run again.`

const operAckUnscopedText = `AI/DLC Rule 8: no live adversarial series could be found for the declared sprint, so the divergence/stall DENY is NOT armed and Rule 8 did not check this ~{TOOL}~. The answer was {OUTCOME}: {WHY}. Fix the declared sprint before dispatching another adversarial pass; no other sprint's series is taken in its place.`

const operAckPauseText = ` -- an operator message is outstanding and has not been acknowledged. ~{TOOL}~ advances the pipeline, so it is denied until you deal with the operator.

Do this now, in order:
1. READ the operator's message. It arrived mid-turn, most likely alongside a tool result, and is easy to scroll past. Find it.
2. RESPOND to it in text. Answer the question, accept the correction, or state what you will do differently. Do not silently continue.
3. THEN classify intent, per the pause contract:
   (a) Resume intent (including /ai-dlc resume, handoff resume, or natural resume language) -> run ~{CLEAR}~ as its own Bash call, with nothing chained before or after it; it must exit 0 before anything advances. A denied call runs none of its parts. Then run ~{RANGES} '<sub_step>' <step file path> --headings~ on the snapshot's sub_step, Read the line ranges it prints, or the whole current step file when it prints none or the snapshot has no sub_step, enumerate the remaining numbered sections in output (Rule 22), and continue.
   (b) Question / correction / clarification -> answer it, leave the flag in place, and wait. The operator is steering.
   (c) Handoff request -> follow the Rule 2 handoff protocol; leave the flag in place.

Read, Grep and Glob are read-only and still ALLOWED -- use them to investigate the operator's question. Bash is also allowed, but it is NOT read-only; use it to investigate and to clear the flag when you resume. Only pipeline-advancing calls are blocked.

{EXPLORE}

This is not a stall and Rule 3 does not override it. Rule 3 forbids stalling when NO ONE is waiting on you. Here a human IS waiting on you. Answer them.`

const operAckExploreText = `To search on the operator's behalf, the LEAD (not a teammate) may dispatch the built-in Explore subagent, and only when all four hold: ~subagent_type: "Explore"~ exactly; no ~name~ or ~team_name~ in the call; no ~team-roles/<role>.md~ in its prompt; and no agent definition whose frontmatter ~name:~ is Explore under ~.claude/agents/~ or ~$HOME/.claude/agents/~. Explore has no Agent, Edit, Write or NotebookEdit, so it adds nothing your own Bash lacks. Every other dispatch is denied, ~ops~ included -- ops writes its repair record.`

const operAckNoExploreText = `This Explore dispatch is DENIED because {WHY}. Do not retry it unchanged; search with Read, Grep, Glob or Bash instead.`
