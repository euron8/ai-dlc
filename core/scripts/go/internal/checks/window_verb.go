package checks

import (
	"fmt"
	"path/filepath"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// WindowVerb judges the auto-compact window in force and the order of the context bands.
const WindowVerb = "check compact-window"

func init() {
	base.Register(base.Verb{Name: WindowVerb, Usage: "[--settings <path>]", Run: Window})
}

// Window answers 0 when the window is one the harness takes, or none is set, and the band values keep their
// order and red its runway; 1 when not; 2 when a setting or a settings file cannot be read. --settings stands in
// for the project's settings file.
func Window(w base.World, args []string) base.Result {
	settings := record.WindowSettings{
		Local:   filepath.Join(w.Root, ".claude", "settings.local.json"),
		Project: filepath.Join(w.Root, ".claude", "settings.json"),
	}
	switch {
	case len(args) == 0:
	case len(args) == 2 && args[0] == "--settings" && args[1] != "":
		settings.Project = args[1]
	default:
		return base.Usage(w, WindowVerb)
	}
	if dir := w.Env("CLAUDE_CONFIG_DIR"); dir != "" {
		settings.User = dir + "/settings.json" // as the caller gave it: the system resolves it
	} else if home := w.Env("HOME"); home != "" {
		settings.User = home + "/.claude/settings.json"
	}
	bands, err := WindowBandsRead(w.Env)
	if err != nil {
		return base.Refuse(w, "ERROR: %v; nothing was judged.", err)
	}
	var prefix *int64
	if raw := w.Env("AI_DLC_FIXED_PREFIX_TOKENS"); raw != "" {
		n, err := windowCount("AI_DLC_FIXED_PREFIX_TOKENS", raw, 0, 0)
		if err != nil {
			return base.Refuse(w, "ERROR: %v; nothing was judged.", err)
		}
		prefix = &n
	}

	session := w.Env("AI_DLC_SESSION_ID")
	if why := windowUnread(w, session, settings); why != "" {
		return base.Refuse(w, "ERROR: %s, so the window in force is not known and nothing was judged.", why)
	}
	got := record.WindowResolve(w, session, settings)
	source := got.Source
	if session == "" {
		source += " [window.json not consulted: no session id]"
	}
	if got.Known && windowSettingRefused(got.Window) {
		fmt.Fprintf(w.Stderr, "FAIL: autoCompactWindow=%d is outside Claude Code's accepted range [%d, %d].\n"+
			"      Values outside the range are silently discarded, so the model default applies.\n",
			got.Window, int64(WindowSettingMin), int64(WindowSettingMax))
		return base.Result{Exit: 1}
	}
	lines, ok := windowReport(bands, got.Window, got.Known, source, prefix)
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	if !got.Known {
		if got.Source == windowUnsetSource(w) {
			fmt.Fprintln(w.Stdout, "\nNOTE  autoCompactWindow is unset, so each model falls back to its own maximum;")
		} else {
			fmt.Fprintf(w.Stdout, "\nNOTE  %s defines the window with a value that is no number of tokens, so each model\n"+
				"      falls back to its own maximum;\n", got.Source)
		}
		fmt.Fprintln(w.Stdout, "      the bands scale with whichever ceiling applies, clamped to the leads above.")
	}
	if !ok {
		return base.Result{Exit: 1}
	}
	return base.Result{}
}

// windowUnsetSource is the source the resolver gives when nothing defines a window.
func windowUnsetSource(w base.World) string {
	w.Env = func(string) string { return "" }
	return record.WindowResolve(w, "", record.WindowSettings{}).Source
}

// windowUnread names a file the answer depends on that is there and could not be read; "" when there is none.
// The resolver passes over such a file as if it set nothing. Files are asked in the resolver's order, up to the
// first that answers.
func windowUnread(w base.World, session string, s record.WindowSettings) string {
	if session != "" {
		if _, why := windowFileText(w, record.WindowFile(w)); why != "" {
			return why
		}
	}
	unset := windowUnsetSource(w)
	if got := record.WindowResolve(w, session, record.WindowSettings{}); got.Source != unset {
		if why := windowUnclear(w.Env(windowEnv)); why != "" && !got.Known {
			return windowEnv + why
		}
		return "" // the runtime file or the environment answers, and no settings file is asked
	}
	for _, layer := range []struct {
		file  string
		alone record.WindowSettings
	}{
		{s.Local, record.WindowSettings{Local: s.Local}},
		{s.Project, record.WindowSettings{Project: s.Project}},
		{s.User, record.WindowSettings{User: s.User}},
	} {
		data, why := windowFileText(w, layer.file)
		if why != "" {
			return why
		}
		if data != nil && !windowIsObject(data) {
			return base.ShownName(layer.file) + " is not a JSON object"
		}
		if got := record.WindowResolve(w, "", layer.alone); got.Source != unset {
			if why := windowSettingUnclear(data); why != "" && !got.Known {
				return "autoCompactWindow of " + base.ShownName(layer.file) + why
			}
			return ""
		}
	}
	return ""
}

// windowFileText reads a file that may be absent (nil). why says what stopped the reading.
func windowFileText(w base.World, file string) (data []byte, why string) {
	if file == "" {
		return nil, ""
	}
	info, err := w.FS.Stat(file)
	if base.NothingThere(err) {
		return nil, ""
	}
	if err == nil && !info.IsRegular {
		return nil, base.ShownName(file) + " is not a plain file"
	}
	if err == nil {
		data, err = w.FS.ReadFile(file)
	}
	if err != nil {
		return nil, base.ShownName(file) + " cannot be read: " + err.Error()
	}
	return append([]byte{}, data...), ""
}
