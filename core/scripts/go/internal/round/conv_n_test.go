package round

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestConvNSharded(t *testing.T) {
	for ids, want := range map[string]bool{
		"01=toolu_a cross=toolu_b": true,
		"cross=call_a":             true,
		"1@toolu_a":                true,
		"":                         false,
		"toolu_a":                  false,
		"1=toolu_":                 false,
		"1=TOOLU_a":                false,
		"1=\u00a0toolu_a":          false,
		"1=é":                      false,
	} {
		if got := convNSharded(ids); got != want {
			t.Errorf("%q: %v", ids, got)
		}
	}
}

func TestConvNDispatched(t *testing.T) {
	for ids, want := range map[string]string{
		"10=toolu_a 02=toolu_b cross=toolu_c 2=call_d": "2 10",
		"00=toolu_a":                  "0",
		"1=x 2=toolu_ 3=toolu_a=b":    "3",
		"4=toolu_=b":                  "",
		"1=toolu_a\t2@toolu_b":        "1 2",
		"1=toolu_a\v2=toolu_b":        "1",
		"1=toolu_a\u00a02=toolu_b":    "1",
		"é1=toolu_a 1é=toolu_a =1":    "",
		"9=toolu_a 10=toolu_a 1=call": "9 10",
	} {
		if got := strings.Join(convNDispatched(ids), " "); got != want {
			t.Errorf("%q: %q, want %q", ids, got, want)
		}
	}
}

func TestConvNHeader(t *testing.T) {
	const pred = "x-adversarial-p1.md"
	for from, want := range map[string]string{
		pred:                  "",
		pred + " (full)":      "",
		pred + "\v(full)":     "",
		"st/s1/" + pred:       "",
		"":                    "carries no `shard_set_derived_from:`",
		"\f" + pred:           "carries no `shard_set_derived_from:`",
		"x-adversarial-p2.md": "the pass before it in this series is " + pred,
		pred + "\u00a0(full)": "the pass before it in this series is " + pred,
		"X-adversarial-p1.md": "the pass before it in this series is " + pred,
		"é" + pred:            "the pass before it in this series is " + pred,
		pred + "/":            "the pass before it in this series is " + pred,
	} {
		got := convNHeader("x-adversarial-p2.md", from, pred)
		if (got == "") != (want == "") || !strings.Contains(got, want) || (got != "" && strings.Count(got, "Fix:") != 1) {
			t.Errorf("%q: %q, want %q", from, got, want)
		}
	}
}

