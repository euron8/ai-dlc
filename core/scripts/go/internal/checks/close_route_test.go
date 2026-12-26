package checks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestCloseRouteMatch(t *testing.T) {
	for _, c := range []struct {
		pattern, path string
		want          bool
	}{
		// * takes a separator like any other character; a pattern of single parts is not enough for a deeper path
		{"steps/*", "steps/a/b.md", true},
		{"steps/*.md", "steps/a/b.md", true},
		{"steps/?.md", "steps/a/b.md", false},
		{"steps/a?b.md", "steps/a/b.md", true},
		{"steps/*.md", "steps/a.py", false},
		{"steps/*.md", "x/steps/a.md", false},
		{"steps/*.md", "steps/a.md.x", false},
		{"steps/*.md", "steps/.md", true},
		{"steps/a.md", "steps/a.md", true},
		{"steps/a.md", "steps/A.md", false},
		{"steps/a.md", "steps/axmd", false},
		{"*a*b", "xaxxaxb", true},
		{"*", "", true},
		{"?", "\u00e9", true},
		{"?", "", false},
		{"[ab]", "b", true},
		{"[!ab]", "b", false},
		{"[!ab]", "/", true},
		{"[a-c]x", "bx", true},
		{"[a-c]x", "dx", false},
		{"[c-a]", "b", false},
		{"[!c-a]", "b", true},
		{"[a-]", "-", true},
		{"[a-c-e]", "d", false},
		{"[a-c-e]", "-", true},
		{"[]a]", "]", true},
		{"[!]a]", "]", false},
		{"[^a]", "^", true}, // only ! negates
		{"[^a]", "b", false},
		{"[ab", "[ab", true}, // never closed
		{"[]", "[]", true},
		{`a\*`, `a\b`, true}, // a backslash is itself
		{`a\*`, "a*", false},
	} {
		if got := closeRouteMatch(c.pattern, c.path); got != c.want {
			t.Errorf("%q on %q: %v", c.pattern, c.path, got)
		}
	}
	if got := closeRouteName("a*", []string{"ab", ".ab", "b"}); !reflect.DeepEqual(got, []string{"ab"}) {
		t.Errorf("names %q", got)
	}
	if got := closeRouteName(".*", []string{"ab", ".ab"}); !reflect.DeepEqual(got, []string{".ab"}) {
		t.Errorf("dot names %q", got)
	}
	if got := closeRouteGlobs([]string{" a ", "", "\u00a0", "b"}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("globs %q", got)
	}
}

func TestCloseRouteCandidate(t *testing.T) {
	for text, want := range map[string]bool{
		"see PC-1": true, "PC-S1-A.B_C": true, "PC-S1. Then": true, "(PC-1)": true, "\u00a0PC-1\u3000": true, "\ufffdPC-1": true,
		"PC-S1.md":   true, // the id ends at the dot
		"\u00e9PC-1": false, "PC-1\u00e9": false, "xPC-1": false, "X-PC-1": false, "_PC-1": false, "PC-1a": false, "PC-1-a": false,
		"PC-": false, "PC-a": false, "pc-1": false, "PC-\u0661": false, "CO-S1": false,
	} {
		if closeRouteCandidate.MatchString(text) != want {
			t.Errorf("%q: %v", text, !want)
		}
	}
}

func TestCloseRouteCore(t *testing.T) {
	globs := []string{"steps/*.md", "hooks/*"}
	got := closeRouteCore("steps/a.md, `steps/b/c.md` steps/a.md src/x.md hooks/x-*.py \u00e9steps/d.md steps/e.txt", globs)
	if want := []string{"steps/a.md", "steps/b/c.md", "hooks/x-*.py", "steps/d.md"}; !reflect.DeepEqual(got, want) {
		t.Errorf("paths %q", got)
	}
	if got := closeRouteCore("steps/1.md steps/2.md steps/3.md steps/4.md steps/5.md steps/6.md steps/7.md", globs); len(got) != 6 || got[5] != "steps/6.md" {
		t.Errorf("the first six: %q", got)
	}
}

