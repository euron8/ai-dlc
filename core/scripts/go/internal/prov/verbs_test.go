package prov

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	distSchemas = "core/schemas"
	instSchemas = ".claude/schemas"
	entryEnv    = "AI_DLC_ENTRY_DIR"
)

// put writes a file under a directory, making the directories above it.
func put(t *testing.T, dir, rel, content string) string {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func slurp(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func putSchema(t *testing.T, dir, sub string, edit func(obj)) {
	t.Helper()
	put(t, dir, sub+"/"+SchemaFile, string(schemaBytes(t, edit)))
}

// distWorld is a distribution World that carries the test schema.
func distWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	putSchema(t, w.Root, distSchemas, nil)
	return w, c
}

// elsewhere is a second tree, laid out as a distribution, that holds the schema; it returns the directory
// our programs would have been started from in it.
func elsewhere(t *testing.T, edit func(obj)) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	putSchema(t, dir, distSchemas, edit)
	entry := filepath.Join(dir, "core", "skills", "ai-dlc", "bin")
	if err := os.MkdirAll(entry, 0o755); err != nil {
		t.Fatal(err)
	}
	return entry
}

func wantExit(t *testing.T, name string, r base.Result, exit int) {
	t.Helper()
	if r.Exit != exit {
		t.Errorf("%s: exit %d, want %d; findings %v", name, r.Exit, exit, r.Findings)
	}
}

func rule(r base.Result) string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule)
	}
	return strings.Join(out, ",")
}

