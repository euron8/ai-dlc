package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	syncTestSettings = ".claude/settings.json"
	syncTestRoles    = ".claude/team-roles/"
	syncTestAgents   = ".claude/agents/"
	// One pinned role with a role file; the smallest project that renders a definition.
	syncTestOneRole = `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus","effort":"high"}}}`
)

// syncTestRecorded copies the made-up project the recorded definitions were rendered from into a World.
func syncTestRecorded(t *testing.T, w base.World) {
	t.Helper()
	in := filepath.Join("testdata", "sync_agents", "in")
	data, err := os.ReadFile(filepath.Join(in, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	syncTestPut(t, w, syncTestSettings, string(data))
	for from, to := range map[string]string{"claude-team-roles": ".claude/team-roles", "core-team-roles": "core/team-roles"} {
		files, err := filepath.Glob(filepath.Join(in, from, "*.md"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no role file under %s (%v)", from, err)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			syncTestPut(t, w, to+"/"+filepath.Base(f), string(data))
		}
	}
}

// Must-nots 4, 5, 6: every definition is, byte for byte, the one recorded for the same settings and role
// files. The recorded files hold two tokens where the text names files other checks reserve; the sha256 of
// each whole definition is pinned beside them.
func TestSyncAgentsRenderRecorded(t *testing.T) {
	syncTestWorlds(t, func(t *testing.T, w base.World, c *basetest.Control) {
		syncTestRecorded(t, w)
		res := SyncAgents(w, nil)
		syncTestWant(t, "write", res, 1, "", "sync-agents-model-key sync-agents-model-key sync-agents-undefined")

		sums := map[string]string{}
		pins, err := os.ReadFile(filepath.Join("testdata", "sync_agents", "sha256.txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range strings.Split(strings.TrimRight(string(pins), "\n"), "\n") {
			sum, role, ok := strings.Cut(l, "  ")
			if !ok {
				t.Fatalf("pin line %q", l)
			}
			sums[role] = sum
		}
		recorded, err := filepath.Glob(filepath.Join("testdata", "sync_agents", "out", "*.md.tok"))
		if err != nil || len(recorded) != 20 || len(sums) != 20 {
			t.Fatalf("recorded definitions: %d files, %d pins, want 20 of each (%v)", len(recorded), len(sums), err)
		}
		for _, f := range recorded {
			role := strings.TrimSuffix(filepath.Base(f), ".md.tok")
			tok, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.ReplaceAll(string(tok), "@@SYNC-AGENTS-PREFIX@@", SyncAgentsPrefix)
			if syncTestSum(want) != sums[role] {
				t.Fatalf("%s: the recorded text with its tokens put back is not the pinned bytes", role)
			}
			got := syncTestMust(t, w, syncTestAgents+role+".md")
			if got != want {
				t.Errorf("%s: rendered\n%s\nrecorded\n%s", role, got, want)
			}
		}
		written, err := os.ReadDir(filepath.Join(w.Root, ".claude", "agents"))
		if err != nil || len(written) != 20 {
			t.Errorf("%d definitions written, want the 20 recorded (%v)", len(written), err)
		}
		for _, name := range []string{"nomodel", "falsemodel", "notobject", "unresolved", "blankmodel", "Bad_Name"} {
			if syncTestExists(w, syncTestAgents+name+".md") {
				t.Errorf("%s has a definition and renders none", name)
			}
		}
		// What was left out is named, and so is the base file that embeds nothing.
		for _, want := range []string{"badeffort(extreme)", "omit-bad(yes)", "tools-bad(Skill,Agent)", "tools-list((array))", `"Bad_Name"`,
			".claude/team-roles/gone.md is missing or empty", ".claude/team-roles/ops.md is missing or empty"} {
			if !strings.Contains(c.Stderr(), want) {
				t.Errorf("stderr does not name %s:\n%s", want, c.Stderr())
			}
		}
		// The check on what was just written reports the two unresolved keys and nothing else.
		before := syncTestTree(t, w, ".claude")
		syncTestWant(t, "check", SyncAgents(w, []string{"--check"}), 1, "", "sync-agents-model-key sync-agents-model-key sync-agents-undefined")
		if syncTestTree(t, w, ".claude") != before {
			t.Error("the check changed a file")
		}
	})
}

// The prefix is the string the uninstaller looks for, pinned by its sha256 and length; --prefix prints it
// alone on one line (must-not 11).
func TestSyncAgentsPrefix(t *testing.T) {
	if len(SyncAgentsPrefix) != 50 || syncTestSum(SyncAgentsPrefix) != "215dec4c9896919a79466a523c1b2ae9eae679ba8b2850c0047a5ebb9b6263cc" {
		t.Fatalf("the prefix changed: %q", SyncAgentsPrefix)
	}
	if !strings.HasPrefix(SyncAgentsPrefix, "<!-- "+SyncAgentsMarker) {
		t.Fatalf("the prefix does not start with the marker")
	}
	w, c := basetest.World(t, basetest.Installed())
	syncTestWant(t, "--prefix", SyncAgents(w, []string{"--prefix"}), 0, "", "")
	if c.Stdout() != SyncAgentsPrefix+"\n" {
		t.Errorf("--prefix printed %q", c.Stdout())
	}
	for _, args := range [][]string{{"--prefix", "--check"}, {"--prefix", "--role", "dev"}, {"--prefix", "--prefix"}, {"--nope"},
		{"--check", "--check"}, {"--role"}, {"--role", "a", "--role", "b"}, {"--root", "."}, {"-h"}, {"dev"}} {
		if r := SyncAgents(w, args); r.Exit != 2 {
			t.Errorf("%v: exit %d, want 2", args, r.Exit)
		}
	}
	if syncTestExists(w, ".claude/agents") {
		t.Error("an argument that was refused made the directory")
	}
}

// The names other units read.
func TestSyncAgentsNames(t *testing.T) {
	if got := SyncRoleContractBegin("dev"); got != "<!-- ROLE-CONTRACT BEGIN .claude/team-roles/dev.md -->" {
		t.Errorf("begin: %q", got)
	}
	if SyncRoleContractEnd != "<!-- ROLE-CONTRACT END -->" {
		t.Errorf("end: %q", SyncRoleContractEnd)
	}
	if got := SyncRoleContractLine("dev"); got != "Your operating contract is `.claude/team-roles/dev.md`. Read it and follow it as your" {
		t.Errorf("line: %q", got)
	}
	out := string(syncAgentsRender(syncAgentsRole{Name: "dev", Model: "opus"}, syncAgentsFiles{Own: []byte("x\n"), HasOwn: true}))
	lines := strings.Split(out, "\n")
	for i, want := range map[int]string{0: "---", 6: SyncRoleContractLine("dev"), 8: SyncRoleContractBegin("dev"), 9: "x", 10: SyncRoleContractEnd} {
		if lines[i] != want {
			t.Errorf("line %d of a definition is %q, want %q", i+1, lines[i], want)
		}
	}
	if lines[5] != "<!-- AI/DLC GENERATED: rendered by scripts/ai-dlc/go/ai-dlc sync agents from .claude/settings.json aiDlcRoles.dev. Edit the settings entry, then run it again. -->" {
		t.Errorf("the marker line is %q", lines[5])
	}
}

// Must-nots 3 and 9: no settings and no aiDlcRoles are "nothing to do"; settings that cannot be read as
// settings stop the run; and none of them makes the directory or changes a file.
func TestSyncAgentsApplicable(t *testing.T) {
	stale := "---\nname: gone\n---\n" + SyncAgentsPrefix + " from x -->\n"
	for _, c := range []struct {
		label, settings string
		has             bool
		exit            int
		status          string
	}{
		{"no settings file", "", false, 0, "SKIP"},
		{"no aiDlcRoles", `{"aiDlcModels":{}}`, true, 0, "SKIP"},
		{"near miss: aiDlcRoles with no role", `{"aiDlcRoles":{}}`, true, 0, ""},
		{"not JSON", `{"aiDlcRoles":`, true, 2, ""},
		{"empty file", ``, true, 2, ""},
		{"two values", `{} {}`, true, 2, ""},
		{"not UTF-8", "{\"a\":\"\xff\"}", true, 2, ""},
		{"a list at the top", `[]`, true, 2, ""},
		{"null at the top", `null`, true, 2, ""},
		{"aiDlcRoles a list", `{"aiDlcRoles":[]}`, true, 2, ""},
		{"aiDlcRoles a string", `{"aiDlcRoles":"x"}`, true, 2, ""},
		{"aiDlcRoles null", `{"aiDlcRoles":null}`, true, 2, ""},
	} {
		for _, mode := range [][]string{nil, {"--check"}, {"--role", "dev"}, {"--check", "--role", "dev"}} {
			w, _ := basetest.World(t, basetest.Installed())
			if c.has {
				syncTestPut(t, w, syncTestSettings, c.settings)
			}
			before := syncTestTree(t, w, ".claude")
			res := SyncAgents(w, mode)
			wantExit := c.exit
			if c.label == "near miss: aiDlcRoles with no role" && len(mode) > 0 && mode[len(mode)-1] == "dev" {
				wantExit = 1 // the one role asked for has no definition
			}
			if res.Exit != wantExit || res.Status != c.status || (c.status == "SKIP" && res.Reason != "empty") {
				t.Errorf("%s %v: exit %d status %q reason %q, want exit %d status %q", c.label, mode, res.Exit, res.Status, res.Reason, wantExit, c.status)
			}
			if syncTestTree(t, w, ".claude") != before {
				t.Errorf("%s %v: a file or directory changed", c.label, mode)
			}
		}
		// With a generated definition already there: nothing unreadable removes it.
		if c.exit == 2 {
			w, _ := basetest.World(t, basetest.Installed())
			syncTestPut(t, w, syncTestSettings, c.settings)
			syncTestPut(t, w, syncTestAgents+"gone.md", stale)
			if res := SyncAgents(w, nil); res.Exit != 2 || syncTestMust(t, w, syncTestAgents+"gone.md") != stale {
				t.Errorf("%s: exit %d, or the generated definition was removed", c.label, res.Exit)
			}
		}
	}
	// A settings path that is there and is no plain file is not "no settings".
	w, _ := basetest.World(t, basetest.Installed())
	if err := os.MkdirAll(filepath.Join(w.Root, ".claude", "settings.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	syncTestWant(t, "settings is a directory", SyncAgents(w, []string{"--check"}), 2, "", "")
	w, _ = basetest.World(t, basetest.Installed())
	if err := os.Symlink("nowhere", filepath.Join(w.Root, ".claude", "settings.json")); err != nil {
		t.Fatal(err)
	}
	syncTestWant(t, "settings is a link to nothing", SyncAgents(w, []string{"--check"}), 2, "", "")
}

// Must-nots 1, 2, 8, 10: every cause the check names, each with the nearest case that stays quiet.
func TestSyncAgentsCheckCauses(t *testing.T) {
	type world struct {
		w base.World
		c *basetest.Control
	}
	fresh := func(t *testing.T, settings string) world {
		w, c := basetest.World(t, basetest.Installed())
		syncTestPut(t, w, syncTestSettings, settings)
		syncTestPut(t, w, syncTestRoles+"dev.md", "# dev\nline two\n")
		syncTestPut(t, w, syncTestRoles+"dev-escalated.md", "# esc\nRead `.claude/team-roles/dev.md` unless your task prompt opens with the line `base-contract-current: dev`\n")
		syncTestWant(t, "write", SyncAgents(w, nil), 0, "", "")
		syncTestWant(t, "check after write", SyncAgents(w, []string{"--check"}), 0, "", "")
		return world{w, c}
	}
	two := `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus","effort":"high"},"dev-escalated":{"model":"opus"}}}`
	def := syncTestAgents + "dev.md"
	esc := syncTestAgents + "dev-escalated.md"
	edit := func(t *testing.T, w base.World, rel, old, new string) {
		t.Helper()
		s := syncTestMust(t, w, rel)
		if !strings.Contains(s, old) {
			t.Fatalf("%s does not hold %q", rel, old)
		}
		syncTestPut(t, w, rel, strings.Replace(s, old, new, 1))
	}
	for _, c := range []struct {
		label string
		do    func(t *testing.T, w base.World)
		rules string
		role  string // the role whose --check --role answer must be 1; "" when no role's is
	}{
		{"current", func(t *testing.T, w base.World) {}, "", ""},
		{"definition missing", func(t *testing.T, w base.World) { os.Remove(filepath.Join(w.Root, def)) }, "sync-agents-missing", "dev"},
		{"a directory at the definition's name", func(t *testing.T, w base.World) {
			os.Remove(filepath.Join(w.Root, def))
			os.MkdirAll(filepath.Join(w.Root, def), 0o755)
		}, "sync-agents-missing", "dev"},
		{"hand-written file at the role's name", func(t *testing.T, w base.World) { syncTestPut(t, w, def, "my own agent\n") }, "sync-agents-not-generated", "dev"},
		{"a file that quotes the prefix inside a line", func(t *testing.T, w base.World) {
			syncTestPut(t, w, def, "mine; it quotes "+SyncAgentsPrefix+" from somewhere -->\n")
		}, "sync-agents-not-generated", "dev"},
		{"model line edited", func(t *testing.T, w base.World) { edit(t, w, def, "model: opus", "model: sonnet") }, "sync-agents-drifted", "dev"},
		{"effort line edited", func(t *testing.T, w base.World) { edit(t, w, def, "effort: high", "effort: low") }, "sync-agents-drifted", "dev"},
		{"effort line removed", func(t *testing.T, w base.World) { edit(t, w, def, "effort: high\n", "") }, "sync-agents-drifted", "dev"},
		{"settings entry changed", func(t *testing.T, w base.World) {
			edit(t, w, syncTestSettings, `"effort":"high"`, `"effort":"max"`)
		}, "sync-agents-drifted", "dev"},
		{"final line feed removed", func(t *testing.T, w base.World) {
			s := syncTestMust(t, w, def)
			syncTestPut(t, w, def, strings.TrimSuffix(s, "\n"))
		}, "sync-agents-drifted", "dev"},
		{"role file changed", func(t *testing.T, w base.World) {
			syncTestPut(t, w, syncTestRoles+"dev.md", "# dev\nline two, edited\n")
		}, "sync-agents-role-file sync-agents-role-file", "dev"}, // dev's own copy, and the base copy in dev-escalated
		{"near miss: role file loses only its final line feed", func(t *testing.T, w base.World) {
			syncTestPut(t, w, syncTestRoles+"dev.md", "# dev\nline two")
		}, "", ""},
		{"embedded copy edited by hand", func(t *testing.T, w base.World) { edit(t, w, def, "line two\n", "line 2\n") }, "sync-agents-role-file", "dev"},
		{"role file removed", func(t *testing.T, w base.World) {
			os.Remove(filepath.Join(w.Root, syncTestRoles+"dev.md"))
		}, "sync-agents-role-file sync-agents-role-file", "dev"},
		{"both a role file and a settings change", func(t *testing.T, w base.World) {
			syncTestPut(t, w, syncTestRoles+"dev.md", "# dev\nother\n")
			edit(t, w, def, "model: opus", "model: sonnet")
		}, "sync-agents-role-file sync-agents-drifted sync-agents-role-file", "dev"},
		{"base copy edited by hand", func(t *testing.T, w base.World) {
			s := syncTestMust(t, w, esc)
			i := strings.LastIndex(s, "line two\n")
			syncTestPut(t, w, esc, s[:i]+"line 2\n"+s[i+len("line two\n"):])
		}, "sync-agents-role-file", "dev-escalated"},
		{"the sentence leaves the escalated role's file", func(t *testing.T, w base.World) {
			syncTestPut(t, w, syncTestRoles+"dev-escalated.md", "# esc\nno sentence\n")
		}, "sync-agents-role-file", "dev-escalated"},
		{"a generated file for a role that left", func(t *testing.T, w base.World) {
			syncTestPut(t, w, syncTestAgents+"old.md", strings.ReplaceAll(syncTestMust(t, w, def), "dev", "old"))
		}, "sync-agents-departed", ""},
		{"near miss: a hand-written file for a role that left", func(t *testing.T, w base.World) {
			syncTestPut(t, w, syncTestAgents+"mine.md", "mine; it quotes "+SyncAgentsPrefix+" inside a line\n")
		}, "", ""},
		{"near miss: a generated file that is not .md, and a hidden one", func(t *testing.T, w base.World) {
			syncTestPut(t, w, syncTestAgents+"old.txt", syncTestMust(t, w, def))
			syncTestPut(t, w, syncTestAgents+".old.md", syncTestMust(t, w, def))
		}, "", ""},
		{"a generated file for a declared role with no model", func(t *testing.T, w base.World) {
			edit(t, w, syncTestSettings, `"dev-escalated":{"model":"opus"}`, `"dev-escalated":{}`)
		}, "sync-agents-undefined", "dev-escalated"},
		{"a model key that resolves nowhere", func(t *testing.T, w base.World) {
			edit(t, w, syncTestSettings, `"dev-escalated":{"model":"opus"}`, `"dev-escalated":{"model":"nope"}`)
		}, "sync-agents-model-key sync-agents-undefined", "dev-escalated"},
	} {
		t.Run(c.label, func(t *testing.T) {
			x := fresh(t, two)
			c.do(t, x.w)
			before := syncTestTree(t, x.w, ".claude")
			res := SyncAgents(x.w, []string{"--check"})
			exit := 0
			if c.rules != "" {
				exit = 1
			}
			syncTestWant(t, "check", res, exit, "", c.rules)
			for _, f := range res.Findings {
				if f.Path == "" || f.Text == "" {
					t.Errorf("a finding with no path or no text: %+v", f)
				}
			}
			for _, role := range []string{"dev", "dev-escalated"} {
				r := SyncAgents(x.w, []string{"--check", "--role", role})
				want := 0
				if role == c.role {
					want = 1
				}
				// A change to dev's role file also changes the base copy dev-escalated embeds.
				if role == "dev-escalated" && (c.label == "role file changed" || c.label == "role file removed" || c.label == "both a role file and a settings change") {
					want = 1
				}
				if r.Exit != want || r.Status != "" {
					t.Errorf("--check --role %s: exit %d status %q, want %d (%v)", role, r.Exit, r.Status, want, r.Findings)
				}
			}
			if syncTestTree(t, x.w, ".claude") != before {
				t.Error("a check changed a file")
			}
			// A render clears every cause a render can clear: the check after it is clean, unless a model
			// key resolves nowhere.
			rendered := SyncAgents(x.w, nil)
			after := SyncAgents(x.w, []string{"--check"})
			if c.label == "a model key that resolves nowhere" {
				syncTestWant(t, "check after render", after, 1, "", "sync-agents-model-key")
			} else if c.label == "a directory at the definition's name" {
				// Nothing is written over or into a directory, and no other definition is written.
				syncTestWant(t, "render", rendered, 2, "", "")
				syncTestWant(t, "check after render", after, 1, "", "sync-agents-missing")
				if syncTestTree(t, x.w, ".claude") != before {
					t.Error("a render that was refused changed a file")
				}
			} else {
				syncTestWant(t, "check after render", after, 0, "", "")
			}
		})
	}
}

// Must-not 2: --check --role for a role that has no current definition never answers 0.
func TestSyncAgentsRoleNoDefinition(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus"},"persona":{"effort":"high"},"lost":{"model":"nope"}}}`)
	syncTestWant(t, "write", SyncAgents(w, nil), 1, "", "sync-agents-model-key")
	for role, rules := range map[string]string{
		"dev":     "",
		"absent":  "sync-agents-undefined",
		"persona": "sync-agents-undefined",
		"lost":    "sync-agents-model-key sync-agents-undefined",
	} {
		exit := 1
		if rules == "" {
			exit = 0
		}
		syncTestWant(t, "--check --role "+role, SyncAgents(w, []string{"--check", "--role", role}), exit, "", rules)
		syncTestWant(t, "--role "+role, SyncAgents(w, []string{"--role", role}), exit, "", rules)
	}
	for _, bad := range []string{"../x", "Dev", "dev_x", "-dev", "", "dév", "ｄev", "dev.md"} {
		if r := SyncAgents(w, []string{"--check", "--role", bad}); r.Exit != 2 {
			t.Errorf("--role %q: exit %d, want 2", bad, r.Exit)
		}
	}
}

// Must-not 8: a write removes generated definitions of roles that render none, and nothing that is not
// ours; --role removes nothing.
func TestSyncAgentsWriteRemoves(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus"},"persona":{}}}`)
	gen := "---\n---\n" + SyncAgentsPrefix + " from elsewhere -->\n"
	mine := "mine: " + SyncAgentsPrefix + " quoted\n"
	syncTestPut(t, w, syncTestAgents+"old.md", gen)
	syncTestPut(t, w, syncTestAgents+"persona.md", gen)
	syncTestPut(t, w, syncTestAgents+"mine.md", mine)
	syncTestPut(t, w, syncTestAgents+"dev.md", mine)
	syncTestPut(t, w, syncTestAgents+"notes.txt", gen)

	syncTestWant(t, "--role dev", SyncAgents(w, []string{"--role", "dev"}), 0, "", "")
	for _, kept := range []string{"old.md", "persona.md", "mine.md", "notes.txt"} {
		if !syncTestExists(w, syncTestAgents+kept) {
			t.Errorf("--role removed %s", kept)
		}
	}
	if !strings.Contains(c.Stdout(), "overwrote file(s) at a pinned role's name that were not generated definitions: dev") {
		t.Errorf("the overwritten file is not named:\n%s", c.Stdout())
	}
	syncTestWant(t, "check before the write", SyncAgents(w, []string{"--check"}), 1, "", "sync-agents-departed sync-agents-undefined")
	syncTestWant(t, "write", SyncAgents(w, nil), 0, "", "")
	for name, want := range map[string]bool{"old.md": false, "persona.md": false, "mine.md": true, "notes.txt": true, "dev.md": true} {
		if syncTestExists(w, syncTestAgents+name) != want {
			t.Errorf("%s: there is %v, want %v", name, !want, want)
		}
	}
	if syncTestMust(t, w, syncTestAgents+"mine.md") != mine {
		t.Error("a file that is not ours was changed")
	}
	syncTestWant(t, "check after the write", SyncAgents(w, []string{"--check"}), 0, "", "")
}

// A file of the project's own at a pinned role's name is copied before it is written over, beside earlier copies and
// never over one; a definition with our marker is not copied, and neither is a file no role is written over.
func TestSyncAgentsKeepsOwn(t *testing.T) {
	const kept = ".claude/agents-replaced/"
	three := `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus"},"pm":{"model":"opus"},"qa":{"model":"opus"}}}`
	w, c := basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, three)
	syncTestPut(t, w, syncTestAgents+"pm.md", "---\n---\n"+SyncAgentsPrefix+" from elsewhere -->\nedited\n")
	syncTestPut(t, w, syncTestAgents+"mine.md", "no role\n")
	syncTestPut(t, w, syncTestAgents+"dev.md", "first \xff\x00 text")
	syncTestChmod(t, w, syncTestAgents+"dev.md", 0o600)
	syncTestPut(t, w, "shared/qa.md", "behind a link\n")
	syncTestLink(t, w, "../../shared/qa.md", syncTestAgents+"qa.md")

	before := syncTestTree(t, w, "")
	syncTestWant(t, "check", SyncAgents(w, []string{"--check"}), 1, "", "sync-agents-not-generated sync-agents-drifted sync-agents-not-generated")
	if syncTestTree(t, w, "") != before {
		t.Error("a check wrote something")
	}
	syncTestWant(t, "write", SyncAgents(w, nil), 0, "", "")
	for _, line := range []string{"kept your own .claude/agents/dev.md as .claude/agents-replaced/dev.md\n", "kept your own .claude/agents/qa.md as .claude/agents-replaced/qa.md\n"} {
		if !strings.Contains(c.Stdout(), line) {
			t.Errorf("no %q in\n%s", line, c.Stdout())
		}
	}
	// Two more runs, one after the other, with the same text again and with another.
	for _, text := range []string{"first \xff\x00 text", "second"} {
		syncTestPut(t, w, syncTestAgents+"dev.md", text)
		syncTestWant(t, "write "+text, SyncAgents(w, []string{"--role", "dev"}), 0, "", "")
	}
	syncTestWant(t, "check after", SyncAgents(w, []string{"--check"}), 0, "", "")
	for name, want := range map[string]string{"dev.md": "first \xff\x00 text", "dev.2.md": "first \xff\x00 text", "dev.3.md": "second", "qa.md": "behind a link\n", ".gitignore": "*\n"} {
		if got := syncTestMust(t, w, kept+name); got != want {
			t.Errorf("%s holds %q, want %q", name, got, want)
		}
	}
	if m := syncTestMode(t, w, kept+"dev.md"); m != 0o600 {
		t.Errorf("the copy's mode is %o", m)
	}
	for _, name := range []string{"pm.md", "mine.md", "dev.4.md"} {
		if syncTestExists(w, kept+name) {
			t.Errorf("%s was copied", name)
		}
	}

	// A copy that cannot be made stops the run with every file as it was, the missing definition too.
	w, c = basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, three)
	syncTestPut(t, w, syncTestAgents+"qa.md", "own\n")
	syncTestPut(t, w, ".claude/agents-replaced", "a file\n")
	before = syncTestTree(t, w, "")
	syncTestWant(t, "no place for the copy", SyncAgents(w, nil), 2, "", "")
	if after := syncTestTree(t, w, ""); after != before {
		t.Errorf("the refused run changed the tree:\n%s", after)
	}
	if !strings.Contains(c.Stderr(), "agents-replaced") {
		t.Errorf("the refusal does not name the place:\n%s", c.Stderr())
	}

	// A run that cannot take the lock refuses with the file as it was. Here this process holds it, so nothing waits.
	w, c = basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, three)
	syncTestPut(t, w, syncTestAgents+"dev.md", "own\n")
	syncTestPut(t, w, kept+"dev.md", "earlier\n")
	unlock, err := w.Lock(base.LockSpec{Dir: syncTestPath(w, syncAgentsKeptLock)})
	if err != nil {
		t.Fatal(err)
	}
	syncTestWant(t, "another run holds the lock", SyncAgents(w, nil), 2, "", "")
	if got := syncTestMust(t, w, syncTestAgents+"dev.md"); got != "own\n" || syncTestExists(w, kept+"dev.2.md") || !strings.Contains(c.Stderr(), syncAgentsKeptLock) {
		t.Errorf("under another run's lock dev.md reads %q:\n%s", got, c.Stderr())
	}
	unlock()
	syncTestWant(t, "after the other run", SyncAgents(w, nil), 0, "", "")
	if got := syncTestMust(t, w, kept+"dev.2.md"); got != "own\n" || syncTestMust(t, w, kept+"dev.md") != "earlier\n" || syncTestExists(w, syncAgentsKeptLock) {
		t.Errorf("the copy reads %q, or the earlier one changed, or the lock is left", got)
	}
}

// Must-nots 7 and 9: a name that is no role name never becomes a file; a write with nothing to render and
// a check never make the directory.
func TestSyncAgentsNamesAndDirectory(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"../x":{"model":"opus"},"Dev":{"model":"opus"},"a/b":{"model":"opus"},"":{"model":"opus"},"ｄev":{"model":"opus"},"d\u00e9v":{"model":"opus"},"Persona":{},"Quiet":{"model":null},"persona":{}}}`)
	before := syncTestTree(t, w, "")
	syncTestWant(t, "write", SyncAgents(w, nil), 1, "", "sync-agents-undefined sync-agents-undefined sync-agents-undefined sync-agents-undefined sync-agents-undefined sync-agents-undefined")
	// A key that pins a model under a name no role can have (an upper-case letter, a letter outside ASCII, a
	// separator) is a finding of the check; one that pins none is only named.
	syncTestWant(t, "check", SyncAgents(w, []string{"--check"}), 1, "", "sync-agents-undefined sync-agents-undefined sync-agents-undefined sync-agents-undefined sync-agents-undefined sync-agents-undefined")
	if syncTestTree(t, w, "") != before {
		t.Errorf("a file or directory was made:\n%s", syncTestTree(t, w, ""))
	}
	for _, name := range []string{`"../x"`, `"Dev"`, `"a/b"`, `""`, `"ｄev"`} {
		if !strings.Contains(c.Stderr(), name) {
			t.Errorf("stderr does not name %s:\n%s", name, c.Stderr())
		}
	}
	// The nearest good name is written.
	syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"x":{"model":"opus"}}}`)
	if r := SyncAgents(w, []string{"--check"}); r.Exit != 1 || syncTestExists(w, ".claude/agents") {
		t.Errorf("check: exit %d, or it made the directory", r.Exit)
	}
	syncTestWant(t, "write", SyncAgents(w, nil), 0, "", "")
	if !syncTestExists(w, syncTestAgents+"x.md") {
		t.Error("x.md was not written")
	}
}

