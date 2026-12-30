package hooks

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// What of this session still runs and will start its next turn: read from the session's own transcript.

// lifeRec is one transcript line as the Stop check reads it.
type lifeRec struct {
	Line   record.TranscriptLine
	Role   string // the message's role
	Stamp  string // the line's time as written
	Text   string // the message's own text: a plain content, or its text blocks joined with nothing between
	Blocks []record.TranscriptBlock
	Result map[string]json.RawMessage // what the harness kept about a tool's result
	Queued string                     // a message the operator typed while the lead was working
}

func lifeStr(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

func lifeObj(raw json.RawMessage) map[string]json.RawMessage {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// lifeRecs reads transcript bytes. A line that is no JSON object, as the last one is while the harness is still
// writing it, is left out and ends nothing. A line that copies earlier messages is left out.
func lifeRecs(data []byte) (recs []lifeRec) {
	lines, _ := record.TranscriptParse(data, record.TranscriptOptions{DropBlobs: true})
	for _, l := range lines {
		r := lifeRec{Line: l, Stamp: lifeStr(l.Fields["timestamp"]), Result: lifeObj(l.Fields["toolUseResult"])}
		if m := l.Message(); m != nil {
			r.Role, r.Text, r.Blocks = lifeStr(m["role"]), lifeStr(m["content"]), l.Blocks()
			for _, b := range r.Blocks {
				if b.Type == "text" {
					r.Text += lifeStr(b.Fields["text"])
				}
			}
		}
		if l.Type == "attachment" {
			if a := lifeObj(l.Fields["attachment"]); !l.Sidechain && lifeStr(a["type"]) == "queued_command" && lifeStr(lifeObj(a["origin"])["kind"]) == "human" {
				r.Queued = lifeStr(a["prompt"])
			}
		}
		recs = append(recs, r)
	}
	return recs
}

// lifeToolMark is the session and its newest tool call: it moves when the session does anything.
func lifeToolMark(recs []lifeRec, session string) string {
	for i := len(recs) - 1; i >= 0; i-- {
		if recs[i].Role != "assistant" {
			continue
		}
		for j := len(recs[i].Blocks) - 1; j >= 0; j-- {
			if b := recs[i].Blocks[j]; b.Type == "tool_use" && b.ID != "" {
				return session + ":" + b.ID
			}
		}
	}
	return session + ":none"
}

// lifeJob is one thing still running, or a notice of an ended one that has not reached the lead.
type lifeJob struct {
	ID     string
	Age    int64 // seconds since it started, or since the notice was queued
	Queued bool
}

// lifeJobQueue is how long a queued notice is believed, in seconds.
const lifeJobQueue = 120

// lifeTeammates is what the records beside the transcript say about the dispatches, by tool use id.
type lifeTeammates struct {
	Ended    []string        // the stopped-teammate ledger closes them, or a damaged line of it names them
	Bound    map[string]bool // the spawn ledger binds them to a role
	Read     bool            // Possible was read
	Possible []string        // the bound ones that are live or, where that is not known, may be
}

// lifeJobNewest is the newest job of the lead's that has started and not ended, and whether it is live: not
// older than the bound. The harness starts the lead's next turn when it ends. A job is:
//   - a teammate started in the background, once the harness said so, until its own result, a queued text that names
//     it as a notice does, or the ledger of stopped teammates. One bound to a role ends as well when the records
//     beside the transcript were read and do not leave it possible;
//   - a teammate started again by a message, until a later notice;
//   - a background command that is bounded work, until a notice or a stop of the task, before or after;
//   - a notice in the queue for something the lead started, until it is delivered or taken out.
//
// tag opens a notice, from the harness-origin
// declaration: with none, no notice in the queue counts as a job, and the ids that end the others are found all the
// same. A job with no readable time, or one in the future, is not live.
func lifeJobNewest(recs []lifeRec, tag string, mates lifeTeammates, now int64) (job lifeJob, live bool) {
	type started struct {
		id, use, stamp string
		kind           byte // l launched, r started again, b background command
		line           int
		gone           bool
	}
	var (
		jobs                     []*started
		launched, ran            = map[string]string{}, map[string]string{} // by tool use: when a teammate was started, what a command was
		own, usesDone, tasksDone = map[string]bool{}, map[string]bool{}, map[string]bool{}
	)
	closeJob := func(kind byte, id string) {
		for _, j := range jobs {
			if j.kind == kind && j.id == id {
				j.gone = true
			}
		}
	}
	var lines []record.TranscriptLine
	for _, r := range recs {
		if r.Line.Sidechain {
			continue
		}
		at := len(lines)
		lines = append(lines, r.Line)
		result := func(key string) string { return lifeStr(r.Result[key]) }
		for _, b := range r.Blocks {
			switch {
			case b.Type == "tool_use":
				own[b.ID] = true
				in := lifeObj(b.Fields["input"])
				switch b.Name {
				case "Agent", "Task":
					launched[b.ID] = r.Stamp
				case "Bash":
					ran[b.ID] = lifeStr(in["command"])
				case "TaskStop", "KillShell":
					id := lifeStr(in["task_id"])
					if id == "" {
						id = lifeStr(in["shell_id"])
					}
					closeJob('b', id)
				}
			case b.Type == "tool_result" && b.ToolUseID != "":
				if string(r.Result["isAsync"]) == "true" && result("status") == "async_launched" {
					jobs = append(jobs, &started{id: result("agentId"), use: b.ToolUseID, stamp: launched[b.ToolUseID], kind: 'l'})
				} else {
					usesDone[b.ToolUseID] = true
				}
				if id := result("resumedAgentId"); id != "" {
					closeJob('r', id)
					jobs = append(jobs, &started{id: id, stamp: r.Stamp, kind: 'r', line: at})
				}
				if id := result("backgroundTaskId"); id != "" && lifeBoundedWork(ran[b.ToolUseID]) {
					jobs = append(jobs, &started{id: id, use: b.ToolUseID, stamp: r.Stamp, kind: 'b'})
				}
			}
		}
		for _, k := range []string{"agentId", "resumedAgentId", "backgroundTaskId"} {
			own[result(k)] = true
		}
	}
	notices := record.LifeNotices(lines, tag)
	for _, n := range notices.Named {
		usesDone[n.Use], tasksDone[n.Task] = true, true
	}
	for _, m := range []map[string]bool{own, usesDone, tasksDone} {
		delete(m, "")
	}

	over := func(j *started) bool {
		if j.kind == 'r' {
			return slices.ContainsFunc(notices.Named, func(n record.LifeNotice) bool { return n.Task == j.id && n.Line > j.line })
		}
		return tasksDone[j.id] || slices.Contains(mates.Ended, j.use) ||
			j.kind == 'l' && (usesDone[j.use] || mates.Read && mates.Bound[j.use] && !slices.Contains(mates.Possible, j.use))
	}
	best := lifeJob{Age: -1}
	take := func(j lifeJob, stamp string, most int64) {
		at, ok := lifeStopTime(stamp)
		if j.Age = now - at; !ok || j.Age < 0 || most > 0 && j.Age > most {
			return
		}
		if best.Age < 0 || j.Age < best.Age {
			best = j
		}
	}
	for _, j := range jobs {
		if j.gone || over(j) {
			continue
		}
		id := j.id
		if j.kind == 'l' {
			id = j.use
		}
		take(lifeJob{ID: id}, j.stamp, 0)
	}
	for _, n := range notices.Waiting {
		if own[n.Task] || own[n.Use] {
			id := n.Task
			if id == "" {
				id = n.Use
			}
			take(lifeJob{ID: id, Queued: true}, n.Stamp, lifeJobQueue)
		}
	}
	return best, best.Age >= 0 && best.Age <= lifeStopFar
}

// lifeBoundedVerbs are the verbs of the pipeline's program that end by themselves, as the scripts they replace did: those
// the units' tables give for a name of lifeBoundedOld. They are read at the first use, when every package has added its
// rows.
var lifeBoundedVerbs = sync.OnceValue(func() []string {
	var verbs []string
	for _, r := range base.ReplacedAll() {
		if verb, ok := strings.CutPrefix(r.Verb, shcmdEntry+" "); ok && lifeBoundedOld[lifeBase(r.Old)] && !slices.Contains(verbs, verb) {
			verbs = append(verbs, verb)
		}
	}
	return verbs
})

// lifeBoundedOld are the file names that work had before the verbs, as a transcript may still hold them.
var lifeBoundedOld = func() map[string]bool {
	m := map[string]bool{shcmdOldWait: true, shcmdOldGateRun: true, shcmdOldCheckpoint: true, shcmdOldSnapUpdate: true, lifeRecoverOldTransition: true}
	for _, n := range []string{"round-run", "join-remediator-shards", "pull", "apply", "emit-report",
		"preclassify", "self-update-gate", "self-update-fixtures", "self-update-push", "post-write-gates",
		"derivation-differential", "dist-clone", "hard-blockers", "push-drain", "layer-drift", "retro-close",
		"sprint-integration-check"} {
		m[n+shcmdExt] = true
	}
	return m
}()

// lifeBounded is bounded work spelled plainly: words on one line with no backslash, and no quote but around a
// value or the directory of -C. What may stand before it is env and assignments.
var lifeBounded = sync.OnceValue(func() string {
	const blank, dir = `[ \t]+`, "(?:[^ \\t\\n;&|()<>\\\\\"']*/)?"
	works := []string{`git(?:` + blank + `-C` + blank + `[^ \t\n;&|()<>\\]+)?` + blank + `push`}
	shell := func(program string) { works = append(works, `(?:(?:bash|sh)`+blank+`)?`+dir+program) }
	shell(regexp.QuoteMeta(steer.SkillUpdater))
	for n := range lifeBoundedOld {
		shell(regexp.QuoteMeta(n))
	}
	for _, v := range lifeBoundedVerbs() {
		shell(regexp.QuoteMeta(shcmdEntry) + blank + strings.Join(base.FieldsBlank(regexp.QuoteMeta(v)), blank))
	}
	return `[ \t]*(?:env` + blank + `)?(?:[A-Za-z_][A-Za-z0-9_]*=[^ \t\n;&|()<>\\]*` + blank + `)*(?:` + strings.Join(works, "|") + `)(?:[ \t;&|)]|$)`
})

var (
	lifeBoundedRe     = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`^` + lifeBounded()) })
	lifeBoundedLineRe = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`(?:^|[;&|(\n])` + lifeBounded()) })
	lifeQuotedRe      = regexp.MustCompile(`'[^']*'`)
	lifeDoubleRe      = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)
	lifeCaseRe        = regexp.MustCompile(`(?:^|[ \t\n;&|(])case[ \t\n]`)
)

