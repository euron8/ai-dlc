package extract

import (
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/hooks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// window is the time an analysis covers: From to To, both in it.
type window struct{ From, To int64 }

func stamp(s string) (int64, bool) { return steer.ParseTime(s, nil) }

// call is a command of the pipeline's, from its start to where its outcome is known.
type call struct {
	id    string
	deeds []deed
	out   outcome
	watch bool // its output comes later, in messages
}

// output is a file that a call sent what it prints to.
type output struct {
	path string
	from *call
}

// reducer turns one file's lines into a transcript.
type reducer struct {
	win    window
	heads  heads
	t      *transcript
	calls  []*call
	byID   map[string]*call
	byTask map[string]*call
	byFile map[string]*call    // the file a background command prints to
	looks  map[string]*call    // a tool use that reads such a file
	byOut  map[string]output   // by the file's name: the call that sent what it prints there
	wrote  map[string][]string // the inputs that wrote each file, by its name
	dir    string              // where the shell stands
	home   string              // where it stood first
	kept   map[string]bool     // the files that hold what a judged program printed
	bare   map[string]output   // by the file's name: the call that wrote its exit there, and nothing else
	ran    []string            // the command lines so far

	spawns   map[string]bool // the calls that start an agent
	consults map[string]int  // place in t.Consults
	waiting  int             // the answered consult whose outcome line has not come, -1 for none
	texts    map[string]bool
}

const blobPrefix = `{"type":"api-request-` // a copy of messages already read

var (
	stepFileRE  = regexp.MustCompile(`skills/ai-dlc(?:-update)?/steps/([A-Za-z0-9_.-]+)\.md$`)
	settingsRE  = regexp.MustCompile(`<command-name>/(?:model|compact|clear|effort|fast|config|status|context|cost)</command-name>`)
	resumeRE    = regexp.MustCompile(`<command-name>/ai-dlc</command-name>\s*<command-args>\s*resume\s*</command-args>`)
	taskRE      = regexp.MustCompile(`<task-id>([^<\s]+)</task-id>`)
	taskFileRE  = regexp.MustCompile(`<output-file>([^<\s]+)</output-file>`)
	taskExitRE  = regexp.MustCompile(`\(exit code ([0-9]+)\)`)
	taskStateRE = regexp.MustCompile(`<status>([a-z_]+)</status>`)
	writtenToRE = regexp.MustCompile(`written to: (\S+[A-Za-z0-9])`)
	startsRE    = regexp.MustCompile(`child_process|spawn|execSync|execFile|subprocess|os\.system|[pP]open|Bun\.\$|exec\.Command|\bsystem\(`) // code that starts a program
	watchRE     = regexp.MustCompile(`\btask ([A-Za-z0-9_-]+)`)
	stoppedRE   = regexp.MustCompile(`Successfully stopped task: ([A-Za-z0-9_-]+)`)
	outcomeRE   = regexp.MustCompile(`(?m)^consult-outcome: (caught|adjusted|confirmed|ignored)\b`)
)

// heads is what tells a message of the operator's from another that arrives as a user's turn. The harness's own openings
// come from its declaration.
type heads struct {
	sender        steer.Origin // the declaration as typed asks steer by it: without the openings of own
	task, command string       // a background command's message, and what a command of the operator's printed
	own, notices  []string     // the declared openings with which the operator acted, and those of a notice
}

// The names of declared openings that are read apart, without their brackets.
const (
	commandName   = "local" + "-" + "command"
	interruptName = "Request" + " " + "interrupted"
)

func headsOf(o record.StatefileOrigin) (h heads, err error) {
	sender, err := steer.OriginOf(o)
	if err != nil {
		return h, err
	}
	for _, p := range o.Prefixes {
		switch {
		case slices.Contains(o.CopyScanExempt, p), strings.HasPrefix(p, "["+interruptName): // the operator typed the one and stopped a turn with the other
			h.own = append(h.own, p)
		case p == "<"+commandName:
			h.command = p
		}
	}
	sender.Prefixes = slices.DeleteFunc(slices.Clone(o.Prefixes), func(p string) bool { return slices.Contains(h.own, p) })
	h.sender = sender
	task, ok := o.NotificationTag()
	if h.task = task; !ok || h.command == "" {
		return h, errors.New("the harness-origin declaration names no opening of a task's message, or none of a command's output")
	}
	peers := []string{"<cross-session", "[Cross-session", "Another Claude session"}
	h.notices = append([]string{h.task, sender.TeammateTag}, peers...)
	return h, nil
}

func begins(s string, heads []string) bool {
	s = base.TrimLeftSpaceC(s)
	for _, h := range heads {
		if strings.HasPrefix(s, h) {
			return true
		}
	}
	return false
}

// typed says whether a message is the operator's. It differs from steer.OperatorPrompt in two ways. A slash command or a
// stopped turn is the operator's act: h.sender leaves their openings out, so that steer judges the words a reminder block
// stands before, and the text as written is asked too, for a command whose arguments hold the teammate tag. Another
// session's message is not the operator's: it is refused by the openings read as notices, which the declaration does not
// all hold.
func (h heads) typed(text string) bool {
	words := steer.OperatorPrompt(h.sender, text)
	return words != "" && !begins(words, h.notices) || begins(text, h.own)
}

// reduce reads one transcript's bytes.
func reduce(session, agent string, data []byte, win window, h heads) *transcript {
	r := &reducer{win: win, heads: h, t: &transcript{Session: session, Agent: agent, Nonces: map[string]bool{}}, byID: map[string]*call{}, byTask: map[string]*call{},
		byFile: map[string]*call{}, looks: map[string]*call{}, byOut: map[string]output{}, kept: map[string]bool{}, bare: map[string]output{}, wrote: map[string][]string{}, spawns: map[string]bool{}, consults: map[string]int{}, waiting: -1, texts: map[string]bool{}}
	record.TranscriptEachLine(data, func(n int, raw []byte) {
		if !strings.HasPrefix(string(raw[:min(len(raw), len(blobPrefix))]), blobPrefix) {
			r.line(n, raw)
		}
	})
	r.settle()
	return r.t
}

type lineJSON struct {
	Type, Subtype, UUID, Timestamp string
	Operation, Cwd                 string
	AttributionSkill               string
	IsCompactSummary, IsMeta       bool
	Content                        json.RawMessage
	Message                        struct {
		ID, Model string
		Content   json.RawMessage
		Usage     json.RawMessage
	}
	ToolUseResult json.RawMessage
	Attachment    *struct {
		Type, HookName, HookEvent, Command string
		DurationMs                         float64
		Content, Prompt                    json.RawMessage
		Origin                             struct{ Kind string }
	}
}

type blockJSON struct {
	Type, Name, ID, Text string
	ToolUseID            string `json:"tool_use_id"`
	IsError              bool   `json:"is_error"`
	Input                json.RawMessage
	Content              json.RawMessage
}

type inputJSON struct {
	Command      string
	Language     string
	Code         string
	Commands     json.RawMessage
	FilePath     string `json:"file_path"`
	File, Path   string // what a tool beside Read is given to read
	Offset       json.RawMessage
	SubagentType string `json:"subagent_type"`
	Description  string
}

func (r *reducer) line(n int, raw []byte) {
	var l lineJSON
	if err := json.Unmarshal(raw, &l); err != nil {
		var any map[string]json.RawMessage
		if json.Unmarshal(raw, &any) != nil || any == nil {
			r.t.Skipped++
			return
		}
		// One field of an unexpected kind: the other fields are filled in all the same.
	}
	if l.Timestamp == "" && l.Type != "assistant" && l.Type != "user" { // the harness's own rows have none
		return
	}
	at, ok := stamp(l.Timestamp)
	if !ok {
		r.t.NoTime++
		return
	}
	if at < r.win.From || at > r.win.To {
		return
	}
	e := event{T: at, Line: n, Type: l.Type, Sub: l.Subtype, UUID: l.UUID, Compact: l.IsCompactSummary,
		Update: l.AttributionSkill == "ai-dlc-update"}
	switch l.Type {
	case "assistant":
		r.assistant(&e, l)
	case "user":
		r.user(&e, l)
	case "attachment":
		r.attachment(&e, l)
	case "queue-operation":
		if text := textOf(l.Content); l.Operation == "enqueue" {
			r.notice(&e, text)
		} else {
			e.Notice, e.NoticeID = begins(text, r.heads.notices), r.noticeOf(text)
		}
	case "system":
		e.Restart = l.Subtype == "local_command" && strings.Contains(textOf(l.Content), "<command-name>/restart<")
	}
	r.t.Events = append(r.t.Events, e)
}

func (r *reducer) assistant(e *event, l lineJSON) {
	e.Msg, e.Model, r.dir = l.Message.ID, l.Message.Model, l.Cwd
	if r.home == "" {
		r.home = l.Cwd
	}
	if len(l.Message.Usage) > 0 && e.Msg == "" {
		r.t.BadUsage++
	} else if len(l.Message.Usage) > 0 {
		var whole bool
		if e.Usage, whole = usageRead(l.Message.Usage); !whole {
			r.t.BadUsage++
		}
	}
	for _, b := range blocksOf(l.Message.Content) {
		switch b.Type {
		case "tool_use", "server_tool_use":
			if b.Name == "advisor" && b.Type == "server_tool_use" || b.Name == "mcp__advisor__consult" {
				r.waiting = -1
				if _, ok := r.consults[b.ID]; !ok {
					r.consults[b.ID] = len(r.t.Consults)
					r.t.Consults = append(r.t.Consults, consult{T: e.T, Line: e.Line, ID: b.ID})
				}
			}
			e.Uses = append(e.Uses, r.use(e.T, b))
		case "advisor_tool_result":
			var c struct {
				Type string
				Code string `json:"error_code"`
			}
			unknown := json.Unmarshal(b.Content, &c) != nil || c.Type == ""
			failed := c.Code != "" || c.Type == "advisor_tool_result_error"
			r.answered(e.T, b.ToolUseID, failed)
			if i, ok := r.consults[b.ToolUseID]; ok && unknown && r.t.Consults[i].Answer == "success" {
				r.t.Consults[i].Answer = "unread"
				r.t.BadAnswer++
			}
			e.Results = append(e.Results, result{ID: b.ToolUseID, Err: failed, Bytes: len(b.Content)})
		default: // the result of another tool that the service runs itself
			if strings.HasSuffix(b.Type, "_tool_result") {
				e.Results = append(e.Results, result{ID: b.ToolUseID, Bytes: len(b.Content)})
			}
		case "text":
			key := e.Msg + "\x00" + b.Text
			if r.texts[key] {
				continue
			}
			m := outcomeRE.FindStringSubmatch(b.Text)
			if m == nil {
				continue
			}
			r.texts[key] = true
			if r.waiting >= 0 {
				r.t.Consults[r.waiting].Outcome = m[1]
				r.waiting = -1
			}
		}
	}
}

func (r *reducer) answered(at int64, id string, failed bool) {
	i, ok := r.consults[id]
	if !ok || r.t.Consults[i].Answer != "" {
		return
	}
	r.t.Consults[i].Done, r.t.Consults[i].Answer, r.waiting = at, "success", i
	if failed {
		r.t.Consults[i].Answer, r.waiting = "error", -1
	}
}

func (r *reducer) use(at int64, b blockJSON) use {
	var in inputJSON
	_ = json.Unmarshal(b.Input, &in) // a field of another kind is left empty
	u := use{ID: b.ID, Name: b.Name, Key: b.Name}
	for _, n := range nonceRE.FindAllString(string(b.Input), -1) {
		r.t.Nonces[n] = true
	}
	if in.FilePath != "" && b.Name != "Read" {
		file := path.Base(in.FilePath)
		r.wrote[file] = append(r.wrote[file], textsOf(b.Input))
		delete(r.byOut, file)
		delete(r.bare, file)
	} else if o, ok := r.byOut[path.Base(in.FilePath)]; ok && o.path == in.FilePath {
		r.looks[b.ID] = o.from
	}
	var from []*call
	for file, c := range r.byFile {
		if (strings.Contains(in.Command, file) || in.FilePath == file) && !slices.Contains(from, c) {
			from = append(from, c)
		}
	}
	if len(from) == 1 { // of two calls' files its output does not say which line is whose
		r.looks[b.ID] = from[0]
	}
	switch b.Name {
	case "Agent", "Task":
		u.Role, u.Desc = in.SubagentType, in.Description
		r.spawns[b.ID] = true
	case "Read":
		if m := stepFileRE.FindStringSubmatch(in.FilePath); m != nil {
			first, err := strconv.Atoi(strings.Trim(string(in.Offset), `"`))
			u.Step, u.Later = m[1], err == nil && first > 1
		}
	}
	if tool := ctxTool(b.Name); tool == "ctx_execute" || tool == "ctx_execute_file" {
		for _, file := range []string{in.File, in.Path} {
			if m := stepFileRE.FindStringSubmatch(file); m != nil {
				u.Step = m[1]
			}
		}
	}
	command, own, whole := shellOf(b.Name, in)
	if !whole {
		r.t.Partial++
	}
	if command != "" {
		deeds, program, partial := deedsOf(command)
		if in.Code != "" && !slices.Contains(shells, in.Language) { // the program is not read, only what it printed
			deeds, partial = nil, false
			if pipelineRE.MatchString(command) && startsRE.MatchString(command) {
				deeds = []deed{{Kind: factLost}}
			}
		}
		if partial {
			r.t.Partial++
		}
		if own {
			u.Key = "Bash:" + program
		} else {
			for i := range deeds {
				deeds[i].Plain, deeds[i].Sound = false, false
			}
		}
		r.ran = append(r.ran, command)
		dir := r.dir
		if !own { // another tool's shell stands elsewhere
			dir = ""
		}
		f := filesOf(command, dir)
		r.look(b.ID, deeds, f)
		stray := slices.ContainsFunc(f.reads, func(n string) bool { return r.kept[n] })
		for i := range deeds {
			if deeds[i].Kind != factLost { // the files by the place where this shell stands
				_, deeds[i].Kept = shown(f.parts, deeds[i].Run, deeds[i].Says, deeds[i].Loose)
			}
			deeds[i].Stray, deeds[i].Home = deeds[i].Stray || stray, r.home
			deeds[i].Away = deeds[i].Kind != factLost && slices.ContainsFunc(f.at[deeds[i].Run], func(place string) bool { return !near(place, r.home) })
		}
		if slices.ContainsFunc(f.writes, func(n string) bool { return !path.IsAbs(n) }) { // it can be any of them
			clear(r.byOut)
			clear(r.bare)
		}
		for _, file := range append(f.writes, f.touches...) {
			delete(r.byOut, path.Base(file))
			delete(r.bare, path.Base(file))
		}
		for _, file := range f.writes {
			r.kept[file] = len(deeds) > 0 || r.kept[file] && slices.Contains(f.adds, file)
		}
		r.noteWrites(command, f)
		if slices.ContainsFunc(deeds, func(d deed) bool { return d.Kind == factLost }) && r.noStepIn(command) {
			for i := range deeds {
				deeds[i].Known = append(deeds[i].Known, saysWritten)
				delete(deeds[i].Room, saysWritten)
			}
		}
		if len(deeds) > 0 && r.byID[b.ID] == nil {
			c := &call{id: b.ID, deeds: deeds, out: outcome{Began: at}, watch: b.Name == "Monitor"}
			for i := range deeds {
				deeds[i].Merged = deeds[i].Merged || c.watch // its messages hold no errors
			}
			r.calls = append(r.calls, c)
			r.byID[b.ID] = c
			for _, file := range f.writes {
				its := slices.ContainsFunc(deeds, func(d deed) bool { return f.own(d.Run)(file) })
				if its && path.IsAbs(file) && !slices.Contains(f.adds, file) {
					r.byOut[path.Base(file)] = output{file, c}
				}
				if path.IsAbs(file) && !slices.Contains(f.adds, file) && f.holdsExit(file) {
					r.bare[path.Base(file)] = output{file, c}
				}
			}
		}
	}
	return u
}

// look joins a command that reads the output of one call, and no other file beside it, to that call.
func (r *reducer) look(id string, deeds []deed, f files) {
	c := r.looks[id]
	others := false
	var exits []*call // those whose exit is read beside it
	for _, file := range f.reads {
		if o, ok := r.byOut[path.Base(file)]; ok && o.path == file && (c == nil || c == o.from) {
			c = o.from
		} else if b := r.bare[path.Base(file)]; b.path == file {
			exits = append(exits, b.from)
		} else if b := r.byFile[file]; b == nil || c != b {
			others = others || holdsLines(file) || r.kept[file]
		}
	}
	if c == nil {
		return
	}
	r.looks[id] = c
	others = others || slices.ContainsFunc(exits, func(o *call) bool { return o != c })
	own := func(n string) bool { o := r.byOut[path.Base(n)]; return o.path == n && o.from == c || r.byFile[n] == c }
	cut := false // the lines that say why it failed may be left out, in the file or here
	for _, d := range c.deeds {
		for i, p := range f.parts {
			for _, n := range p.reads {
				if own(n) {
					seen, _ := shown(f.parts, i, d.Says, p.seg.Depth > 0)
					cut = cut || !seen || !isWhole(p.seg, d.Says) || !slices.Contains(d.Kept, n) && !(d.Seen && r.byFile[n] == c)
				}
			}
		}
	}
	others = others || cut && foreign(f.parts, -1, func(n string) bool { return own(n) || r.bare[path.Base(n)].path == n })
	if others || slices.ContainsFunc(deeds, func(d deed) bool {
		return d.Says != nil && slices.ContainsFunc(c.deeds, func(o deed) bool { return o.Says == d.Says })
	}) {
		delete(r.looks, id) // whose lines it prints cannot be told
	}
	for i := range deeds {
		for _, o := range c.deeds {
			deeds[i].Known = append(deeds[i].Known, o.Says)
		}
	}
}

// noteWrites keeps what is known of the files that a command line writes, or may write.
func (r *reducer) noteWrites(command string, f files) {
	for _, file := range f.writes {
		r.wrote[path.Base(file)] = append(r.wrote[path.Base(file)], command)
	}
	for _, s := range hooks.FrameShell(command).Segs {
		if s.Prog() == "git" && len(s.Words) > 2 && (s.Words[1].Text == "checkout" || s.Words[1].Text == "restore") {
			for _, w := range s.Words[2:] {
				r.wrote[path.Base(w.Text)] = append(r.wrote[path.Base(w.Text)], stepKey)
			}
		}
		if p := s.Prog(); (p == "cp" || p == "mv") && len(s.Words) > 2 {
			what := command
			if slices.ContainsFunc(s.Words[1:len(s.Words)-1], func(w hooks.FrameShellWord) bool {
				return !strings.HasPrefix(w.Text, "-") && !fileNameRE.MatchString(w.Text)
			}) {
				what = stepKey // it can hold anything
			}
			to := path.Base(s.Words[len(s.Words)-1].Text)
			r.wrote[to] = append(r.wrote[to], what)
		}
	}
	for _, file := range f.touches {
		if n := path.Base(file); len(r.wrote[n]) > 0 {
			r.wrote[n] = append(r.wrote[n], command)
		}
	}
}

var (
	nonceRE    = regexp.MustCompile(`[a-z][a-z0-9-]*-[0-9]{8}T[0-9]{6}Z`)
	fileNameRE = regexp.MustCompile(`[A-Za-z0-9_][A-Za-z0-9_.-]*\.(?:sh|txt|tsv|json|list|py|js|pl)\b`)
	feeds      = map[string]bool{"cat": true, "head": true, "tail": true, "grep": true, "sed": true, "awk": true, "jq": true, "ls": true, "find": true}
	updateRE   = regexp.MustCompile(`snapshot-update(?:\.sh)?|snapshot\s+update`)
)

// noStepIn says whether a command line that runs what is not read here can have set no step: it and every file it names
// were written by calls of this transcript, and in none of them stands the step's key, the start of a sprint or a program
// that sets a step by itself.
func (r *reducer) noStepIn(command string) bool {
	sets := func(text string) bool {
		rest := updateRE.ReplaceAllString(text, "")
		return strings.Contains(rest, "--init") || pipelineRE.MatchString(rest)
	}
	seen := map[string]bool{}
	var clean func(text string) bool
	clean = func(text string) bool {
		if sets(text) || takesUnread(text) {
			return false
		}
		for _, file := range fileNameRE.FindAllString(text, -1) {
			if oldProgramRE.MatchString(file) || seen[file] {
				continue
			}
			seen[file] = true
			if len(r.wrote[file]) == 0 || r.edited(file, sets) || slices.ContainsFunc(r.wrote[file], func(in string) bool { return !clean(in) }) {
				return false
			}
		}
		return true
	}
	if !fileNameRE.MatchString(command) {
		return false
	}
	return clean(command)
}

// takesUnread says whether a text of commands gives a shell, xargs or the snapshot's program what the text does not show.
func takesUnread(text string) bool {
	unknown := func(w hooks.FrameShellWord) bool {
		return !strings.HasPrefix(w.Text, "-") && !fileNameRE.MatchString(w.Text)
	}
	line := hooks.FrameShell(text)
	segs, vars := line.Segs, valuesOf(line)
	fed := slices.ContainsFunc(segs, func(s hooks.FrameShellSeg) bool { return s.Prog() == "xargs" || s.Before == "|" && inShell(s) })
	for _, s := range segs {
		if (fed || inShell(s)) && slices.ContainsFunc(s.Redirs, func(r hooks.FrameShellRedir) bool { return r.Op == "<" && unknown(r.Target) }) {
			return true
		}
		if inShell(s) && !quoted(s) && len(s.Words) > 0 && unknown(s.Words[0]) && !judged(s) { // a script with no name of a known kind
			return true
		}
		names := updateRE.MatchString(s.Prog()) || len(s.Words) > 2 && updateRE.MatchString(s.Words[1].Text+" "+s.Words[2].Text)
		for i, w := range named(s, vars).Words {
			if i > 0 && w.Text == unread && (inShell(s) && !names || names && loose(named(s, vars).Words, i)) {
				return true
			}
		}
		if len(s.Words) > 0 && s.Words[0].Expands && unknown(s.Words[0]) {
			return true
		}
		if fed && s.After == "|" && feeds[s.Prog()] && slices.ContainsFunc(s.Words[1:], unknown) {
			return true
		}
	}
	return false
}

// textsOf is every string of a tool's input, one below the other.
func textsOf(raw json.RawMessage) string {
	var fields map[string]any
	var all []string
	_ = json.Unmarshal(raw, &fields)
	for _, name := range sortedKeys(fields) {
		if s, ok := fields[name].(string); ok {
			all = append(all, s)
		}
	}
	return strings.Join(all, "\n")
}

// edited says whether a command names the file and holds what sets a step: it may have put it there.
func (r *reducer) edited(file string, sets func(string) bool) bool {
	return slices.ContainsFunc(r.ran, func(command string) bool { return strings.Contains(command, file) && sets(command) })
}

// tells says whether a text read later holds a line that decides one of the call's deeds. Any other part of its output
// shows nothing of the rest.
func (c *call) tells(text string) bool {
	return slices.ContainsFunc(c.deeds, func(d deed) bool {
		not := refusals[d.Says]
		return d.Says != nil && (d.Says.MatchString(text) || not != nil && not.MatchString(text)) || d.Exit != nil && d.Exit.MatchString(text)
	})
}

// add takes a text read from the file that the call's output went to. When the command line sent it there, that text alone is
// the run's own; of several runs the text does not say which it is of.
func (c *call) add(text string) {
	if !slices.ContainsFunc(c.deeds, func(d deed) bool { return d.Silent }) {
		c.out.Text += "\n" + text
		return
	}
	for _, d := range c.deeds {
		if d.Kind == factLost || d.Run != c.deeds[0].Run {
			return
		}
	}
	c.out.Text = text
	for i := range c.deeds {
		d := &c.deeds[i]
		d.Quiet, d.Hidden, d.Stray, d.Again, d.Near, d.Beside = false, false, false, false, false, false
	}
}

var shells = []string{"shell", "bash", "sh", "zsh"}

// ctxTool is the name of a context tool without what its install puts before it, "" for any other tool.
func ctxTool(tool string) string {
	for _, p := range hooks.WriteCtxPrefixes {
		if name, ok := strings.CutPrefix(tool, p); ok {
			return name
		}
	}
	return ""
}

// shellOf is the shell commands a tool call runs, or a context tool's code in any language. own is false for a tool whose result is not the command's own exit,
// whole false when one of several commands cannot be read.
func shellOf(tool string, in inputJSON) (command string, own, whole bool) {
	if tool == "Bash" {
		return in.Command, true, true
	}
	if tool == "Monitor" {
		return in.Command, false, true
	}
	switch name := ctxTool(tool); {
	case strings.HasPrefix(name, "ctx_execute"):
		return in.Code, false, true
	case strings.HasPrefix(name, "ctx_batch"):
		var all []string
		var list []json.RawMessage
		whole = len(in.Commands) == 0 || json.Unmarshal(in.Commands, &list) == nil
		for _, raw := range list {
			var one struct{ Command string }
			var text string
			if json.Unmarshal(raw, &text) != nil {
				_ = json.Unmarshal(raw, &one)
				text, whole = one.Command, whole && one.Command != ""
			}
			all = append(all, text)
		}
		return strings.Join(all, "\n"), false, whole
	}
	return "", false, true
}

func (r *reducer) user(e *event, l lineJSON) {
	var side struct{ BackgroundTaskID, AgentID string }
	if len(l.ToolUseResult) > 0 {
		_ = json.Unmarshal(l.ToolUseResult, &side)
	}
	e.Started = side.BackgroundTaskID
	blocks := blocksOf(l.Message.Content)
	for _, b := range blocks {
		if b.Type != "tool_result" {
			continue
		}
		text := textOf(b.Content)
		one := result{ID: b.ToolUseID, Err: b.IsError, Bytes: len(text)}
		if len(blocks) == 1 && r.spawns[b.ToolUseID] { // a message to an agent names it too, and starts none
			one.Agent = side.AgentID
		}
		e.Results = append(e.Results, one)
		r.answered(e.T, b.ToolUseID, b.IsError)
		for _, m := range stoppedRE.FindAllStringSubmatch(text, -1) {
			e.Stopped = append(e.Stopped, m[1])
		}
		if c := r.looks[b.ToolUseID]; c != nil && !b.IsError && c.tells(text) {
			c.add(text)
		}
		for _, n := range nonceRE.FindAllString(text, -1) {
			r.t.Nonces[n] = true
		}
		c := r.byID[b.ToolUseID]
		if c == nil {
			continue
		}
		if side.BackgroundTaskID != "" {
			r.byTask[side.BackgroundTaskID] = c
			if m := writtenToRE.FindStringSubmatch(text); m != nil {
				r.byFile[m[1]] = c
			}
			continue
		}
		if m := watchRE.FindStringSubmatch(text); c.watch && !b.IsError && m != nil {
			r.byTask[m[1]] = c
			continue
		}
		c.out.Ended, c.out.Known, c.out.OK, c.out.Text = e.T, true, !b.IsError, text
		if steer.HookDenied(text, b.IsError) || b.IsError && strings.HasPrefix(text, "<tool_use_error>") { // no part of it ran
			c.deeds = nil
		}
	}
	if len(e.Results) > 0 {
		return
	}
	text := textOf(l.Message.Content)
	r.notice(e, text)
	if len(l.ToolUseResult) == 0 && !l.IsMeta {
		e.Human = !l.IsCompactSummary && r.heads.typed(text)
	}
	e.Resume = e.Human && resumeRE.MatchString(text)
	e.Settings = e.Human && settingsRE.MatchString(text) || begins(text, []string{r.heads.command})
}

// noticeOf is the background command that a message is about, "" for none.
func (r *reducer) noticeOf(text string) string {
	if m := taskRE.FindStringSubmatch(text); m != nil && begins(text, []string{r.heads.task}) {
		return m[1]
	}
	return ""
}

// notice reads a message that says a background command ended.
func (r *reducer) notice(e *event, text string) {
	e.Notice, e.NoticeID = begins(text, r.heads.notices), r.noticeOf(text)
	if e.NoticeID == "" {
		return
	}
	c := r.byTask[e.NoticeID]
	if c == nil || c.out.Known {
		return
	}
	if c.watch { // each message is a part of its output; the first that tells of a deed is when it was done
		if strings.Contains(c.out.Text, text) { // the file holds it twice: when it was queued and when it was read
			return
		}
		if !lost(c.out.Text, nil) {
			c.out.Ended = e.T
		}
		c.out.Text += "\n" + text
		return
	}
	c.out.Ended = e.T
	if x := taskExitRE.FindStringSubmatch(text); x != nil {
		c.out.Known, c.out.OK = true, x[1] == "0"
	} else if s := taskStateRE.FindStringSubmatch(text); s != nil && s[1] == "completed" {
		c.out.Known, c.out.OK = true, true
	}
	if f := taskFileRE.FindStringSubmatch(text); f != nil {
		r.byFile[f[1]] = c
	}
}

func (r *reducer) attachment(e *event, l lineJSON) {
	a := l.Attachment
	if a == nil {
		return
	}
	switch a.Type {
	case "queued_command":
		text := textOf(a.Prompt)
		e.Notice, e.NoticeID = begins(text, r.heads.notices), r.noticeOf(text)
		e.Human = a.Origin.Kind == "human" && r.heads.typed(text)
	case "hook_success", "hook_additional_context", "hook_non_blocking_error", "hook_blocking_error":
		h := &hookRun{Name: a.HookName, Event: a.HookEvent, Kind: a.Type, MS: a.DurationMs, Bytes: len(textOf(a.Content))}
		if words := base.FieldsAwk(a.Command); len(words) > 0 {
			h.Name = path.Base(strings.Trim(words[len(words)-1], `"'`))
		}
		e.Hook = h
	}
}

// settle turns the calls into facts, once every outcome that the file tells is known.
func (r *reducer) settle() {
	for _, c := range r.calls {
		ended := c.out.Ended != 0
		if !ended {
			c.out.Ended = c.out.Began
		}
		for _, d := range tellApart(c.deeds, c.out.Text) {
			f, did, unclear := judge(d, c.out)
			f.Session = r.t.Session
			if did {
				r.t.Facts = append(r.t.Facts, f)
			}
			if unclear {
				f.Session = ""
				r.t.Unclear = append(r.t.Unclear, doubt{T: c.out.Began, What: d.name(), Kind: d.Kind, F: f, Ended: ended})
			}
		}
	}
}

func (d deed) name() string {
	return map[factKind]string{factStep: "a step change", factOpen: "a gate's opening", factClose: "a gate's close",
		factDropGate: "a gate given up", factPause: "a pause", factUnpause: "the end of a pause", factStart: "a sprint's start",
		factEnd: "a sprint's close", factLost: "something in the pipeline, or only printed the line of an earlier call,"}[d.Kind]
}

func blocksOf(raw json.RawMessage) (blocks []blockJSON) {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	for _, one := range list {
		var b blockJSON
		if json.Unmarshal(one, &b) == nil || b.Type != "" {
			blocks = append(blocks, b)
		}
	}
	return blocks
}

// textOf is a content's text: a string as it is, a list's text blocks joined, any other value as written.
func textOf(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []string
	for _, b := range blocksOf(raw) {
		if b.Type == "text" {
			parts = append(parts, b.Text)
		}
	}
	if parts != nil {
		return strings.Join(parts, " ")
	}
	return string(raw)
}
