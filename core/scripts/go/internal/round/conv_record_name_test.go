package round

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"

	"ai-dlc/internal/basetest"
)

func TestConvRecordUnusableFix(t *testing.T) {
	const rename = "Fix: rename the record so its path holds no blank and cite it again."
	for p, want := range map[string]string{
		"d/x y.md":          rename,
		"d e/x.md":          "Fix: move the series out of d e to a path with no blank, or cite the record under such a path.",
		"/a b/c/x y.md":     "Fix: move the series out of /a b/c to a path with no blank, or cite the record under such a path.",
		"d/x[1].md":         "Fix: rename the record so its name holds none of * ? [ and cite it again.",
		"d/x*.md":           "Fix: rename the record so its name holds none of * ? [ and cite it again.",
		"d/x?.md":           "Fix: rename the record so its name holds none of * ? [ and cite it again.",
		"d/x [1].md":        rename,
		"d/x]{1}~$.md":      "",
		"d/\u00e9\u00a0.md": "",
	} {
		got := convRecordUnusable(p)
		if (got == "") != (want == "") || !strings.HasSuffix(got, want) || strings.Count(got, "Fix: ") > 1 {
			t.Errorf("%q: %q, want %q", p, got, want)
		}
	}
}

func TestConvReleaseList(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"d/a.md d/b.md", "d/a.md d/b.md"},
		{"d/x[1].md", "d/x[1].md"},
		{"d/x1.md d/x[1].md", "d/x1.md d/x1.md"},
		{"d/x2.md d/x[1].md", "d/x2.md d/x[1].md"},
		{"d/x*.md d/x1.md d/y.md", "d/x*.md d/x1.md d/x1.md d/y.md"},
		{"d/x?.md d/x1.md d/x22.md", "d/x?.md d/x1.md d/x1.md d/x22.md"},
		{"d/x1.md d/x2.md d/x[!1].md", "d/x1.md d/x2.md d/x2.md"},
		{"d/x[1.md d/x1.md", "d/x[1.md d/x1.md"},
		{"d/x[*.md d/x[1.md d/x1.md", "d/x[*.md d/x[1.md d/x[1.md d/x1.md"},
	} {
		if got := strings.Join(convReleaseList(strings.Split(c.in, " ")), " "); got != c.want {
			t.Errorf("%s: %s, want %s", c.in, got, c.want)
		}
	}
	if got := convReleaseList([]string{"d/x y.md", "d/x\ty[1].md", "d/z.md"}); !reflect.DeepEqual(got, []string{"d/z.md"}) {
		t.Errorf("blanks: %q", got)
	}
}

// A record whose name is a pattern lifts nothing and is counted as a release, itself or as what it matches.
func TestConvRecordPatternName(t *testing.T) {
	basetest.Beside(t)
	build := func(first, second string) *convScene {
		s := convSceneNew(t)
		s.approves(1, 2)
		s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "a")
		s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b", "resolves_divergence: "+first)
		s.put(s.dir+"/"+first, convSceneRecord("CHANGE_APPROACH", 1, "a", "b"))
		s.put(s.dir+"/"+second, convSceneRecord("CHANGE_APPROACH", 2, "b", "c"))
		return s
	}
	for _, c := range []struct {
		name, first, second string
		top                 int
	}{
		{"it matches no other", "w-resolution-p1.md", "x[1]-resolution-p2.md", 1},
		{"it matches another", "x1-resolution-p2.md", "x[1]-resolution-p2.md", 0},
	} {
		s := build(c.first, c.second)
		s.want(c.name+", counted", "CEILING")
		s.c.SetEnv(ConvReleaseCeilingEnv, "2")
		r := s.want(c.name, "DIVERGENT")
		if convSceneArms(r.Findings) != "f" || r.Findings[0].Path != s.dir+"/"+c.second || !strings.Contains(r.Findings[0].Text, "none of * ? [") {
			t.Errorf("%s: %+v", c.name, r.Findings)
		}
		if g := s.gate(); g.core.Releases != 2 || g.core.ReleaseTop != c.top || g.core.Resolved {
			t.Errorf("%s: %+v", c.name, g.core)
		}
		os.Rename(s.dir+"/"+c.second, s.dir+"/z-resolution-p2.md")
		if r := s.want(c.name+", renamed", "RESOLVED"); len(r.Findings) != 0 || s.gate().core.Releases != 2 {
			t.Errorf("%s: renamed: %+v", c.name, r.Findings)
		}
	}
}