// lifeBoundedWork says whether a command runs work of ours that ends by itself, so that its end can be waited
// for: a push, a verb, an old script, or anything through the update's program. The work must be a command of
// the line itself, spelled plainly, both where the text is searched and where it is read as commands with what is
// quoted taken out. Work in a loop, a case, a quote or a text handed to a shell never counts. A command that holds
// a while or until loop anywhere, in such a text too, never counts, nor one not read whole.
func lifeBoundedWork(command string) bool {
	all, whole := lifeCommandSegs(command, 0)
	if !whole || slices.ContainsFunc(all, lifeOpensLoop) {
		return false
	}
	bare := lifeDoubleRe.ReplaceAllString(lifeQuotedRe.ReplaceAllString(command, `''`), `""`)
	c := FrameShell(bare)
	return !c.Unread && !c.Open && !lifeCaseRe.MatchString(bare) && lifeBoundedLineRe().MatchString(bare) && slices.ContainsFunc(c.Segs, lifeBoundedSeg)
}

func lifeBoundedSeg(s FrameShellSeg) bool {
	return s.Loops == 0 && !s.InC && lifeBoundedRe().MatchString(s.Raw)
}

func lifeOpensLoop(s FrameShellSeg) bool {
	is := func(w string) bool { return w == "while" || w == "until" }
	return is(s.Before) || slices.ContainsFunc(s.Wrap, is)
}

