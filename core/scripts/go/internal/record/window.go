package record

import (
	"path/filepath"

	"ai-dlc/internal/base"
)

// WindowFile is the file a statusline writes the live window to, or "" when there is no home directory. Every
// session on the machine writes the same one.
func WindowFile(w base.World) string {
	if file := w.Env("AI_DLC_WINDOW_FILE"); file != "" {
		return file
	}
	home := w.Env("HOME")
	if home == "" {
		return ""
	}
	return home + "/.ai-dlc/window.json" // joined as text: the system follows a link before a ".." in it
}

// WindowResolve is the window the session compacts at: from the runtime file, else the environment, else the
// settings files in their order. A caller with no session id passes "" and the runtime file is not asked.
func WindowResolve(w base.World, session string, settings WindowSettings) WindowAnswer {
	if file := WindowFile(w); session != "" && file != "" {
		if data, err := w.FS.ReadFile(file); err == nil {
			if a, ok := windowRuntime(data, session, w.Now(), windowAge(w.Env("AI_DLC_WINDOW_MAX_AGE"))); ok {
				return a
			}
		}
	}
	if raw := w.Env(windowEnv); raw != "" {
		return windowDefined(raw, "env "+windowEnv)
	}
	for _, layer := range []struct{ source, file string }{
		{"settings.local.json", settings.Local},
		{"settings.json", settings.Project},
		{"user settings", settings.User},
	} {
		if raw := windowText(windowRead(w, layer.file)["autoCompactWindow"]); raw != "" {
			return windowDefined(raw, layer.source)
		}
	}
	return WindowAnswer{Source: windowUnset}
}

// WindowFamilyWindow is the window declared for a model family, in the environment and then in the env block of
// each settings file. ok is false when none is in range; source then holds what was refused, or "".
func WindowFamilyWindow(w base.World, family string, files ...string) (window int64, source string, ok bool) {
	variable := windowVariable(family)
	places := []windowDeclared{{value: w.Env(variable)}}
	for _, file := range files {
		env, _ := windowRead(w, file)["env"].(map[string]any)
		places = append(places, windowDeclared{file: filepath.Base(file), value: windowText(env[variable])})
	}
	return windowFamily(variable, places)
}

// WindowModelWindow is the context window of a model, from its id or alias.
func WindowModelWindow(w base.World, id string, files ...string) WindowModelAnswer {
	n, source, ok := WindowFamilyWindow(w, WindowFamily(id), files...)
	return windowModel(id, n, source, ok)
}

// windowRead is a settings file's object. A file that is absent or cannot be read sets nothing.
func windowRead(w base.World, file string) map[string]any {
	if file == "" {
		return nil
	}
	data, err := w.FS.ReadFile(file)
	if err != nil {
		return nil
	}
	return windowObject(data)
}
