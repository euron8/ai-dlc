package hooks

import (
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() { Attach("rules-floor", evStart, 1, lifeFloorRow) }

const (
	lifeFloorLimitEnv    = "AI_DLC_CANARY_LIMIT" // seconds for one run of the plugin
	lifeFloorRecordName  = ".context-mode-canary"
	lifeFloorVersionTime = 10 * time.Second // the longest `claude --version` may take
)

// lifeFloorRow runs at every start of a session. It keeps the session's copy of the agent definitions, checks
// the context-mode plugin once for each build, and gives the lead the provenance contract with a warning when
// the harness does not read the rule files, or when that is not known. It never blocks a start.
func lifeFloorRow(w base.World, p Payload) Answer {
	var notes []string
	atStart := p.Source == "startup" || p.Source == "resume"
	if atStart {
		if _, err := record.AgentDefSnapWrite(w, p.SessionID); err != nil {
			notes = append(notes, "AI/DLC: the session's copy of the agent definitions is not whole: "+err.Error())
		}
	}
	plugin := ""
	if atStart || p.Source == "compact" {
		var said []string
		plugin, said = lifeFloorPluginOf(w, p)
		notes = append(notes, said...)
		if plugin != "" {
			notes = append(notes, plugin)
		}
	}

	names, err := w.FS.ReadDir(w.Root + "/" + lifeFloorRules)
	unlisted := err != nil && !base.NothingThere(err)
	files := lifeFloorShipped(names)
	floor := unlisted || len(files) > 0
	if !floor && plugin == "" {
		return Answer{Message: strings.Join(notes, "\n")}
	}
	version := lifeFloorLowest // with no rule file there is nothing to say about the floor
	if len(files) > 0 {
		version = lifeFloorVersion(w)
	}
	most := p.ContextLeft - 1 // a context at the harness's limit does not count as arrived
	head := lifeStartWrap(w, p, lifeFloorName, "")
	contract := lifeContract(lifeRecoverFromRoot(w, record.ProvenancePath(w)))
	block := head + lifeFloorBody(contract, version, files, unlisted, min(lifeFloorRoom, most)-lifeRecoverLen(head))
	if plugin != "" {
		if with := block + "\n\n" + plugin; lifeRecoverLen(with) <= most {
			block = with
		} else if !floor {
			block = "" // the plugin's text was the only reason for a block, and the operator has it
		}
	}
	return Answer{Context: block, Message: strings.Join(notes, "\n")}
}

// lifeFloorVersion is the harness's version, "" when it is not known.
func lifeFloorVersion(w base.World) string {
	if v := lifeFloorAgentVersion(w.Env("AI_AGENT")); v != "" {
		return v
	}
	out := w.Run(base.Cmd{Argv: []string{"claude", "--version"}, Timeout: lifeFloorVersionTime})
	if out.Err != nil || out.Exit != 0 {
		return ""
	}
	return lifeFloorVersionRE.FindString(string(out.Stdout))
}

// lifeFloorPluginOf checks the installed context-mode plugin. text is for the lead and the operator, notes for
// the operator alone.
func lifeFloorPluginOf(w base.World, p Payload) (text string, notes []string) {
	config := w.Env("CLAUDE_CONFIG_DIR")
	if config == "" {
		if config = w.Env("HOME"); config == "" {
			return "", nil
		}
		config += "/.claude"
	}
	list := config + "/plugins/installed_plugins.json"
	data, err := w.FS.ReadFile(list)
	if base.NothingThere(err) {
		return "", nil
	}
	var in lifeFloorInstall
	if err == nil {
		real, rerr := base.PhysicalPath(w.FS, w.Cwd, w.Root)
		if rerr != nil {
			real = "" // the project is then known by its given name alone
		}
		in, err = lifeFloorInstalled(data, w.Root, real)
	}
	if err != nil {
		return "", []string{"AI/DLC: context-mode was not checked: " + list + " could not be read: " + err.Error()}
	}
	off := func() bool {
		for _, f := range []string{w.Root + "/.claude/settings.json", w.Root + "/.claude/settings.local.json", config + "/settings.json"} {
			if s, err := w.FS.ReadFile(f); err == nil && lifeFloorOff(s) {
				return true
			}
		}
		return false
	}
	if p.Source == "startup" && in.Users == 0 && !off() {
		notes = append(notes, lifeFloorNoInstall)
	}
	if !in.Active {
		return "", notes
	}
	version := lifeFloorVersionWord(in.Version)
	recordPath := record.OutputPath(w, lifeFloorRecordName)
	verdict, known, why := "", false, ""
	hook := in.Path + "/hook.mjs"
	if body, _, err := lifeRecoverRead(w, hook); err != nil {
		why = "its hook.mjs is missing or cannot be read"
	} else {
		build := lifeFloorBuild(version, body)
		if had, err := w.FS.ReadFile(recordPath); err == nil {
			verdict = lifeFloorRecorded(had, build)
		}
		if known = verdict != ""; !known {
			if off() {
				return "", notes
			}
			var left string
			verdict, why, left = lifeFloorRun(w, p, hook)
			if left != "" {
				notes = append(notes, "AI/DLC: a temporary directory could not be removed: "+left)
			}
			if st, err := w.FS.Stat(record.OutputDir(w)); verdict != "" && err == nil && st.IsDir {
				if err := w.FS.WriteFile(recordPath, []byte(build+" "+verdict+"\n"), 0o644); err != nil {
					notes = append(notes, "AI/DLC: the context-mode check could not be recorded and runs again at the next start: "+err.Error())
				}
			}
		}
	}
	text = lifeFloorPluginText(verdict, known, why, version, lifeRecoverFromRoot(w, recordPath))
	if text != "" && off() {
		text = ""
	}
	return text, notes
}

// lifeFloorRun runs the check in a temporary directory that is the plugin's home and is removed whatever
// happens. left is the directory when it could not be removed.
func lifeFloorRun(w base.World, p Payload, hook string) (verdict, why, left string) {
	at := w.Env("TMPDIR")
	if at == "" {
		at = "/tmp"
	}
	made := w.Run(base.Cmd{Argv: []string{"mktemp", "-d", at + "/ai-dlc-canary.XXXXXX"}, Timeout: lifeFloorRunTime})
	dir := strings.TrimSuffix(string(made.Stdout), "\n")
	if made.Err != nil || made.Exit != 0 || !strings.HasPrefix(dir, at+"/ai-dlc-canary.") {
		return "", "no temporary directory could be made", ""
	}
	w.AtExit(func(w base.World) { lifeFloorRemove(w, dir) }) // for a stop by a signal
	defer func() {
		lifeFloorRemove(w, dir)
		if _, err := w.FS.Lstat(dir); !base.NothingThere(err) {
			left = dir
		}
	}()
	limit := lifeFloorRunTime
	if n := lifeRecoverNumber(w.Env(lifeFloorLimitEnv), 0); n > 0 {
		limit = min(time.Duration(min(n, 3600))*time.Second, lifeFloorRunTime)
	}
	verdict, why = lifeFloorCheck(func(event []byte) lifeFloorAnswer {
		most := limit
		if !p.Deadline.IsZero() {
			if most = min(most, p.Deadline.Sub(w.Now())); most <= 0 {
				return lifeFloorAnswer{lifeFloorNoRun, "no time was left for it"}
			}
		}
		out := w.Run(base.Cmd{Dir: dir, Argv: []string{"node", hook, "--agent", "claude-code"}, Stdin: event, Timeout: most,
			Env: []string{"HOME=" + dir, "CONTEXT_MODE_DATA_DIR=" + dir + "/data", "CLAUDE_CONFIG_DIR=" + dir + "/.claude", "CLAUDE_PROJECT_DIR=" + dir}})
		return lifeFloorAnswerOf(out, most)
	})
	return verdict, why, ""
}

// lifeFloorRemove removes a directory and all that is under it. A link in it is removed, never followed.
func lifeFloorRemove(w base.World, path string) {
	if st, err := w.FS.Lstat(path); err == nil && st.IsDir {
		names, _ := w.FS.ReadDir(path) // what cannot be listed cannot be removed, and the caller looks
		for _, n := range names {
			lifeFloorRemove(w, path+"/"+n)
		}
	}
	_ = w.FS.Remove(path)
}
