package hooks

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// The advisor gate. The first phase judges the call as it was sent and refuses what it can already see. The
// second takes only the call that is owed an advisor call and was not refused: it waits for the call's own
// transcript line and then judges, and it alone gives the warning, so that no call gets it twice.

func init() {
	Attach("advisor-gate", evPre, 1, shcmdAdvisorJudge)
	Attach("advisor-gate", evPre, 2, shcmdAdvisorWait)
}

const shcmdAdvWindowEnv = "ADVISOR_GATE_WINDOW"

func shcmdAdvisorJudge(w base.World, p Payload) Answer {
	c := shcmdAdvCaseOf(w, p)
	if c.Note != "" {
		io.WriteString(w.Stderr, shcmdAdvLine(c.Note))
	}
	if c.Deny == "" && c.Open && c.Judged.Seen && c.Judged.verdict() == shcmdAdvOwed {
		c.Deny = shcmdAdvOwedText(c.Judged, c.Ask.Lead, c.Ask.Anchored)
	}
	return Answer{Deny: c.Deny}
}

func shcmdAdvisorWait(w base.World, p Payload) Answer {
	c := shcmdAdvCaseOf(w, p) // what it could not read, the first phase has said
	if c.Deny != "" || !c.Open {
		return Answer{Deny: c.Deny}
	}
	if !c.Judged.Seen && !shcmdAdvHold(w, p, &c) {
		return Answer{}
	}
	switch c.Judged.verdict() {
	case shcmdAdvOwed:
		return Answer{Deny: shcmdAdvOwedText(c.Judged, c.Ask.Lead, c.Ask.Anchored)}
	case shcmdAdvWithdrawn:
		// The text is whole when the marker's nonce could not be stored, too.
		text, _ := record.ProvenanceWrap(w, shcmdAdvName, evPre, shcmdAdvWarnText(c.Judged.Owed[0]))
		return Answer{Context: text}
	case shcmdAdvUnheld:
		io.WriteString(w.Stderr, shcmdAdvLine(shcmdAdvUnheldText(c.File)))
	}
	return Answer{}
}

// shcmdAdvCase is one call as far as it can be judged now.
type shcmdAdvCase struct {
	Deny   string // refused whatever the transcript says
	Note   string // the one line about what could not be read
	Open   bool   // it is owed an advisor call by what the transcript holds so far
	Ask    shcmdAdvAsk
	File   string // the transcript it is judged on
	Judged shcmdAdvJudged
	Read   int64 // how far whole lines of File had been read
}

func shcmdAdvCaseOf(w base.World, p Payload) shcmdAdvCase {
	home := w.Env("HOME")
	call := shcmdAdvCallOf(p.ToolName, p.ToolInput)
	lead := p.AgentID == ""
	facts := shcmdAdvKind(call, lead, home)

	if facts.SkipHook && shcmdAdvLayered(w) && !shcmdAdvUpdater(w, p.TranscriptPath) {
		return shcmdAdvCase{Deny: shcmdAdvSkipText()}
	}
	if projects := shcmdAdvProjects(p.TranscriptPath); projects != "" && shcmdAdvWritesTranscript(w, p, shcmdAdvTargets(call, home), projects) {
		return shcmdAdvCase{Deny: shcmdAdvTranscriptText(projects)}
	}
	if facts.has(shcmdAdvGatelogW) {
		facts.Kinds = facts.without(shcmdAdvGatelogW)
		if facts.Headings > shcmdAdvHeadingsOnDisk(w, p, call.text("file_path")) {
			facts.Kinds = append(facts.Kinds, shcmdAdvGatelog)
		}
	}
	note := ""
	if facts.has(shcmdAdvPush) && !facts.Merge {
		on, could := shcmdAdvOnUpdateBranch(w, p.Cwd)
		if on {
			facts.Kinds = facts.without(shcmdAdvPush)
		}
		if !could {
			note = shcmdAdvGitText("which branch is checked out", p.Cwd)
		}
	}
	if len(facts.Kinds) == 0 {
		return shcmdAdvCase{Note: note}
	}
	if p.TranscriptPath == "" {
		return shcmdAdvCase{Note: shcmdAdvNoPathText}
	}
	c := shcmdAdvCase{File: p.TranscriptPath, Ask: shcmdAdvAsk{Lead: lead, ID: p.ToolUseID, Home: home, Kinds: facts.Kinds,
		Paths: facts.Paths, Anchored: facts.Anchored, Window: shcmdAdvWindow(w.Env(shcmdAdvWindowEnv))}}
	if !lead {
		c.File = record.TranscriptSubagentPath(p.TranscriptPath, p.AgentID) // never the lead's in its place
	}
	if !c.look(w) {
		c.Note = shcmdAdvNoFileText(c.File)
		return c
	}
	c.Note = note
	switch c.Judged.verdict() {
	case shcmdAdvCleared:
		return c
	case shcmdAdvUnheld:
		c.Note = shcmdAdvUnheldText(c.File)
		return c
	}
	if len(facts.Kinds) == 1 && facts.has(shcmdAdvPush) && call.Name == "Bash" {
		if push, one := shcmdAdvOnePush(call.text("command")); one {
			only, could := shcmdAdvOnlyState(w, p.Cwd, home, push)
			if only {
				return c
			}
			if !could && c.Note == "" {
				c.Note = shcmdAdvGitText("what the push would send", p.Cwd)
			}
		}
	}
	if p.ToolUseID == "" {
		c.Note = shcmdAdvNoIDText(c.File)
		return c
	}
	c.Open = true
	return c
}

