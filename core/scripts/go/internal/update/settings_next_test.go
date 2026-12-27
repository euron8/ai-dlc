package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// The check that a merge's last line names is a command that runs from the project's root.
func TestSettingsMergeNamesAWholeCommand(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed(), basetest.In("sub"))
	put(t, w.Root, "sub/t.json", `{"hooks":{}}`)
	var said strings.Builder
	w.Stdout, w.Stderr = &said, &said
	if got := settingsMergeRun(w, []string{"--template", "t.json"}); got.Exit != 0 {
		t.Fatalf("exit %d: %s", got.Exit, &said)
	}
	_, step, _ := strings.Cut(said.String(), "(see `")
	step, _, _ = strings.Cut(step, "`)")
	if want := NextStep(SettingsCheckVerb, "--template", w.Root+"/sub/t.json"); step != want {
		t.Fatalf("it names %q, not %q", step, want)
	}
	if got := settingsCheck(w, strings.Fields(strings.TrimPrefix(step, NextProgram+" "+SettingsCheckVerb))); got.Exit != 0 {
		t.Errorf("the command it names: exit %d: %s", got.Exit, &said)
	}
	if got := settingsNext("/p", "/p/s", []string{"--base", "a", "--theirs", "b", "--dist", "d"}); got != NextStep(SettingsCheckVerb, "--base", "a", "--theirs", "b", "--dist", "/p/s/d") {
		t.Errorf("%q", got)
	}
}

// A section that is no object stays as it was written, spelling and all, beside the project's other values, and is
// named; our hooks still go.
func TestSettingsUnmergeLeavesAnOddSection(t *testing.T) {
	basetest.Beside(t)
	for _, key := range []string{settingsModels, settingsRoles} {
		for _, odd := range []string{`"\u00e9\/x"`, `[1.0,"\u00e9",{"b":1,"a":2e0}]`} {
			own := `"mine":{"z":1.50,"a":"\/"},"` + key + `":` + odd
			u, err := settingsUnmerge([]byte(`{`+own+`,"hooks":{"Stop":[`+settingsOurs+`]}}`),
				[]byte(`{"`+key+`":{"x":{"model":"m"}},"hooks":{"Stop":[`+settingsOurs+`]}}`), settingsFile{})
			must(t, err)
			if got := settingsTight(t, u.Data); got != `{`+own+`}` || !u.Changed || u.Remove {
				t.Errorf("%s as %s: left %s, removed %v", key, odd, got, u.Remove)
			}
			if said := strings.Join(settingsUnmergeLines("unmerged", u), "\n"); strings.Count(said, "kept=") != 1 || !strings.Contains(said, "\nkept="+key+"\n") {
				t.Errorf("%s as %s: said %s", key, odd, said)
			}
		}
	}
}
