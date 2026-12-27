package update

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// TestSettingsVerbs runs the verbs one after another in one project, which each row sets up again.
func TestSettingsVerbs(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	file := filepath.Join(w.Root, settingsPath)
	template := filepath.Join(w.Root, "template.json")
	archives := filepath.Join(w.Root, settingsArchives)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	put := func(path, text string, mode os.FileMode) {
		t.Helper()
		must(os.MkdirAll(filepath.Dir(path), 0o755))
		must(os.WriteFile(path, []byte(text), 0o600))
		must(os.Chmod(path, mode))
	}
	archive := func(at, text string) { put(filepath.Join(archives, at, settingsArchived), text, 0o644) }
	reset := func() { must(os.RemoveAll(filepath.Dir(file))); must(os.RemoveAll(archives)) }
	ours := `{"env":{"T":"1"},"hooks":{"Stop":[` + settingsOurs + `]}}`
	put(template, ours, 0o644)
	files := []string{"--settings", file, "--template", template}
	merged := "{\n  \"a\": \"<\",\n  \"hooks\": {\n    \"Stop\": [\n      {\n        \"hooks\": [\n          {\n            \"command\": \"" +
		base.FrameHookCommand("Stop") + "\"\n          }\n        ]\n      }\n    ]\n  }\n}\n"

	for _, r := range []struct {
		name    string
		setup   func()
		run     func(base.World, []string) base.Result
		args    []string
		exit    int
		outcome string
		want    string // the file afterwards; "": gone; "same": as the setup left it
	}{
		{"check", func() { put(file, `{"a":"<"}`, 0o644) }, settingsCheck, files, 0, "changes", "same"},
		{"check, nothing there", func() {}, settingsCheck, files, 0, "changes", ""},
		{"merge keeps the mode", func() { put(file, `{"a":"<"}`, 0o600) }, settingsMergeRun, files, 0, "merged", merged},
		{"merge again", func() { put(file, merged, 0o640) }, settingsMergeRun, files, 0, "current", "same"},
		{"merge, the project's own file unnamed", func() { put(file, `{"a":"<"}`, 0o644) }, settingsMergeRun, files[2:], 0, "merged", merged},
		{"merge, nothing there", func() {}, settingsMergeRun, files, 0, "created", ours},
		{"merge, a link to nothing", func() { must(os.MkdirAll(filepath.Dir(file), 0o755)); must(os.Symlink("none", file)) },
			settingsMergeRun, files, 2, "", ""},
		{"merge, unreadable", func() { put(file, `{"a":"<"}`, 0o200) }, settingsMergeRun, files, 2, "", "same"},
		{"merge, write-protected", func() { put(file, `{"a":"<"}`, 0o444) }, settingsMergeRun, files, 2, "", "same"},
		{"merge, a pipe", func() { must(os.MkdirAll(filepath.Dir(file), 0o755)); must(syscall.Mkfifo(file, 0o644)) }, settingsMergeRun, files, 2, "", ""},
		{"merge, a directory", func() { must(os.MkdirAll(file, 0o755)) }, settingsMergeRun, files, 2, "", ""},
		{"merge, empty", func() { put(file, "", 0o644) }, settingsMergeRun, files, 2, "", ""},
		{"merge, a repeated key", func() { put(file, `{"a":1,"a":2}`, 0o644) }, settingsMergeRun, files, 2, "", "same"},
		{"merge, no template", func() { put(file, `{"a":1}`, 0o644) }, settingsMergeRun, []string{"--template", template + "x"}, 2, "", "same"},
		{"merge, no such prior", func() { put(file, `{"a":1}`, 0o644) }, settingsMergeRun,
			append([]string{"--prior-template", template + "x"}, files...), 2, "", "same"},
		{"merge, no such distribution", func() { put(file, `{"a":1}`, 0o644) }, settingsMergeRun,
			[]string{"--dist", filepath.Join(w.Root, "none"), "--theirs", "main"}, 2, "", "same"},
		{"unmerge, the install made it", func() { put(file, ours, 0o644) }, settingsUnmergeRun, files, 0, "removed", ""},
		{"unmerge, a file was there", func() { put(file, ours, 0o644); archive("2", `{"env":{"T":"0"}}`) },
			settingsUnmergeRun, files, 0, "unmerged", "{\n  \"env\": {\n    \"T\": \"1\"\n  }\n}\n"},
		{"unmerge goes by the oldest copy there is",
			func() {
				put(file, ours, 0o644)
				archive("3", ours)
				archive("2", `{}`)
				must(os.MkdirAll(filepath.Join(archives, "1"), 0o755))
				put(filepath.Join(archives, "0"), "a file", 0o644)
			}, settingsUnmergeRun, files, 0, "unmerged", "{}\n"},
		{"unmerge, an unreadable copy", func() {
			put(file, ours, 0o644)
			archive("1", `{}`)
			must(os.Chmod(filepath.Join(archives, "1", settingsArchived), 0))
		}, settingsUnmergeRun, files, 2, "", "same"},
		{"unmerge, a copy that is no settings file", func() { put(file, ours, 0o644); archive("1", `{"a":`) },
			settingsUnmergeRun, files, 2, "", "same"},
		{"unmerge, archives that cannot be listed", func() { put(file, ours, 0o644); put(archives, "a file", 0o644) },
			settingsUnmergeRun, files, 2, "", "same"},
		{"unmerge, nothing there", func() {}, settingsUnmergeRun, files, 0, "absent", ""},
		{"unmerge, nothing of ours", func() { put(file, `{"a":1}`, 0o644) }, settingsUnmergeRun, files, 0, "current", "same"},
		{"unmerge, another file than the project's", func() { put(file, ours, 0o644) }, settingsUnmergeRun,
			[]string{"--settings", template, "--template", template}, 2, "", "same"},
	} {
		reset()
		r.setup()
		var before []byte
		if r.want == "same" {
			before, _ = os.ReadFile(file)
		}
		st, _ := os.Stat(file)
		seen := len(c.Stderr())
		got := r.run(w, r.args)
		if got.Exit != r.exit || got.Values["outcome"] != r.outcome {
			t.Errorf("%s: exit %d, outcome %q; want %d, %q; it says %q", r.name, got.Exit, got.Values["outcome"], r.exit, r.outcome, c.Stderr()[seen:])
		}
		if r.exit == 2 && len(c.Stderr()) == seen {
			t.Errorf("%s: refused without a word", r.name)
		}
		want := r.want
		if want == "same" {
			want = string(before)
		}
		if st != nil && st.Mode()&os.ModeNamedPipe != 0 {
			continue // reading it would wait for ever
		}
		if after, _ := os.ReadFile(file); string(after) != want {
			t.Errorf("%s: the file holds %q; want %q", r.name, after, want)
		}
		if now, err := os.Stat(file); err == nil && st != nil && now.Mode() != st.Mode() {
			t.Errorf("%s: the mode went from %v to %v", r.name, st.Mode(), now.Mode())
		}
		if left, _ := filepath.Glob(filepath.Join(filepath.Dir(file), ".settings*")); left != nil {
			t.Errorf("%s: left behind %q", r.name, left)
		}
	}
	if _, err := os.Stat(template); err != nil {
		t.Errorf("the template: %v", err)
	}
	if out := c.Stdout(); !strings.Contains(out, "\nsettings.json reconciled (ai-dlc hooks upserted; user config preserved)\n") {
		t.Errorf("the merge does not say what it did: %q", out)
	}
}