// Must-not 6, on the settings reader: what a value must be to reach the frontmatter.
func TestSyncAgentsPlanValues(t *testing.T) {
	plan := func(entry string) (syncAgentsPlan, syncAgentsRole) {
		p, err := syncAgentsPlanOf([]byte(`{"aiDlcModels":{"opus":"m","7":"n","true":"b","nul":"\u0000","nl":"\n","zero":0,"obj":{},"f":false,"opus\n":"m","op\tus":"m","del\u007f":"m","7.0":"m","-0":"m"},"aiDlcRoles":{"r":` + entry + `}}`))
		if err != nil {
			t.Fatalf("%s: %v", entry, err)
		}
		return p, p.Roles[0]
	}
	for _, c := range []struct {
		entry                     string
		model, effort, tools, why string
		omit                      bool
		badEffort, badOmit, badDT int
		unresolved                int
	}{
		{entry: `{"model":"opus"}`, model: "opus"},
		{entry: `{"model":7}`, model: "7"},
		{entry: `{"model":true}`, model: "true"},
		{entry: `{"model":"zero"}`, model: "zero"},
		{entry: `{"model":"obj"}`, model: "obj"},
		{entry: `{"model":false}`, why: "no model"},
		{entry: `{"model":null}`, why: "no model"},
		{entry: `{"model":""}`, why: "no model"},
		{entry: `{}`, why: "no model"},
		{entry: `"text"`, why: "no model"},
		{entry: `null`, why: "no model"},
		{entry: `[]`, why: "no model"},
		{entry: `{"model":"nope"}`, why: "model key nope does not resolve", unresolved: 1},
		{entry: `{"model":"nul"}`, why: "model key nul does not resolve", unresolved: 1},
		{entry: `{"model":"nl"}`, why: "model key nl does not resolve", unresolved: 1},
		{entry: `{"model":"f"}`, why: "model key f does not resolve", unresolved: 1},
		{entry: `{"model":7.0}`, why: "model key 7.0 does not resolve", unresolved: 1},
		{entry: `{"model":-0}`, why: "model key -0 does not resolve", unresolved: 1},
		{entry: `{"model":"opus\n"}`, why: "model key opus\n does not resolve", unresolved: 1},
		{entry: `{"model":"op\tus"}`, why: "model key op\tus does not resolve", unresolved: 1},
		{entry: `{"model":"del\u007f"}`, why: "model key del\u007f does not resolve", unresolved: 1},
		{entry: `{"model":["opus"]}`, why: "model key (array) does not resolve", unresolved: 1},
		{entry: `{"model":"opus","effort":"max"}`, model: "opus", effort: "max"},
		{entry: `{"model":"opus","effort":""}`, model: "opus"},
		{entry: `{"model":"opus","effort":null}`, model: "opus"},
		{entry: `{"model":"opus","effort":false}`, model: "opus"},
		{entry: `{"model":"opus","effort":"Max"}`, model: "opus", badEffort: 1},
		{entry: `{"model":"opus","effort":"max\n"}`, model: "opus", badEffort: 1},
		{entry: `{"model":"opus","effort":" max"}`, model: "opus", badEffort: 1},
		{entry: `{"model":"opus","effort":"ｍax"}`, model: "opus", badEffort: 1},
		{entry: `{"model":"opus","effort":3}`, model: "opus", badEffort: 1},
		{entry: `{"model":"opus","effort":true}`, model: "opus", badEffort: 1},
		{entry: `{"model":"opus","omitClaudeMd":true}`, model: "opus", omit: true},
		{entry: `{"model":"opus","omitClaudeMd":"true"}`, model: "opus", omit: true},
		{entry: `{"model":"opus","omitClaudeMd":false}`, model: "opus"},
		{entry: `{"model":"opus","omitClaudeMd":"false"}`, model: "opus"},
		{entry: `{"model":"opus","omitClaudeMd":null}`, model: "opus"},
		{entry: `{"model":"opus","omitClaudeMd":""}`, model: "opus"},
		{entry: `{"model":"opus","omitClaudeMd":"True"}`, model: "opus", badOmit: 1},
		{entry: `{"model":"opus","omitClaudeMd":"true\n"}`, model: "opus", badOmit: 1},
		{entry: `{"model":"opus","omitClaudeMd":1}`, model: "opus", badOmit: 1},
		{entry: `{"model":"opus","omitClaudeMd":"yes"}`, model: "opus", badOmit: 1},
		{entry: `{"model":"opus","disallowedTools":"Skill"}`, model: "opus", tools: "Skill"},
		{entry: `{"model":"opus","disallowedTools":"Skill, Agent, mcp__a_*-b9"}`, model: "opus", tools: "Skill, Agent, mcp__a_*-b9"},
		{entry: `{"model":"opus","disallowedTools":""}`, model: "opus"},
		{entry: `{"model":"opus","disallowedTools":null}`, model: "opus"},
		{entry: `{"model":"opus","disallowedTools":"Skill,Agent"}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":"Skill,  Agent"}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":"Skill, "}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":"9Skill"}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":"Skill\n"}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":"Skíll"}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":"Skill,\u00a0Agent"}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":"Skill,\tAgent"}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":true}`, model: "opus", badDT: 1},
		{entry: `{"model":"opus","disallowedTools":["Skill"]}`, model: "opus", badDT: 1},
	} {
		p, r := plan(c.entry)
		if r.Model != c.model || r.Effort != c.effort || r.Tools != c.tools || r.Omit != c.omit || r.Why != c.why ||
			len(p.BadEffort) != c.badEffort || len(p.BadOmit) != c.badOmit || len(p.BadTools) != c.badDT || len(p.Unresolved) != c.unresolved {
			t.Errorf("%s: %+v (bad effort %v omit %v tools %v, unresolved %v)", c.entry, r, p.BadEffort, p.BadOmit, p.BadTools, p.Unresolved)
		}
	}
	// A key given twice: the last one counts, and the role is listed once.
	p, err := syncAgentsPlanOf([]byte(`{"aiDlcModels":{"a":"x"},"aiDlcRoles":{"r":{"model":"nope"},"r":{"model":"a","model":"a"}}}`))
	if err != nil || len(p.Roles) != 1 || p.Roles[0].Model != "a" {
		t.Errorf("a key given twice: %+v, %v", p.Roles, err)
	}
}