// Must-not 13, 14: where the schema is found, and that no reader answers without one.
func TestSchemaLookup(t *testing.T) {
	good := doc(skillBlock("bmad-prd").block())

	t.Run("distribution", func(t *testing.T) {
		w, _ := distWorld(t)
		put(t, w.Root, "a.md", good)
		wantExit(t, "check", Check(w, []string{"a.md"}), 0)
		if p, ok := SchemaPath(w); !ok || p != w.Root+"/"+distSchemas+"/"+SchemaFile {
			t.Errorf("SchemaPath = %q, %v", p, ok)
		}
	})
	t.Run("installed", func(t *testing.T) {
		w, _ := basetest.World(t, basetest.Installed())
		putSchema(t, w.Root, instSchemas, nil)
		put(t, w.Root, "a.md", good)
		wantExit(t, "check", Check(w, []string{"a.md"}), 0)
		if p, ok := SchemaPath(w); !ok || p != w.Root+"/"+instSchemas+"/"+SchemaFile {
			t.Errorf("SchemaPath = %q, %v", p, ok)
		}
	})
	t.Run("none anywhere", func(t *testing.T) {
		w, c := basetest.World(t)
		put(t, w.Root, "a.md", good)
		put(t, w.Root, "p.md", passOf(native().block()))
		wantExit(t, "check", Check(w, []string{"a.md"}), 2)
		wantExit(t, "strays", Strays(w, nil), 2)
		wantExit(t, "stamp", Stamp(w, []string{"--terminal", "p.md", "a.md"}), 2)
		if _, err := LoadSchema(w); err == nil {
			t.Error("LoadSchema answered with no schema file")
		}
		if !strings.Contains(c.Stderr(), "not found") || slurp(t, w.Root+"/a.md") != good {
			t.Errorf("stderr %q, or the story changed", c.Stderr())
		}
	})
	t.Run("broken", func(t *testing.T) {
		for name, content := range map[string]string{
			"not JSON":                    "{",
			"a pattern Go cannot compile": string(schemaBytes(t, func(d obj) { d["patterns"].(obj)["integer"] = `^(?<n>\d+)(?=x)$` })),
			"no envelope":                 string(schemaBytes(t, func(d obj) { d["envelope"] = obj{"open": "", "close": "", "marker": ""} })),
			"no fields":                   string(schemaBytes(t, func(d obj) { d["fields"] = []obj{} })),
			"no known skills":             string(schemaBytes(t, func(d obj) { delete(d, "known_skills") })),
			"a byte that is no UTF-8":     strings.Replace(string(schemaBytes(t, nil)), "bmad-prd", "bmad-prd\xff", 1),
			"an unknown way to match":     string(schemaBytes(t, func(d obj) { d["fields"].([]obj)[3]["forbidden_match"] = "glob" })),
			"a pattern nobody defined":    string(schemaBytes(t, func(d obj) { d["fields"].([]obj)[2]["pattern_ref"] = "nope" })),
		} {
			w, _ := basetest.World(t)
			put(t, w.Root, distSchemas+"/"+SchemaFile, content)
			put(t, w.Root, "a.md", good)
			wantExit(t, name+": check", Check(w, []string{"a.md"}), 2)
			wantExit(t, name+": strays", Strays(w, nil), 2)
		}
	})
	t.Run("the tree our programs run from, both layouts", func(t *testing.T) {
		w, c := basetest.World(t)
		put(t, w.Root, "a.md", good)
		entry := elsewhere(t, nil)
		c.SetEnv(entryEnv, entry)
		wantExit(t, "third place", Check(w, []string{"a.md"}), 0)

		inst, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		putSchema(t, inst, instSchemas, nil)
		put(t, inst, "scripts/tool/x", "")
		c.SetEnv(entryEnv, filepath.Join(inst, "scripts", "tool"))
		if p, ok := SchemaPath(w); !ok || p != inst+"/"+instSchemas+"/"+SchemaFile {
			t.Errorf("fourth place: SchemaPath = %q, %v", p, ok)
		}
		wantExit(t, "fourth place", Check(w, []string{"a.md"}), 0)
	})
	t.Run("a root with its own schema is judged by it, in check and stamp alike", func(t *testing.T) {
		// The tree our programs run from knows a skill the root's schema does not.
		entry := elsewhere(t, func(d obj) { d["known_skills"] = append(d["known_skills"].([]string), "house-review") })
		house := doc(skillBlock("house-review").block())

		own, c := distWorld(t)
		c.SetEnv(entryEnv, entry)
		put(t, own.Root, "a.md", house)
		wantExit(t, "the root's schema refuses it", Check(own, []string{"a.md"}), 1)
		s, err := LoadSchema(own)
		if p, _ := SchemaPath(own); err != nil || s.Path != p || p != own.Root+"/"+distSchemas+"/"+SchemaFile {
			t.Errorf("check and stamp resolve %q and %q", s.Path, p)
		}

		bare, c := basetest.World(t)
		c.SetEnv(entryEnv, entry)
		put(t, bare.Root, "a.md", house)
		wantExit(t, "a root with none falls back", Check(bare, []string{"a.md"}), 0)
	})
}