// lifeCommandDeep is how many texts inside one another are read as commands.
const lifeCommandDeep = 4

// lifeCommandSegs is every simple command of a command line, those of a text it hands to a shell included: the
// text of eval, and a heredoc or here-string a shell reads. whole is false when some text was not read, or when
// a heredoc that is data has a line opening a while or until loop: such a text is never told from a loop.
func lifeCommandSegs(command string, deep int) (segs []FrameShellSeg, whole bool) {
	if deep > lifeCommandDeep {
		return nil, false
	}
	c := FrameShell(command)
	whole = !c.Unread && !c.Open
	inner := func(text string) {
		more, ok := lifeCommandSegs(text, deep+1)
		segs, whole = append(segs, more...), whole && ok
	}
	var fed []bool // for each heredoc, in order: a shell reads it
	for _, s := range c.Segs {
		segs = append(segs, s)
		if s.Prog() == "eval" {
			var words []string
			for _, w := range s.Words[1:] {
				words = append(words, w.Text)
			}
			inner(strings.Join(words, " "))
		}
		for _, r := range s.Redirs {
			switch {
			case r.Op == "<<":
				fed = append(fed, lifeShellReads(s))
			case r.Op == "<<<" && lifeShellReads(s):
				inner(r.Target.Text)
			}
		}
	}
	for i, body := range c.Heredocs {
		if len(fed) == len(c.Heredocs) && fed[i] {
			inner(body)
			continue
		}
		data := FrameShell(body)
		whole = whole && !data.Unread && !slices.ContainsFunc(data.Segs, lifeOpensLoop)
	}
	return segs, whole
}

// lifeShellReads says whether the segment is a shell with no script named, which runs what it is fed.
func lifeShellReads(s FrameShellSeg) bool {
	return len(s.Words) == 0 && slices.ContainsFunc(s.Wrap, func(w string) bool { return frameShellShells[w[strings.LastIndex(w, "/")+1:]] })
}