// The lines a definition embeds and is compared by, and who is a generated file.
func TestSyncAgentsLinesAndMarker(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"a\nb\n", []string{"a", "b"}},
		{"a\nb", []string{"a", "b"}},
		{"\n", []string{""}},
		{"a\n\n", []string{"a", ""}},
		{"a\x00b\nc\x00", []string{"a", "c"}},
		{"a\n\x00tail", []string{"a"}},
		{"a\r\nb\r\n", []string{"a\r", "b\r"}},
	} {
		got := syncAgentsLines([]byte(c.in))
		if !syncAgentsSame(got, c.want) {
			t.Errorf("%q: %q, want %q", c.in, got, c.want)
		}
	}
	for text, want := range map[string]bool{
		SyncAgentsPrefix + " from x -->\n": true,
		"<!-- AI/DLC GENERATED: rendered by scripts/ai-dlc/render-agent-definitions" + ".sh from .claude/settings.json aiDlcRoles.dev. Edit the settings entry, then re-render. -->\n": true,
		"---\n---\n" + SyncAgentsPrefix + "\n":                                true,
		"x " + SyncAgentsPrefix + "\n":                                        false,
		" " + SyncAgentsPrefix + "\n":                                         false,
		"<!-- " + SyncAgentsMarker + " rendered by me\n":                      false,
		strings.Replace(SyncAgentsPrefix, "GENERATED", "generated", 1) + "\n": false,
		"": false,
	} {
		if got := SyncAgentsGenerated([]byte(text)); got != want {
			t.Errorf("%q: generated %v, want %v", text, got, want)
		}
	}
	for text, want := range map[string]bool{
		SyncAgentsPrefix + " from x -->\n":                            true,
		"---\n<!-- " + SyncAgentsMarker + " by a later program -->\n": true,
		"<!-- " + SyncAgentsMarker:                                    true,
		"---\r\n<!-- " + SyncAgentsMarker + " x -->\r\n":              true,
		"a\x00\n<!-- " + SyncAgentsMarker + "\n":                      true,
		"\x00<!-- " + SyncAgentsMarker + "\n":                         false,
		"\ufeff<!-- " + SyncAgentsMarker + "\n":                       false,
		"x <!-- " + SyncAgentsMarker + " by a later program -->\n":    false,
		" <!-- " + SyncAgentsMarker + "\n":                            false,
		SyncAgentsMarker + "\n":                                       false,
		"":                                                            false,
	} {
		if got := SyncAgentsMarked([]byte(text)); got != want {
			t.Errorf("%q: marked %v, want %v", text, got, want)
		}
	}
	for role, want := range map[string]string{"dev-escalated": "dev", "dev": "", "-escalated": "", "a-b-escalated": "a-b"} {
		own := []byte("x\nRead `.claude/team-roles/" + strings.TrimSuffix(role, "-escalated") + ".md` unless your task prompt opens with the line `base-contract-current: " + strings.TrimSuffix(role, "-escalated") + "` and more\n")
		if got := syncAgentsBaseRole(role, own, true); got != want {
			t.Errorf("base of %s: %q, want %q", role, got, want)
		}
		if got := syncAgentsBaseRole(role, own, false); got != "" {
			t.Errorf("base of %s with no role file: %q", role, got)
		}
	}
	if got := syncAgentsBaseRole("dev-escalated", []byte(" Read `.claude/team-roles/dev.md` unless your task prompt opens with the line `base-contract-current: dev`\n"), true); got != "" {
		t.Errorf("a sentence that does not start its line was taken: %q", got)
	}
}

