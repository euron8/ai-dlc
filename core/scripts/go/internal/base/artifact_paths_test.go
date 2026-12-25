package base_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	artifactGrammarText  = "# g\n\n```scan-roots\nsrc\nout\n```\n\nareas:\n  out/b\n  out/a\n"
	artifactContractText = "x: y\nconsumer_artifact_paths_file: declared/paths.txt\n"
	artifactConsumerText = "areas:\n  out/c\n  out/a\n\nnot-sprint-ids:\n  S93-2\n"
)

func artifactPut(t *testing.T, root, rel, text string) string {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func artifactTree(t *testing.T, root, skill string) {
	t.Helper()
	artifactPut(t, root, skill+"/artifact-path-grammar.md", artifactGrammarText)
	artifactPut(t, root, skill+"/layer-contract.yaml", artifactContractText)
	artifactPut(t, root, "declared/paths.txt", artifactConsumerText)
}

// artifactRun runs the verb and returns only what this call printed.
func artifactRun(w base.World, args ...string) (string, base.Result) {
	r := base.Call(w, base.PathsArtifactVerb, args...)
	return string(r.Printed), r
}

func artifactWant(t *testing.T, w base.World, exit int, out string, args ...string) {
	t.Helper()
	got, r := artifactRun(w, args...)
	if r.Exit != exit || got != out || (exit == 2) != (len(r.PrintedErr) > 0) {
		t.Errorf("%q: exit %d, printed %q, %q; want exit %d, %q", args, r.Exit, got, r.PrintedErr, exit, out)
	}
}

var artifactLayouts = []struct {
	skill string
	opts  []basetest.Option
}{
	{"core/skills/ai-dlc", nil},
	{".claude/skills/ai-dlc", []basetest.Option{basetest.Installed()}},
}

func TestPathsArtifactGoodTree(t *testing.T) {
	for _, l := range artifactLayouts {
		w, _ := basetest.World(t, l.opts...)
		artifactTree(t, w.Root, l.skill)
		artifactWant(t, w, 0, "src\nout\n", "scan-roots")
		artifactWant(t, w, 0, "out/a\nout/b\nout/c\n", "areas")
		artifactWant(t, w, 0, l.skill+"/artifact-path-grammar.md\n", "grammar-file")
		artifactWant(t, w, 0, "declared/paths.txt\n", "consumer-file")
		artifactWant(t, w, 0, "", "consumer-syntax")
		artifactWant(t, w, 0, "s93-2\n", "not-sprint-ids")

		artifactPut(t, w.Root, "declared/paths.txt", "area: out/z\n")
		if got, r := artifactRun(w, "consumer-syntax"); r.Exit != 0 || strings.Count(got, "\n") != 1 {
			t.Errorf("consumer-syntax on an unreadable declaration: exit %d, %q", r.Exit, got)
		}
		if err := os.Remove(filepath.Join(w.Root, "declared/paths.txt")); err != nil {
			t.Fatal(err)
		}
		artifactWant(t, w, 0, "out/a\nout/b\n", "areas")
		artifactWant(t, w, 0, "", "not-sprint-ids")
		artifactWant(t, w, 0, "declared/paths.txt\n", "consumer-file")
	}
}

func TestPathsArtifactRefusals(t *testing.T) {
	for _, l := range artifactLayouts {
		w, _ := basetest.World(t, l.opts...)
		for _, what := range []string{"scan-roots", "areas", "grammar-file", "consumer-syntax", "consumer-file"} {
			artifactWant(t, w, 2, "", what)
		}
		artifactTree(t, w.Root, l.skill)
		artifactPut(t, w.Root, l.skill+"/artifact-path-grammar.md", "```scan-roots\nsrc\n```\nareas:\n")
		artifactWant(t, w, 2, "", "areas")
		artifactWant(t, w, 0, "src\n", "scan-roots")
		artifactPut(t, w.Root, l.skill+"/artifact-path-grammar.md", "```scan-roots\n```\nareas:\n  a\n")
		artifactWant(t, w, 2, "", "scan-roots")
		artifactWant(t, w, 0, "a\nout/a\nout/c\n", "areas")

		artifactWant(t, w, 2, "", "areas", "scan-roots")
		artifactWant(t, w, 2, "")
		artifactWant(t, w, 2, "", "areas", "--root", "nowhere")
		artifactWant(t, w, 2, "", "not-sprint-ids", "--root", "nowhere")
		artifactWant(t, w, 2, "", "areas", "--grammar", "nowhere.md")
	}
}

func TestPathsArtifactUnreadable(t *testing.T) {
	breaks := map[string]func(t *testing.T, p string){
		"invalid UTF-8": func(t *testing.T, p string) {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, append(b, "\ncaf\xe9\n"...), 0o644); err != nil {
				t.Fatal(err)
			}
		},
		"mode 000": func(t *testing.T, p string) {
			if os.Getuid() == 0 {
				t.Skip("root reads every file")
			}
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
		},
	}
	for how, spoil := range breaks {
		for _, l := range artifactLayouts {
			for file, refuses := range map[string]string{
				l.skill + "/artifact-path-grammar.md": "scan-roots areas",
				l.skill + "/layer-contract.yaml":      "areas not-sprint-ids consumer-file",
				"declared/paths.txt":                  "areas not-sprint-ids",
			} {
				t.Run(how+"/"+file, func(t *testing.T) {
					w, _ := basetest.World(t, l.opts...)
					artifactTree(t, w.Root, l.skill)
					spoil(t, filepath.Join(w.Root, file))
					for _, what := range []string{"scan-roots", "areas", "grammar-file", "consumer-file", "consumer-syntax", "not-sprint-ids"} {
						want := 0
						if strings.Contains(" "+refuses+" ", " "+what+" ") {
							want = 2
						}
						got, r := artifactRun(w, what)
						if r.Exit != want || (want == 2 && got != "") {
							t.Errorf("%s: exit %d, printed %q; want exit %d", what, r.Exit, got, want)
						}
						if what == "consumer-syntax" && strings.Contains(got, file) == strings.HasSuffix(file, "grammar.md") {
							t.Errorf("consumer-syntax printed %q", got)
						}
					}
				})
			}
		}
	}
}

