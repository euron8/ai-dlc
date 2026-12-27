package update

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The template is read from a release, and an edit made while a verb is at work is never written over.
func TestSettingsAgain(t *testing.T) {
	basetest.Beside(t)
	ours := `{"hooks":{"Stop":[` + settingsOurs + `]}}`
	w, c, r := classifyPair(t, classifyFiles{settingsTemplatePath: `{}`}, classifyFiles{settingsTemplatePath: ours}, classifyFiles{settingsPath: `{"a":1}`})
	file := w.Root + "/" + settingsPath
	from := []string{"--dist", r.Dist.Dir(), "--base", r.Base, "--theirs", r.Theirs}
	if res := settingsCheck(w, from); res.Exit != 0 || res.Values["outcome"] != "changes" {
		t.Errorf("the check: %+v %s", res, c.Stderr())
	}
	const edit = `{"a":2}`
	template := w.Root + "/template.json"
	put(t, w.Root, "template.json", ours)
	for name, x := range map[string]struct {
		holds string
		run   func(base.World, []string) base.Result
		args  []string
	}{
		"merge":             {`{"a":1}`, settingsMergeRun, from},
		"unmerge":           {strings.Replace(ours, "{", `{"a":1,`, 1), settingsUnmergeRun, []string{"--settings", file, "--template", template}},
		"unmerge, all ours": {ours, settingsUnmergeRun, []string{"--settings", file, "--template", template}},
	} {
		put(t, w.Root, settingsPath, x.holds)
		left := 1
		at := w
		at.FS = applyEditFS{w.FS, settingsPath, &left, func() { put(t, w.Root, settingsPath, edit) }}
		res := x.run(at, x.args)
		if text, _ := os.ReadFile(file); res.Exit != 2 || string(text) != edit {
			t.Errorf("%s: exit %d, the file holds %q", name, res.Exit, text)
		}
		put(t, w.Root, settingsPath, x.holds)
		if res := x.run(w, x.args); res.Exit != 0 {
			t.Errorf("%s, with no edit: exit %d %s", name, res.Exit, c.Stderr())
		}
		text, _ := os.ReadFile(file)
		if has := strings.Contains(string(text), base.FrameHookCommand("Stop")); has != (name == "merge") {
			t.Errorf("%s: the file holds %q", name, text)
		}
	}
}
