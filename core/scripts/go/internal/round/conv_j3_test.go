package round

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// convJ3TestSha is a sha256 value of one digit.
func convJ3TestSha(c string) string { return strings.Repeat(c, 64) }

// convJ3TestEntry is one entry under a triple of its own.
func convJ3TestEntry(artifact, before, after, source, disposition string) string {
	return "\n### R\n- artifact: " + artifact + "\n- artifact_sha_before: " + before + "\n- artifact_sha_after: " + after +
		"\n- **source:** " + source + "\n- disposition: " + disposition + "\n- edit: doc:3\n- derivation: n/a\n"
}

func convJ3TestDefer(source, step string) string {
	return "- source: " + source + "\n- deferred-to: " + step + "\n"
}

func convJ3TestDoc(ids ...string) string {
	s := "\n## Findings\n"
	for _, id := range ids {
		s += "\n### " + id + " — MAJOR — a finding\n"
	}
	return s
}

func TestConvJ3SuccessorTable(t *testing.T) {
	want := []convJ3Succession{
		{"coe", "carry-over-evaluation", "requirements", "requirements-context" + ".md"},
		{"carry-over-evaluation", "carry-over-evaluation", "requirements", "requirements-context" + ".md"},
		{"requirements", "requirements", "architecture", "architecture-context" + ".md"},
		{"research-requirements", "research-requirements", "architecture", "architecture-context" + ".md"},
	}
	if !reflect.DeepEqual(convJ3Successors, want) {
		t.Fatalf("%+v", convJ3Successors)
	}
	for _, s := range want {
		if step, context := convJ3Next(s.Stem); step != s.Successor || context != s.Context {
			t.Errorf("%s: %q %q", s.Stem, step, context)
		}
		if c := convJ3ContextOf(s.Successor); c != s.Context {
			t.Errorf("%s: %q", s.Successor, c)
		}
	}
	for _, stem := range []string{"stories", "architecture", "", "COE", "coé"} {
		if step, context := convJ3Next(stem); step != "" || context != "" {
			t.Errorf("%q has a step after it: %q", stem, step)
		}
	}
	for _, step := range []string{"coe", "stories", ""} {
		if c := convJ3ContextOf(step); c != "" {
			t.Errorf("%q reads %q", step, c)
		}
	}
	if convJ3Release != "0.949.0" {
		t.Errorf("dated against %s", convJ3Release)
	}
}