// Must-not 16, and the verb's own usage refusals (3).
func TestCheckVerb(t *testing.T) {
	w, c := distWorld(t)
	good := doc(skillBlock("bmad-prd").block())
	put(t, w.Root, "a.md", good)
	put(t, w.Root, "dir/keep", "")
	put(t, w.Root, "bad.md", "a\xffb")

	r := Check(w, []string{"absent.md", "--require-skill", "bmad-prd"})
	wantExit(t, "absent", r, 1)
	if rule(r) != RuleAbsent {
		t.Errorf("absent: rules %q", rule(r))
	}
	wantExit(t, "a directory", Check(w, []string{"dir"}), 2)
	wantExit(t, "not text", Check(w, []string{"bad.md"}), 2)
	if os.Getuid() != 0 {
		p := put(t, w.Root, "locked.md", good)
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		wantExit(t, "unreadable", Check(w, []string{"locked.md"}), 2)
	}

	wantExit(t, "no argument", Check(w, nil), 2)
	wantExit(t, "both flags", Check(w, []string{"a.md", "--allow-missing", "--require-skill", "bmad-prd"}), 2)
	wantExit(t, "both flags, other order", Check(w, []string{"a.md", "--require-skill", "bmad-prd", "--allow-missing"}), 2)
	wantExit(t, "a flag with no value", Check(w, []string{"a.md", "--require-skill"}), 2)
	wantExit(t, "an unknown flag", Check(w, []string{"a.md", "--strays"}), 2)
	wantExit(t, "two artifacts", Check(w, []string{"a.md", "b.md"}), 2)
	if !strings.Contains(c.Stderr(), "contradicts") || !strings.Contains(c.Stderr(), "usage: "+CheckVerb) {
		t.Errorf("stderr: %s", c.Stderr())
	}

	wantExit(t, "pass", Check(w, []string{"a.md", "--require-skill", "bmad-prd"}), 0)
	if !strings.Contains(c.Stdout(), CheckVerb+": PASS (a.md, 1 block(s), 0 party-mode)") {
		t.Errorf("stdout: %s", c.Stdout())
	}
	r = Check(w, []string{"a.md", "--require-skill", "bmad-party-mode"})
	if r.Exit != 1 || rule(r) != RulePin || r.Findings[0].Path != "a.md" {
		t.Errorf("a pin not met: %+v", r)
	}
	abs := Check(w, []string{w.Root + "/a.md"})
	wantExit(t, "an absolute path", abs, 0)
}

// Must-not 11 at the verb: the retro is known by its path from the root, however the caller spells it.
func TestCheckVerbKnowsARetroByItsPathFromTheRoot(t *testing.T) {
	retroRel := "docs" + "/retro/s3/retro.md"
	plain := doc(skillBlock("bmad-prd").block())
	w, _ := distWorld(t)
	put(t, w.Root, retroRel, plain)
	put(t, w.Root, "x"+retroRel, plain)
	wantExit(t, "from the root", Check(w, []string{retroRel}), 1)
	wantExit(t, "with a dot", Check(w, []string{"./" + retroRel}), 1)
	wantExit(t, "absolute", Check(w, []string{w.Root + "/" + retroRel}), 1)
	wantExit(t, "a file that only ends like one", Check(w, []string{"x" + retroRel}), 0)
	if r := Check(w, []string{retroRel, "--allow-missing"}); r.Exit != 1 || rule(r) != RuleRetro {
		t.Errorf("a retro with no party-mode block: %+v", r)
	}

	in, _ := basetest.World(t, basetest.In("docs"+"/retro/s3"))
	putSchema(t, in.Root, distSchemas, nil)
	put(t, in.Root, retroRel, plain)
	wantExit(t, "named from inside its directory", Check(in, []string{"retro.md"}), 1)
}

