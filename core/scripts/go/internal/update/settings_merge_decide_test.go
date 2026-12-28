package update

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// settingsTight is a settings text on one line, so that a row can be read.
func settingsTight(t *testing.T, data []byte) string {
	t.Helper()
	v, err := settingsParse(data)
	if err != nil {
		t.Fatalf("%v in %q", err, data)
	}
	var out strings.Builder
	for _, line := range strings.Split(string(v.bytes()), "\n") {
		out.WriteString(strings.Replace(strings.TrimLeft(line, " "), `": `, `":`, 1))
	}
	return out.String()
}

// settingsBlock is a hook block with one command.
func settingsBlock(command string) string { return `{"hooks":[{"command":"` + command + `"}]}` }

var (
	settingsOurs = settingsBlock(base.FrameHookCommand("Stop"))
	settingsOld  = settingsBlock("/x/.claude/hooks/ai-dlc-old." + "sh")
)

func TestSettingsMerge(t *testing.T) {
	basetest.Beside(t)
	mine := settingsBlock("mine")
	near := settingsBlock("/x/.claude/hooks/AI-DLC-old." + "sh")
	hooks := `{"hooks":{"Stop":[` + settingsOurs + `]}}`
	for _, c := range []struct{ name, settings, template, prior, want string }{
		{"our blocks are replaced, the project's stay, events keep their order",
			`{"z":1,"hooks":{"Z":[` + mine + `],"Stop":[` + settingsOld + `,` + near + `,` + mine + `],"Gone":[` + settingsOld + `]}}`,
			`{"hooks":{"A":[` + settingsOurs + `],"Stop":[` + settingsOurs + `]}}`, "",
			`{"z":1,"hooks":{"Z":[` + mine + `],"Stop":[` + near + `,` + mine + `,` + settingsOurs + `],"Gone":[],"A":[` + settingsOurs + `]}}`},
		{"the old mandate text is ours, its lower-case neighbour is not",
			`{"hooks":{"Stop":[` + settingsBlock("echo RULE 3 CONTINUATION MANDATE") + `,` + settingsBlock("rule 3 continuation mandate") + `]}}`,
			hooks, "", `{"hooks":{"Stop":[` + settingsBlock("rule 3 continuation mandate") + `,` + settingsOurs + `]}}`},
		{"a block of the project's and ours keeps all but our commands",
			`{"hooks":{"Stop":[{"matcher":"M","hooks":[{"command":"/.claude/hooks/ai-dlc-a.` + `sh"},{"type":"prompt","prompt":"p"},{"command":"mine","timeout":3},{"command":"/.claude/hooks/ai-dlc-b.` + `sh"}],"x":1},` + settingsOld + `]}}`,
			hooks, "", `{"hooks":{"Stop":[{"matcher":"M","hooks":[{"type":"prompt","prompt":"p"},{"command":"mine","timeout":3}],"x":1},` + settingsOurs + `]}}`},
		{"a block of two commands of ours goes, an empty one of the project's stays",
			`{"hooks":{"Stop":[{"hooks":[{"command":"/.claude/hooks/ai-dlc-a.` + `sh"},{"command":"RULE 3 CONTINUATION MANDATE"}]},{"hooks":[]}]}}`,
			hooks, "", `{"hooks":{"Stop":[{"hooks":[]},` + settingsOurs + `]}}`},
		{"one command that runs ours and the project's is ours", `{"hooks":{"Stop":[` + settingsBlock("mine; /.claude/hooks/ai-dlc-a."+"sh") + `]}}`,
			hooks, "", hooks},
		{"a template block of no known mark is added once",
			`{"hooks":{"Stop":[` + mine + `]}}`, `{"hooks":{"Stop":[` + mine + `,` + settingsBlock("new") + `]}}`, "",
			`{"hooks":{"Stop":[` + mine + `,` + settingsBlock("new") + `]}}`},
		{"no hooks on either side", `{"a":1}`, `{}`, "", `{"a":1}`},
		{"a null event stays, a null section is filled", `{"hooks":{"Own":null},"aiDlcModels":null}`, `{"aiDlcModels":{"m":"m"}}`, "",
			`{"hooks":{"Own":null},"aiDlcModels":{"m":"m"}}`},
		{"env is never written", `{"env":{"A":"1"}}`, `{"env":{"B":"2"},"other":3}`, "", `{"env":{"A":"1"}}`},
		{"the project's values win and the new keys come after",
			`{"aiDlcModels":{"z":"mine","opus":"mine"},"enabledPlugins":{"p":false},"bashOutputMaxChars":7}`,
			`{"aiDlcModels":{"a":"a","opus":"opus"},"enabledPlugins":{"q":true,"p":true},"bashOutputMaxChars":8}`, "",
			`{"aiDlcModels":{"z":"mine","opus":"mine","a":"a"},"enabledPlugins":{"p":false,"q":true},"bashOutputMaxChars":7}`},
		{"a false cap is the project's", `{"bashOutputMaxChars":false}`, `{"bashOutputMaxChars":8}`, "", `{"bashOutputMaxChars":false}`},
		{"a null cap is none", `{"bashOutputMaxChars":null}`, `{"bashOutputMaxChars":8}`, "", `{"bashOutputMaxChars":8}`},
		{"the context-mode enable goes, and the section it empties",
			`{"enabledPlugins":{"` + settingsContextMode + `":true}}`, hooks, "", hooks},
		{"a context-mode false stays",
			`{"enabledPlugins":{"` + settingsContextMode + `":false}}`, `{"hooks":{"S":[]}}`, "",
			`{"enabledPlugins":{"` + settingsContextMode + `":false},"hooks":{"S":[]}}`},
		{"a template with no hooks retires nothing",
			`{"enabledPlugins":{"` + settingsContextMode + `":true}}`, `{}`, "",
			`{"enabledPlugins":{"` + settingsContextMode + `":true}}`},
		{"a role lacks a key, tunes one, or is no object",
			`{"aiDlcRoles":{"dev":{"model":"m","disallowedTools":"tuned"},"odd":"x"}}`,
			`{"aiDlcRoles":{"dev":{"model":"t","effort":"e","omitClaudeMd":true,"disallowedTools":"new"},"odd":{"omitClaudeMd":true},"pm":{"model":"p"}}}`,
			`{"aiDlcRoles":{"dev":{"disallowedTools":"old"}}}`,
			`{"aiDlcRoles":{"dev":{"model":"m","disallowedTools":"tuned","omitClaudeMd":true},"odd":"x","pm":{"model":"p"}}}`},
		{"a role key at the prior value is replaced in its place",
			`{"aiDlcRoles":{"dev":{"disallowedTools":"old","model":"old"}}}`,
			`{"aiDlcRoles":{"dev":{"model":"new","disallowedTools":"new"}}}`,
			`{"aiDlcRoles":{"dev":{"model":"old","disallowedTools":"old"}}}`,
			`{"aiDlcRoles":{"dev":{"disallowedTools":"new","model":"old"}}}`},
		{"without a prior nothing is replaced",
			`{"aiDlcRoles":{"dev":{"disallowedTools":"old"}}}`, `{"aiDlcRoles":{"dev":{"disallowedTools":"new"}}}`, "",
			`{"aiDlcRoles":{"dev":{"disallowedTools":"old"}}}`},
	} {
		prior := settingsFile{Data: []byte(c.prior), Present: c.prior != ""}
		m, err := settingsMerge(settingsFile{Data: []byte(c.settings), Present: true}, []byte(c.template), prior)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := settingsTight(t, m.Data); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
		if m.Changed != (string(m.Data) != c.settings) {
			t.Errorf("%s: Changed is %v", c.name, m.Changed)
		}
		again, err := settingsMerge(settingsFile{Data: m.Data, Present: true}, []byte(c.template), prior)
		if err != nil || again.Changed || string(again.Data) != string(m.Data) {
			t.Errorf("%s: a second merge gives %s, %v", c.name, again.Data, err)
		}
	}
}

