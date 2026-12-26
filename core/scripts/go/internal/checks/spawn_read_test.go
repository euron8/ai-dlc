package checks

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const spawnTestSettingsText = `{"aiDlcRoles":{"dev":{"model":"opus"},"qa":{"model":"sonnet"},"ux":{}},"aiDlcModels":{"opus":"claude-opus-5[1m]","sonnet":"claude-sonnet-5"}}`

func spawnPut(t *testing.T, w base.World, rel, text string) {
	t.Helper()
	at := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func spawnUnreadable(t *testing.T, w base.World, rel string) {
	t.Helper()
	at := filepath.Join(w.Root, rel)
	if err := os.Chmod(at, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(at, 0o755) })
	if _, err := os.ReadFile(at); err == nil {
		t.Skip("this user reads every file")
	}
}

// spawnWorld is a project with settings, one party seat, and the rows given in its ledger. State files stand
// in the directory state/.
func spawnWorld(t *testing.T, rows ...string) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t)
	spawnPut(t, w, "conf/settings.json", spawnTestSettingsText)
	spawnPut(t, w, "conf/team-roles/ux.md", "# UX\n"+spawnSeatLine+".\n")
	spawnPut(t, w, "conf/team-roles/dev.md", "# Dev\n")
	spawnPut(t, w, "state/ledger.jsonl", strings.Join(spawnTestLines(t, rows...), "\n")+"\n")
	return w, c
}

var spawnTestOpts = SpawnOptions{Ledger: "state/ledger.jsonl", Probe: "state/ended.jsonl", Settings: "conf/settings.json", Sprint: 7}

func TestSpawnRemediated(t *testing.T) {
	rows := []string{`{"name":"u1","role":"ux","tool_use_id":"V","role_contract_cited":true,"shard":"invalid-exception"}`,
		`{"role":"ux","tool_use_id":"R","role_contract_cited":true,"shard":"1/1 x","remediates":"V"}`}
	ended := `{"v":3,"tool_use_id":"R"}` + "\n"
	setup := func() base.World {
		w, _ := spawnWorld(t, rows...)
		spawnPut(t, w, "state/ended.jsonl", ended)
		return w
	}
	w := setup()
	got, err := SpawnRemediated(w, spawnTestOpts)
	if want := []SpawnRemediation{{Key: "V", Class: "shard", By: "R"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v", got, err)
	}
	quiet := func(label string, w base.World, o SpawnOptions) {
		if got, err := SpawnRemediated(w, o); err != nil || len(got) != 0 {
			t.Errorf("%s: %+v, %v; want none and no error", label, got, err)
		}
	}
	o := spawnTestOpts
	o.Settings = ""
	quiet("no settings, so no party seat", w, o)
	o = spawnTestOpts
	o.Sprint = 8
	quiet("another sprint", w, o)
	os.Remove(filepath.Join(w.Root, "state/ended.jsonl"))
	quiet("no teammate has ended", w, spawnTestOpts)

	for label, breakIt := range map[string]func(w base.World, o *SpawnOptions){
		"no ledger":              func(w base.World, o *SpawnOptions) { o.Ledger = "state/none.jsonl" },
		"no ledger named":        func(w base.World, o *SpawnOptions) { o.Ledger = "" },
		"no probe named":         func(w base.World, o *SpawnOptions) { o.Probe = "" },
		"a directory for ledger": func(w base.World, o *SpawnOptions) { o.Ledger = "state" },
		"a cut ledger line": func(w base.World, o *SpawnOptions) {
			spawnPut(t, w, o.Ledger, strings.Join(spawnTestLines(t, rows...), "\n")+"\n{\"v\":1")
		},
		"a ledger line of a list": func(w base.World, o *SpawnOptions) {
			spawnPut(t, w, o.Ledger, strings.Join(spawnTestLines(t, rows...), "\n")+"\n[]\n")
		},
		"a ledger line of U+0085": func(w base.World, o *SpawnOptions) {
			spawnPut(t, w, o.Ledger, strings.Join(spawnTestLines(t, rows...), "\n")+"\n\u0085\n")
		},
		"a cut probe line":        func(w base.World, o *SpawnOptions) { spawnPut(t, w, o.Probe, ended+`{"tool_use_id":"R"`) },
		"a probe id of a number":  func(w base.World, o *SpawnOptions) { spawnPut(t, w, o.Probe, ended+`{"tool_use_id":5}`) },
		"no settings file":        func(w base.World, o *SpawnOptions) { o.Settings = "conf/none.json" },
		"settings not JSON":       func(w base.World, o *SpawnOptions) { spawnPut(t, w, o.Settings, "{") },
		"an unreadable role file": func(w base.World, o *SpawnOptions) { spawnUnreadable(t, w, "conf/team-roles/dev.md") },
		"a dangling ledger link": func(w base.World, o *SpawnOptions) {
			o.Ledger = "state/link.jsonl"
			os.Symlink("gone", filepath.Join(w.Root, o.Ledger))
		},
	} {
		w, o := setup(), spawnTestOpts
		breakIt(w, &o)
		if got, err := SpawnRemediated(w, o); err == nil || len(got) != 0 {
			t.Errorf("%s: %+v, %v; want an error and no row", label, got, err)
		}
	}
}

func TestSpawnPartySeats(t *testing.T) {
	w, _ := spawnWorld(t)
	for _, n := range []string{"cis.md", ".hidden.md", "tea.txt"} {
		spawnPut(t, w, "conf/team-roles/"+n, spawnSeatLine+"\n")
	}
	spawnPut(t, w, "conf/team-roles/dir.md/x", "")
	if got, err := SpawnPartySeats(w, "conf/team-roles"); err != nil || strings.Join(got, " ") != "cis ux" {
		t.Errorf("seats %q, %v", got, err)
	}
	if got, err := SpawnPartySeats(w, "conf/none"); err != nil || len(got) != 0 {
		t.Errorf("no directory: %q, %v", got, err)
	}
	if _, err := SpawnPartySeats(w, "conf/settings.json"); err == nil {
		t.Error("a file was read as a directory of roles")
	}
}

func TestSpawnDir(t *testing.T) {
	for p, want := range map[string]string{"a": ".", "/a": "/", "a/b": "a", "a//b": "a", "a/../b/c": "a/../b", "/x/y/z": "/x/y"} {
		if got := spawnDir(p); got != want {
			t.Errorf("directory of %q is %q, want %q", p, got, want)
		}
	}
}
