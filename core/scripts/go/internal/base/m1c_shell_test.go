package base_test

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const m1cUTF8 = "en_US.UTF-8"

var m1cWide = []string{" ", "\t", "\r", "\v", "\f", "\u0085", "\u00a0", "\u2003"}

// m1cCompared is the separators whose rows are compared with the shell program's answers under every locale.
var m1cCompared = []string{" ", "\t", "\v", "\f", "\u0085", "\u00a0", "\u2003"}

func m1cASCII(s string) bool { return s[0] < 0x80 }

func TestM1cPathsCoreAsTheShell(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	const manifest, steps = ".claude/skills/ai-dlc/core-manifest.md", ".claude/skills/ai-dlc/steps/a.md"
	calls := basetest.Kept(t, 42).Calls(t)
	core := map[int]int{}
	for _, locale := range []string{"C", m1cUTF8} {
		same := func(text, path string) {
			t.Helper()
			corePut(t, w, manifest, text)
			want := calls.Answer(locale, "--is-core", path, text).Exit
			if got := base.PathsCore(w, []string{path}).Exit; got != want {
				t.Errorf("%s: %q with %q: exit %d, the shell program %d", locale, path, text, got, want)
			}
			core[want]++
		}
		for _, s := range m1cCompared {
			same("core_manifest:"+s+"\n  - steps/*.md\n", steps)
			same("core_manifest:\n  - steps/a.md"+s+"\n", steps)
			same("core_manifest:\n  - x\n"+s+"\n  - steps/a.md\n", steps)
		}
	}
	if core[0] == 0 || len(core) < 2 {
		t.Errorf("the shell program gave one answer to everything: %v", core)
	}
}

// The comparison is one way: what the shell program took for core under either locale, the Go takes.
func TestM1cPathsCoreOfEitherLocale(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	const manifest = ".claude/skills/ai-dlc/core-manifest.md"
	calls := basetest.Kept(t, 160).Calls(t)
	both := func(locale, pat, path string) (sh, got int) {
		t.Helper()
		text := "core_manifest:\n  - " + pat + "\n"
		corePut(t, w, manifest, text)
		sh = calls.Answer(locale, "--is-core", path, text).Exit
		if got = base.PathsCore(w, []string{path}).Exit; sh == 0 && got != 0 {
			t.Errorf("%s: %q against %q: exit %d, the shell program 0", locale, pat, path, got)
		}
		return sh, got
	}
	ranged := map[string]int{}
	for _, locale := range []string{"C", m1cUTF8} {
		// A range of letters.
		for _, pat := range []string{"steps/[a-z]*.md", "steps/[A-Z]*.md", "steps/[!a-z]*.md", "steps/[a-c]*.md", "steps/[B-Y]*.md", "steps/[k]*.md"} {
			for _, name := range []string{"Kick.md", "kick.md", "Zed.md", "zed.md", "a.md", "A.md", "b.md", "B.md", "1.md", "_.md"} {
				sh, got := both(locale, pat, ".claude/skills/ai-dlc/steps/"+name)
				ranged[fmt.Sprint(sh, got)]++
			}
		}
		// A character that is more than one byte.
		for _, pat := range []string{"steps/a?.md", "steps/a??.md", "steps/a[!x].md", "steps/a[a-z].md", "steps/a[\u00e9].md"} {
			for _, x := range []string{"\u00e9", "\u212a", "\u2003", "b"} {
				both(locale, pat, ".claude/skills/ai-dlc/steps/a"+x+".md")
			}
		}
	}
	if ranged["0 0"] < 10 || ranged["1 1"] < 10 {
		t.Errorf("the letter ranges do not tell: %v", ranged)
	}
}

// m1cKept is what the shell program answered (testdata/answers) to a flag under a locale, where the file that decides
// the answer holds text. What it printed as errors is not kept.
func m1cKept(calls *basetest.KeptCalls, locale, text, flag string) (string, int) {
	a := calls.Answer(locale, flag, text)
	return a.Out, a.Exit
}