// Must-not: a sharded later pass that dispatched more or fewer parts than its derived set passes.
func TestConvNWidth(t *testing.T) {
	derived := func(full string, ordinals ...string) MergeAdvDerived {
		return MergeAdvDerived{From: "/st/p1.md", Full: full, Ordinals: ordinals}
	}
	for _, c := range []struct {
		name, ids string
		got       MergeAdvDerived
		want      string
	}{
		{"the set", "03=toolu_a 1=toolu_b cross=toolu_c", derived("", "1", "3"), ""},
		{"the set in another order", "1=toolu_a 3=toolu_b", derived("", "3", "1"), ""},
		{"the cross shard alone, nothing owed", "cross=toolu_a", derived(""), ""},
		{"more", "1=toolu_a 2=toolu_b", derived("", "1"), "dispatched parts {1 2} but owed {1}"},
		{"fewer", "1=toolu_a", derived("all of it", "1", "2"), "dispatched parts {1} but owed {1 2}, derived from p1.md (full width: all of it)"},
		{"as many, not the same", "1=toolu_a", derived("", "2"), "dispatched parts {1} but owed {2}"},
		{"the cross shard alone, one owed", "cross=toolu_a", derived("", "2"), "dispatched parts {} but owed {2}"},
		{"a pass between them on disk", "1=toolu_a", MergeAdvDerived{From: "/st/p2.md", Ordinals: []string{"1"}}, "derived from p2.md"},
	} {
		got := convNWidth("p3.md", "p1.md", c.ids, c.got)
		if (got == "") != (c.want == "") || !strings.Contains(got, c.want) || (got != "" && strings.Count(got, "Fix:") != 1) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// convNTestRun is a run over a stories series of two passes whose second dispatched the given ids.
func convNTestRun(t *testing.T, w base.World, at, ids, from string) *convRun {
	t.Helper()
	dir := w.Root + "/st/s1"
	rows := []string{"1\tS1.md", "2\tS2.md", "3\tS3.md"}
	put := func(k int, extra ...string) {
		list := ""
		for i := range rows {
			list += fmt.Sprintf(" S%d=%s", i+1, mergeAdvDeriveTestSha(fmt.Sprint(i, k*(i/2))))
		}
		convTestWrite(t, w, fmt.Sprintf("%s/stories-adversarial-p%d.md", dir, k), mergeAdvDeriveTestPass(append([]string{
			"findings_critical: 0", "findings_major: 0", "invoked_at: " + at, "artifact_sha:" + list}, extra...), rows))
	}
	put(1, "shard_tool_use_ids: 1=toolu_a 2=toolu_b 3=toolu_c")
	put(2, "shard_tool_use_ids: "+ids, "shard_set_derived_from: "+from)
	return convTestOpen(t, w, convModeFull, "--series", dir+"/stories-adversarial-p")
}

// convNMade is a project whose rulebook holds the sentence that dates a round, and convNMadeNone one whose rulebook does not.
var convNMade, convNMadeNone = convNTestMade(ConvEraToken), convNTestMade("none")

func convNTestMade(book string) *basetest.Prepared {
	return basetest.Prepare(func(m *basetest.Making) error {
		return convMadeCommit(m.World, m.World.Root, "2028-01-01T00:00:00Z", convEraRulebook, book+"\n")
	}, basetest.Installed())
}

// convNTestBook installs the rulebook with a text and commits it.
func convNTestBook(t *testing.T, w base.World, text string) {
	t.Helper()
	convTestWrite(t, w, w.Root+"/"+convEraRulebook, text+"\n")
	convTestGit(t, w, w.Root, "2028-01-01T00:00:00Z", "add", "-f", convEraRulebook)
	convTestGit(t, w, w.Root, "2028-01-01T00:00:00Z", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "rule")
}

func TestConvArmN(t *testing.T) {
	basetest.Beside(t)
	const after, before, pred = "2028-01-01T00:00:01Z", "2027-12-31T23:59:59Z", "stories-adversarial-p1.md"
	for _, c := range []struct {
		name, book, at, ids, from string
		finding, unjudged         string
	}{
		{"narrowed to what changed", ConvEraToken, after, "3=toolu_a cross=toolu_b", pred, "", ""},
		{"the full map", ConvEraToken, after, "1=toolu_a 2=toolu_b 3=toolu_c", pred, "", ""},
		{"one more", ConvEraToken, after, "1=toolu_a 3=toolu_b", pred, "{1 3} but owed {3}", ""},
		{"one less", ConvEraToken, after, "cross=toolu_a", pred, "{} but owed {3}", ""},
		{"no predecessor named", ConvEraToken, after, "3=toolu_a", "", "carries no", ""},
		{"another predecessor", ConvEraToken, after, "3=toolu_a", "stories-adversarial-p2.md", "the pass before it in this series", ""},
		{"opened before the rule", ConvEraToken, before, "1=toolu_a", "", "", "N\tlegacy"},
		{"a rulebook without the rule", "none", after, "1=toolu_a", "", "", ""},
		{"no shard ids", ConvEraToken, after, "none", "", "", ""},
	} {
		made := convNMade
		if c.book != ConvEraToken {
			made = convNMadeNone
		}
		w, _, _ := made.Copy(t, basetest.In("sub/dir"))
		r := convNTestRun(t, w, c.at, c.ids, c.from)
		if res := r.convArmN(); res != nil {
			t.Errorf("%s: %+v", c.name, *res)
		}
		if got := strings.Join(r.unjudged, " "); got != c.unjudged {
			t.Errorf("%s: not judged %q, want %q", c.name, got, c.unjudged)
		}
		if c.finding == "" && len(r.findings) == 0 {
			continue
		}
		if len(r.findings) != 1 || r.findings[0].Rule != "converge-n" || c.finding == "" || !strings.Contains(r.findings[0].Text, c.finding) || convBase(r.findings[0].Path) != "stories-adversarial-p2.md" {
			t.Errorf("%s: %+v, want %q", c.name, r.findings, c.finding)
		}
	}
}

// The rulebook is the one above the series as its path is spelled: a project whose series directory is a link
// binds it, and the project the link leads into does not.
func TestConvArmNThroughALink(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ name, book, finding string }{
		{"the project the path is spelled through", "proj", "{1 2} but owed"},
		{"the project the link leads into", "real", ""},
	} {
		w, _ := basetest.World(t, basetest.Installed())
		for _, d := range []string{"proj", "real"} {
			convTestPut(t, w, d+"/st/s1/x", "x\n")
			if d == c.book {
				basetest.EmptyAtToChange(t, w, w.Root+"/"+d, basetest.OnlyThisTest)
			} else {
				basetest.EmptyAt(t, w, w.Root+"/"+d)
			}
		}
		if err := errors.Join(os.RemoveAll(w.Root+"/proj/st"), os.Symlink("../real/st", w.Root+"/proj/st")); err != nil {
			t.Fatal(err)
		}
		at := w
		at.Root = w.Root + "/" + c.book
		convNTestBook(t, at, ConvEraToken)
		at.Root = w.Root + "/proj"
		r := convNTestRun(t, at, "2029-01-01T00:00:00Z", "1=toolu_a 2=toolu_b", "stories-adversarial-p1.md")
		if res := r.convArmN(); res != nil || len(r.unjudged) != 0 || (len(r.findings) == 1) != (c.finding != "") || !strings.Contains(r.failText, c.finding) {
			t.Errorf("%s: %+v %v %+v", c.name, res, r.unjudged, r.findings)
		}
	}
}

// convNTestFS answers an error for one path once armed.
type convNTestFS struct {
	base.FS
	bad string
}

func (f convNTestFS) ReadFile(p string) ([]byte, error) {
	if p == f.bad {
		return nil, errors.New("refused")
	}
	return f.FS.ReadFile(p)
}

func (f convNTestFS) ReadDir(p string) ([]string, error) {
	if p == f.bad {
		return nil, errors.New("refused")
	}
	return f.FS.ReadDir(p)
}

func TestConvArmNEdges(t *testing.T) {
	basetest.Beside(t)
	w, _, _ := convNMade.Copy(t)
	open := func() *convRun {
		return convNTestRun(t, w, "2029-01-01T00:00:00Z", "1=toolu_a", "stories-adversarial-p1.md")
	}
	stops := func(name string, r *convRun) {
		t.Helper()
		if res := r.convArmN(); res == nil || res.Exit != 2 || len(r.findings) != 0 {
			t.Errorf("%s: %+v %+v", name, res, r.findings)
		}
	}

	// The era the core resolved is the one read.
	r := open()
	r.n = convN{era: ConvEra{State: ConvEraLegacy}, eraDone: true}
	if res := r.convArmN(); res != nil || strings.Join(r.unjudged, "") != "N\tlegacy" {
		t.Errorf("a resolved era: %+v %v", res, r.unjudged)
	}
	r = open()
	r.n = convN{eraDone: true}
	stops("an era of no state", r)

	r = open()
	r.w.FS = convNTestFS{w.FS, w.Root + "/" + convEraRulebook}
	stops("a rulebook that cannot be read", r)
	r = open()
	r.w.FS = convNTestFS{w.FS, r.passes[0].File}
	stops("a predecessor that cannot be read", r)

	// A pass that embeds no map refuses the derivation; so does one with none before it where it stands.
	r = open()
	convTestWrite(t, w, r.passes[1].File, convTestBlock("shard_tool_use_ids: 1=toolu_a", "shard_set_derived_from: stories-adversarial-p1.md"))
	if res := r.convArmN(); res != nil || len(r.findings) != 0 || strings.Join(r.unjudged, "") != "N\trefused" {
		t.Errorf("no map: %+v %v %+v", res, r.unjudged, r.findings)
	}
	// A map that a fence nothing closes hides is a finding, and names the fence's line.
	r = open()
	cut := strings.Replace(string(r.passes[1].Data), "\n```\n\n## Findings", "\n\n## Findings", 1)
	convTestWrite(t, w, r.passes[1].File, cut)
	if res := r.convArmN(); cut == string(r.passes[1].Data) || res != nil || len(r.unjudged) != 0 || len(r.findings) != 1 || !strings.Contains(r.failText, fmt.Sprintf("the fence that line %d opens", strings.Count(cut[:strings.Index(cut, "```")], "\n")+1)) {
		t.Errorf("an open map: %+v %v %+v %s", res, r.unjudged, r.findings, r.failText)
	}
	r = open()
	alone := w.Root + "/st/s2/stories-adversarial-p2.md"
	convTestWrite(t, w, alone, string(r.passes[1].Data))
	r.passes[1].File = alone
	if res := r.convArmN(); res != nil || len(r.findings) != 0 || strings.Join(r.unjudged, "") != "N\tno-record" {
		t.Errorf("alone: %+v %v %+v", res, r.unjudged, r.findings)
	}
	// The series' first pass is never asked.
	r = open()
	r.passes = r.passes[:1]
	if res := r.convArmN(); res != nil || len(r.findings)+len(r.unjudged) != 0 {
		t.Errorf("a first pass: %+v %v %+v", res, r.unjudged, r.findings)
	}
}

// A series named with a step to a parent directory and no link is one directory: arm N binds it as it binds the
// plain name, and never reads the name as one with no rule.
func TestConvArmNParentStep(t *testing.T) {
	basetest.Beside(t)
	w, _, _ := convNMade.Copy(t)
	plain := convNTestRun(t, w, "2029-01-01T00:00:00Z", "1=toolu_a 2=toolu_b", "stories-adversarial-p1.md")
	stepped := convTestOpen(t, w, convModeFull, "--series", w.Root+"/st/s1/../s1/stories-adversarial-p")
	for name, r := range map[string]*convRun{"plain": plain, "a parent step": stepped} {
		if res := r.convArmN(); res != nil || len(r.unjudged) != 0 || len(r.findings) != 1 || !strings.Contains(r.failText, "{1 2} but owed") {
			t.Errorf("%s: %+v %v %+v", name, res, r.unjudged, r.findings)
		}
	}
}

func TestConvNFixIsWhole(t *testing.T) {
	const want = " Fix: dispatch the parts `scripts/ai-dlc/go/ai-dlc round merge map --derived <the mode and the shard directory of this round's merge>` prints and the cross shard, merge them with `scripts/ai-dlc/go/ai-dlc round merge adversarial <the arguments of this round's merge>`, and write the result as the next pass number."
	if convNFix != want {
		t.Errorf("%q, want %q", convNFix, want)
	}
}