// look reads the judged transcript whole and judges the call on it. false when it cannot be read; the last
// judgement then stands.
func (c *shcmdAdvCase) look(w base.World) bool {
	data, err := w.FS.ReadFile(c.File)
	if err != nil {
		return false
	}
	lines, _ := record.TranscriptParse(data, record.TranscriptOptions{DropBlobs: true})
	c.Judged = shcmdAdvJudge(lines, c.Ask)
	c.Read = int64(bytes.LastIndexByte(data, '\n') + 1)
	return true
}

// shcmdAdvHold waits for the call's own line. It answers true when the call can be judged, and false when the
// wait ended without the line, which it has then said on standard error.
func shcmdAdvHold(w base.World, p Payload, c *shcmdAdvCase) bool {
	state := shcmdAdvWaitFrom(w.Now(), p.Deadline)
	var hold record.PendingHold
	marked := false
	// PendingMark has an exit function take the marker away too, and then writes it no more.
	defer func() {
		if marked {
			record.PendingClear(w, hold)
		}
	}()
	var seen shcmdAdvSight
	for {
		var act shcmdAdvAction
		state, act = shcmdAdvStep(state, seen, w.Now())
		switch {
		case act.Judge:
			return true
		case act.Expired:
			io.WriteString(w.Stderr, shcmdAdvLine(shcmdAdvExpiryText(act.Seconds, state.Overlap, c.File)))
			return false
		}
		if !marked {
			hold, _ = record.PendingMark(w, "advisor", p.SessionID, p.ToolUseID) // with no marker the overlap answers yes
			marked = true
		}
		w.Sleep(act.Sleep)
		seen = shcmdAdvSight{Overlap: !state.Overlap && record.PendingOverlap(w, hold)}
		if shcmdAdvLanded(w, c) && c.look(w) {
			seen.Settled = c.Judged.Seen || c.Judged.verdict() == shcmdAdvCleared
		}
	}
}

// shcmdAdvLanded says whether the call's id stands in what the transcript gained since it was last read
// whole. Everything after that place is read, however long its lines are.
func shcmdAdvLanded(w base.World, c *shcmdAdvCase) bool {
	info, err := w.FS.Stat(c.File)
	if err != nil {
		return false
	}
	from := c.Read
	if info.Size < from {
		from = 0 // it is another file by now
	}
	const spare = 1 << 16 // what it may gain between the two calls
	tail, err := w.FS.ReadTail(c.File, info.Size-from+spare)
	return err == nil && bytes.Contains(tail, []byte(c.Ask.ID))
}

// shcmdAdvLayered: a version stamp stands under the root. One that cannot be read counts as there.
func shcmdAdvLayered(w base.World) bool {
	_, err := record.StatefileStampRead(w)
	return !errors.Is(err, fs.ErrNotExist)
}

// shcmdAdvUpdater: the last marker of the handed transcript is the update skill's. A transcript that cannot
// be read, or holds no marker, is no updater's.
func shcmdAdvUpdater(w base.World, transcript string) bool {
	if transcript == "" {
		return false
	}
	facts, err := steer.SessionKind(w, transcript)
	return err == nil && facts.Marker == steer.MarkerUpdater
}