// A write leaves a definition that is already what it renders alone, and when one definition cannot be
// written, none is.
func TestSyncAgentsWriteOnlyWhatChanged(t *testing.T) {
	w, c := basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus"},"qa":{"model":"opus"}}}`)
	syncTestWant(t, "write", SyncAgents(w, nil), 0, "", "")
	dev := filepath.Join(w.Root, ".claude", "agents", "dev.md")
	qa := filepath.Join(w.Root, ".claude", "agents", "qa.md")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	for _, p := range []string{dev, qa} {
		if err := os.Chtimes(p, old, old); err != nil {
			t.Fatal(err)
		}
	}
	syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus"},"qa":{"model":"opus","effort":"low"}}}`)
	syncTestWant(t, "second write", SyncAgents(w, nil), 0, "", "")
	if !syncTestTime(t, dev).Equal(old) {
		t.Error("a definition that was current was written again")
	}
	if syncTestTime(t, qa).Equal(old) {
		t.Error("the definition whose settings entry changed was not written")
	}
	if !strings.Contains(c.Stdout(), "1 definition(s) written, 1 already current") {
		t.Errorf("the counts:\n%s", c.Stdout())
	}

	// A directory stands at the name of the role written last: the first role's missing definition is not
	// written either.
	if err := os.Remove(dev); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(qa); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(qa, 0o755); err != nil {
		t.Fatal(err)
	}
	syncTestWant(t, "write with a directory at a name", SyncAgents(w, nil), 2, "", "")
	if _, err := os.Lstat(dev); err == nil {
		t.Error("another definition was written by a run that refused")
	}
	if !strings.Contains(c.Stderr(), ".claude/agents/qa.md") {
		t.Errorf("the refusal does not name the path:\n%s", c.Stderr())
	}
}

