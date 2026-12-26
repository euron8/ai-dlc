package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func draftsPut(t *testing.T, w base.World, rel, text string) {
	t.Helper()
	mutatePut(t, filepath.Join(w.Root, filepath.FromSlash(rel)), text, 0o644)
}

func TestDraftsHits(t *testing.T) {
	path := DraftsUnstamped("research-notes")
	cases := []struct {
		name, data string
		want       []string
	}{
		{"none", "nothing\n", nil},
		{"empty", "", nil},
		{"one line", "write to " + path + " now\n", []string{"1:write to " + path + " now"}},
		{"the last line with no newline", "a\nb " + path, []string{"2:b " + path}},
		{"twice", path + "\nx\n" + path + "\n", []string{"1:" + path, "3:" + path}},
		{"the stamped path", strings.Replace(path, "research-notes", "s12/research-notes", 1) + "\n", nil},
		{"another draft", DraftsUnstamped("test-strategy") + "\n", nil},
		{"the name alone", "research-notes.md\n", nil},
		{"capitals", strings.Replace(path, "research-notes", "RESEARCH-NOTES", 1) + "\n", nil},
		{"another ending", strings.TrimSuffix(path, ".md") + "xmd\n", nil},
		{"a longer ending still names it", path + "x\n", []string{"1:" + path + "x"}},
		{"cut by a line end", strings.Replace(path, "/research", "/\nresearch", 1) + "\n", nil},
		{"beside a byte that is no text", "\xff" + path + "\n", []string{"1:\xff" + path}},
	}
	for _, c := range cases {
		got := DraftsHits([]byte(c.data), "research-notes")
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if n := len(DraftsNames()); n != 6 {
		t.Errorf("%d names, want 6", n)
	}
}

func TestDraftsVerb(t *testing.T) {
	for _, layout := range [][]basetest.Option{nil, {basetest.Installed()}, {basetest.In("deep/er")}} {
		// A project with no planning directory and no layer: Exit 0, and the line says what was not looked at.
		w, ctl := basetest.World(t, layout...)
		layerThere := false
		for _, d := range draftsLayerDirs() {
			if _, err := os.Stat(filepath.Join(w.Root, d)); err == nil {
				layerThere = true
			}
		}
		res := Drafts(w, nil)
		if res.Exit != 0 || res.Status != "" || !strings.HasPrefix(ctl.Stdout(), "PASS WITH SKIPS: 0 artifact name(s) checked on disk") || !strings.Contains(ctl.Stdout(), " disk(no ") {
			t.Errorf("a bare project: exit %d status %q %q", res.Exit, res.Status, ctl.Stdout())
		}
		if !layerThere && !strings.Contains(ctl.Stdout(), " layer(no extensions/ or overrides/)") {
			t.Errorf("a bare project: %q", ctl.Stdout())
		}

		// Everything stamped, a layer that names only stamped paths.
		w, ctl = basetest.World(t, layout...)
		draftsPut(t, w, strings.Replace(DraftsUnstamped("research-notes"), "research", "s3/research", 1), "notes\n")
		draftsPut(t, w, draftsLayerDirs()[0]+"/a/step.md", "write "+strings.Replace(DraftsUnstamped("test-strategy"), "test-", "s<N>/test-", 1)+"\n")
		draftsPut(t, w, draftsLayerDirs()[1]+"/b.md", "nothing\n")
		res = Drafts(w, nil)
		if res.Exit != 0 || ctl.Stdout() != "PASS: all per-sprint planning artifacts are sprint-stamped (6 artifact name(s) checked on disk, 2 layer file(s) scanned).\n" {
			t.Errorf("a clean project: exit %d %q", res.Exit, ctl.Stdout())
		}

		// Each of the six names on disk with no sprint directory is a finding.
		for _, name := range DraftsNames() {
			w, ctl := basetest.World(t, layout...)
			draftsPut(t, w, DraftsUnstamped(name), "draft\n")
			res := Drafts(w, nil)
			if res.Exit != 1 || !strings.Contains(ctl.Stdout(), "ERROR: unstamped per-sprint planning artifact on disk:\n         "+DraftsUnstamped(name)+"\n") ||
				!strings.HasSuffix(ctl.Stdout(), "\nFAIL: 1 unstamped per-sprint planning-artifact write path(s).\n") {
				t.Errorf("%s on disk: exit %d %q", name, res.Exit, ctl.Stdout())
			}
		}
	}

	// Near misses on disk: a directory of that name, another name, the name under a sprint.
	w, ctl := basetest.World(t)
	if err := os.MkdirAll(filepath.Join(w.Root, filepath.FromSlash(DraftsUnstamped("research-notes"))), 0o755); err != nil {
		t.Fatal(err)
	}
	draftsPut(t, w, DraftsUnstamped("prd"), "durable\n")
	if res := Drafts(w, nil); res.Exit != 0 {
		t.Errorf("near misses on disk: exit %d %q", res.Exit, ctl.Stdout())
	}

	// A layer file that names an unstamped path, in either layer directory, at any depth.
	for _, dir := range draftsLayerDirs() {
		w, ctl := basetest.World(t)
		draftsPut(t, w, dir+"/deep/er/step.md", "one\nWrite the draft to "+DraftsUnstamped("discovery-context")+"\n")
		draftsPut(t, w, dir+"/clean.md", "nothing\n")
		res := Drafts(w, nil)
		want := "ERROR: consumer layer declares an UNSTAMPED per-sprint write path:\n         " + dir + "/deep/er/step.md:2:Write the draft to " + DraftsUnstamped("discovery-context") + "\n       Required: " + DraftsStamped("discovery-context") + "\n"
		if res.Exit != 1 || !strings.Contains(ctl.Stdout(), want) {
			t.Errorf("%s: exit %d %q", dir, res.Exit, ctl.Stdout())
		}
	}

	// Two findings are counted as two; a file reached through a link is read, a linked directory is not entered.
	w, ctl = basetest.World(t)
	draftsPut(t, w, DraftsUnstamped("test-strategy"), "draft\n")
	draftsPut(t, w, "outside/real.md", DraftsUnstamped("research-notes")+"\n")
	draftsPut(t, w, "outside/dir/in.md", DraftsUnstamped("requirements-context")+"\n")
	layer := filepath.Join(w.Root, filepath.FromSlash(draftsLayerDirs()[1]))
	if err := os.MkdirAll(layer, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(w.Root, "outside", "real.md"), filepath.Join(layer, "link.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(w.Root, "outside", "dir"), filepath.Join(layer, "linked-dir")); err != nil {
		t.Fatal(err)
	}
	res := Drafts(w, nil)
	if res.Exit != 1 || !strings.HasSuffix(ctl.Stdout(), "\nFAIL: 2 unstamped per-sprint planning-artifact write path(s).\n") || strings.Contains(ctl.Stdout(), "requirements-context.md\n       pipeline") {
		t.Errorf("two findings: exit %d %q", res.Exit, ctl.Stdout())
	}
	if strings.Contains(ctl.Stdout(), "in.md") {
		t.Errorf("a linked directory was entered: %q", ctl.Stdout())
	}

	// Could not run.
	w, _ = basetest.World(t)
	if res := Drafts(w, []string{"."}); res.Exit != 2 {
		t.Errorf("an argument: exit %d", res.Exit)
	}
	if os.Getuid() != 0 {
		w, ctl := basetest.World(t)
		draftsPut(t, w, draftsLayerDirs()[0]+"/secret.md", DraftsUnstamped("research-notes")+"\n")
		p := filepath.Join(w.Root, filepath.FromSlash(draftsLayerDirs()[0]), "secret.md")
		os.Chmod(p, 0o000)
		if res := Drafts(w, nil); res.Exit != 2 || ctl.Stdout() != "" {
			t.Errorf("an unreadable layer file: exit %d %q", res.Exit, ctl.Stdout())
		}
	}
	// What cannot be looked at or listed is never "nothing there".
	layer = draftsLayerDirs()[0]
	for _, c := range []struct {
		name, dir string
		mode      os.FileMode
		says      string
	}{
		{"the planning directory", draftsArea(), 0, "could not be looked at"},
		{"the directory above the layer", filepath.Dir(layer), 0, "could not be looked at"},
		{"a layer directory", layer, 0, "could not be listed"},
		{"a directory inside the layer", layer + "/deep", 0, "could not be listed"},
		{"a layer directory that only gives names", layer, 0o444, "could not be listed"},
	} {
		if os.Getuid() == 0 {
			break
		}
		w, ctl := basetest.World(t)
		draftsPut(t, w, layer+"/deep/a.md", "nothing\n")
		draftsPut(t, w, draftsArea()+"/s3/a.md", "nothing\n")
		dir := filepath.Join(w.Root, filepath.FromSlash(c.dir))
		if err := os.Chmod(dir, c.mode); err != nil {
			t.Fatal(err)
		}
		res := Drafts(w, nil)
		os.Chmod(dir, 0o755)
		if res.Exit != 2 || !strings.Contains(ctl.Stderr(), c.says) || ctl.Stdout() != "" {
			t.Errorf("%s: exit %d %q %q", c.name, res.Exit, ctl.Stdout(), ctl.Stderr())
		}
		if res := Drafts(w, nil); res.Exit != 0 {
			t.Errorf("%s, open again: exit %d", c.name, res.Exit)
		}
	}
	w, ctl = basetest.World(t)
	draftsPut(t, w, layer+"/a.md", "nothing\n")
	if err := os.Symlink("self.md", filepath.Join(w.Root, filepath.FromSlash(layer), "self.md")); err != nil {
		t.Fatal(err)
	}
	if res := Drafts(w, nil); res.Exit != 2 || !strings.Contains(ctl.Stderr(), "could not be listed") {
		t.Errorf("a link to itself: exit %d %q", res.Exit, ctl.Stderr())
	}
}