// A blank in the directory: found there a record resolves nothing, cited by a pass it does.
func TestConvRecordBlankDirectory(t *testing.T) {
	basetest.Beside(t)
	for _, dir := range []string{"/my s7", "/mys7"} {
		s := convSceneNew(t)
		s.approves(1, 2)
		s.dir = s.w.Root + "/" + record.OutputName + "/planning-artifacts" + dir
		blank := strings.Contains(dir, " ")
		s.pass(1, "EXIT_CONDITION_NOT_MET", 1, 0, "a")
		s.pass(2, "DIVERGENT_HARD_BLOCK", 2, 0, "b")
		s.rec("CHANGE_APPROACH", 2, "b", "c")
		stop, arms := "RESOLVED", ""
		if blank {
			stop, arms = "DIVERGENT", "f"
		}
		r := s.want("found in"+dir, stop)
		if convSceneArms(r.Findings) != arms || blank && !strings.HasSuffix(r.Findings[0].Text, "Fix: move the series out of "+s.dir+" to a path with no blank, or cite the record under such a path.") {
			t.Errorf("%s: %+v", dir, r.Findings)
		}
		s.pass(3, "EXIT_CONDITION_MET", 0, 0, "c", "resolves_divergence: x-resolution-p2.md")
		s.want("cited in"+dir, "CONVERGED")
	}
	// Cited by a whole path elsewhere, with a blank in the directory and in the name.
	s := convSceneNew(t)
	s.approves(1)
	at := s.w.Root + "/old records/x y.md"
	s.put(at, convSceneRecord("CHANGE_APPROACH", 1, "a", "b"))
	s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "a")
	s.pass(2, "EXIT_CONDITION_MET", 0, 0, "b", "resolves_divergence: "+at)
	if r := s.want("cited elsewhere", "CONVERGED"); len(r.Findings) != 0 || len(s.gate().findings) != 0 {
		t.Errorf("%+v", r.Findings)
	}
	s.pass(2, "EXIT_CONDITION_MET", 0, 0, "b", "resolves_divergence: "+at+" ")
	s.want("cited with a blank after its name", "DIVERGENT")
}

func TestConvManifestFile(t *testing.T) {
	for in, want := range map[string]string{
		"file: one a/one.md\n":                         "a/one.md",
		"file: one a/x.md\nM v1\nfile: one a/one.md\n": "a/x.md",
		" \tfile:\tone \t a/one.md b\n":                "a/one.md",
		"file: one\nfile: one a/one.md\n":              "",
		"file: two a/two.md\n":                         "",
		"xfile: one a\nfile:one b\n":                   "",
		"file: one a/one.md\r\n":                       "a/one.md\r",
		"":                                             "",
	} {
		if got := convManifestFile([]byte(in), "one"); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// A subject's files are where the manifest's first line for each says, in its block or above it.
func TestConvRecordManifest(t *testing.T) {
	basetest.Beside(t)
	const span = "the export path that nobody asked for"
	before, after := span+"\n", "something else, and longer than the text before it was\n"
	s := convSceneNew(t)
	s.approves(1)
	s.put(s.w.Root+"/plan/one.md", after)
	s.put(s.w.Root+"/plan/old.md", "neither\n")
	p, _ := record.MergeSnapshotPath(s.dir, convSha([]byte(before)))
	s.put(p, before)
	manifest := s.dir + "/requirements-subject" + ".md"
	block := string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "7", Files: []record.PartSubjectFile{{Stem: "one", Path: "plan/one.md"}}}))
	s.pass(1, "DIVERGENT_HARD_BLOCK", 2, 0, "", "artifact: "+manifest, "artifact_sha: one="+convSha([]byte(before)))
	s.rec("CUT_SCOPE", 1, "b", "c", "artifact_sha_before: one="+convSha([]byte(before)), "artifact_sha_after: one="+convSha([]byte(after)),
		"artifact_bytes_before: 10", "artifact_bytes_after: 20", "scope_delta: cut \""+span+"\"")
	s.put(manifest, block)
	s.want("the block's file", "RESOLVED")
	s.put(manifest, "file: one plan/old.md\n"+block)
	s.want("a line above the block", "DIVERGENT")
	s.put(manifest, "file: two plan/old.md\n"+block)
	s.want("a line above it for another file", "RESOLVED")
}