// Must-not 3: settings holding half of a character pair cannot be read as settings; nothing is written.
func TestSyncAgentsHalfPair(t *testing.T) {
	for note, exit := range map[string]int{`\ud800`: 2, `\ud83d\ude00`: 0} {
		w, _ := basetest.World(t, basetest.Installed())
		syncTestPut(t, w, syncTestSettings, strings.Replace(syncTestOneRole, "{", `{"note":"`+note+`",`, 1))
		before := syncTestTree(t, w, "")
		res := SyncAgents(w, nil)
		syncTestWant(t, note, res, exit, "", "")
		if wrote := syncTestTree(t, w, "") != before; wrote != (exit == 0) {
			t.Errorf("%s: something was written is %v", note, wrote)
		}
		syncTestWant(t, note+", check", SyncAgents(w, []string{"--check"}), exit, "", "")
	}
}

// Must-not 8: where the volume takes two letter cases as one name, a rendered role's own definition listed
// under another spelling is that role's: it is rewritten, not removed as another role's.
func TestSyncAgentsOtherCaseFile(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, syncTestOneRole)
	syncTestPut(t, w, syncTestAgents+"DEV.md", "---\n---\n"+SyncAgentsPrefix+" from elsewhere -->\n")
	if _, err := os.Stat(syncTestPath(w, syncTestAgents+"dev.md")); err != nil {
		t.Skipf("the test's volume is case-sensitive: DEV.md is not found as dev.md (%v)", err)
	}
	syncTestWant(t, "check before", SyncAgents(w, []string{"--check"}), 1, "", "sync-agents-drifted")
	syncTestWant(t, "write", SyncAgents(w, nil), 0, "", "")
	syncTestWant(t, "check after", SyncAgents(w, []string{"--check"}), 0, "", "")
	files, err := os.ReadDir(syncTestPath(w, ".claude/agents"))
	if err != nil || len(files) != 1 {
		t.Errorf("%d files remain, want 1 (%v)", len(files), err)
	}
}

