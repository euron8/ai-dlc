package prov

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// An extension file that is there but whose name cannot be resolved is refused, never read as no extension.
// One that is not there is still no extension.
func TestExtensionNameThatCannotBeResolved(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: no listing can be closed to this test")
	}
	const ext = `{"known_skills": ["house-review"], "party_mode_homes": ["talks/**"]}`
	searched := ".claude/" + extTail
	for _, c := range []struct {
		name, rel string
		env       string
		opts      []Option
	}{
		{name: "found by the search", rel: searched},
		{name: "named by the variable", rel: "given/ext.json", env: "given/ext.json"},
		{name: "named by the option", rel: "given/ext.json", opts: []Option{ExtFile("given/ext.json")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ctl := distWorld(t)
			ctl.SetEnv(extEnv, c.env)
			put(t, w.Root, "a.md", doc(skillBlock("house-review").block()))
			put(t, w.Root, "talks/t.md", doc(skillBlock("bmad-party-mode").block()))
			file := put(t, w.Root, c.rel, ext)
			dir := filepath.Dir(file)
			t.Cleanup(func() { os.Chmod(dir, 0o755) })
			mode := func(m os.FileMode) {
				t.Helper()
				if err := os.Chmod(dir, m); err != nil {
					t.Fatal(err)
				}
			}
			both := func(name string, exit int) {
				t.Helper()
				wantExit(t, name+": check", Check(w, []string{"a.md"}, c.opts...), exit)
				wantExit(t, name+": strays", Strays(w, nil, c.opts...), exit)
			}

			both("the directory can be listed: the extension is read", 0)

			mode(0o111)
			if _, err := base.PhysicalPath(w.FS, w.Cwd, file); err == nil {
				t.Fatal("the name was resolved: this test has no subject")
			}
			both("the name cannot be resolved", 2)
			for _, verb := range []string{CheckVerb, StraysVerb} {
				if !strings.Contains(ctl.Stderr(), verb+": the known-skills extension ") || !strings.Contains(ctl.Stderr(), "cannot be read: ") {
					t.Errorf("%s did not say the extension cannot be read: %q", verb, ctl.Stderr())
				}
			}

			mode(0o755)
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			both("no such file", 1)
			mode(0o111)
			both("no such file, in a directory that cannot be listed", 1)
		})
	}
}
