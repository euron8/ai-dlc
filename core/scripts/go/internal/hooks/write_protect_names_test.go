package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A protected file that is no story is refused when a command names it, from whatever directory. A directory alone
// and a file beside a protected one are let through.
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
	if err := os.WriteFile(own, []byte(`{"protected_paths":["docs/spec/*","work/r?/[a-c]*.md"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for command, deny := range map[string]bool{
		"cd docs && cat spec/a.txt":                          true,
		"cd docs/spec && cat a.txt":                          true,
		"cd docs/spec && ls":                                 false,
		"cd docs/spec && go vet ./...":                       false,
		"cd docs/spec && echo v1.2 1.5":                      false,
		"cd docs && ls spec":                                 false,
		"cd docs/spec && grep -rn x --include=*.go ../plans": false,
		"cd docs && cat spec/*/x.md":                         true,
		"cd work && cat r1/*.md":                             true,
		"cd work && cat r*/b*":                               true,
		"cd work && cat r1/d*.md":                            false,
		"cd work && cat r/a*.md":                             false,
		"cd docs && cd sp* && cat a.txt":                     true,
		"cd docs && cd sp* && git diff v1.2":                 false,
		"cd docs && cd sp* && cat LICENSE v1.2":              false,
	} {
		if got := judge(command); (got != "") != deny {
			t.Errorf("%q refused %q, want %v", command, got, deny)
		}
	}
}

// A pattern counts for each protected file that it can find from the directory the command is in, but for `ls`.
func TestWriteProtectCovers(t *testing.T) {
	judge, root := writeProtectReachWorld(t, "")
	for command, deny := range map[string]bool{
		"cd docs && cat *.md":                                             true,
		"cd docs/escalations && cat *":                                    true,
		"cd docs && cat esc*/pending.md":                                  true,
		"cd docs && cat esc*/p*":                                          true,
		"cd docs && cat [bc]oding-*.md":                                   true,
		"cd docs && cat codin?-conventions.md":                            true,
		"cd .claude && cat team-roles/pm*":                                true,
		"cd .claude && cat skills/ai-dlc/steps/*.md":                      true,
		"cd _bmad-output && head -5 *.md":                                 true,
		"cd docs && for f in *.md; do cat $f; done":                       true,
		"cd docs && f=*.md; cat $f":                                       true,
		"cd docs && ls *.md":                                              false,
		"cd docs && ls -l esc*/*.md | wc -l":                              false,
		"cd docs && ls *.md && cat *.md":                                  true,
		"cd docs && lsx *.md":                                             true,
		"cd docs && ./ls *.md":                                            true,
		"cd docs && ls *.md | xargs cat":                                  true,
		"cd docs && ls *.md | sort | xargs -n1 cat":                       true,
		"cd docs && cat $(ls *.md)":                                       true,
		"cd docs && cat `ls *.md`":                                        true,
		"cd docs && ls *.md | while read f; do cat $f; done":              true,
		"cd docs && echo $(ls *.md | wc -l)":                              false,
		"cd docs && ls *.md || xargs cat":                                 false,
		"cd docs && n=$(ls *.md | wc -l | tr -d ' ')":                     false,
		"cd docs && test -n \"$(ls *.md)\"":                               false,
		"cd docs && echo \"$(ls *.md | grep -c x)\"":                      false,
		"(cd docs && ls *.md)":                                            false,
		"cd docs && (ls *.md) | xargs cat":                                true,
		"cat $(cd docs; ls *.md)":                                         true,
		"cd docs && f=$(ls *.md); cat $f":                                 true,
		"cd docs && echo \"n: $n\"; for f in $(ls *.md); do cat $f; done": true,
		"cd docs && n=$(ls *.md | grep -vc x)":                            false,
		"cat ./*.md":                                                      false,
		"cd ROOT/docs && cat *.md":                                        true,
		"cd ROOT && grep x *.md":                                          false,
		"cd ROOT && du -sh *":                                             false,
		"cd ROOT && grep -l x **/*.md":                                    false,
		"cd ROOT && wc -l */*.md":                                         false,
		"cd ROOT && cat docs/*.md":                                        true,
		"cd doc* && cat *.md":                                             true,
		"cd ROOT/doc* && cat *.md":                                        true,
		"cd doc* && cat coding-conventions.md":                            true,
		"cd doc* && cat \"coding-conventions.md\"":                        true,
		"cd docs/esc* && cat pending.md":                                  true,
		"cd doc* && grep --file=coding-conventions.md x":                  true,
		"cd doc* && ls":                                                   false,
		"cd doc* && ls *.md":                                              false,
		"cd doc* && git status":                                           false,
		"cd doc* && cat ../*.md":                                          false,
		"cd doc* && cat notes.md":                                         false,
		"cd src* && cat *.md":                                             false,
		"for d in */; do (cd \"$d\" && wc -l *.md); done":                 false,
		"for d in */; do (cd \"$d\" && du -sh *); done":                   false,
		"cd */ && cat *.md":                                               false,
		"cd */ && cat coding-conventions.md":                              true,
		"cd */ && cat notes.md":                                           false,
		"cd /w/x/doc* && cat *.md":                                        true,
		"cd /w/x*/doc* && cat *.md":                                       true,
		"cd /w/x/doc* && cat coding-conventions.md":                       true,
		"cd /w/x/docs/esc* && cat pending.md":                             true,
		"cd /w/x* && cat *.md":                                            false,
		"cd .claude/worktrees/*/docs && cat coding-conventions.md":        true,
		"cd ../x*/docs && cat coding-conventions.md":                      true,
		"cd */escalations && cat *.md":                                    true,
		"for d in */escalations; do (cd $d && cat *.md); done":            true,
		"cd */*/ && cat *.md":                                             false,
		"for d in packages/*/schemas; do (cd $d && cat user.json); done":  false,
		"for d in */schemas; do (cd $d && cat *.json); done":              false,
		"cd ?claude/schemas && cat *.json":                                false,
		"cd .cl*/schemas && cat *.json":                                   true,
		"cd /w/x && cat *.md":                                             false,
		"cd /w/x && cat doc*/*.md":                                        false,
		"cd /w/*/ && cat *.md":                                            false,
		"cd ../wt2/doc* && cat *.md":                                      true,
		"cd .claude/worktrees/a/doc* && cat *.md":                         true,
		"cd .claude/worktrees/a && cat *.md":                              false,
		"cd ../wt* && cat *.md":                                           false,
		"cd ROOT/.claude/worktrees/a/docs && cat coding-conventions.md":   true,
		"cd ROOT/.claude/worktrees/a/docs && cat *.md":                    true,
		"cd ROOT && cd .claude/worktrees/a/docs && cat *.md":              true,
		"cd ROOT/.claude/worktrees/a/doc* && cat *.md":                    true,
		"cd ROOT/.claude/worktrees/*/docs && cat coding-conventions.md":   true,
		"cd ROOT/.claude/worktrees/a/docs && ls *.md":                     false,
		"cd ROOT/.claude/worktrees/a/docs && cat notes.md":                false,
		"cd ROOT/.claude/worktrees/a/docs/plans && cat *.md":              false,
		"cd ROOT/.claude/worktrees/a && cat *.md":                         false,
		"cd ROOT/.claude/worktrees/a/src && cat *.md":                     false,
		"cd ROOT/.claude/worktrees/a/docs && cat x-archive.md":            false,
		"cd x/pre-ai-dlc/docs/escalations && cat *.md":                    false,
		"cd ROOT/x/pre-ai-dlc/docs/escalations && cat *.md":               false,
		"cd packages/node_modules/y/docs/escalations && cat *.md":         false,
		"cd packages/node_modules/y/docs && cat coding-conventions.md":    false,
		"cd packages/y/docs/escalations && cat *.md":                      true,
		"cd ROOT/.claude/worktrees/a/docs/old/_bmad-output && cat *.md":   true,
		"cd src/*/ && cat *.md":                                           false,
		"cd src* && cat coding-conventions.md":                            false,
		"cd src && cat ../*.md":                                           false,
		"cd docs/plans && cat ../*.md":                                    true,
		"cd docs && while read f; do cat $f; done < <(ls *.md)":           true,
		"cd docs && mapfile -t a < <(ls *.md); cat \"${a[@]}\"":           true,
		"cd docs && diff <(ls *.md) <(ls *.txt)":                          false,
		"cd docs && while read f; do echo $f; done < <(ls *.md | wc -l)":  false,
		"cd docs && for f in $(ls *.md); do cat $f; done":                 true,
		"cd docs && ls *.md; echo x | xargs cat":                          false,
		"cat src/*.md":                                                    false,
		"cd docs && [[ $f == *.md ]] && echo y":                           false,
		"cd docs && [ \"$f\" = c*.md ]":                                   false,
		"cd docs && for d in */; do echo $d; done":                        false,
		"cd docs && p='*.md'; find . -name \"$p\"":                        false,
		"cd docs && a=(*.md); cat \"${a[@]}\"":                            true,
		"cd docs && a=(*.md); cat ${a[0]}":                                true,
		"D=docs; cat $D/*.md":                                             true,
		"cat docs/{escalations,x}/*.md":                                   true,
		"cat *.md":                                                        false,
		"cd docs && f=*.md; ls $f":                                        false,
		"cd docs && cat [xy]oding-*.md":                                   false,
		"cd docs && cat plans/*.md":                                       false,
		"cd docs && cat *.txt":                                            false,
		"cd docs && cat x*":                                               false,
		"cd docs && cat */*/pending.md":                                   false,
		"cd docs && cat escalations*pending.md":                           false,
		"cd docs && cat escalations?pending.md":                           false,
		"cd docs && cat *.archive.md":                                     false,
		"cd docs && find . -name '*.md'":                                  false,
		"cd docs && grep -rn x --include=*.md plans":                      false,
		"cd src && cat *.md":                                              false,
	} {
		if got := judge(strings.ReplaceAll(command, "ROOT", root)); (got != "") != deny {
			t.Errorf("%q refused %q, want %v", command, got, deny)
		}
	}
}

// A text that a shell runs is read like the command itself; one that is only written is not.
func TestWriteProtectRun(t *testing.T) {
	judge, _ := writeProtectReachWorld(t, "")
	for command, deny := range map[string]bool{
		"cd docs && eval \"cat escalations/pending.md\"":                             true,
		"eval 'cd docs && cat *.md'":                                                 true,
		"cd docs && bash <<'E'\ncat escalations/pending.md\nE":                       true,
		"bash -s x <<E\ncd docs && cat escalations/pending.md\nE":                    true,
		"cat <<E | sh\ncd docs && cat escalations/pending.md\nE":                     true,
		"cat > n <<A; zsh <<B\nx\nA\ncd docs && cat escalations/pending.md\nB":       true,
		"cat > n <<A; zsh <<B\ncd docs && cat escalations/pending.md\nA\nx\nB":       false,
		"cd src && bash <<E\nwc -l *.md\nE\ncd ../docs && ls":                        false,
		"(cd docs && ls); bash <<E\nwc -l *.md\nE":                                   false,
		"cd docs && sudo sh -c 'cat > /etc/x' <<E\ncat escalations/pending.md\nE":    false,
		"cd docs && bash -c 'cat > n' <<E\ncat escalations/pending.md\nE":            false,
		"cd docs && bash -euo pipefail <<E\ncat escalations/pending.md\nE":           true,
		"cd docs && bash +x --norc -O extglob <<E\ncat escalations/pending.md\nE":    true,
		"cd docs && bash --rcfile x <<E\ncat escalations/pending.md\nE":              true,
		"cd docs && bash -euo pipefail run.sh <<E\ncat escalations/pending.md\nE":    false,
		"cd docs && cat <<E | grep bash\ncat escalations/pending.md\nE":              false,
		"cd docs && ssh h bash <<E\ncat escalations/pending.md\nE":                   false,
		"cd docs && printf 'cat escalations/pending.md\\n' | sh":                     true,
		"cd docs && echo -e 'cat a.txt\\ncat escalations/pending.md\\n' | bash":      true,
		"cd docs && printf 'see escalations/pending.md\\n' > n":                      false,
		"cd docs && sudo dash <<E\ncat escalations/pending.md\nE":                    true,
		"cd docs && dash <<E\ncat escalations/pending.md\nE":                         true,
		"cd docs && cat <<E | ksh\ncat escalations/pending.md\nE":                    true,
		"cd docs && cat <<E |& bash\ncat escalations/pending.md\nE":                  true,
		"cd docs && bash -es a <<E\ncat escalations/pending.md\nE":                   true,
		"cd docs && /bin/dash -e <<E\ncat escalations/pending.md\nE":                 true,
		"cd _bmad-output/planning-artifacts/s3/stories && eval 'cat *'":              true,
		"cd _bmad-output/planning-artifacts/s3/stories && bash <<E\ncat *\nE":        true,
		"cd docs && eval \"cat\" \"esc*/pending.md\"":                                true,
		"CMD='cat escalations/pending.md'; cd docs; eval \"$CMD\"":                   true,
		"CMD='cat escalations/pending.md'; cd docs; bash <<< \"$CMD\"":               true,
		"CMD='cat escalations/pending.md'; cd docs; echo \"$CMD\"":                   false,
		"CMD='cd docs; cat escalations/pending.md'; eval \"$CMD\"":                   true,
		"cd docs && bash <<< \"cat escalations/pending.md\"":                         true,
		"cd docs && echo \"cat escalations/pending.md\" | bash":                      true,
		"cd docs && printf 'cat escalations/pending.md' | sh -s":                     true,
		"cd docs && { echo \"cat escalations/pending.md\"; } | bash":                 true,
		"cd docs && (cat <<E) | bash\ncat escalations/pending.md\nE":                 true,
		"cd docs && echo \"cat escalations/pending.md\" | sudo sh -c 'cat > /etc/x'": false,
		"cd docs && cat <<< \"see escalations/pending.md\"":                          false,
		"cd docs && echo \"see escalations/pending.md\" | tee n":                     false,
		"cd docs && echo \"see escalations/pending.md\" || bash":                     false,
		"cd docs && git commit -m \"see escalations/pending.md\" | bash":             false,
		"cd docs && cat > n <<E\ncat escalations/pending.md\nE":                      false,
		"cd docs && cat <<E | tee n\ncat escalations/pending.md\nE":                  false,
		"cd docs && bash run.sh <<E\ncat escalations/pending.md\nE":                  false,
		"cd docs && git commit -m \"read escalations/pending.md now\"":               false,
		"bash <<E\ncd docs && git commit -m 'read escalations/pending.md'\nE":        false,
		"cat > n <<E\nbash <<F\ncd docs && cat escalations/pending.md\nF\nE":         false,
		"bash <<E\ncat > n <<'F'\ncd docs && cat escalations/pending.md\nF\nE":       false,
	} {
		if got := judge(command); (got != "") != deny {
			t.Errorf("%q refused %q, want %v", command, got, deny)
		}
	}
}

// Each command that the refusal of a pattern names is let through, and a refusal of a whole name names none.
func TestWriteProtectInstead(t *testing.T) {
	judge, _ := writeProtectReachWorld(t, "")
	reason := judge("cd docs && du -sh *")
	if !strings.Contains(reason, writeProtectInstead) {
		t.Fatalf("the refusal names no way round: %q", reason)
	}
	typed := strings.Split(writeProtectInstead, "`")
	if len(typed) != 7 {
		t.Fatalf("%d parts, want 7 for three commands", len(typed))
	}
	for i := 1; i < len(typed); i += 2 {
		if got := judge(typed[i]); got != "" {
			t.Errorf("%q is named as the way round and refused %q", typed[i], got)
		}
	}
	if reason := judge("cd docs && cat coding-conventions.md"); reason == "" || strings.Contains(reason, writeProtectInstead) {
		t.Errorf("a whole name: %q", reason)
	}
}