// A definition that is a link is written where it leads and stays a link; one that leads into a directory
// that is not there stops the run before any definition is written.
func TestSyncAgentsLinkedDefinition(t *testing.T) {
	two := `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus"},"qa":{"model":"opus"}}}`
	w, c := basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, two)
	syncTestLink(t, w, "../../nowhere/qa.md", syncTestAgents+"qa.md")
	before := syncTestTree(t, w, "")
	syncTestWant(t, "a link into a missing directory", SyncAgents(w, nil), 2, "", "")
	if after := syncTestTree(t, w, ""); after != before {
		t.Errorf("the refused run changed the tree:\n%s", after)
	}
	if !strings.Contains(c.Stderr(), ".claude/agents/qa.md") {
		t.Errorf("the refusal does not name the path:\n%s", c.Stderr())
	}

	w, _ = basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, two)
	syncTestPut(t, w, "shared/qa.md", "not yet rendered\n")
	syncTestLink(t, w, "../../shared/qa.md", syncTestAgents+"qa.md")
	syncTestWant(t, "a link to a file", SyncAgents(w, nil), 0, "", "")
	if !syncTestIsLink(w, syncTestAgents+"qa.md") {
		t.Error("the link was replaced")
	}
	if got := syncTestMust(t, w, "shared/qa.md"); !strings.Contains(got, "\nname: qa\n") {
		t.Errorf("through the link: %q", got)
	}
	syncTestWant(t, "check after", SyncAgents(w, []string{"--check"}), 0, "", "")
}

