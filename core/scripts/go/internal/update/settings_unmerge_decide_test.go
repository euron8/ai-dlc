package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestSettingsUnmerge(t *testing.T) {
	basetest.Beside(t)
	mine := settingsBlock("mine")
	template := `{"aiDlcModels":{"opus":"opus"},"aiDlcRoles":{"dev":{"model":"m","effort":"e"},"pm":{"model":"p"}},` +
		`"bashOutputMaxChars":8,"env":{"T":"1"},"list":[1,2],"hooks":{"Stop":[` + settingsOurs + `]}}`
	for _, c := range []struct {
		name, settings, archive, want, kept string // archive "": there is none
		remove                              bool
	}{
		{"only ours, and the install made it", template, "", `{}`, "", true},
		{"only ours, and a file was there", template, `{}`, `{}`, "", false},
		{"the project's own stays",
			`{"p":1,"env":{"T":"1","M":"2"},"hooks":{"Stop":[` + mine + `,` + settingsOld + `],"Own":[]},"enabledPlugins":{}}`, "",
			`{"p":1,"env":{"M":"2"},"hooks":{"Stop":[` + mine + `],"Own":[]},"enabledPlugins":{}}`, "", false},
		{"a tuned value stays, a role whole",
			`{"aiDlcRoles":{"pm":{"model":"p"},"dev":{"model":"mine","effort":"e"}},"bashOutputMaxChars":9,"env":{"T":"2"},"list":[1,2,3]}`, "",
			`{"aiDlcRoles":{"dev":{"model":"mine","effort":"e"}},"bashOutputMaxChars":9,"env":{"T":"2"},"list":[1,2,3]}`, "aiDlcRoles.dev", false},
		{"what the archive held stays, though equal to the template",
			template, `{"aiDlcModels":{"opus":"x"},"env":{"T":"0"},"bashOutputMaxChars":8}`,
			`{"aiDlcModels":{"opus":"opus"},"bashOutputMaxChars":8,"env":{"T":"1"}}`, "aiDlcModels.opus", false},
		{"a null in the archive is none", template, `{"env":null,"bashOutputMaxChars":null,"hooks":null}`, `{}`, "", false},
		{"a section that is no object stays and is named", `{"aiDlcRoles":"x","aiDlcModels":{"z":1}}`, `{"aiDlcRoles":"x"}`,
			`{"aiDlcRoles":"x","aiDlcModels":{"z":1}}`, "aiDlcModels.z aiDlcRoles", false},
		{"a null section is none", `{"aiDlcRoles":null}`, `{}`, `{"aiDlcRoles":null}`, "", false},
		{"nothing comes back from the archive", `{"now":1}`, `{"then":1,"env":{"T":"0"}}`, `{"now":1}`, "", false},
		{"an empty object and an empty event the archive held stay",
			`{"env":{"T":"1"},"hooks":{"Stop":[` + settingsOurs + `]}}`, `{"env":{},"hooks":{"Stop":[]}}`,
			`{"env":{},"hooks":{"Stop":[]}}`, "", false},
		{"our own blocks in an archive hold nothing back",
			`{"hooks":{"Stop":[` + settingsOurs + `]}}`, `{"hooks":{"Stop":[` + settingsOld + `]}}`, `{}`, "", false},
	} {
		u, err := settingsUnmerge([]byte(c.settings), []byte(template), settingsFile{Data: []byte(c.archive), Present: c.archive != ""})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := settingsTight(t, u.Data); got != c.want || u.Remove != c.remove || strings.Join(u.Kept, " ") != c.kept {
			t.Errorf("%s:\n got %s, remove %v, kept %q\nwant %s, remove %v, kept %q", c.name, got, u.Remove, u.Kept, c.want, c.remove, c.kept)
		}
		if u.Changed != (string(u.Data) != c.settings) {
			t.Errorf("%s: Changed is %v", c.name, u.Changed)
		}
	}
	for _, c := range []struct{ settings, template, archive string }{
		{`[]`, `{}`, `{}`}, {`{}`, `[]`, `{}`}, {`{}`, `{}`, ``}, {`{}`, `{}`, `null`}, {`{}`, `{}`, `{"a":1,"a":1}`},
		{`{"hooks":"x"}`, `{}`, `{}`}, {`{}`, `{}`, `{"hooks":"x"}`}, {`{"hooks":{"S":[{"hooks":[{"command":1}]}]}}`, `{}`, `{}`},
	} {
		if u, err := settingsUnmerge([]byte(c.settings), []byte(c.template), settingsFile{Data: []byte(c.archive), Present: true}); err == nil {
			t.Errorf("%+v gives %q", c, u.Data)
		}
	}
}