// Must-not 12, 24: the extension file.
func TestExtensionFile(t *testing.T) {
	house := doc(skillBlock("house-review").block())
	extRel := ".claude/" + extTail
	ext := `{"known_skills": ["house-review"], "party_mode_homes": ["talks/**"]}`
	stray := doc(skillBlock("bmad-party-mode").block())

	w, c := distWorld(t)
	put(t, w.Root, "a.md", house)
	put(t, w.Root, "talks/t.md", stray)
	wantExit(t, "no extension: the skill is unknown", Check(w, []string{"a.md"}), 1)
	wantExit(t, "no extension: the block is a stray", Strays(w, nil), 1)

	put(t, w.Root, extRel, ext)
	wantExit(t, "found by the search", Check(w, []string{"a.md"}), 0)
	wantExit(t, "its homes are homes", Strays(w, nil), 0)
	wantExit(t, "given, empty: no extension and no search", Check(w, []string{"a.md"}, ExtFile("")), 1)
	wantExit(t, "given, empty: strays", Strays(w, nil, ExtFile("")), 1)

	other := put(t, w.Root, "elsewhere/ext.json", `["other-skill"]`)
	c.SetEnv(extEnv, other)
	wantExit(t, "the variable names another file: no search", Check(w, []string{"a.md"}), 1)
	wantExit(t, "the option wins over the variable", Check(w, []string{"a.md"}, ExtFile(w.Root+"/"+extRel)), 0)
	c.SetEnv(extEnv, w.Root+"/no-such-file.json")
	wantExit(t, "the variable names no file: no extension", Check(w, []string{"a.md"}), 1)
	c.SetEnv(extEnv, "")

	for name, content := range map[string]string{"not JSON": "{", "the wrong shape": `{"known_skills": "x"}`, "a byte that is no UTF-8": "{\"known_skills\": [\"house-review\", \"b\xff\"]}"} {
		put(t, w.Root, extRel, content)
		wantExit(t, name+": check", Check(w, []string{"a.md"}), 2)
	}
	for name, content := range map[string]string{"not JSON": "{", "homes not a list": `{"party_mode_homes": "talks/**"}`, "a home above the root": `{"party_mode_homes": ["../x/**"]}`} {
		put(t, w.Root, extRel, content)
		wantExit(t, name+": strays", Strays(w, nil), 2)
	}
	if !strings.Contains(c.Stderr(), "never read as an empty one") || !strings.Contains(c.Stderr(), "never read as no extra home") {
		t.Errorf("stderr: %s", c.Stderr())
	}
}