// A role file or a definition that is there and cannot be read is never "not there".
func TestSyncAgentsUnreadable(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("run as root: a mode of 0 keeps nothing from being read")
	}
	for _, c := range []struct{ label, locked string }{
		{"the role's own file", syncTestRoles + "dev-escalated.md"},
		{"the base role's file", syncTestRoles + "dev.md"},
		{"the directory of role files", ".claude/team-roles"},
		{"an existing definition", syncTestAgents + "dev-escalated.md"},
	} {
		w, stderr := basetest.World(t, basetest.Installed())
		syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"aa":{"model":"opus"},"dev-escalated":{"model":"opus"}}}`)
		syncTestPut(t, w, syncTestRoles+"dev.md", "# dev\n")
		syncTestPut(t, w, syncTestRoles+"dev-escalated.md", "# esc\nRead `.claude/team-roles/dev.md` unless your task prompt opens with the line `base-contract-current: dev`\n")
		syncTestWant(t, c.label+": write", SyncAgents(w, nil), 0, "", "")
		if err := os.Remove(syncTestPath(w, syncTestAgents+"aa.md")); err != nil { // a definition a write would make
			t.Fatal(err)
		}
		syncTestChmod(t, w, c.locked, 0)
		before := syncTestTree(t, w, ".claude/agents")
		for _, args := range [][]string{nil, {"--check"}} {
			syncTestWant(t, c.label+" cannot be read", SyncAgents(w, args), 2, "", "")
		}
		if syncTestTree(t, w, ".claude/agents") != before {
			t.Errorf("%s cannot be read: a definition changed", c.label)
		}
		if !strings.Contains(stderr.Stderr(), "permission denied") {
			t.Errorf("%s: the refusal does not say why:\n%s", c.label, stderr.Stderr())
		}
	}
}

// Must-not 10: a number names a model by its digits up to 15 of them; a longer one names none, whatever
// aiDlcModels holds.
func TestSyncAgentsNumberKey(t *testing.T) {
	for num, why := range map[string]string{
		"123456789012345":  "",
		"1234567890123456": "model key 1234567890123456 does not resolve",
	} {
		p, err := syncAgentsPlanOf([]byte(`{"aiDlcModels":{"` + num + `":"m"},"aiDlcRoles":{"r":{"model":` + num + `}}}`))
		if err != nil {
			t.Fatal(err)
		}
		if r := p.Roles[0]; r.Why != why || (why == "") != (r.Model == num) {
			t.Errorf("%s: %+v, want why %q", num, r, why)
		}
	}
}

// Under --role only that role's left-out values are named.
func TestSyncAgentsRoleNotes(t *testing.T) {
	for _, mode := range [][]string{{"--role", "dev"}, {"--check", "--role", "dev"}, nil} {
		w, c := basetest.World(t, basetest.Installed())
		syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{`+
			`"dev":{"model":"opus","effort":"e-dev","omitClaudeMd":"o-dev","disallowedTools":"t,dev"},`+
			`"dev-two":{"model":"opus","effort":"e-two","omitClaudeMd":"o-two","disallowedTools":"t,two"}}}`)
		SyncAgents(w, mode)
		for _, own := range []string{"dev(e-dev)", "dev(o-dev)", "dev(t,dev)"} {
			if !strings.Contains(c.Stderr(), own) {
				t.Errorf("%v: stderr does not name %s:\n%s", mode, own, c.Stderr())
			}
		}
		for _, other := range []string{"dev-two(e-two)", "dev-two(o-two)", "dev-two(t,two)"} {
			if strings.Contains(c.Stderr(), other) != (mode == nil) {
				t.Errorf("%v: stderr names %s is %v:\n%s", mode, other, mode != nil, c.Stderr())
			}
		}
	}
}

// Must-not 8: a generated definition under a name that is no pinned role's, which is a link to a pinned
// role's own definition, is a departed role's file like any other: the check names it and a write removes it.
func TestSyncAgentsLeftoverLink(t *testing.T) {
	for _, hard := range []bool{false, true} {
		w, _ := basetest.World(t, basetest.Installed())
		syncTestPut(t, w, syncTestSettings, syncTestOneRole)
		syncTestWant(t, "first write", SyncAgents(w, nil), 0, "", "")
		dev, old := syncTestPath(w, syncTestAgents+"dev.md"), syncTestPath(w, syncTestAgents+"old.md")
		var err error
		if hard {
			err = os.Link(dev, old)
		} else {
			err = os.Symlink("dev.md", old)
		}
		if err != nil {
			t.Fatal(err)
		}
		want := syncTestMust(t, w, syncTestAgents+"dev.md")
		syncTestWant(t, "check", SyncAgents(w, []string{"--check"}), 1, "", "sync-agents-departed")
		syncTestWant(t, "write", SyncAgents(w, nil), 0, "", "")
		if _, err := os.Lstat(old); err == nil {
			t.Errorf("hard link %v: the leftover name is still there", hard)
		}
		if syncTestMust(t, w, syncTestAgents+"dev.md") != want {
			t.Errorf("hard link %v: the role's own definition changed", hard)
		}
		syncTestWant(t, "check after", SyncAgents(w, []string{"--check"}), 0, "", "")
	}
}

// syncTestBothNames is a file system whose listing of the definitions holds a role's file under two letter
// cases, as a volume that keeps them apart would list a link beside the file it leads to.
type syncTestBothNames struct {
	base.FS
	also string
}

func (f syncTestBothNames) ReadDir(p string) ([]string, error) {
	names, err := f.FS.ReadDir(p)
	if err == nil && strings.HasSuffix(p, "/agents") {
		names = append([]string{f.also}, names...)
	}
	return names, err
}

func (f syncTestBothNames) SameFile(a, b string) (bool, error) { return true, nil }