func TestM1cPathsArtifactAsTheShell(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	const dir = ".claude/skills/ai-dlc/"
	contract := func(text string) { artifactPut(t, w.Root, dir+"layer-contract.yaml", text) }
	artifactPut(t, w.Root, dir+"artifact-path-grammar.md", artifactGrammarText)
	calls := basetest.Kept(t, 20).Calls(t, "{ROOT}", w.Root)
	for _, locale := range []string{"C", m1cUTF8} {
		for _, s := range m1cWide {
			if !m1cASCII(s) {
				continue
			}
			text := "consumer_artifact_paths_file:" + s + "declared/paths.txt" + s + "\n"
			contract(text)
			sh, _ := m1cKept(calls, locale, text, "--consumer-file")
			if got, err := base.ArtifactConsumerFile(w, w.Root); err != nil || got+"\n" != sh {
				t.Errorf("%s: %q around the path: %q %v, the shell program %q", locale, s, got, err, sh)
			}

			contract(artifactContractText)
			text = "not-sprint-ids:\n  s9-1\n" + s + "\n\ts9-2\n"
			artifactPut(t, w.Root, "declared/paths.txt", text)
			sh, _ = m1cKept(calls, locale, text, "--consumer-syntax")
			got, err := base.ArtifactConsumerSyntax(w, w.Root, "")
			if err != nil || len(got) != strings.Count(sh, "\n") {
				t.Errorf("%s: %q alone on a line: %q %v, the shell program %q", locale, s, got, err, sh)
			}
		}
	}
}

// The comparison is one way: what the shell program refuses under either locale, the Go refuses.
func TestM1cPathsArtifactOfEitherLocale(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	const dir = ".claude/skills/ai-dlc/"
	contract := func(text string) { artifactPut(t, w.Root, dir+"layer-contract.yaml", text) }
	artifactPut(t, w.Root, dir+"artifact-path-grammar.md", artifactGrammarText)
	calls := basetest.Kept(t, 32).Calls(t, "{ROOT}", w.Root)
	refused := map[string]bool{} // ids some locale refuses
	ids := []string{"a-s9", "a"}
	for _, s := range append([]string{"\u00ad", "\u0131", "\u017f"}, m1cWide...) {
		ids = append(ids, "a"+s+"b-s9")
	}
	for _, s := range m1cWide {
		if m1cASCII(s) {
			continue
		}
		text := "consumer_artifact_paths_file:" + s + "declared/paths.txt" + s + "\n"
		contract(text)
		sh, _ := m1cKept(calls, "C", text, "--consumer-file")
		if got, err := base.ArtifactConsumerFile(w, w.Root); err != nil || got+"\n" != sh {
			t.Errorf("%q around the path: %q %v, the shell program %q", s, got, err, sh)
		}

		contract(artifactContractText)
		text = "not-sprint-ids:\n  s9-1\n" + s + "\n\ts9-2\n"
		artifactPut(t, w.Root, "declared/paths.txt", text)
		sh, _ = m1cKept(calls, "C", text, "--consumer-syntax")
		got, err := base.ArtifactConsumerSyntax(w, w.Root, "")
		if err != nil || len(got) != strings.Count(sh, "\n") {
			t.Errorf("%q alone on a line: %q %v, the shell program %q", s, got, err, sh)
		}
	}
	contract(artifactContractText)
	for _, locale := range []string{"C", m1cUTF8} {
		for _, id := range ids {
			text := "not-sprint-ids:\n  " + id + "\n"
			artifactPut(t, w.Root, "declared/paths.txt", text)
			if sh, exit := m1cKept(calls, locale, text, "--not-sprint-ids"); exit != 0 {
				t.Fatalf("%s: %q: exit %d", locale, id, exit)
			} else if sh == "" {
				refused[id] = true
			}
		}
	}
	for _, id := range ids {
		artifactPut(t, w.Root, "declared/paths.txt", "not-sprint-ids:\n  "+id+"\n")
		got, err := base.ArtifactNotSprintIDs(w, w.Root)
		if err != nil || (len(got) == 0) != refused[id] {
			t.Errorf("%q: %q %v, refused by the shell program: %v", id, got, err, refused[id])
		}
	}
}

// A manifest that holds a carriage return is refused, whatever path is asked about.
func TestM1cPathsCoreRefusesACarriageReturn(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	const manifest, steps, other = ".claude/skills/ai-dlc/core-manifest.md", ".claude/skills/ai-dlc/steps/a.md", "notes/a.md"
	for _, c := range []struct {
		text, path string
		exit       int
	}{
		{"core_manifest:\n  - steps/*.md\n", steps, 0},
		{"core_manifest:\n  - steps/*.md\n", other, 1},
		{"core_manifest:\r\n  - steps/*.md\r\n", steps, 2},
		{"core_manifest:\n  - steps/a.md\r\n", steps, 2},
		{"core_manifest:\n  - x\n\r\n  - steps/a.md\n", steps, 2},
		{"core_manifest:\n  - steps/*.md\n# a note\r\n", other, 2},
	} {
		corePut(t, w, manifest, c.text)
		if got := base.PathsCore(w, []string{c.path}).Exit; got != c.exit {
			t.Errorf("%q with %q: exit %d, want %d", c.path, c.text, got, c.exit)
		}
	}
}
