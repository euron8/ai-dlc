package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A protected file that is no story is refused when a command names it, from whatever directory. A directory alone,
// a pattern and a file beside a protected one are let through.
func TestWriteProtectNames(t *testing.T) {
	judge, root := writeProtectReachWorld(t, "")
	for command, deny := range map[string]bool{
		"cd docs && cat escalations/pending.md":                              true,
		"cd docs/escalations && cat pending.md":                              true,
		"cd docs && cat coding-conventions.md":                               true,
		"cd docs; cat ./escalations//pending.md":                             true,
		"cd docs/adr && cat ../escalations/pending.md":                       true,
		"cd ROOT/docs && head -5 escalations/pending.md":                     true,
		"pushd docs && cat escalations/pending.md":                           true,
		"cd docs && f=pending.md; cat escalations/$f":                        true,
		"git -C docs show HEAD:escalations/pending.md":                       true,
		"x || cd docs; cat escalations/pending.md":                           true,
		"cd _bmad-output && cat pipeline-snapshot.md":                        true,
		"cd _bmad-output && cat audit-anchors.md":                            true,
		"cd _bmad-output/implementation-artifacts && tail gate-log.md":       true,
		"cd _bmad-output/implementation-artifacts && cat sprint-status.yaml": true,
		"cd _bmad-output && grep x planning-artifacts/sprint-status.yaml":    true,
		"cd .claude && cat team-roles/pm.md":                                 true,
		"cd .claude && cat schemas/sprint-status.json":                       true,
		"cd .claude && cat skills/ai-dlc/steps/plan.md":                      true,
		"cd docs && sh -c 'cat escalations/pending.md'":                      true,
		"sh -c 'cd docs && cat escalations/pending.md'":                      true,
		"cd docs && cat \"escalations/pending.md\"":                          true,
		"D=docs; cat $D/escalations/pending.md":                              true,
		"cat docs/{adr,escalations}/pending.md":                              true,
		"cd docs && git add coding-conventions.md":                           true,
		"F='index.md coding-conventions.md'; cd docs; cat $F":                true,
		"cd docs && ls": false,
		"cd _bmad-output/planning-artifacts/s3/stories && ls | sed 's/.md//'":                        false,
		"cd _bmad-output/planning-artifacts/s3/stories && ls | sed 's/\\.md//'":                      false,
		"cd docs/escalations && ls | sed 's/.md/.txt/'":                                              false,
		"F='index.md notes.md'; cd docs; cat $F":                                                     false,
		"x || cd a; x || cd b; x || cd c; x || cd d; x || cd e; ls " + strings.Repeat("a.go ", 2000): false, // many words, none a name
		"cd .claude && ls ./skills/ai-dlc/steps":                                                     false,
		"cd docs && ls escalations":                                                                  false,
		"cd docs && ls *.md":                                                                         false,
		"cd docs && cat README.md":                                                                   false,
		"cd docs && cat escalations/other.md":                                                        false,
		"cd docs && cd .. && cat pending.md":                                                         false,
		"cd docs; cd /tmp; cat coding-conventions.md":                                                false,
		"(cd docs); cat coding-conventions.md":                                                       false,
		"cd docs && cat ../coding-conventions.md":                                                    false,
		"cd docs && cat coding-conventions.md.bak":                                                   false,
		"cd _bmad-output && cat pipeline-snapshot.archive.md":                                        false,
		"cd _bmad-output && cat gate-log.md":                                                         false,
		"cd _bmad-output/planning-artifacts && ls s3":                                                false,
		"cd .claude && ls skills":                                                                    false,
		"cd .claude && ls team-roles schemas":                                                        false,
		"cd .claude && ls skills/ai-dlc":                                                             false,
		"cd .claude && ls skills/ai-dlc/steps":                                                       false,
		"cd .claude && cat settings.json":                                                            false,
		"cd .claude && cat skills/other/notes.md":                                                    false,
		"cd docs && git commit -m 'fix escalations/pending.md now'":                                  false,
		"cd docs && perl -pi -e 's/x y/escalations\\/pending.md/' a.txt":                             false,
		"cd docs && cat > /tmp/n <<'E'\nread escalations/pending.md\nE\n":                            false,
		"cat coding-conventions.md":                                                                  false,
	} {
		command = strings.ReplaceAll(command, "ROOT", root)
		if got := judge(command); (got != "") != deny {
			t.Errorf("%q refused %q, want %v", command, got, deny)
		}
	}
	if got := judge("cd docs && cat escalations/pending.md"); !strings.Contains(got, "docs/escalations/pending.md") {
		t.Errorf("the refusal names no path from the root: %q", got)
	}
}

// A project may protect every name in a directory: a word there that is no file is let through all the same.
func TestWriteProtectNamesOwn(t *testing.T) {
	judge, root := writeProtectReachWorld(t, "")
	own := filepath.Join(root, ".claude/skills/ai-dlc/extensions/protected-paths.json")
	if err := os.MkdirAll(filepath.Dir(own), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(own, []byte(`{"protected_paths":["docs/spec/*"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for command, deny := range map[string]bool{
		"cd docs && cat spec/a.txt":     true,
		"cd docs/spec && cat a.txt":     true,
		"cd docs/spec && ls":            false,
		"cd docs/spec && go vet ./...":  false,
		"cd docs/spec && echo v1.2 1.5": false,
		"cd docs && ls spec":            false,
	} {
		if got := judge(command); (got != "") != deny {
			t.Errorf("%q refused %q, want %v", command, got, deny)
		}
	}
}
