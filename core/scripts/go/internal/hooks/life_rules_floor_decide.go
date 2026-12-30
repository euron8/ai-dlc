package hooks

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

const (
	lifeFloorName   = "ai-dlc-rules-floor"
	lifeFloorLowest = "2.0.64" // the first harness release that reads .claude/rules
	lifeFloorRules  = ".claude/rules"
)

var (
	lifeFloorAgentRE   = regexp.MustCompile(`^claude-code_([0-9]+)-([0-9]+)-([0-9]+)(?:[^0-9].*)?_agent$`)
	lifeFloorVersionRE = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+`)
)

// lifeFloorAgentVersion is the harness version in the AI_AGENT variable, "" when it holds none.
func lifeFloorAgentVersion(agent string) string {
	if m := lifeFloorAgentRE.FindStringSubmatch(agent); m != nil {
		return strings.Join(m[1:], ".")
	}
	return ""
}

// lifeFloorMet compares a version with the floor. known is false for a text that is no version.
func lifeFloorMet(version string) (met, known bool) {
	have, ok := lifeFloorParts(version)
	want, _ := lifeFloorParts(lifeFloorLowest)
	if !ok {
		return false, false
	}
	for i := range want {
		if have[i] != want[i] {
			return have[i] > want[i], true
		}
	}
	return true, true
}

func lifeFloorParts(version string) (n [3]int, ok bool) {
	parts := strings.Split(version, ".")
	if len(parts) != len(n) {
		return n, false
	}
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return n, false
		}
		n[i] = v
	}
	return n, true
}

// lifeFloorShipped is the rule files of ours among the names in the rules directory.
func lifeFloorShipped(names []string) []string {
	var out []string
	for _, n := range names {
		if strings.HasPrefix(n, "ai-dlc-") && strings.HasSuffix(n, ".md") {
			out = append(out, n)
		}
	}
	return out
}

// lifeFloorText is what is said about the floor, "" when it is met. unlisted says that the rules directory is
// there and could not be listed.
func lifeFloorText(version, names string, unlisted bool) string {
	if unlisted {
		return "AI/DLC RULES FLOOR -- UNRESOLVED. " + lifeFloorRules + " could not be listed, so it is NOT known which rule files are there " +
			"or whether they are being read. Treat Rule 23 as carried by SKILL.md alone until this resolves."
	}
	met, known := lifeFloorMet(version)
	switch {
	case !known:
		return "AI/DLC RULES FLOOR -- UNRESOLVED. Could not determine the Claude Code version from AI_AGENT or `claude --version`, " +
			"so it is NOT known whether " + names + " under " + lifeFloorRules + "/ is being read. Those files require Claude Code >= " + lifeFloorLowest +
			". Treat Rule 23 as carried by SKILL.md alone until this resolves."
	case !met:
		return "AI/DLC RULES FLOOR NOT MET -- an installed rule file is INERT. Claude Code " + version + " is below " + lifeFloorLowest +
			", the release that added the " + lifeFloorRules + "/ loader. These file(s) are present and are NOT being read: " + names +
			". Rule 23 (resident-context discipline) is therefore carried by .claude/skills/ai-dlc/SKILL.md ALONE, and its Carrier declaration " +
			"overstates what is in force -- do not rely on it surviving a compaction. Upgrade Claude Code, or treat SKILL.md as the only source. " +
			"Nothing else in this tree reports this: the audit scans the file and passes, and .ai-dlc-version says the tree is current."
	}
	return ""
}

// lifeFloorBody is the block without its marker line: the contract, then the text about the floor with as
// many file names as keep the whole at most most characters. The contract is never cut.
func lifeFloorBody(contract, version string, files []string, unlisted bool, most int) string {
	body := func(names string) string {
		if text := lifeFloorText(version, names, unlisted); text != "" {
			return contract + "\n" + text
		}
		return contract
	}
	for n := len(files); n > 0; n-- {
		names := lifeRecoverPlain(strings.Join(files[:n], ", "))
		if more := len(files) - n; more > 0 {
			names += fmt.Sprintf(" and %d more", more)
		}
		if got := body(names); lifeRecoverLen(got) <= most {
			return got
		}
	}
	return body(fmt.Sprintf("%d rule file(s)", len(files)))
}

// The check of the context-mode plugin: does it leave a Read that carries an offset alone.

const (
	lifeFloorPlugin  = "context-mode@context-mode"
	lifeFloorProven  = "2.2.24"         // the plugin's version this was last seen to hold on
	lifeFloorRunTime = 15 * time.Second // the longest one run of the plugin may take
)

// lifeFloorInstall is what the harness's list of installed plugins says of context-mode.
type lifeFloorInstall struct {
	Users         int  // installs for every project
	Active        bool // one is loaded in this project
	Path, Version string
}

// lifeFloorInstalled reads the list. The harness loads the first entry that is for every project or for this
// one; roots are the names this project goes by.
func lifeFloorInstalled(data []byte, roots ...string) (lifeFloorInstall, error) {
	var file struct {
		Version json.Number                  `json:"version"`
		Plugins map[string][]json.RawMessage `json:"plugins"`
	}
	var got lifeFloorInstall
	if err := json.Unmarshal(data, &file); err != nil {
		return got, err
	}
	if file.Version != "2" || file.Plugins == nil {
		return got, fmt.Errorf("it is not a list of version 2")
	}
	for _, raw := range file.Plugins[lifeFloorPlugin] {
		var e struct{ Scope, ProjectPath, InstallPath, Version string }
		if err := json.Unmarshal(raw, &e); err != nil {
			return lifeFloorInstall{}, err
		}
		all := e.Scope == "user" || e.Scope == "managed"
		here := all
		for _, r := range roots {
			here = here || r != "" && e.ProjectPath == r
		}
		if all {
			got.Users++
		}
		if here && !got.Active {
			got.Active, got.Path, got.Version = true, e.InstallPath, e.Version
		}
	}
	return got, nil
}

// lifeFloorOff says whether a settings file turns the plugin off.
func lifeFloorOff(settings []byte) bool {
	var s struct {
		EnabledPlugins map[string]json.RawMessage `json:"enabledPlugins"`
	}
	return json.Unmarshal(settings, &s) == nil && string(s.EnabledPlugins[lifeFloorPlugin]) == "false"
}

var lifeFloorVersionWordRE = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,40}$`)