// Must-not 17-23: the walk.
func TestStraysWalk(t *testing.T) {
	stray := doc(skillBlock("bmad-party-mode").block())
	fine := doc(skillBlock("bmad-prd").block())

	t.Run("a healthy tree", func(t *testing.T) {
		w, c := distWorld(t)
		put(t, w.Root, "out/talk.md", stray)
		put(t, w.Root, "notes/retro/s1/retro.md", stray)
		put(t, w.Root, "notes/design.md", stray)
		put(t, w.Root, "core/fixtures/f/sample.md", stray)
		put(t, w.Root, "src/story.md", fine)
		put(t, w.Root, "src/role.md", "# Role\n<!-- BEGIN GENERATED: provenance-block/retro -->\n"+skillBlock("bmad-party-mode").block()+"\n<!-- END GENERATED: provenance-block -->\n")
		put(t, w.Root, "a/node_modules/pkg/x.md", stray)
		put(t, w.Root, "a/b/worktrees/x.md", stray)
		put(t, w.Root, ".git/x.md", stray)
		put(t, w.Root, "src/blob.bin", "\x00\x01"+stray)
		put(t, w.Root, "src/empty.md", "")
		if err := os.Symlink(filepath.Join(w.Root, "out"), filepath.Join(w.Root, "src", "linked-dir")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(w.Root, "out", "talk.md"), filepath.Join(w.Root, "linked-file.md")); err != nil {
			t.Fatal(err)
		}
		// A link at depth to a file that holds a party-mode block: read through, it would be a stray.
		if err := os.Symlink(filepath.Join(w.Root, "out", "talk.md"), filepath.Join(w.Root, "src", "linked-file.md")); err != nil {
			t.Fatal(err)
		}
		r := Strays(w, nil)
		wantExit(t, "strays", r, 0)
		if strings.Contains(c.Stderr(), "could not be read") {
			t.Errorf("a link was opened: %s", c.Stderr())
		}
		// Carriers outside the places not walked: the schema, the story, the role file, and three files in homes
		// the walk does enter (a home that is one file, and two homes that are not a whole directory of the root).
		if !strings.Contains(c.Stdout(), "PASS (no out-of-place party-mode blocks; 6 file(s) carried the envelope)") {
			t.Errorf("stdout: %s", c.Stdout())
		}
	})
	t.Run("strays are found", func(t *testing.T) {
		w, c := distWorld(t)
		put(t, w.Root, "top.md", stray)
		put(t, w.Root, "a/b/c/deep.md", stray)
		put(t, w.Root, "sub/out/same-name.md", stray)
		put(t, w.Root, "notes/other.md", stray)
		put(t, w.Root, "notes/design.md.bak", "x\n"+tMarker+" in a sentence\n   skill: bmad-party-mode  # copied\n")
		put(t, w.Root, "out/home.md", stray)
		r := Strays(w, nil)
		wantExit(t, "strays", r, 1)
		var got []string
		for _, f := range r.Findings {
			if f.Rule != RuleStray || !strings.Contains(f.Text, "[skill:bmad-party-mode]") {
				t.Errorf("finding %+v", f)
			}
			got = append(got, f.Path)
		}
		if strings.Join(got, " ") != "a/b/c/deep.md notes/design.md.bak notes/other.md sub/out/same-name.md top.md" {
			t.Errorf("strays reported: %v", got)
		}
		if r.Findings[1].Line != 3 || !strings.Contains(c.Stderr(), "FAIL (5 out-of-place") {
			t.Errorf("line %d; stderr %s", r.Findings[1].Line, c.Stderr())
		}
	})
	t.Run("an untracked and an ignored file are walked", func(t *testing.T) {
		w, _ := distWorld(t)
		put(t, w.Root, ".gitignore", "ignored/\n")
		put(t, w.Root, "ignored/x.md", stray)
		wantExit(t, "strays", Strays(w, nil), 1)
	})
	t.Run("usage", func(t *testing.T) {
		w, _ := distWorld(t)
		wantExit(t, "an argument", Strays(w, []string{"src"}), 2)
	})
	t.Run("no verdict", func(t *testing.T) {
		// The schema comes from the tree our programs run from, so the root holds no carrier of its own.
		for name, edit := range map[string]func(obj){
			"no party-mode skills":   func(d obj) { d["stray_scan"].(obj)["party_mode_skills"] = []string{} },
			"no homes":               func(d obj) { delete(d["stray_scan"].(obj), "homes") },
			"no exclude list":        func(d obj) { delete(d["stray_scan"].(obj), "scan_exclude_dirs") },
			"no stray_scan":          func(d obj) { delete(d, "stray_scan") },
			"no region slug":         func(d obj) { d["region_slug"] = "" },
			"a home it cannot judge": func(d obj) { d["stray_scan"].(obj)["homes"] = []string{"out/*.md"} },
			"nothing to walk":        func(d obj) { d["stray_scan"].(obj)["homes"] = []string{"core/**"} },
		} {
			w, c := basetest.World(t)
			c.SetEnv(entryEnv, elsewhere(t, edit))
			wantExit(t, name, Strays(w, nil), 2)
		}
	})
	t.Run("something unreadable", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("SKIP root-reads-everything: a file cannot be made unreadable for this user")
		}
		w, c := basetest.World(t)
		c.SetEnv(entryEnv, elsewhere(t, nil))
		locked := put(t, w.Root, "src/locked.md", "text")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		wantExit(t, "no carrier was found", Strays(w, nil), 2)
		put(t, w.Root, "src/story.md", fine)
		wantExit(t, "a carrier was found: one unreadable file does not wedge the tree", Strays(w, nil), 0)
		if !strings.Contains(c.Stderr(), "could not be read and were not judged (first: src/locked.md)") {
			t.Errorf("stderr: %s", c.Stderr())
		}
		put(t, w.Root, "src/stray.md", stray)
		wantExit(t, "a stray is still a stray", Strays(w, nil), 1)

		dir := filepath.Join(w.Root, "src", "sealed")
		put(t, w.Root, "src/sealed/x.md", stray)
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(dir, 0o755) })
		if err := os.Remove(filepath.Join(w.Root, "src", "stray.md")); err != nil {
			t.Fatal(err)
		}
		wantExit(t, "a directory that cannot be listed", Strays(w, nil), 0)
	})
}