// settingsLosing is a file system whose writes do not arrive as given.
type settingsLosing struct{ base.FS }

func (f settingsLosing) WriteFile(p string, data []byte, mode uint32) error {
	return f.FS.WriteFile(p, data[:len(data)-1], mode)
}

func TestSettingsReadBack(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	template := filepath.Join(w.Root, "template.json")
	if err := os.WriteFile(template, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	w.FS = settingsLosing{w.FS}
	if got := settingsMergeRun(w, []string{"--template", template}); got.Exit != 2 {
		t.Errorf("a file that does not read back as written: exit %d", got.Exit)
	}
}

// TestSettingsLinesRead holds the lines that install and uninstall read, by the whole line.
func TestSettingsLinesRead(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	file, template := filepath.Join(w.Root, settingsPath), filepath.Join(w.Root, "template.json")
	if err := os.WriteFile(template, []byte(`{"aiDlcModels":{"opus":"opus"},"aiDlcRoles":{"dev":{"model":"m"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct {
		name, settings string // settings "": no file
		run            func(base.World, []string) base.Result
		exit           int
		want           string // the read lines, in order
	}{
		{"check, a window", `{"env":{"AI_DLC_MODEL_OTHER_WINDOW":"1m"}}`, settingsCheck, 0, "model_window_needed=no"},
		{"check, none", `{}`, settingsCheck, 0, "model_window_needed=yes"},
		{"check, no file", "", settingsCheck, 0, "model_window_needed=yes"},
		{"check, refused", `[]`, settingsCheck, 2, ""},
		{"unmerge, entries stay", `{"aiDlcRoles":{"qa":1,"dev":{"model":"x"},"a\nremoved=yes":2},"aiDlcModels":{"opus":"mine"}}`, settingsUnmergeRun, 0,
			"kept=aiDlcModels.opus|kept=aiDlcRoles.\"a\\nremoved=yes\"|kept=aiDlcRoles.dev|kept=aiDlcRoles.qa|removed=no"},
		{"unmerge, no objects", `{"aiDlcRoles":"x","aiDlcModels":[1]}`, settingsUnmergeRun, 0, "kept=aiDlcModels|kept=aiDlcRoles|removed=no"},
		{"unmerge, none stay", `{"a":1,"aiDlcModels":{"opus":"opus"}}`, settingsUnmergeRun, 0, "removed=no"},
		{"unmerge, nothing of ours", `{"a":1}`, settingsUnmergeRun, 0, "removed=no"},
		{"unmerge, the file goes", `{"aiDlcModels":{"opus":"opus"}}`, settingsUnmergeRun, 0, "removed=yes"},
		{"unmerge, no file", "", settingsUnmergeRun, 0, "removed=no"},
		{"unmerge, refused", `{"hooks":1}`, settingsUnmergeRun, 2, ""},
	} {
		os.Remove(file)
		if r.settings != "" {
			if err := os.WriteFile(file, []byte(r.settings), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		seen := len(c.Stdout())
		got := r.run(w, []string{"--settings", file, "--template", template})
		var lines []string
		for _, l := range strings.Split(c.Stdout()[seen:], "\n") {
			for _, key := range []string{"model_window_needed=", "kept=", "removed="} {
				if strings.HasPrefix(l, key) {
					lines = append(lines, l)
				}
			}
		}
		if have := strings.Join(lines, "|"); got.Exit != r.exit || have != r.want {
			t.Errorf("%s: exit %d, lines %q; want %d, %q", r.name, got.Exit, have, r.exit, r.want)
		}
		if _, err := os.Stat(file); (err == nil) != (r.settings != "" && r.want != "removed=yes") {
			t.Errorf("%s: the file is there: %v", r.name, err == nil)
		}
	}
}