// Must-not 8: with the role's exact file listed, a second name for it in another letter case is not the
// role's own definition under another spelling: it is a departed role's file, and the check names it.
func TestSyncAgentsOtherCaseBesideExact(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	syncTestPut(t, w, syncTestSettings, syncTestOneRole)
	syncTestWant(t, "first write", SyncAgents(w, nil), 0, "", "")
	syncTestWant(t, "check, one name", SyncAgents(w, []string{"--check"}), 0, "", "")
	if _, err := os.Stat(syncTestPath(w, syncTestAgents+"DEV.md")); err != nil {
		t.Skipf("the test's volume is case-sensitive, so DEV.md cannot be read as dev.md here (%v)", err)
	}
	w.FS = syncTestBothNames{w.FS, "DEV.md"}
	syncTestWant(t, "check, both names listed", SyncAgents(w, []string{"--check"}), 1, "", "sync-agents-departed")
}

// A definition that differs from today's render in its marker line alone, as an older release wrote that line, is
// current. Every other difference is still found, and a render rewrites the old line without keeping a copy.
func TestSyncAgentsOlderMarkerLine(t *testing.T) {
	const dev, qa = syncTestAgents + "dev.md", syncTestAgents + "qa.md"
	edit := func(t *testing.T, w base.World, rel, old, new string) {
		t.Helper()
		s := syncTestMust(t, w, rel)
		if strings.Count(s, old) != 1 {
			t.Fatalf("%s holds %q %d times, want once", rel, old, strings.Count(s, old))
		}
		syncTestPut(t, w, rel, strings.Replace(s, old, new, 1))
	}
	old := func(role string) string {
		return "<!-- AI/DLC GENERATED: rendered by scripts/ai-dlc/render-agent-definitions" + ".sh from .claude/settings.json aiDlcRoles." + role + ". Edit the settings entry, then re-render. -->"
	}
	fresh := func(t *testing.T) (base.World, *basetest.Control) {
		w, c := basetest.World(t, basetest.Installed())
		syncTestPut(t, w, syncTestSettings, `{"aiDlcModels":{"opus":"m"},"aiDlcRoles":{"dev":{"model":"opus"},"qa":{"model":"opus"}}}`)
		syncTestPut(t, w, syncTestRoles+"dev.md", "# dev\nbuilds\n")
		syncTestPut(t, w, syncTestRoles+"qa.md", "# qa\ntests\n")
		syncTestWant(t, "write", SyncAgents(w, nil), 0, "", "")
		for role, rel := range map[string]string{"dev": dev, "qa": qa} {
			lines := strings.Split(syncTestMust(t, w, rel), "\n")
			n := 0
			for i, l := range lines {
				if strings.HasPrefix(l, "<!-- AI/DLC GENERATED:") {
					lines[i] = old(role)
					n++
				}
			}
			if n != 1 {
				t.Fatalf("%s: %d marker lines, want 1", rel, n)
			}
			syncTestPut(t, w, rel, strings.Join(lines, "\n"))
		}
		return w, c
	}
	// quote gives qa's role file a line that starts as a marker line does and renders again.
	const today = "<!-- AI/DLC GENERATED: rendered by scripts/ai-dlc/go/ai-dlc sync agents from .claude/settings.json aiDlcRoles.qa. Edit the settings entry, then run it again. -->"
	quote := func(t *testing.T, w base.World, line string) {
		syncTestPut(t, w, syncTestRoles+"qa.md", "# qa\ntests\n"+line+"\n")
		syncTestWant(t, "write with the quoted line", SyncAgents(w, nil), 0, "", "")
	}
	for _, c := range []struct {
		label string
		do    func(t *testing.T, w base.World)
		rules string // every finding is at qa's definition
	}{
		{"the old line alone", func(t *testing.T, w base.World) {}, ""},
		{"a changed model", func(t *testing.T, w base.World) { edit(t, w, qa, "model: opus", "model: sonnet") }, "sync-agents-drifted"},
		{"an added line", func(t *testing.T, w base.World) { syncTestPut(t, w, qa, syncTestMust(t, w, qa)+"more\n") }, "sync-agents-drifted"},
		{"an edited role file", func(t *testing.T, w base.World) { syncTestPut(t, w, syncTestRoles+"qa.md", "# qa\ntests more\n") }, "sync-agents-role-file"},
		{"another role's definition, whole", func(t *testing.T, w base.World) { syncTestPut(t, w, qa, syncTestMust(t, w, dev)) }, "sync-agents-role-file sync-agents-drifted"},
		{"a changed prefix", func(t *testing.T, w base.World) {
			edit(t, w, qa, "rendered by scripts/ai-dlc/", "rendered by scripts/other/")
		}, "sync-agents-not-generated"},
		{"a marker line edited by hand", func(t *testing.T, w base.World) { edit(t, w, qa, old("qa"), SyncAgentsPrefix+"by hand\x00\r") }, ""},
		{"line ends of the whole file changed", func(t *testing.T, w base.World) {
			syncTestPut(t, w, qa, strings.ReplaceAll(syncTestMust(t, w, qa), "\n", "\r\n"))
		}, "sync-agents-role-file sync-agents-drifted"},
		// The quoted line is today's marker line, so that writing it over the edited copy would hide the edit.
		{"the opening inside the role's text, edited", func(t *testing.T, w base.World) {
			quote(t, w, today)
			syncTestPut(t, w, qa, strings.Replace(syncTestMust(t, w, qa), today, old("qa"), 1))
			edit(t, w, qa, today, SyncAgentsPrefix+"edited -->")
		}, "sync-agents-role-file"},
		// The quoted line is then the first that opens so: it is read as the marker line, and its copy as changed.
		{"no marker line, the opening inside the role's text", func(t *testing.T, w base.World) {
			quote(t, w, SyncAgentsPrefix+"quoted -->")
			edit(t, w, qa, today+"\n", "")
		}, "sync-agents-role-file sync-agents-drifted"},
	} {
		t.Run(c.label, func(t *testing.T) {
			w, out := fresh(t)
			c.do(t, w)
			res := SyncAgents(w, []string{"--check"})
			exit := 0
			if c.rules != "" {
				exit = 1
			}
			syncTestWant(t, "check", res, exit, "", c.rules)
			for _, f := range res.Findings {
				if f.Path != qa {
					t.Errorf("a finding at %s: %+v", f.Path, f)
				}
			}
			if c.rules == "" && !strings.Contains(out.Stdout(), "2 definition(s) current") {
				t.Errorf("not counted current:\n%s", out.Stdout())
			}
		})
	}

	w, out := fresh(t)
	syncTestWant(t, "render over old lines", SyncAgents(w, nil), 0, "", "")
	if !strings.Contains(out.Stdout(), "2 definition(s) written, 0 already current") {
		t.Errorf("the old lines were not rewritten:\n%s", out.Stdout())
	}
	for _, rel := range []string{dev, qa} {
		if s := syncTestMust(t, w, rel); strings.Contains(s, "render-agent-definitions") || !strings.Contains(s, "rendered by scripts/ai-dlc/go/ai-dlc sync agents from ") {
			t.Errorf("%s:\n%s", rel, s)
		}
	}
	if syncTestExists(w, ".claude/agents-replaced") {
		t.Error("a copy of a generated definition was kept")
	}
	syncTestWant(t, "check after the render", SyncAgents(w, []string{"--check"}), 0, "", "")
}