// shcmdAdvWritesTranscript compares each target as it is written and as the system resolves it, its last name as
// its directory holds it and as it was asked for. A transcript's name the system will not resolve, for another
// reason than that nothing is there, counts as one. Any other name can only lead to a transcript when it is a
// link itself; one that cannot be resolved counts as one too, unless its links only lead round.
func shcmdAdvWritesTranscript(w base.World, p Payload, targets []string, projects string) bool {
	real := ""
	for _, t := range targets {
		if shcmdAdvUnder(t, projects) {
			return true
		}
		if t == "" || strings.ContainsAny(t, "$`") {
			continue
		}
		named := shcmdAdvNamed(t)
		if !named {
			at := t
			if !strings.HasPrefix(at, "/") {
				at = shcmdAdvDir(w, p.Cwd) + "/" + at
			}
			if info, err := w.FS.Lstat(at); err != nil || !info.IsLink {
				continue
			}
		}
		if real == "" {
			var err error
			if real, err = base.PhysicalPath(w.FS, w.Cwd, projects); err != nil {
				return shcmdNotAbsent(err) != nil // no such directory: no file of it can be written
			}
		}
		dir := shcmdAdvDir(w, p.Cwd)
		file, ferr := base.PhysicalFile(w.FS, dir, t)
		to, asked, terr := base.PhysicalPathAsked(w.FS, dir, t)
		for _, at := range []struct {
			got, asked string
			err        error
		}{{file, t, ferr}, {to, asked, terr}} {
			if at.err != nil {
				if shcmdNotAbsent(at.err) != nil && (named || !strings.HasSuffix(at.err.Error(), "too many levels of symbolic links")) {
					return true
				}
				continue
			}
			last := at.got[:strings.LastIndex(at.got, "/")+1] + at.asked[strings.LastIndex(at.asked, "/")+1:]
			if shcmdAdvUnder(at.got, real) || shcmdAdvUnder(last, real) {
				return true
			}
		}
	}
	return false
}

func shcmdAdvDir(w base.World, cwd string) string {
	if cwd == "" {
		return w.Cwd
	}
	return cwd
}

// shcmdAdvHeadingsOnDisk counts the entries of the very file a Write names. A file that is not there, or
// cannot be read, holds none.
func shcmdAdvHeadingsOnDisk(w base.World, p Payload, file string) int {
	path, err := base.PhysicalFile(w.FS, shcmdAdvDir(w, p.Cwd), file)
	if err != nil {
		return 0
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return 0
	}
	return shcmdAdvHeadings(string(data))
}

// The questions to git, each asked where the call stands and never where an inherited variable points.

const shcmdAdvGitTimeout = 10 * time.Second

// shcmdAdvGit is one answer of git: its output, whether it said yes (exit 0), and whether it could answer at
// all (exit 0 or 1).
func shcmdAdvGit(w base.World, dir string, args ...string) (out string, yes, could bool) {
	r := w.Run(base.Cmd{Dir: dir, Argv: append([]string{"git"}, args...), Unset: shcmdAdvGitUnset, Timeout: shcmdAdvGitTimeout})
	return strings.TrimRight(string(r.Stdout), "\n"), r.Err == nil && r.Exit == 0, r.Err == nil && (r.Exit == 0 || r.Exit == 1)
}

func shcmdAdvOnUpdateBranch(w base.World, cwd string) (on, could bool) {
	branch, yes, could := shcmdAdvGit(w, cwd, "symbolic-ref", "--short", "-q", "HEAD")
	return yes && strings.HasPrefix(branch, shcmdAdvUpdate), could
}

// shcmdAdvOnlyState says whether every commit the push would send touches the state directory alone. could is
// false when git failed to answer; a set that is empty or cannot be derived is not that.
func shcmdAdvOnlyState(w base.World, cwd, home string, push shcmdAdvOutgoing) (only, could bool) {
	if cwd == "" {
		return false, true
	}
	for _, d := range push.Dirs {
		if d == "" {
			return false, true
		}
		if strings.HasPrefix(d, "~/") {
			d = home + d[1:]
		}
		if d[0] != '/' {
			d = cwd + "/" + d
		}
		if same, err := w.FS.SameFile(d, cwd); err != nil || !same {
			return false, true
		}
	}
	branch, yes, could := shcmdAdvGit(w, cwd, "symbolic-ref", "--short", "-q", "HEAD")
	if !yes || branch == "" {
		return false, could
	}
	if !shcmdAdvAll(push.Refs, func(r string) bool { return r == "HEAD" || r == branch }) {
		return false, true
	}
	tracked, _, could := shcmdAdvGit(w, cwd, "config", "--get", "branch."+branch+".remote")
	if !could {
		return false, false
	}
	remote := push.Remote
	if remote == "" {
		if remote = tracked; remote == "" {
			remote = "origin"
		}
	}
	target := ""
	if tracked == remote {
		if target, yes, _ = shcmdAdvGit(w, cwd, "rev-parse", "-q", "--verify", "@{u}"); !yes {
			target = ""
		}
	}
	if target == "" {
		if target, yes, could = shcmdAdvGit(w, cwd, "rev-parse", "-q", "--verify", "refs/remotes/"+remote+"/HEAD"); !yes || target == "" {
			return false, could
		}
	}
	names, yes, _ := shcmdAdvGit(w, cwd, "log", "--format=", "--name-only", "--no-renames", "-m", target+"..HEAD")
	if !yes {
		return false, false
	}
	return shcmdAdvStateOnly(names), true
}
