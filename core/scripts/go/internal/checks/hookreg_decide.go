package checks

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// hookregSettings is what one settings file registers.
type hookregSettings struct {
	Events map[string]bool // each event our command for it is registered on, for every call
	Stale  []string        // each command of ours that is not one the program answers where it stands
	Owned  int             // commands of ours, those included
	Off    bool            // it turns every hook off
}

// hookregRead reads the text of a settings file. An error means nothing can be said about it.
func hookregRead(data []byte) (hookregSettings, error) {
	s := hookregSettings{Events: map[string]bool{}}
	if !utf8.Valid(data) {
		return s, errors.New("it is not UTF-8")
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return s, err
	}
	if doc == nil {
		return s, errors.New("it is no JSON object")
	}
	hooks, ok := doc["hooks"].(map[string]any)
	if !ok && doc["hooks"] != nil {
		return s, errors.New("its `hooks` is no JSON object")
	}
	s.Off = doc["disableAllHooks"] == true
	for event, node := range hooks {
		if base.FrameIsEvent(event) && hookregHas(node, base.FrameHookCommand(event)) {
			s.Events[event] = true
		}
		hookregCommands(node, func(command string) {
			if !base.FrameOwnsCommand(command) {
				return
			}
			s.Owned++
			if !base.FrameIsEvent(event) || command != base.FrameHookCommand(event) {
				s.Stale = append(s.Stale, hookregShort(command))
			}
		})
	}
	return s, nil
}

// hookregHas says whether an event's blocks run a command on every call: in the harness's own shape, in a block
// that no matcher narrows, with no condition of its own.
func hookregHas(node any, command string) bool {
	blocks, _ := node.([]any)
	for _, b := range blocks {
		block, _ := b.(map[string]any)
		if m, has := block["matcher"]; has && m != "" && m != "*" {
			continue
		}
		entries, _ := block["hooks"].([]any)
		for _, e := range entries {
			entry, _ := e.(map[string]any)
			if cond := entry["if"]; cond != nil && cond != "" {
				continue
			}
			if entry["type"] == "command" && entry["command"] == command {
				return true
			}
		}
	}
	return false
}

// hookregCommands hands on every command text below a node, whatever holds it.
func hookregCommands(node any, each func(command string)) {
	switch n := node.(type) {
	case map[string]any:
		for k, v := range n {
			if text, ok := v.(string); ok && k == "command" {
				each(text)
			} else {
				hookregCommands(v, each)
			}
		}
	case []any:
		for _, v := range n {
			hookregCommands(v, each)
		}
	}
}

// hookregShort is a command of ours from the hook file's name on, on one line.
func hookregShort(command string) string {
	const dir = "/.claude/hooks/"
	at := strings.Index(command, dir+"ai-dlc-")
	return strings.NewReplacer("\n", " ", "\r", " ").Replace(command[at+len(dir):])
}

// hookregInput is what is on disk. Entry: the program's entry file is a plain file; Runs: its owner may run it.
type hookregInput struct {
	Main, Local hookregSettings
	Files       []string // every plain file of the hook directory whose name is ours
	Entry, Runs bool
}

type hookregAnswer struct {
	Empty                                    bool // neither side has a member
	Unregistered, Dangling, LocalOnly, Stale []string
	Disabled                                 []string // settings files
	Findings                                 []base.Finding
}

func hookregDecide(in hookregInput) (a hookregAnswer) {
	if in.Main.Owned+in.Local.Owned+len(in.Files) == 0 {
		a.Empty = true
		return a
	}
	const settings, dir = ".claude/settings.json", ".claude/hooks/"
	find := func(rule, path, text string) {
		a.Findings = append(a.Findings, base.Finding{Rule: rule, Path: path, Text: text})
	}
	for _, e := range base.FrameEvents {
		switch {
		case in.Main.Events[e]:
		case in.Local.Events[e]:
			a.LocalOnly = append(a.LocalOnly, e)
		default:
			a.Unregistered = append(a.Unregistered, e)
			find("hook-unregistered", settings, "the event "+e+" does not run the hook program on every call, so none of its rules run there and nothing says so")
		}
	}
	if len(a.Unregistered) < len(base.FrameEvents) && !(in.Entry && in.Runs) {
		a.Dangling = []string{base.FrameHookFile}
		text := "events are registered on this file and it is not there"
		if in.Entry {
			text = "events are registered on this file and it is not executable"
		}
		find("hook-dangling", dir+base.FrameHookFile, text)
	}
	for _, f := range []struct {
		path string
		hookregSettings
	}{{settings, in.Main}, {".claude/settings.local.json", in.Local}} {
		if f.Off {
			a.Disabled = append(a.Disabled, f.path)
			find("hook-disabled", f.path, "its disableAllHooks is true, which turns every hook off for whoever does not turn them on again")
		}
		for _, s := range slices.Compact(slices.Sorted(slices.Values(f.Stale))) {
			a.Stale = append(a.Stale, s)
			find("hook-stale", f.path, "a registration of ours that the hook program does not answer where it stands: "+s)
		}
	}
	slices.Sort(a.Stale)
	a.Stale = slices.Compact(a.Stale)
	for _, f := range in.Files {
		if f != base.FrameHookFile {
			if !slices.Contains(a.Stale, f) {
				a.Stale = append(a.Stale, f)
			}
			find("hook-stale", dir+f, "a hook file of ours that this release does not have")
		}
	}
	return a
}