func TestPathsArtifactConsumerLayoutFirst(t *testing.T) {
	w, _ := basetest.World(t)
	artifactTree(t, w.Root, "core/skills/ai-dlc")
	artifactPut(t, w.Root, ".claude/skills/ai-dlc/artifact-path-grammar.md", "```scan-roots\nmine\n```\nareas:\n  mine\n")
	artifactPut(t, w.Root, ".claude/skills/ai-dlc/layer-contract.yaml", "consumer_artifact_paths_file: other.txt\n")
	artifactWant(t, w, 0, "mine\n", "scan-roots")
	artifactWant(t, w, 0, "mine\n", "areas")
	artifactWant(t, w, 0, "other.txt\n", "consumer-file")
}

func TestPathsArtifactOtherTree(t *testing.T) {
	w, _ := basetest.World(t, basetest.In("sub"))
	artifactTree(t, w.Root, "core/skills/ai-dlc")
	other := filepath.Join(w.Root, "other")
	artifactPut(t, other, ".claude/skills/ai-dlc/artifact-path-grammar.md", "```scan-roots\nx\n```\nareas:\n  x\n")
	artifactPut(t, other, ".claude/skills/ai-dlc/layer-contract.yaml", artifactContractText)
	artifactPut(t, other, "declared/paths.txt", "areas:\n  y\n")

	artifactWant(t, w, 0, "out/a\nout/b\nout/c\n", "areas")
	artifactWant(t, w, 0, "x\ny\n", "areas", "--root", other)
	artifactWant(t, w, 0, "x\ny\n", "--root", "../other", "areas")

	// A caller's grammar is relative to where the caller stands, not to the tree.
	g := artifactPut(t, w.Root, "sub/g.md", "```scan-roots\nz\n```\nareas:\n  z\n")
	artifactWant(t, w, 0, "y\nz\n", "areas", "--root", other, "--grammar", "g.md")
	artifactWant(t, w, 0, g+"\n", "grammar-file", "--root", other, "--grammar", "g.md")
}

// --root and --grammar are the paths the system resolves: a ".." after a link climbs from where the link
// leads, into the tree whose declarations are then the ones read. A root that does not resolve is refused,
// never read as the tree its text names.
func TestPathsArtifactThroughALink(t *testing.T) {
	for _, l := range artifactLayouts {
		w, _ := basetest.World(t, l.opts...)
		far := filepath.Join(w.Root, "far")
		artifactTree(t, w.Root, l.skill) // beside the link: scan-roots src and out
		artifactTree(t, far, l.skill)
		grammar := artifactPut(t, far, l.skill+"/artifact-path-grammar.md", "```scan-roots\nfarroot\n```\nareas:\n  far/a\n")
		if err := os.MkdirAll(filepath.Join(far, "deep"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(far, "deep"), filepath.Join(w.Root, "ln")); err != nil {
			t.Fatal(err)
		}
		artifactWant(t, w, 0, "src\nout\n", "scan-roots")
		artifactWant(t, w, 0, "farroot\n", "scan-roots", "--root", "ln/..")
		artifactWant(t, w, 0, "farroot\n", "scan-roots", "--root", w.Root+"/ln/..")
		artifactWant(t, w, 0, "farroot\n", "scan-roots", "--grammar", "ln/../"+l.skill+"/artifact-path-grammar.md")
		artifactWant(t, w, 0, grammar+"\n", "grammar-file", "--grammar", "ln/../"+l.skill+"/artifact-path-grammar.md")
		artifactWant(t, w, 2, "", "scan-roots", "--root", "nope/../far")
		// The consumer's file, named in the contract, is read as the system resolves it under the tree.
		artifactPut(t, w.Root, l.skill+"/layer-contract.yaml", "x: y\nconsumer_artifact_paths_file: ln/../declared/paths.txt\n")
		artifactPut(t, far, "declared/paths.txt", "areas:\n  far/only\n")
		if got, r := artifactRun(w, "areas"); r.Exit != 0 || !strings.Contains(got, "far/only\n") || strings.Contains(got, "out/c\n") {
			t.Errorf("the consumer's file through the link: exit %d %q", r.Exit, got)
		}
	}
}
