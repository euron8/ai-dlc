package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// repoFound is the findings, one `rule path:line` each.
func repoFound(found []base.Finding) string {
	var out []string
	for _, f := range found {
		out = append(out, strings.TrimSuffix(base.FindingLine(f), ": "+f.Text))
	}
	return strings.Join(out, "; ")
}

func TestRepoShips(t *testing.T) {
	doc := repoDocs + "a" + repoMD
	for text, want := range map[string]bool{
		`cp x "$P/` + doc + `"`:          true,
		"cp x " + doc:                    true,
		"cp x " + doc + "\r":             true,
		"# cp x " + doc:                  false,
		"\t # " + doc:                    false,
		"cp " + doc + ".template y":      false,
		"cp " + doc + "x y":              false,
		"cp " + doc + "-x y; cp " + doc:  true,
		"cp " + repoDocs + "b" + repoMD:  false,
		"cp a" + repoMD + " " + repoDocs: false,
		"":                               false,
	} {
		if got := repoShips(text, doc); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

func TestRepoDeadDocs(t *testing.T) {
	a, shipped, deep := repoDocs+"a"+repoMD, repoDocs+"p/s"+repoMD, repoDocs+"x"+repoDocs+"y"+repoMD
	for _, c := range []struct{ name, text, want string }{
		{"cited", "x\nsee `" + a + "`\n", "DEAD-DOC-REF: core/f:2"},
		{"twice on a line, once on the next", a + " " + a + "\n" + a, "DEAD-DOC-REF: core/f:1; DEAD-DOC-REF: core/f:2"},
		{"a directory whose name ends in docs", deep, "DEAD-DOC-REF: core/f:1"},
		{"shipped", shipped, ""},
		{"not a document here", repoDocs + "own" + repoMD, ""},
		{"one directory off", repoDocs + "q/a" + repoMD, ""},
		{"the name alone", "a" + repoMD, ""},
		{"beside a NUL and a stray byte", "\x00\xff" + a + "\x00", "DEAD-DOC-REF: core/f:1"},
		{"after a wide space, before a wide letter", "\u00a0" + a + "é", "DEAD-DOC-REF: core/f:1"},
		{"after a tab, at a CRLF", "\t" + a + "\r\n", "DEAD-DOC-REF: core/f:1"},
		{"cut by a line end", repoDocs + "\na" + repoMD, ""},
	} {
		got, err := repoDeadDocs([]string{a, shipped, deep}, "cp x "+shipped, []repoFile{{Path: "core/f", Text: c.text}})
		if repoFound(got) != c.want || err != nil {
			t.Errorf("%s: %q %v", c.name, repoFound(got), err)
		}
	}
	if _, err := repoDeadDocs(nil, "", []repoFile{{Path: "core/f"}}); err == nil {
		t.Error("no document was an answer")
	}
	if _, err := repoDeadDocs([]string{a}, "", nil); err == nil {
		t.Error("no file was an answer")
	}
}

func TestRepoDeadSchemas(t *testing.T) {
	schema := repoFile{Path: repoSchemasDir + "/s.json"}
	for _, c := range []struct{ name, text, want string }{
		{"bare", "x\n`schemas/s.json`", "DEAD-SCHEMA-REF: core/m.md:2"},
		{"at the start", "schemas/s.json", "DEAD-SCHEMA-REF: core/m.md:1"},
		{"relative", "./schemas/s.json ../schemas/s.json", "DEAD-SCHEMA-REF: core/m.md:1; DEAD-SCHEMA-REF: core/m.md:1"},
		{"below another directory", "x/schemas/s.json", "DEAD-SCHEMA-REF: core/m.md:1"},
		{"the consumer's", "`.claude/schemas/s.json`", ""},
		{"this repository's", "core/schemas/s.json", ""},
		{"placed, then bare", ".claude/schemas/s.json, schemas/s.json", "DEAD-SCHEMA-REF: core/m.md:1"},
		{"another directory's name", "subschemas/s.json", ""},
		{"no schema here", "schemas/t.json", ""},
		{"after a wide letter and a wide space", "éschemas/s.json\u00a0schemas/s.json", "DEAD-SCHEMA-REF: core/m.md:1; DEAD-SCHEMA-REF: core/m.md:1"},
		{"after a tab, at a CRLF", "\tschemas/s.json\r\n", "DEAD-SCHEMA-REF: core/m.md:1"},
	} {
		got, err := repoDeadSchemas([]repoFile{schema, {Path: "core/m" + repoMD, Text: c.text}, {Path: "core/m.txt", Text: "schemas/s.json"}})
		if repoFound(got) != c.want || err != nil {
			t.Errorf("%s: %q %v", c.name, repoFound(got), err)
		}
	}
	for name, core := range map[string][]repoFile{
		"no schema":                {{Path: "core/m" + repoMD}},
		"a schema that is no JSON": {{Path: "core/m" + repoMD}, {Path: repoSchemasDir + "/s.txt"}},
		"a JSON file elsewhere":    {{Path: "core/m" + repoMD}, {Path: "core/x/s.json"}},
		"no markdown":              {schema},
	} {
		if _, err := repoDeadSchemas(core); err == nil {
			t.Errorf("%s was an answer", name)
		}
	}
}

func TestRepoCorePaths(t *testing.T) {
	step, role := repoStepsDir+"/s"+repoMD, repoRolesDir+"/r"+repoMD
	for _, c := range []struct{ name, path, text, want string }{
		{"a step", step, "x\nsee `core/hooks/x`", "I16: " + step + ":2"},
		{"a role, twice on a line", role, "core/hooks/ core/team-roles/x", "I16: " + role + ":1"},
		{"no such directory, then one", step, "core/none/core/hooks/x", "I16: " + step + ":1"},
		{"no such directory", step, "core/none/x", ""},
		{"no slash after it", step, "core/hooks", ""},
		{"a flat file", step, "core/flat.txt/", ""},
		{"a directory whose name ends in core", step, "core/xcore/a", "I16: " + step + ":1"},
		{"the consumer's path", step, ".claude/hooks/x", ""},
		{"the manifest", repoManifestFile, "core/hooks/x", ""},
		{"another file of that name", repoStepsDir + "/core-manifest" + repoMD, "core/hooks/x", "I16: " + repoStepsDir + "/core-manifest" + repoMD + ":1"},
		{"a file that is no markdown", repoSkillDir + "/map.yaml", "core/hooks/x", ""},
		{"the update skill", repoSkillDir + "-update/s" + repoMD, "core/hooks/x", ""},
		{"wide letters about it, at a CRLF", step, "é\u00a0core/hooks/é\r\n", "I16: " + step + ":1"},
		{"a wide space in the name", step, "core/hooks\u00a0/x", ""},
	} {
		core := []repoFile{{Path: "core/hooks/h"}, {Path: "core/xcore/h"}, {Path: "core/flat.txt"}, {Path: repoStepsDir + "/z" + repoMD}, {Path: repoRolesDir + "/z" + repoMD}}
		got, err := repoCorePaths(append(core, repoFile{Path: c.path, Text: c.text}))
		if repoFound(got) != c.want || err != nil {
			t.Errorf("%s: %q %v", c.name, repoFound(got), err)
		}
	}
	for name, core := range map[string][]repoFile{
		"no role":               {{Path: step}},
		"no step":               {{Path: role}},
		"the manifest and role": {{Path: repoManifestFile}, {Path: role}},
	} {
		if _, err := repoCorePaths(core); err == nil {
			t.Errorf("%s was an answer", name)
		}
	}
}

// repoDocWorld is a tree that `check doc-refs` finds nothing in.
func repoDocWorld(t *testing.T, made base.World) base.World {
	w := repoFolder(t, made)
	put(t, w, "VERSION", "1\n")
	put(t, w, repoDocs+"a"+repoMD, "")
	put(t, w, repoInstall, "cp x\n")
	put(t, w, repoSchemasDir+"/s.json", "{}")
	put(t, w, repoStepsDir+"/s"+repoMD, "`.claude/schemas/s.json`\n")
	put(t, w, repoRolesDir+"/r"+repoMD, "r\n")
	put(t, w, repoDocs+"b.txt", "")
	put(t, w, "core/bin", "\x00\xff"+repoDocs+"b.txt")
	put(t, w, "core/scripts/go/x.go", "// "+repoDocs+"a"+repoMD)
	return w
}

func TestRepoDocRefsVerb(t *testing.T) {
	run := func(w base.World) base.Result { return repoVerb(t, RepoVerbDocRefs).Run(w, nil) }
	made, c := basetest.World(t)
	w := repoDocWorld(t, made)
	if r := run(w); r.Exit != 0 || len(r.Findings) != 0 {
		t.Fatalf("a right tree: %+v %s", r, c.Stderr())
	}
	put(t, w, repoStepsDir+"/s"+repoMD, "schemas/s.json core/schemas/s.json\n")
	put(t, w, "core/bin", "\x00\xff"+repoDocs+"a"+repoMD)
	put(t, w, "core/scripts/gox", repoDocs+"a"+repoMD)
	all := "DEAD-DOC-REF: core/bin:1; DEAD-DOC-REF: core/scripts/gox:1; DEAD-SCHEMA-REF: " + repoStepsDir + "/s" + repoMD + ":1; I16: " + repoStepsDir + "/s" + repoMD + ":1"
	if r := run(w); r.Exit != 1 || repoFound(r.Findings) != all {
		t.Errorf("one of each: %d %q", r.Exit, repoFound(r.Findings))
	}
	for _, bad := range []string{"a\x00b", "\xff"} {
		put(t, w, repoRolesDir+"/z"+repoMD, bad)
		if r := run(w); r.Exit != 2 || repoFound(r.Findings) != all {
			t.Errorf("a role file that is no text hid something: %d %q", r.Exit, repoFound(r.Findings))
		}
	}
	for name, path := range map[string]string{"install": repoInstall, "the documents": repoDocs + "a" + repoMD,
		"the schemas": repoSchemasDir + "/s.json", "the roles": repoRolesDir + "/r" + repoMD} {
		w, before := repoDocWorld(t, made), len(c.Stderr())
		if err := os.Remove(filepath.Join(w.Root, path)); err != nil {
			t.Fatal(err)
		}
		if r := run(w); r.Exit != 2 || len(c.Stderr()) == before {
			t.Errorf("without %s: %+v", name, r)
		}
	}
	w = repoDocWorld(t, made)
	if err := os.Symlink("bin", filepath.Join(w.Root, "core/link")); err != nil {
		t.Fatal(err)
	}
	if r := run(w); r.Exit != 2 {
		t.Errorf("a link under core: %+v", r)
	}
}
