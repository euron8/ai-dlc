package jointest

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// writeOwedDeny is the reason a call was refused, "" when it was let through.
func writeOwedDeny(got map[string]any) string {
	spec, _ := got["hookSpecificOutput"].(map[string]any)
	if spec == nil || writeJoinStr(spec, "permissionDecision") != "deny" {
		return ""
	}
	return writeJoinStr(spec, "permissionDecisionReason")
}

// A path the Write arm of the artifact-path guard refuses is one the push's path check refuses, or says it cannot read
// (it then stops too). The two kinds of path made here that the check names and does not refuse are held by their form:
// a sprint directory that stands directly under a scan root and is no area, and a story whose stories/ directory has no
// sprint directory above it and whose name opens with two numbers, the first of them another sprint. No path that names
// its sprint in its file name alone is let through and refused by the check.
func TestWriteOwedPathCheck(t *testing.T) {
	w, c := writeJoinWorld(t)
	skill := w.Root + "/.claude/skills/ai-dlc/"
	grammar, err := os.ReadFile(filepath.Join(installDistRoot(t), "core/skills/ai-dlc/artifact-path-grammar.md"))
	if err != nil {
		t.Fatal(err)
	}
	writeJoinPut(t, w.Root+"/.claude/.ai-dlc-version", "1\n")
	writeJoinPut(t, skill+"artifact-path-grammar.md", string(grammar))
	writeJoinPut(t, skill+"layer-contract.yaml", "consumer_artifact_paths_file: .claude/skills/ai-dlc/artifact-paths.md\n")
	writeJoinPut(t, skill+"artifact-paths.md", "not-sprint-ids:\n  s93-2\n")
	var in checks.ArtpathInput
	if in.ScanRoots, err = base.ArtifactScanRoots(w, w.Root, ""); err != nil {
		t.Fatal(err)
	}
	if in.Areas, err = base.ArtifactAreas(w, w.Root, ""); err != nil {
		t.Fatal(err)
	}
	if in.NotSprintIDs, err = base.ArtifactNotSprintIDs(w, w.Root); err != nil || len(in.NotSprintIDs) != 1 {
		t.Fatal(in.NotSprintIDs, err)
	}
	// One scan root of one name, one of two, and an area below the first.
	var bases []string
	single := ""
	for _, r := range in.ScanRoots {
		if !strings.Contains(r, "/") && single == "" {
			single = r
			bases = append(bases, r)
		}
	}
	for _, list := range [][]string{in.ScanRoots, in.Areas} {
		if i := slices.IndexFunc(list, func(p string) bool { return strings.Contains(p, "/") && !slices.Contains(bases, p) }); i >= 0 {
			bases = append(bases, list[i])
		}
	}
	if single == "" || len(bases) != 3 {
		t.Fatalf("the grammar's roots %v and areas %v", in.ScanRoots, in.Areas)
	}

	dirs := []string{"", "s3/", "s4/", "s03/", "S3/", "sprint-3/", "s3-x/", "sub/", "sub/s3/", "s3/sub/", "stories/", "s3/stories/", "sub/stories/x/", "stories/s3/"}
	names := []string{"x.md", "s3-x.md", "x-s3.md", "x-s3-y.md", "x.s3.md", "s3.md", "S3-x.md", "sprint-3-x.md", "sprint-s3-x.md", "s03-x.md", "s3-s4-x.md",
		"s93-2-x.md", "s93-2-s3.md", "s99999999999999999999-x.md", "story-3-2-s3.md", "story-1-2-s3.md", "story-2-s3-x.md", "\u00e9-s3.md",
		"s3-x y.md", "s3-x,y.md", "s3-x\ty.md", "s3-x.md\r"}
	// Nothing is ignored in this project: git is asked for the first path, and its answer stands for every other.
	git, asked := w.Run, false
	w.Run = func(c base.Cmd) base.Out {
		if len(c.Argv) < 2 || c.Argv[0] != "git" || c.Argv[1] != "check-ignore" {
			return git(c)
		}
		if !asked {
			asked = true
			if out := git(c); out.Err != nil || out.Exit != 1 {
				t.Errorf("%v: exit %d %v", c.Argv, out.Exit, out.Err)
				return out
			}
		}
		return base.Out{Exit: 1}
	}
	slot := regexp.MustCompile(`^(s|S|sprint-)[0-9]+/`)
	twoNumbers := regexp.MustCompile(`(^|/)stories/((x|s3)/)?story-1-2-s3\.md$`)
	count := map[string]int{}
	for _, b := range bases {
		for _, d := range dirs {
			for _, n := range names {
				rel := b + "/" + d + n
				deny := writeOwedDeny(writeJoinRun(t, w, c, "PreToolUse", map[string]any{"tool_name": "Write",
					"tool_input": map[string]any{"file_path": w.Root + "/" + rel, "content": "x\n"}}))
				in.Paths = []string{rel}
				class := checks.ArtpathClassify(in)[0].Class
				if deny == "" {
					count["let through, "+class]++
					if class == checks.ArtpathNonconforming && d == "" {
						t.Errorf("%s is let through and names its sprint in its file name alone", rel)
					}
					continue
				}
				count["refused, "+class]++
				want := checks.ArtpathNonconforming
				if b == single && slot.MatchString(d) {
					want = checks.ArtpathNoArea
				}
				if twoNumbers.MatchString(d+n) && !strings.HasPrefix(d, "s3/") {
					want = checks.ArtpathAmbiguous
				}
				if n == "sprint-s3-x.md" { // a token whose number cannot be read
					want = checks.ArtpathSelfCheck
				}
				if class != want {
					t.Errorf("%s is refused and the path check says %s, not %s", rel, class, want)
				}
			}
		}
	}
	if !asked {
		t.Error("git was never asked whether a path is ignored")
	}
	for _, kind := range []string{"refused, " + checks.ArtpathNonconforming, "refused, " + checks.ArtpathNoArea,
		"refused, " + checks.ArtpathAmbiguous, "refused, " + checks.ArtpathSelfCheck, "let through, " + checks.ArtpathConforming} {
		if count[kind] == 0 {
			t.Errorf("no path is %s: %v", kind, count)
		}
	}
}