func TestCloseRouteUp(t *testing.T) {
	for _, c := range []struct {
		p, parent string
		climbs    bool
	}{
		{"/a/b", "/a", false}, {"/a", "", false}, {"/", "", false}, {"", "", false}, {"/a/b/.", "/a", false},
		{"/a/b//", "/a", false}, {"/a//b", "/a/", false}, {"/a/b/..", "/a/b/../..", true}, {"/a/..b", "/a", false},
	} {
		if p, climbs := closeRouteUp(c.p); p != c.parent || climbs != c.climbs {
			t.Errorf("%q: %q %v", c.p, p, climbs)
		}
	}
}

const closeRouteTestList = "# Core\n\n```\ncore_manifest:\n  - steps/*.md\n  - hooks/*\n```\n"

// Paths the test manifest makes core, in a project's own spelling.
const (
	closeRouteTestStep = ".claude/skills/ai-dlc/steps/"
	closeRouteTestHook = ".claude/hooks/"
)

// closeRouteTestWorld is a World with a manifest and, when layered, the marks of a project with layers.
func closeRouteTestWorld(t *testing.T, layered bool, opts ...basetest.Option) base.World {
	t.Helper()
	w, _ := basetest.World(t, opts...)
	manifest := "core/skills/ai-dlc/core-manifest.md"
	if w.Layout == base.Installed {
		manifest = ".claude/skills/ai-dlc/core-manifest.md"
	}
	closeDebtTestWrite(t, filepath.Join(w.Root, manifest), closeRouteTestList)
	if layered {
		closeRouteTestLayers(t, w.Root)
	}
	return w
}

