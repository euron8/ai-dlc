package state

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
)

// Every path the check refuses the migration moves or names with a reason; what it moves is where the check no
// longer refuses it, and with these ids it stays there.
func TestSyncPathsAnswersTheCheck(t *testing.T) {
	basetest.Beside(t)
	for _, ids := range [][]string{nil, {"s7-notes", "adr-s8", "S8"}} {
		syncPathsAnswers(t, ids...)
	}
}

func syncPathsAnswers(t *testing.T, ids ...string) {
	t.Helper()
	r := syncPathsTestRules(ids...)
	r.Roots = append(r.Roots, "stories", "docs/s7-root")
	class := func(p string) string {
		return checks.ArtpathClassify(checks.ArtpathInput{Paths: []string{p}, Areas: r.Areas, ScanRoots: r.Roots, NotSprintIDs: ids})[0].Class
	}
	headers := map[string]syncPathsHeader{"no line": {}, "unread": {Unread: true}, "no number": {Spoke: true},
		"7": {Spoke: true, Sprint: "7"}, "9": {Spoke: true, Sprint: "9"}}
	dirs := []string{"", "s7/", "s8/", "s007/", "S7/", "s7-notes/", "stories/", "epics/"}
	moved, named := 0, 0
	for _, top := range []string{syncPathsHome, syncPathsTestPlan, "docs/retro", "stories", "docs/s7-root"} {
		for _, a := range dirs {
			for _, b := range dirs {
				for _, c := range dirs {
					for _, name := range []string{"s7-kind.md", "kind.md", "story-7-1-x.md", "story-07-1-x.md", "story-8.md",
						"story-1234567-1-x.md", "bug-7-x.md", "s7.md", "s7-notes-s9.md", "ADR-S8-x.md",
						"story-7-1-2fa.md", "story-s8-8-1.md", "sprint--7-s8.md"} {
						p := top + "/" + a + b + c + name
						for said, h := range headers {
							if said != "no line" && !checks.ArtpathLegacyStory(p) {
								continue
							}
							s := syncPathsDecide(r, p, h)
							if class(p) == checks.ArtpathNonconforming {
								switch {
								case s.Dest != "":
									moved++
								case s.Text != "":
									named++
								default:
									t.Errorf("%s (%s, ids %q) is refused by the check, and not moved or named", p, said, ids)
								}
							}
							if s.Dest == "" {
								continue
							}
							if got := class(s.Dest); got == checks.ArtpathNonconforming || got == checks.ArtpathAmbiguous {
								t.Errorf("%s (%s) is moved to %s, which is %s", p, said, s.Dest, got)
							}
							if again := syncPathsDecide(r, s.Dest, h); again != (syncPathsAnswer{}) {
								t.Errorf("%s (%s) is moved to %s, and then %+v", p, said, s.Dest, again)
							}
						}
					}
				}
			}
		}
	}
	t.Logf("ids %q: of the paths the check refuses, %d moved and %d named", ids, moved, named)
	if moved == 0 || named == 0 {
		t.Error("nothing was compared")
	}
}

// The two verbs on one tree: after the migration the check refuses only what the migration named.
func TestSyncPathsThenCheck(t *testing.T) {
	basetest.Beside(t)
	const nested = syncPathsHome + "/stories/s8/stories/"
	x := syncPathsNew(t, map[string]string{
		"docs/reviews/s3-x.md":        "x\n",
		"docs/reviews/s4/x.md":        "x\n",
		nested + "story-8-1-x.md":     "x\n",
		nested + "story-8-2-other.md": "**Sprint:** TBD\n",
	})
	check := func(want ...string) {
		t.Helper()
		got := base.Call(x.w, checks.ArtpathVerb)
		var paths []string
		for _, f := range got.Findings {
			paths = append(paths, f.Path)
		}
		if strings.Join(paths, "\n") != strings.Join(want, "\n") || (got.Exit == 1) != (len(want) > 0) || got.Exit > 1 {
			t.Errorf("exit %d, refused %q, want %q\n%s", got.Exit, paths, want, got.PrintedErr)
		}
	}
	check(nested+"story-8-1-x.md", nested+"story-8-2-other.md", "docs/reviews/s3-x.md")
	r := SyncArtifactPaths(x.w, []string{"--apply"})
	x.want(r, 0, "applied")
	if got := syncPathsRulesOf(r); got != "story-no-sprint "+nested+"story-8-2-other.md" {
		t.Errorf("the migration named:\n%s", got)
	}
	if !x.has(nested+"story-1-x.md") || !x.has("docs/reviews/s3/x.md") {
		t.Errorf("not where they belong:\n%s", x.git("ls-files"))
	}
	x.commit()
	check(nested + "story-8-2-other.md")
}