func lifeFloorVersionWord(v string) string {
	if lifeFloorVersionWordRE.MatchString(v) {
		return v
	}
	return "unknown"
}

// lifeFloorBuild names one build of the plugin: its version and its hook's content.
func lifeFloorBuild(version string, hook []byte) string {
	sum := sha256.Sum256(hook)
	return version + " " + hex.EncodeToString(sum[:8]) + "-" + strconv.Itoa(len(hook))
}

// The verdicts of the check. Without one it could not be run.
const (
	lifeFloorClean      = "clean"      // the Read with an offset arrived whole, the bare one was cut
	lifeFloorCut        = "cut"        // the Read with an offset was cut
	lifeFloorNoCut      = "nocut"      // neither Read was cut, a Bash result was
	lifeFloorUnresolved = "unresolved" // a run failed, or nothing at all was cut
)

// lifeFloorRecorded is the verdict a record holds for a build, "" for none: another build, or a record that is
// not exactly one line of ours.
func lifeFloorRecorded(record []byte, build string) string {
	verdict, ok := strings.CutPrefix(strings.TrimSuffix(string(record), "\n"), build+" ")
	switch verdict {
	case lifeFloorClean, lifeFloorCut, lifeFloorNoCut, lifeFloorUnresolved:
		if ok {
			return verdict
		}
	}
	return ""
}

// What one run of the plugin's hook did with a tool's result.
type lifeFloorDid int

const (
	lifeFloorNoRun  lifeFloorDid = iota // it could not be run, or did not answer in time
	lifeFloorFailed                     // it failed or wrote an error
	lifeFloorLeft                       // it left the result whole
	lifeFloorCutIt                      // it put something in the result's place
)

type lifeFloorAnswer struct {
	Did lifeFloorDid
	Why string // for the first two
}

func lifeFloorAnswerOf(out base.Out, limit time.Duration) lifeFloorAnswer {
	switch {
	case out.Err == base.ErrTimeout:
		return lifeFloorAnswer{lifeFloorNoRun, fmt.Sprintf("its hook did not answer in %d s", limit/time.Second)}
	case out.Err != nil:
		return lifeFloorAnswer{lifeFloorNoRun, "node could not be started: " + out.Err.Error()}
	case out.Exit != 0:
		return lifeFloorAnswer{lifeFloorFailed, fmt.Sprintf("its hook exited %d", out.Exit)}
	case len(out.Stderr) > 0:
		return lifeFloorAnswer{lifeFloorFailed, "its hook wrote to stderr"}
	case bytes.Contains(out.Stdout, []byte(`"updatedToolOutput"`)):
		return lifeFloorAnswer{Did: lifeFloorCutIt}
	}
	return lifeFloorAnswer{Did: lifeFloorLeft}
}