func TestSettingsMergeReport(t *testing.T) {
	basetest.Beside(t)
	template := `{"env":{"T":"1"},"aiDlcRoles":{"b":{"omitClaudeMd":true,"disallowedTools":"n"},"a":{"omitClaudeMd":true,"disallowedTools":"n"}},"hooks":{"Stop":[` + settingsOurs + `]}}`
	prior := settingsFile{Data: []byte(`{"aiDlcRoles":{"b":{"disallowedTools":"o"}}}`), Present: true}
	settings := `{"aiDlcRoles":{"b":{"disallowedTools":"o"},"a":{}},"env":{"AI_DLC_MODEL_OPUS_WINDOW":"1m","AI_DLC_MODEL_FABLE_WINDOW":"","` +
		settingsProbe + `":"x"},"enabledPlugins":{"` + settingsContextMode + `":true}}`
	m, err := settingsMerge(settingsFile{Data: []byte(settings), Present: true}, []byte(template), prior)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"outcome": "x", "model_window_needed": "no", "probe": "declared", "retired": "yes",
		"declared": "AI_DLC_MODEL_FABLE_WINDOW AI_DLC_MODEL_OPUS_WINDOW",
		"filled":   "a=omitClaudeMd,disallowedTools\nb=omitClaudeMd", "replaced": "b=disallowedTools"}
	if got := settingsValues(m, "x"); !reflect.DeepEqual(got, want) {
		t.Errorf("values are %q", got)
	}
	lines := strings.Join(settingsCheckLines(m), "\n")
	if want := `settings-merge: filled omitClaudeMd,disallowedTools into aiDlcRoles.a
settings-merge: filled omitClaudeMd into aiDlcRoles.b
settings-merge: replaced disallowedTools in aiDlcRoles.b (the file held the prior template value)
enabledPlugins: this project's context-mode enable is retired (context-mode is installed once at user scope); every user of this project needs it: claude plugin install context-mode@context-mode --scope user
sensor_wired=true
declared_model_windows=AI_DLC_MODEL_FABLE_WINDOW AI_DLC_MODEL_OPUS_WINDOW
model_window_needed=no
suite_admission_probe=declared`; lines != want {
		t.Errorf("the check prints\n%s", lines)
	}

	// A value that stays as it is, and a role that is no object, are not reported as written.
	quiet, err := settingsMerge(settingsFile{Data: []byte(`{"aiDlcRoles":{"b":{"disallowedTools":"o"},"odd":"x"}}`), Present: true},
		[]byte(`{"aiDlcRoles":{"b":{"disallowedTools":"o"},"odd":{"omitClaudeMd":true}}}`), prior)
	if err != nil || quiet.Changed || quiet.Filled != nil || quiet.Replaced != nil {
		t.Errorf("a merge with nothing to do gives %+v, %v", quiet, err)
	}

	// With no file the template is the start, whole; and the window question does not wait for a sensor.
	fresh, err := settingsMerge(settingsFile{}, []byte(`{"env":{"T":"1"},"x":2}`), settingsFile{})
	if err != nil || !fresh.Created || !fresh.Changed || string(fresh.Data) != `{"env":{"T":"1"},"x":2}` {
		t.Errorf("an absent file gives %+v, %v", fresh, err)
	}
	lines = strings.Join(settingsCheckLines(fresh), "\n")
	for _, l := range []string{"sensor_wired=false", "declared_model_windows=<none>", "model_window_needed=yes",
		"suite_admission_probe=none", "optional: " + settingsProbe + " in", "ask: This project's context sensor has no model window declared."} {
		if !strings.Contains("\n"+lines, "\n"+l) {
			t.Errorf("the check does not print %q", l)
		}
	}
	// A name that only looks like a window's declares none.
	odd, err := settingsMerge(settingsFile{Data: []byte(`{"env":{"AI_DLC_MODEL_OPUS_WINDOW\n":"1m"}}`), Present: true}, []byte(`{}`), settingsFile{})
	if err != nil || odd.Declared != nil {
		t.Errorf("declared is %q, %v", odd.Declared, err)
	}
	// A role's name cannot write a line of its own.
	for _, l := range settingsRoleLines(settingsMerged{Filled: []settingsRole{{"a\nask: b", []string{"k"}}}}) {
		if strings.Contains(l, "\n") {
			t.Errorf("%q", l)
		}
	}
}