func TestConvJ3SubjectOf(t *testing.T) {
	for name, want := range map[string]string{
		"coe-adversarial-p1.md":               "coe 1",
		"a-adversarial-p1-adversarial-p02.md": "a-adversarial-p1 02",
		"é-adversarial-p3.md":                 "é 3",
		"-adversarial-p1.md":                  "",
		"coe-adversarial-p1x.md":              "",
		"coe-adversarial-pass1.md":            "",
		"coe-adversarial-p1 .md":              "",
		"coe-p1.md":                           "",
	} {
		got := ""
		if s, ok := convJ3SubjectOf(name); ok {
			got = s.Stem + " " + s.Pass
		}
		if got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestConvJ3Keys(t *testing.T) {
	const c = "\n### C-1 — CRITICAL — x\n"
	rows := []struct {
		name, body, want string
		critical         bool
		heads            int
	}{
		{"an unsharded pass", convJ3TestDoc("F-1", "F-2"), "x.md#F-1 x.md#F-2", false, 2},
		{"a critical is not asked for", convJ3TestDoc("F-1") + c, "x.md#F-1", false, 1},
		{"a critical is asked for", convJ3TestDoc("F-1") + c, "x.md#F-1 x.md#C-1", true, 2},
		{"a minor", "## Findings\n### F-1 — MINOR — a MAJOR one\n", "", true, 0},
		{"a longer findings heading above every shard", "## Findings introduced by the repair\n### N1: MAJOR\n", "x.md#N1", false, 1},
		{"a longer findings heading under a shard", "## Shard: part 01\n## Findings (pass 2)\n### N1: MAJOR\n", "", false, 0},
		{"a findings heading under a shard", "## Shard: part 01\n## Findings\t\n### N1: MAJOR\n", "1.md#N1", false, 1},
		{"both", "## Findings of old\n### A1 MAJOR\n## Shard: cross-story group 02 (x)\n## Findings of old\n### A2 MAJOR\n## Findings\n### A3 MAJOR\n", "x.md#A1 cross-2.md#A3", false, 2},
		{"a longer heading in a fence", "```\n## Findings of old\n```\n### A1 MAJOR\n", "", false, 0},
		{"another heading", "## Finding\n### A1 MAJOR\n", "", false, 0},
		{"a finding without an id", convJ3TestDoc("F-1") + "### MAJOR — x\n", "x.md#F-1", false, 2},
		{"a key twice", convJ3TestDoc("F-1", "F-1"), "x.md#F-1", false, 2},
		{"one id in two shards", "## Shard: section 1\n" + convJ3TestDoc("F-1") + "## Shard: section 2\n" + convJ3TestDoc("F-1"), "1.md#F-1 2.md#F-1", false, 2},
		{"a shard heading that names no file", "## Shard: other\n" + convJ3TestDoc("F-1"), "", false, 1},
		{"a letter that is none of A to Z", convJ3TestDoc("É1", "F\u00a01"), "", false, 2},
		{"lower case", "## Findings\n### F-1 major\n", "", false, 0},
	}
	for _, r := range rows {
		keys, heads := convJ3Keys("x.md", []byte(r.body), r.critical)
		if got := strings.Join(keys, " "); got != r.want || heads != r.heads {
			t.Errorf("%s: %q %d, want %q %d", r.name, got, heads, r.want, r.heads)
		}
	}
	for _, r := range [][4]int{{3, 2, 2, 1}, {1, 3, 2, 1}, {1, 2, 2, 0}, {2, 2, 2, 0}, {0, 1, 2, 0}} {
		if got := convJ3Unkeyed(r[0], r[1], r[2]); got != r[3] {
			t.Errorf("unkeyed %v: %d", r, got)
		}
	}
	for s, want := range map[string]int{"": 0, "-": 0, "3": 3, "007": 7, "0": 0, "3é": 0, "18446744073709551617": 1000000000, "3\v": 0, "99999999999999999999999": 1000000000} {
		if got := convJ3Count(s); got != want {
			t.Errorf("count %q: %d", s, got)
		}
	}
}

func TestConvJ3BytesOf(t *testing.T) {
	a, b := convJ3TestSha("a"), convJ3TestSha("b")
	rows := []struct{ name, before, after, want string }{
		{"moved", a, b, "moved"},
		{"kept", a, a, "kept"},
		{"kept under another name", "1=" + a, "doc@" + a, "kept"},
		{"kept in another order", "1=" + a + " 2=" + b, "2=" + b + " 1=" + a, "kept"},
		{"one of two moved", "1=" + a + " 2=" + b, "1=" + a + " 2=" + a, "moved"},
		{"a vertical tab between two", "1=" + a + "\v2=" + b, "1=" + a, "moved"},
		{"no after", a, "", ""},
		{"an after that is no sha", a, "pending", ""},
		{"no before", "", a, ""},
		{"a short before", a[:63], b, ""},
		{"a tab in a list", "1=" + a + "\t2=" + a, b, ""},
		{"a tab in the list after", a, "1=" + b + "\t2=" + b, ""},
		{"a no-break space", a + "\u00a0", b, ""},
		{"a comma between two", a + "," + a, b, ""},
	}
	for _, r := range rows {
		x := convJ3BytesOf(record.ConvRepairTriple{Before: r.before, After: r.after})
		got := ""
		if x.Moved {
			got += "moved"
		}
		if x.Kept {
			got += "kept"
		}
		if got != r.want {
			t.Errorf("%s: %q, want %q", r.name, got, r.want)
		}
	}
	set := convJ3Notarized("1="+strings.Repeat("A", 64)+"\t"+b, "x@"+convJ3TestSha("c")+"\r")
	if len(set) != 2 || !set[a] || !set[b] {
		t.Errorf("notarized %v", set)
	}
}

func TestConvJ3Token(t *testing.T) {
	const same = ""
	for token, want := range map[string]string{
		"1.md#F-1":                         same,
		"01.md#F-1":                        "1.md#F-1",
		"cross-01.md#F-1":                  "cross-1.md#F-1",
		"coe-p1/01.md#F-1":                 "1.md#F-1",
		"./coe-p1/1.md#F-1":                "1.md#F-1",
		"shards/coe-p1/1.md#F-1":           "1.md#F-1",
		"./shards/coe-p1/1.md#F-1":         "1.md#F-1",
		"/a/s7/shards/coe-p1/1.md#F-1":     "1.md#F-1",
		"/a/s6/shards/coe-p1/1.md#F-1":     same,
		"../shards/coe-p1/1.md#F-1":        same,
		"other/coe-p1/1.md#F-1":            same,
		"coe-p1/shards/coe-p1/1.md#F-1":    same,
		"coe-p1/s7/shards/coe-p1/1.md#F-1": same,
		"coe-p2/1.md#F-1":                  same,
		"xcoe-p1/1.md#F-1":                 same,
		"COE-p1/1.md#F-1":                  same,
		"coe-p1/1.md":                      same,
		"x#a/coe-p1/1.md#F-1":              same,
		"1.md.draft#F-1":                   same,
		"é1.md#F-1":                        same,
	} {
		if want == same {
			want = token
		}
		if got := convJ3Token(token, "coe-p1", "s7"); got != want {
			t.Errorf("%q: %q, want %q", token, got, want)
		}
	}
	if got := convJ3Token("a//shards/coe-p1/1.md#F-1", "coe-p1", convJ3Sprint("a/..")); got == "1.md#F-1" {
		t.Errorf("an unknown sprint is matched: %q", got)
	}
}

func TestConvJ3Deferrals(t *testing.T) {
	text := "- **source:** 1.md#F-1, 2.md#F-2;3.md#F-3\n- `deferred-to`: requirements then\v\n" +
		"- deferred-to: architecture\n- source: 4.md#F-4\n- source: 5.md#F-5\n- deferred-to:\n" +
		"- source: 6.md#F-6\n- deferred-to: requirements\u00a0x\n- source: 7.md#F-7\n- Deferred-to: requirements\n"
	want := []convJ3Deferral{{"1.md#F-1", "requirements"}, {"2.md#F-2", "requirements"}, {"3.md#F-3", "requirements"}, {"5.md#F-5", ""}, {"6.md#F-6", "requirements\u00a0x"}}
	if got := convJ3Deferrals([]byte(text)); !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
	for name, want := range map[string]bool{"coe-deferral-p1.md": true, "-deferral-p.md": true, ".x-deferral-p1.md": false, "coe-deferral-p1.txt": false, "coe-deferral-1.md": false, "coe-Deferral-p1.md": false} {
		if convJ3DeferralName(name) != want {
			t.Errorf("%q is wanted %v", name, want)
		}
	}
}

func TestConvJ3Odd(t *testing.T) {
	for text, want := range map[string]string{
		convJ3TestDefer("k", "requirements"):                           "",
		convJ3TestDefer("k", "stories (see x)"):                        "",
		convJ3TestDefer("k", "step-3b"):                                "",
		convJ3TestDefer("k", "**requirements**"):                       "",
		"- deferred-to: Requirements\n":                                "",
		convJ3TestDefer("k", "requirements\u00a0"):                     `k is deferred to "requirements\u00a0"`,
		convJ3TestDefer("k", "\u2003requirements"):                     `k is deferred to "\u2003requirements"`,
		convJ3TestDefer("k", "requirementsé"):                          `k is deferred to "requirements\u00e9"`,
		convJ3TestDefer("k", "requirements\x01"):                       `k is deferred to "requirements\x01"`,
		convJ3TestDefer("k", "architecture\u00a0later"):                `k is deferred to "architecture\u00a0later"`,
		convJ3TestDefer("k", "requirements — later"):                   "",
		convJ3TestDefer("k", "Requirements"):                           "",
		convJ3TestDefer("k", "requirements,"):                          "",
		convJ3TestDefer("k", "3"):                                      "",
		convJ3TestDefer("k", ""):                                       "",
		convJ3TestDefer("k\u00a0", "requirements"):                     "k stands in a source that holds a blank outside ASCII",
		convJ3TestDefer("k\u00a0", "architecture"):                     "",
		"\u00a0- source: k\n- deferred-to: requirements\n":             "",
		"- source: k\n\u00a0- deferred-to: architecture\n":             "",
		"- source: k — a finding\u200a\n- deferred-to: architecture\n": "",
		"- source: k\xe9\n- deferred-to: requirements\n":               "",
	} {
		if got := strings.Join(convJ3Odd(convJ3Labels([]byte(text)), "requirements"), "|"); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

func TestConvJ3Judge(t *testing.T) {
	rows := []struct {
		name, successor string
		repaired        bool
		introduced      bool
		steps           []string
		want            string
	}{
		{"nothing", "requirements", false, false, nil, "deferred by none"},
		{"repaired", "requirements", true, true, []string{"x"}, ""},
		{"deferred", "requirements", false, false, []string{"requirements"}, ""},
		{"deferred twice", "requirements", false, false, []string{"requirements", "requirements"}, ""},
		{"deferred elsewhere", "requirements", false, false, []string{"stories"}, "not to requirements"},
		{"deferred elsewhere first", "requirements", false, false, []string{"stories", "requirements"}, "not to requirements"},
		{"deferred to nothing first", "requirements", false, false, []string{"", "requirements"}, "not to requirements"},
		{"another case", "requirements", false, false, []string{"Requirements"}, "not to requirements"},
		{"no successor", "", false, false, []string{"requirements"}, "no successor"},
		{"no successor and no step", "", false, false, []string{""}, "no successor"},
		{"introduced and deferred", "requirements", false, true, []string{"requirements"}, "introduced by the last repair"},
	}
	for _, r := range rows {
		in := convJ3In{Keys: []string{"1.md#F-1"}, Pass: "2", Successor: r.successor, Repaired: map[string]bool{"1.md#F-1": r.repaired},
			Introduced: map[string]bool{"1.md#F-1": r.introduced}, Deferred: map[string][]string{"1.md#F-1": r.steps}}
		got := strings.Join(convJ3Judge(in), "|")
		if (r.want == "") != (got == "") || !strings.Contains(got, r.want) {
			t.Errorf("%s: %q, want %q", r.name, got, r.want)
		}
	}
}

func TestConvJ3Named(t *testing.T) {
	const key = "1.md#F-1"
	for text, want := range map[string]bool{
		"1.md#F-1":                         true,
		"x\n`1.md#F-1`\n":                  true,
		"(1.md#F-1, y)":                    true,
		"cross-1.md#F-1":                   false,
		"11.md#F-1":                        false,
		"a/1.md#F-1":                       false,
		"a_1.md#F-1":                       false,
		"1.md#F-10":                        false,
		"1.md#F-1.":                        false,
		"1.md#F-1-a":                       false,
		"1.md#F-1Z":                        false,
		"1.md#F-1_":                        true,
		"1.md#F-10 and 1.md#F-1":           true,
		"1.md#f-1":                         false,
		"é1.md#F-1é":                       true,
		"\v1.md#F-1\u00a0":                 true,
		"x\x001.md#F-1":                    false,
		"1.md#F-\n1":                       false,
		"":                                 false,
		"see 1.md #F-1 and nothing else\r": false,
	} {
		if got := convJ3Named([]byte(text), key); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
	if convJ3Named([]byte("111"), "11") || convJ3Named([]byte("x"), "") {
		t.Error("a key inside a longer run is named, or an empty one is")
	}
}

type convJ3Scene struct{ *convKScene }

// pass writes a pass that notarizes the sha of `a`; major is its count, lines go before the scene's own.
func (s convJ3Scene) pass(name, at, major, body string, lines ...string) string {
	head := append(lines, "invoked_at: "+at, "verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: "+major, "artifact_sha: "+convJ3TestSha("a"))
	return s.put(convKTestSprint+"/"+name, convTestPass(head...)+body)
}

func (s convJ3Scene) at(name, text string) string { return s.put(convKTestSprint+"/"+name, text) }

func (s convJ3Scene) drop(name string) {
	s.t.Helper()
	if err := os.RemoveAll(filepath.Join(s.w.Root, convKTestSprint, name)); err != nil {
		s.t.Fatal(err)
	}
}

// asks runs the three arms over the files and compares what they answered: a finding as its rule word and `!`, an
// arm that could not judge as its name and reason. The run is given back with its findings' text.
func (s convJ3Scene) asks(name, want string, files ...string) *convRun {
	s.t.Helper()
	r := convTestOpen(s.t, s.w, convModeFull, files...)
	var got []string
	for _, arm := range []func() *base.Result{r.convArmJ3, r.convArmP1J, r.convArmJ3Deferral} {
		if res := arm(); res != nil {
			if res.Exit != 2 || res.Findings != nil {
				s.t.Errorf("%s: %+v", name, *res)
			}
			got = append(got, "stop")
		}
	}
	for _, f := range r.findings {
		got = append(got, strings.TrimPrefix(f.Rule, "converge-")+"!")
		if strings.Count(f.Text, "Fix: ") != 1 || f.Path == "" {
			s.t.Errorf("%s: finding %+v", name, f)
		}
	}
	for _, u := range r.unjudged {
		if !strings.HasPrefix(u, "ATTESTATION") {
			got = append(got, strings.ReplaceAll(u, "\t", " "))
		}
	}
	if have := strings.Join(got, "; "); have != want {
		s.t.Errorf("%s: %q, want %q\n%s", name, have, want, r.failText)
	}
	return r
}

func TestConvArmJ3(t *testing.T) {
	basetest.Beside(t)
	s := convJ3Scene{convKTestScene(t, "0.948.0", convKDay1, "0.949.0", convKDay3)}
	a, b := convJ3TestSha("a"), convJ3TestSha("b")
	const name = "requirements-adversarial-p1.md"
	const repair, serial, deferral = "requirements-repair-p1.md", "requirements-serial-repair-p1.md", "requirements-deferral-p1.md"
	p := s.pass(name, convKDay4, "0", "")
	s.asks("no MAJOR", "", p)
	s.pass(name, convKDay4, "0", convJ3TestDoc("F-1"))
	s.asks("a header that counts none", "", p)
	s.pass(name, convKDay4, "2", convJ3TestDoc("F-1", "F-2"), "verdict: EXIT_CONDITION_NOT_MET")
	s.asks("a pass that does not close", "", p)
	s.pass(name, convKDay4, "2", convJ3TestDoc("F-1", "F-2"))
	r := s.asks("both open", "j3!", p)
	for _, want := range []string{name + "#F-1", name + "#F-2", "architecture-context" + ".md", "read: none"} {
		if !strings.Contains(r.failText, want) {
			t.Errorf("the finding does not say %q: %s", want, r.failText)
		}
	}
	if r.findings[0].Path != p {
		t.Errorf("path %s", r.findings[0].Path)
	}
	for at, want := range map[string]string{convKDay3: "j3!", convKDay2: "J3 legacy", "2026-04-10": "J3 undated"} {
		s.pass(name, at, "2", convJ3TestDoc("F-1", "F-2"))
		s.asks("opened "+at, want, p)
	}
	s.pass(name, convKDay4, "2", convJ3TestDoc("F-1", "F-2"))

	one := convJ3TestEntry("doc", a, b, name+"#F-1", "Repaired")
	s.at(repair, one)
	r = s.asks("one repaired", "j3!", p)
	if strings.Contains(r.failText, "#F-1 is") || !strings.Contains(r.failText, "read: "+repair) {
		t.Errorf("one repaired: %s", r.failText)
	}
	s.at(serial, convJ3TestEntry("doc", a, b, name+"#F-2", "repaired"))
	s.asks("one repaired in each record", "", p)
	s.at(serial, convJ3TestEntry("doc", b, a, name+"#F-2", "repaired"))
	s.asks("a repair from bytes the pass did not see", "j3!", p)
	s.at(serial, convJ3TestEntry("doc", a, a, name+"#F-2", "repaired"))
	s.asks("a repair that moved nothing", "j3!", p)
	s.at(serial, convJ3TestEntry("doc", a, b, name+"#F-2", "skipped (nit)"))
	s.asks("a finding skipped", "j3!", p)
	s.at(serial, convJ3TestEntry("doc", a, b, name+"#F-9", "repaired")+convJ3TestEntry("doc", b, a, name+"#F-2", "repaired"))
	s.asks("a link does not close under another triple", "j3!", p)
	for _, label := range []string{"edit", "derivation"} {
		s.at(serial, strings.Replace(convJ3TestEntry("doc", a, b, name+"#F-2", "repaired"), "- "+label+":", "- "+label+"s:", 1))
		s.asks("a record without "+label, "j3!", p)
	}
	s.at(serial, "")
	s.drop(serial)
	s.at("requirements-repair-p2.md", convJ3TestEntry("doc", a, b, name+"#F-2", "repaired"))
	s.asks("another pass's record", "j3!", p)

	s.at(deferral, convJ3TestDefer(name+"#F-2", "architecture"))
	s.asks("the other deferred", "", p)
	s.at(deferral, convJ3TestDefer(name+"#F-2", "stories"))
	s.asks("deferred to another step", "j3!", p)
	s.at(deferral, convJ3TestDefer(name+"#F-2", "architecture"))
	s.pass(name, convKDay4, "2", convJ3TestDoc("F-1", "F-2"), "repair_introduced_keys: x "+name+"#F-2\r")
	s.asks("an introduced one deferred", "j3!", p)
	s.pass(name, convKDay4, "2", convJ3TestDoc("F-1", "F-2"), "artifact_sha: "+a+"\r")
	s.asks("a carriage return after the sha", "j3!", p)
	s.pass(name, convKDay4, "3", convJ3TestDoc("F-1", "F-2"))
	if r = s.asks("a MAJOR no key names", "j3!", p); !strings.Contains(r.failText, "1 MAJOR(s) have no key") {
		t.Errorf("no key: %s", r.failText)
	}
	s.pass(name, convKDay4, "2", convJ3TestDoc("F-1", "F-2"))
	s.asks("the same with its own count", "", p)

	if os.Getuid() != 0 {
		for f, want := range map[string]string{repair: "stop", deferral: "stop; stop"} {
			at := filepath.Join(s.w.Root, convKTestSprint, f)
			if err := os.Chmod(at, 0); err != nil {
				t.Fatal(err)
			}
			s.asks("a record that cannot be read", want, p)
			if err := os.Chmod(at, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}

	const wide = "pl\u00a0an-adversarial-p1.md"
	named := s.pass(wide, convKDay4, "1", convJ3TestDoc("F-1"))
	s.at("pl\u00a0an-repair-p1.md", convJ3TestEntry("doc", "01="+a, "01="+b, "F-9 "+wide+"#F-1", "repaired"))
	if r = s.asks("a series named with a wide blank", "j3!", named); !strings.Contains(r.failText, "without that blank") {
		t.Errorf("a series named with a wide blank: %s", r.failText)
	}

	stories := s.pass("stories-adversarial-p1.md", convKDay4, "1", "## Shard: story 01\n"+convJ3TestDoc("F-1"))
	s.at("stories-deferral-p1.md", convJ3TestDefer("1.md#F-1", "requirements"))
	if r = s.asks("a step with no successor", "j3!", stories); strings.Contains(r.failText, "deferred-to:") {
		t.Errorf("a deferral is offered: %s", r.failText)
	}
	s.at("stories-repair-p1.md", convJ3TestEntry("doc", "01="+a, "01="+b, "s7/shards/stories-p1/1.md#F-1", "repaired"))
	s.asks("the same repaired", "", stories)
	s.at("stories-repair-p1.md", convJ3TestEntry("doc", "01="+a, "01="+b, "s6/shards/stories-p1/1.md#F-1", "repaired"))
	s.asks("a repair of another sprint's finding", "j3!", stories)
	odd := s.pass("stories-pass1.md", convKDay4, "1", convJ3TestDoc("F-1"))
	s.asks("a name of another form", "J3 unreadable", odd)

	none := convJ3Scene{convKTestScene(t)}
	s.asks("the first pass dates the series", "j3!", s.pass("prd-adversarial-p1.md", convKDay4, "0", ""), s.pass("prd-adversarial-p2.md", convKDay1, "1", convJ3TestDoc("F-1")))
	none.asks("nothing installed", "J3 no-stamp", none.pass(name, convKDay4, "1", convJ3TestDoc("F-1")))
}

func TestConvArmJ3Deferral(t *testing.T) {
	basetest.Beside(t)
	s := convJ3Scene{convKTestScene(t, "0.949.0", convKDay3)}
	context := "requirements-context" + ".md"
	const name = "requirements-adversarial-p1.md"
	p := s.pass(name, convKDay4, "0", "", "verdict: EXIT_CONDITION_NOT_MET")
	s.asks("nothing deferred", "", p)
	s.at("coe-deferral-p2.md", convJ3TestDefer("1.md#F-1, 01.md#F-2", "requirements")+convJ3TestDefer("9.md#F-9", "architecture"))
	r := s.asks("no context", "j3-deferral!", p)
	if !strings.Contains(r.failText, "not on disk") || !strings.Contains(r.failText, "1.md#F-1 (coe-deferral-p2.md)") || strings.Contains(r.failText, "9.md#F-9") {
		t.Errorf("no context: %s", r.failText)
	}
	at := s.at(context, "Input 1.md#F-1 and 1.md#F-2 and cross-01.md#F-2\n")
	if r = s.asks("one named", "j3-deferral!", p); strings.Contains(r.failText, "1.md#F-1 (") || strings.Contains(r.failText, "on disk") || r.findings[0].Path != at {
		t.Errorf("one named: %+v", r.findings)
	}
	s.at(context, "Input 1.md#F-1 and 01.md#F-2\n")
	s.asks("both named", "", p)
	s.at("zz-deferral-p1.md", convJ3TestDefer("3.md#F-1", "requirements"))
	if r = s.asks("a second record", "j3-deferral!", p); strings.Count(r.failText, "3.md#F-1 (zz-deferral-p1.md)") != 1 {
		t.Errorf("a second record is owed once: %s", r.failText)
	}
	for day, want := range map[string]string{convKDay2: "J3-DEFERRAL legacy", "": "J3-DEFERRAL undated"} {
		s.pass(name, day, "0", "")
		s.asks("opened "+day, want, p)
	}
	s.pass(name, convKDay4, "0", "")
	s.at("zz-deferral-p1.md", convJ3TestDefer("1.md#F-1", "requirements\u00a0"))
	if r = s.asks("a step with a no-break space after it", "j3-deferral!", p); !strings.Contains(r.failText, "(zz-deferral-p1.md)") || r.findings[0].Path != p {
		t.Errorf("a step with a no-break space after it: %+v", r.findings)
	}
	s.pass(name, convKDay2, "0", "")
	s.asks("the same, opened before", "J3-DEFERRAL legacy", p)
	s.pass(name, convKDay4, "0", "")
	s.at("zz-deferral-p1.md", convJ3TestDefer("1.md#F-1", "requirements\v"))
	s.asks("a step with a vertical tab after it", "", p)
	for _, step := range []string{"Requirements", "requirements,", "3", "", "architecture", "architecture — later"} {
		s.at("zz-deferral-p1.md", convJ3TestDefer("9.md#F-9", step))
		s.asks("a step of "+step, "", p)
	}
	s.at("zz-deferral-p1.md", "\u00a0"+convJ3TestDefer("9.md#F-9", "requirements"))
	if r = s.asks("a no-break space before the label", "j3-deferral!", p); !strings.Contains(r.failText, "9.md#F-9 (zz-deferral-p1.md)") || strings.Contains(r.failText, "printable") {
		t.Errorf("a no-break space before the label: %q", r.failText)
	}
	s.at("zz-deferral-p1.md", "\u00a0"+convJ3TestDefer("1.md#F-1", "requirements"))
	s.asks("the same, named in the context", "", p)
	// The second source line is one in some locales alone: what either reading defers is owed.
	s.at("zz-deferral-p1.md", "- source: 7.md#F-1\n\u00a0"+convJ3TestDefer("1.md#F-1", "requirements"))
	if r = s.asks("a source behind a wide blank", "j3-deferral!", p); !strings.Contains(r.failText, "7.md#F-1 (zz") || strings.Contains(r.failText, "1.md#F-1 (zz-deferral-p1.md);") {
		t.Errorf("a source behind a wide blank: %s", r.failText)
	}
	s.at("zz-deferral-p1.md", "- source: 1.md#F-1\n\u00a0- source: 1.md#F-1\n- deferred-to: requirements\u00a0\n")
	if r = s.asks("both readings alike", "j3-deferral!", p); strings.Count(r.failText, "is deferred to") != 1 {
		t.Errorf("both readings alike: %s", r.failText)
	}
	s.at("zz-deferral-p1.md", "- source: 7.md#F-1\n- deferred-to: requirements\u00a0\n- source: 1.md#F-1\n\u00a0- deferred-to: architecture\n- deferred-to: requirements\u2003\n")
	if r = s.asks("a step only one reading gives a source", "j3-deferral!", p); !strings.Contains(r.failText, `1.md#F-1 is deferred to "requirements\u2003"`) {
		t.Errorf("a step only one reading gives a source: %s", r.failText)
	}
	s.at("zz-deferral-p1.md", convJ3TestDefer("3.md#F-1", "requirements"))
	arch := s.pass("architecture-adversarial-p1.md", convKDay4, "0", "")
	s.asks("the other step's own", "j3-deferral!", arch)
	s.asks("a series no step defers to", "", s.pass("coe-adversarial-p1.md", convKDay4, "0", ""))
	if os.Getuid() == 0 {
		return
	}
	s.pass(name, convKDay4, "0", "")
	dir := filepath.Join(s.w.Root, convKTestSprint)
	for _, c := range []struct {
		path      string
		off, back os.FileMode
	}{{filepath.Join(dir, "zz-deferral-p1.md"), 0, 0o644}, {filepath.Join(dir, context), 0, 0o644}, {dir, 0o311, 0o755}} {
		if err := os.Chmod(c.path, c.off); err != nil {
			t.Fatal(err)
		}
		s.asks("cannot be read: "+c.path, "stop", p)
		if err := os.Chmod(c.path, c.back); err != nil {
			t.Fatal(err)
		}
	}
}

func TestConvJ3Structured(t *testing.T) {
	entry := convJ3TestEntry("doc", "a", "b", "k", "repaired")
	if !convJ3Structured([]byte(entry)) {
		t.Error("an entry is not structured")
	}
	for _, label := range []string{"disposition", "edit", "derivation"} {
		if convJ3Structured([]byte(strings.Replace(entry, "- "+label+":", "- "+label+" :", 1))) {
			t.Errorf("structured without %s", label)
		}
	}
	for dir, want := range map[string]string{"/a/s7": "s7", "a/..": "", "a/.": "", "s7": "s7"} {
		if got := convJ3Sprint(dir); got != want {
			t.Errorf("%q: %q", dir, got)
		}
	}
}

func TestConvJ3KeysThatStayOpen(t *testing.T) {
	const key, dir = "1.md#F-2", "requirements-p1"
	for token, want := range map[string]bool{
		key: true, "y\u00a0" + key: true, "01.md#F-2": true, dir + "/1.md#F-2": true, "other/" + dir + "/01.md#F-2": true, "s6/shards/" + dir + "/1.md#F-2": true,
		"other/requirements-p2/1.md#F-2": false, "other" + dir + "/1.md#F-2": false, "é/1.md#F-2": false,
		"other/" + dir + "/x/1.md#F-2": false, "other/" + dir + "/1.md": false, "1.md#F-20": false,
	} {
		if got := convJ3IntroducedKeys("x.md#F-1 "+token+"\r", dir, "s7")[key]; got != want {
			t.Errorf("introduced %q: %v", token, got)
		}
	}
	rows := []struct {
		name, token, step string
		open              bool
	}{
		{"another sprint's, elsewhere", "s6/shards/" + dir + "/1.md#F-2", "stories", true},
		{"another sprint's, to the successor", "s6/shards/" + dir + "/1.md#F-2", "architecture", false},
		{"another pass's, elsewhere", "s6/shards/requirements-p2/1.md#F-2", "stories", false},
	}
	for _, r := range rows {
		in := convJ3In{Keys: []string{key}, Pass: "1", Successor: "architecture"}
		in.Deferred = convJ3DeferredKeys([]convJ3Deferral{{key, "architecture"}, {r.token, r.step}}, dir, "s7", "architecture")
		if got := len(convJ3Judge(in)) > 0; got != r.open {
			t.Errorf("%s: open %v", r.name, got)
		}
	}
	alone := convJ3DeferredKeys([]convJ3Deferral{{"s6/shards/" + dir + "/1.md#F-2", "architecture"}}, dir, "s7", "architecture")
	if len(alone[key]) != 0 {
		t.Errorf("another sprint's deferral closes the key: %v", alone)
	}
}