// lifeFloorCheck asks the plugin about a Read with an offset, the same Read without one and, only when neither
// was cut and neither failed, a Bash result. The first run that could not be made ends the check with no
// verdict.
func lifeFloorCheck(ask func(event []byte) lifeFloorAnswer) (verdict, why string) {
	ranged := ask(lifeFloorEvent("Read", true))
	if ranged.Did == lifeFloorNoRun {
		return "", ranged.Why
	}
	bare := ask(lifeFloorEvent("Read", false))
	switch {
	case bare.Did == lifeFloorNoRun:
		return "", bare.Why
	case ranged.Did == lifeFloorCutIt:
		return lifeFloorCut, ""
	case ranged.Did == lifeFloorFailed:
		return lifeFloorUnresolved, ranged.Why
	case bare.Did == lifeFloorFailed:
		return lifeFloorUnresolved, bare.Why
	case bare.Did == lifeFloorCutIt:
		return lifeFloorClean, ""
	}
	bash := ask(lifeFloorEvent("Bash", false))
	switch bash.Did {
	case lifeFloorNoRun:
		return "", bash.Why
	case lifeFloorCutIt:
		return lifeFloorNoCut, ""
	}
	return lifeFloorUnresolved, bash.Why
}

// lifeFloorEvent is the payload of a made-up tool call whose result is 100,000 characters, about the most one
// Read returns.
func lifeFloorEvent(tool string, offset bool) []byte {
	const file = "/ai-dlc-canary/canary.md"
	text := strings.Repeat("canary line "+strings.Repeat("-", 87)+"\n", 1000)
	input := map[string]any{"file_path": file}
	var response any = map[string]any{"type": "text", "file": map[string]any{
		"filePath": file, "content": text, "numLines": 1001, "startLine": 1, "totalLines": 1001}}
	if offset {
		input["offset"] = 1
	}
	if tool == "Bash" {
		input = map[string]any{"command": "cat canary.md"}
		response = map[string]any{"stdout": text, "stderr": "", "interrupted": false, "isImage": false}
	}
	event, _ := json.Marshal(map[string]any{ // plain strings and numbers always encode
		"session_id": "ai-dlc-canary", "transcript_path": "/ai-dlc-canary/t.jsonl", "cwd": "/ai-dlc-canary", "hook_event_name": evPost,
		"tool_name": tool, "tool_input": input, "tool_response": response, "tool_use_id": "toolu_canary"})
	return event
}

// lifeFloorPluginText is what is said about the plugin, "" for nothing. known is true for a verdict taken from
// the record: a plugin that cuts no Read at all is told of once.
func lifeFloorPluginText(verdict string, known bool, why, version, recordPath string) string {
	const open = "AI/DLC CONTEXT-MODE CANARY -- "
	switch {
	case verdict == lifeFloorClean, verdict == lifeFloorNoCut && known:
		return ""
	case verdict == lifeFloorCut:
		return open + "AI/DLC files may arrive as stubs. context-mode " + version + " cuts a native Read result even when the Read carries offset 1, " +
			"which AI/DLC relies on to get whole files (last proven on " + lifeFloorProven + "). Before relying on a Read of an AI/DLC file, " +
			"check that it returned the file's lines and not a short pointer."
	case verdict == lifeFloorNoCut:
		return open + "context-mode " + version + " no longer cuts the whole native Read this check sends, though it still cuts a Bash result. " +
			"AI/DLC files arrive whole. Either the offset 1 rewrite may no longer be needed, or the test Read no longer matches what the plugin reads. " +
			"This is said once per plugin build."
	case verdict == lifeFloorUnresolved:
		if why != "" {
			why = " (" + why + ")"
		}
		return open + "UNRESOLVED. The check of context-mode " + version + " got no clear answer: it failed" + why +
			", or the plugin did not cut a result it is known to cut. So it is NOT known whether AI/DLC files arrive whole (last proven on " +
			lifeFloorProven + "). Delete " + recordPath + " to run the check again at the next session start."
	}
	return open + "UNRESOLVED. The check of context-mode " + version + " could not run because " + why +
		", so it is NOT known whether AI/DLC files arrive whole (last proven on " + lifeFloorProven + "). The next session start tries again."
}

const lifeFloorNoInstall = "AI/DLC: context-mode has no user-scope install on this machine. Install it once, for every project:\n" +
	"  claude plugin marketplace add mksglu/context-mode\n" +
	"  claude plugin install context-mode@context-mode --scope user"