func TestSettingsMergeRefuses(t *testing.T) {
	basetest.Beside(t)
	good := settingsFile{Data: []byte(`{}`), Present: true}
	for _, bad := range []string{``, `[]`, `{"a":1,"a":1}`, `{"hooks":[]}`, `{"hooks":"x"}`, `{"hooks":false}`, `{"aiDlcRoles":false}`,
		`{"aiDlcModels":1}`, `{"enabledPlugins":[]}`, `{"hooks":{"Stop":{}}}`, `{"hooks":{"Stop":["x"]}}`,
		`{"hooks":{"Stop":[{"hooks":{}}]}}`, `{"hooks":{"Stop":[{"hooks":["x"]}]}}`, `{"hooks":{"Stop":[{"hooks":[{"command":5}]}]}}`} {
		if m, err := settingsMerge(settingsFile{Data: []byte(bad), Present: true}, []byte(`{}`), settingsFile{}); err == nil {
			t.Errorf("settings %q merged to %q", bad, m.Data)
		}
		if m, err := settingsMerge(good, []byte(bad), settingsFile{}); err == nil {
			t.Errorf("template %q merged to %q", bad, m.Data)
		}
	}
	for _, bad := range []string{``, `[]`, `{"aiDlcRoles":[]}`} {
		if m, err := settingsMerge(good, []byte(`{}`), settingsFile{Data: []byte(bad), Present: true}); err == nil {
			t.Errorf("prior %q merged to %q", bad, m.Data)
		}
	}
	// The nearest shapes that pass.
	for _, ok := range []string{`{"hooks":{"Stop":[null,{"matcher":"x"},{"hooks":null},{"hooks":[null,{"type":"prompt"},{"command":null}]}]}}`,
		`{"env":[]}`} {
		if _, err := settingsMerge(settingsFile{Data: []byte(ok), Present: true}, []byte(ok), good); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
}

func TestSettingsParseArgs(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		args    string
		unmerge bool
		ok      bool
	}{
		{"--template t", false, true},
		{"--settings s --template t --prior-template p", false, true},
		{"--theirs r --base b --dist d", false, true},
		{"", false, false},
		{"--settings s", false, false},
		{"--template t --theirs r", false, false},
		{"--template t --base b", false, false},
		{"--template t --dist d", false, false},
		{"--theirs r --prior-template p", false, false},
		{"--template", false, false},
		{"--template t --template t", false, false},
		{"--template t --check", false, false},
		{"--settings s --template t", true, true},
		{"--template t", true, false},
		{"--settings s", true, false},
		{"--settings s --template t --dist d", true, false},
	} {
		if _, problem := settingsParseArgs(strings.Split(c.args, " ")[:len(strings.Fields(c.args))], c.unmerge); (problem == "") != c.ok {
			t.Errorf("%q (unmerge %v): %q", c.args, c.unmerge, problem)
		}
	}
	if _, problem := settingsParseArgs([]string{"--settings", "", "--template", "t"}, false); problem == "" {
		t.Error("an empty path was taken")
	}
}