func closeRouteTestLayers(t *testing.T, root string) {
	t.Helper()
	closeDebtTestWrite(t, filepath.Join(root, ".claude/.ai-dlc-version"), "1\n")
	for _, d := range []string{"overrides", "extensions"} {
		if err := os.MkdirAll(filepath.Join(root, ".claude/skills/ai-dlc", d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

var closeRouteTestBacklog = strings.Join([]string{
	"# Carry-over",
	"### CO-S1-HERE: misrouted, present",
	"names " + closeRouteTestStep + "sub/here.md \xff",
	"## [CO-S1-GONE] misrouted, absent",
	closeRouteTestStep + "gone.md and " + closeRouteTestStep + "sub/here.md",
	"### CO-S1-PAIRED",
	"PC-S1-A covers " + closeRouteTestStep + "sub/here.md",
	"### CO-S1-LOST",
	"PC-S1-B covers " + closeRouteTestStep + "gone.md",
	"### CO-S1-NEAR",
	"\u00e9PC-1 is no candidate: " + closeRouteTestHook + "x-*.py",
	"### CO-S1-OURS",
	"src/app.py and steps/retro.md",
}, "\n") + "\n"

const closeRouteTestText = `AI/DLC UPSTREAM ROUTING  —  BACKLOG
  entries examined: 6    machinery globs: 2
  already paired with a PC- id: 2

MISROUTED (3) — these name AI/DLC's own machinery and cite no push candidate.
A defect in machinery belongs in OUTPUT/ai-dlc-update/push-candidate-ledger.md as a
PC- entry. Keep a CO- item too ONLY if local work remains — a workaround to remove later.

  CO-S1-HERE  [line 2]
      names: STEPsub/here.md
  CO-S1-GONE  [line 4]
      names: STEPgone.md   [NO SUCH FILE HERE]
      names: STEPsub/here.md
  CO-S1-NEAR  [line 10]
      names: HOOKx-*.py

REPORT-ONLY: this exits 0. Routing is a judgement and some of these may be consumer work
that merely USES a core tool — read each before refiling.

PAIRED BUT UNPLACEABLE (1) — already routed upstream, and naming one or more AI/DLC
paths that resolve to no file here. Routed is not the same as actionable: a candidate
against a subject nobody can locate cannot be worked and cannot be closed. Check the
push candidate names a path that exists, or says plainly that it proposes a new one.

  CO-S1-LOST  [line 8]
      names: STEPgone.md   [NO SUCH FILE HERE]

1 named path(s) marked [NO SUCH FILE HERE] match a core DESTINATION but name no file in
this tree. That is not a verdict either way: a file an item PROPOSES at a core destination
is still upstream's, while a renamed, fictional or wildcard path would arrive upstream as a
candidate against a subject no tree contains. Read the item; do not route on the match alone.
`

func closeRouteTestWant(backlog string) string {
	return strings.NewReplacer("BACKLOG", backlog, "OUTPUT", record.OutputName, "STEP", closeRouteTestStep, "HOOK", closeRouteTestHook).Replace(closeRouteTestText)
}

func TestCloseUpstreamRouting(t *testing.T) {
	basetest.Beside(t)
	for name, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}, "subdirectory": {basetest.In("sub")}} {
		t.Run(name, func(t *testing.T) {
			w := closeRouteTestWorld(t, true, opts...)
			p := record.CloseBacklogPath(w)
			closeDebtTestWrite(t, p, closeRouteTestBacklog)
			closeDebtTestWrite(t, filepath.Join(w.Root, closeRouteTestStep+"sub/here.md"), "")
			closeDebtTestWrite(t, filepath.Join(w.Root, closeRouteTestHook+"x-1.py"), "")
			res := closeCallOwn(w, CloseUpstreamRouting)
			if want := closeRouteTestWant(p); res.Exit != 0 || res.Status != "" || res.Findings != nil || len(res.PrintedErr) != 0 || string(res.Printed) != want {
				t.Fatalf("exit %d %q %v %s\n%s", res.Exit, res.Status, res.Findings, res.PrintedErr, res.Printed)
			}
			res = closeCallOwn(w, CloseUpstreamRouting, "--json", "--backlog", "")
			var doc closeRouteReport
			if err := json.Unmarshal(res.Printed, &doc); err != nil || res.Exit != 0 || res.Findings != nil {
				t.Fatalf("exit %d, %v:\n%s", res.Exit, err, res.Printed)
			}
			if text := closeRouteText(doc); text != closeRouteTestWant(p) {
				t.Errorf("the JSON holds other rows than the text:\n%s", text)
			}
		})
	}
}

// The tree a path is looked for in is the one the backlog lies in, not the project the verb runs for, and a
// backlog in no tree with layers gets no mark at all.
func TestCloseUpstreamRoutingTree(t *testing.T) {
	basetest.Beside(t)
	const mark = "[NO SUCH FILE HERE]\n"
	w := closeRouteTestWorld(t, false, basetest.In("sub"))
	entry := "### CO-1\n" + closeRouteTestStep + "a.md\n"
	closeDebtTestWrite(t, filepath.Join(w.Root, closeRouteTestStep+"a.md"), "")
	other := filepath.Join(w.Root, "other")
	closeDebtTestWrite(t, filepath.Join(other, "x/deep/backlog.md"), entry)
	closeDebtTestWrite(t, filepath.Join(w.Cwd, "backlog.md"), entry)
	run := func(p string) string {
		t.Helper()
		res := closeCallOwn(w, CloseUpstreamRouting, "--backlog", p)
		if res.Exit != 0 || !strings.Contains(string(res.Printed), "MISROUTED (1)") || !strings.Contains(string(res.Printed), "—  "+p+"\n") {
			t.Fatalf("%s: exit %d %s\n%s", p, res.Exit, res.PrintedErr, res.Printed)
		}
		return string(res.Printed)
	}
	if out := run("../other/x/deep/backlog.md"); strings.Contains(out, mark) {
		t.Errorf("no tree, yet a mark:\n%s", out)
	}
	closeRouteTestLayers(t, other)
	if out := run("../other/x/deep/backlog.md"); !strings.Contains(out, mark) {
		t.Errorf("the file is in the project, not in the backlog's tree:\n%s", out)
	}
	if out := run("../other/x/../x/deep/./backlog.md"); !strings.Contains(out, mark) {
		t.Errorf("a path with dots:\n%s", out)
	}
	// A directory the path only passes through is not above the backlog.
	if out := run("../other/../sub/backlog.md"); strings.Contains(out, mark) {
		t.Errorf("read against a directory the backlog is not under:\n%s", out)
	}
	closeDebtTestWrite(t, filepath.Join(other, closeRouteTestStep+"a.md"), "")
	if out := run("../other/x/deep/backlog.md"); strings.Contains(out, mark) {
		t.Errorf("the file is there:\n%s", out)
	}
}

func TestCloseRoutePresent(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	for _, p := range []string{"a/one/x.md", "a/two/y.md", "a/.dot/z.md", "a/file"} {
		closeDebtTestWrite(t, filepath.Join(w.Root, p), "")
	}
	if err := os.Symlink("nowhere", filepath.Join(w.Root, "a/link.md")); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]bool{
		"a/one/x.md": true, "a/one/y.md": false, "a/*/y.md": true, "a/*/z.md": false, "a/.*/z.md": true,
		"a/*.md": true, "a/link.md": true, "a/x*.md": false, "*/*/x.md": true, "a/*": true, "*/x.md": false, "b/*.md": false, "a/file/*.md": false,
	} {
		if look := (&closeLook{w: w}); closeRoutePresent(look, w.Root, p) != want || look.err != nil {
			t.Errorf("%q: %v", p, !want)
		}
	}
}

// Nothing to judge, and what cannot be judged, never look like nothing misrouted.
func TestCloseUpstreamRoutingNothing(t *testing.T) {
	basetest.Beside(t)
	w := closeRouteTestWorld(t, true)
	p := record.CloseBacklogPath(w)
	skip := func(name string, args ...string) {
		t.Helper()
		res := closeCallOwn(w, CloseUpstreamRouting, args...)
		if res.Exit != 0 || res.Status != "SKIP" || res.Reason != "empty" || len(res.Printed) != 0 || !strings.Contains(string(res.PrintedErr), "EXAMINED NOTHING") {
			t.Errorf("%s: %+v\n%s%s", name, res, res.Printed, res.PrintedErr)
		}
	}
	refused := func(name, why string, w base.World, args ...string) {
		t.Helper()
		res := closeCallOwn(w, CloseUpstreamRouting, args...)
		if res.Exit != 2 || res.Status != "" || len(res.Printed) != 0 || !strings.Contains(string(res.PrintedErr), "EXAMINED NOTHING: "+why) {
			t.Errorf("%s: %+v\n%s%s", name, res, res.Printed, res.PrintedErr)
		}
	}
	skip("absent")
	skip("absent, JSON", "--json")
	skip("a named one that is absent", "--backlog", "none.md")
	closeDebtTestWrite(t, p, "")
	skip("empty")
	closeDebtTestWrite(t, p, "# Carry-over\n\nCO-1 "+closeRouteTestStep+"a.md\n")
	skip("no entry")
	refused("a directory", "the backlog "+filepath.Dir(p)+" is not a regular file", w, "--backlog", filepath.Dir(p))
	refused("a path through a file", "the backlog "+p+"/x.md cannot be read", w, "--backlog", p+"/x.md")

	closeDebtTestWrite(t, p, "### CO-1\nsrc/app.py\n")
	if res := closeCallOwn(w, CloseUpstreamRouting); res.Exit != 0 || res.Status != "" || !strings.Contains(string(res.Printed), "MISROUTED (0)") {
		t.Errorf("one entry, nothing misrouted: %+v\n%s", res, res.Printed)
	}
	if res := closeCallOwn(w, CloseUpstreamRouting, "--json"); !strings.Contains(string(res.Printed), "\"paired_unplaceable\": [],\n  \"findings\": []\n}") {
		t.Errorf("empty lists:\n%s", res.Printed)
	}
	// A heading after a lone carriage return is an entry, and its lines are counted that way.
	closeDebtTestWrite(t, p, "### CO-1\rPC-1\r### CO-2\r\n"+closeRouteTestStep+"a.md\r\n")
	if res := closeCallOwn(w, CloseUpstreamRouting); !strings.Contains(string(res.Printed), "entries examined: 2 ") || !strings.Contains(string(res.Printed), "  CO-2  [line 3]\n") {
		t.Errorf("carriage returns:\n%s", res.Printed)
	}
	bare, _ := basetest.World(t)
	closeDebtTestWrite(t, record.CloseBacklogPath(bare), "### CO-1\nsrc/app.py\n")
	refused("no manifest", "it cannot be told what is core", bare)
}
