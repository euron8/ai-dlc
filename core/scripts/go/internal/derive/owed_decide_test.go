package derive

import (
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// o is a path under the state directory, built from parts.
func o(rel string) string { return out + "/" + rel }

func TestClassify(t *testing.T) {
	const stem = "gate-20300102T030405Z"
	cases := []struct {
		path, want string
	}{
		{o("planning-artifacts/prd.md"), ScopeLiving},
		{o("planning-artifacts/s7/story.md"), ScopeCurrent},
		{o("planning-artifacts/s6/story.md"), ScopePast},
		{o("planning-artifacts/s07/story.md"), ScopeCurrent},
		{o("planning-artifacts/s7x/story.md"), ScopeLiving},
		{o("planning-artifacts/s7.md"), ScopeLiving},
		{o("a/b/s6/c/s7/x.md"), ScopePast},
		{o("planning-artifacts/prd-history.md"), ScopeHistory},
		{o("planning-artifacts/s7/prd-history.md"), ScopeHistory},
		{o("planning-artifacts/my-prd-history.md"), ScopeLiving},
		{o("planning-artifacts/archive/x.md"), ScopeHistory},
		{o("planning-artifacts/s7/archive/x.md"), ScopeHistory},
		{o("planning-artifacts/archived/x.md"), ScopeLiving},
		{o("planning-artifacts/archive.md"), ScopeLiving},
		{"docs/archive/x.md", ScopeLiving},
		{o("pipeline-history/pipeline-snapshot-archive.md"), ScopeHistory},
		{o("other/pipeline-snapshot-archive.md"), ScopeLiving},
		{o("ai-dlc-update/reconcile-log-20300102T0304Z.md"), ScopeHistory},
		{o("ai-dlc-update/reconcile-log-20300102T030405Z.md"), ScopeHistory},
		{o("ai-dlc-update/reconcile-log-notes.md"), ScopeLiving},
		{o("ai-dlc-update/push-candidate-ledger.md"), ScopeLiving},
		{o("ai-dlc-update/push-candidate-ledger.archive.md"), ScopeHistory},
		{o("planning-artifacts/implementation-readiness-report-2030-01-02.md"), ScopeHistory},
		{o("planning-artifacts/implementation-readiness-report.md"), ScopeLiving},
		{o("implementation-artifacts/pre-series/gate-adjudication/x.md"), ScopeHistory},
		{o("implementation-artifacts/s7/gate-adjudication/x.md"), ScopeHistory},
		{o("implementation-artifacts/s7/x.md"), ScopeCurrent},
		{o("gate-adjudication/" + stem + ".md"), ScopeCurrent},
		{o("gate-adjudication/" + stem), ScopeCurrent},
		{o("gate-adjudication/" + stem + "x.md"), ScopeHistory},
		{o("gate-adjudication/gate-20290101T000000Z.md"), ScopeHistory},
		{o("gate-adjudication/s7/x.md"), ScopeCurrent},
		{o("gate-adjudication/s6/x.md"), ScopePast},
		{"docs/s6/x.md", ScopeLiving},
		{"README.md", ScopeLiving},
	}
	for _, tc := range cases {
		if got := classify(tc.path, stem, 7); got != tc.want {
			t.Errorf("classify(%s) = %s, want %s", tc.path, got, tc.want)
		}
	}
	// With no live gate, every unslotted file of the gate directory is history.
	if got := classify(o("gate-adjudication/"+stem+".md"), "", 7); got != ScopeHistory {
		t.Errorf("no live gate: %s", got)
	}
}

func TestPickLiveGate(t *testing.T) {
	v := func(s string) string { return s + verdictSuffix }
	live, stems := pickLiveGate([]string{v("a-20300101T000000Z"), v("b-20300103T000000Z"), v("c-20300102T000000Z"), v("no-stamp"), v("d-20300103T0000Z"), "e-20300109T000000Z.json", v("z-20300103T000000Z")})
	if live != "b-20300103T000000Z" {
		t.Errorf("the greatest stamp, the first of two equal: %q", live)
	}
	if want := []string{"a-20300101T000000Z", "b-20300103T000000Z", "c-20300102T000000Z", "z-20300103T000000Z"}; !reflect.DeepEqual(stems, want) {
		t.Errorf("conforming stems %v", stems)
	}
	if live, stems := pickLiveGate([]string{v("no-stamp")}); live != "" || stems != nil {
		t.Errorf("no conforming verdict: %q %v", live, stems)
	}
	if !LiveGateHas("g-1", "g-1") || !LiveGateHas("g-1", "g-1.review.md") || LiveGateHas("g-1", "g-12.md") || LiveGateHas("", "") || LiveGateHas("", ".md") {
		t.Error("LiveGateHas")
	}
}

func TestRepointAndLocate(t *testing.T) {
	rp := func(key, to, cmd string) record.OwedRow {
		return record.OwedRow{Kind: record.OwedKindRepointed, Key: key, NewKey: to, Command: cmd}
	}
	rows := []record.OwedRow{rp("a:1", "b:2", "c1"), rp("b:2", "c:3", "c2"), rp("a:1", "d:4", "c3"), rp("x:1", "y:1", "cx"), rp("y:1", "x:1", "cy"), rp("s:1", "s:1", "fixed")}
	for _, tc := range []struct {
		key, tkey, tcmd string
		hops            int
	}{
		{"n:1", "n:1", "orig", 0},
		{"a:1", "d:4", "c3", 1},    // the LATEST re-point of a key
		{"b:2", "c:3", "c2", 1},    // one hop
		{"x:1", "x:1", "cy", 2},    // a cycle ends at the key already visited
		{"s:1", "s:1", "fixed", 1}, // the same key: a command fixed in place
	} {
		tkey, tcmd, hops, ok := repointTarget(tc.key, "orig", rows)
		if !ok || tkey != tc.tkey || tcmd != tc.tcmd || hops != tc.hops {
			t.Errorf("repointTarget(%s) = %s %s %d %v", tc.key, tkey, tcmd, hops, ok)
		}
	}
	var chain []record.OwedRow
	key := func(i int) string { return "f:" + strings.Repeat("1", i+1) }
	for i := 0; i < maxRepoints+1; i++ {
		chain = append(chain, rp(key(i), key(i+1), "c"))
	}
	if _, _, _, ok := repointTarget(key(0), "c", chain); ok {
		t.Error("a chain past the bound was followed")
	}
	if tkey, _, hops, ok := repointTarget(key(1), "c", chain); !ok || hops != maxRepoints || tkey != key(maxRepoints+1) {
		t.Errorf("a chain at the bound: %s %d %v", tkey, hops, ok)
	}
	for _, tc := range []struct {
		lines       []int
		rec, line   int
		found, okay bool
	}{
		{nil, 5, 0, false, true},
		{[]int{9}, 5, 9, true, true},
		{[]int{3, 5, 9}, 5, 5, true, true},
		{[]int{3, 9}, 5, 0, false, false},
	} {
		line, found, ok := locate(tc.lines, tc.rec)
		if line != tc.line || found != tc.found || ok != tc.okay {
			t.Errorf("locate(%v, %d) = %d %v %v", tc.lines, tc.rec, line, found, ok)
		}
	}
	if f, l := splitKey("a:b.md:12"); f != "a:b.md" || l != 12 {
		t.Errorf("splitKey: %s %d", f, l)
	}
}

func TestOwedLines(t *testing.T) {
	r := record.OwedRow{Key: "f.md:3", Command: "wc -l f", Range: "a..b", Log: "log.md"}
	if got := infoLine(ScopePast, r); !strings.HasPrefix(got, "INFO\tpast-sprint\tf.md:3 recorded in a sprint that has since finished") || !strings.HasSuffix(got, "NOT closed ($ wc -l f; a..b; log.md)") {
		t.Errorf("past: %q", got)
	}
	if got := infoLine(ScopeHistory, r); !strings.HasPrefix(got, "INFO\thistory\tf.md:3 is in a history file") {
		t.Errorf("history: %q", got)
	}
	if got := openLine("f.md:3", "STALE", "wc -l f", "a..b", "log.md"); got != "OPEN\tf.md:3\tSTALE\t$ wc -l f\ta..b\tlog.md" {
		t.Errorf("open: %q", got)
	}
	lines := []string{unmeasuredAbsent("r"), infoLine(ScopePast, r), infoLine(ScopeHistory, r), infoLine(ScopeHistory, r), "OPEN\tx", "OPEN\ty", "OPEN\tz"}
	if got := summaryLine(lines, 1, "out.txt"); got != "owed-derivations: OPEN 3, INFO past-sprint 1, INFO history 2, UNMEASURED 1, exit 1, full output out.txt" {
		t.Errorf("summary: %q", got)
	}
	for kind, want := range map[string]string{KindStale: "LIVING-STALE", KindRefused: "LIVING-ALLOWLIST", KindReadsStdin: "LIVING-READS-STDIN", KindUnrun: "LIVING-UNRUN"} {
		if got := livingReason(kind); got != want {
			t.Errorf("livingReason(%s) = %s", kind, got)
		}
	}
	all := []Derivation{{Line: 3, Command: "a", Kind: KindStale}, {Line: 9, Command: "a", Kind: KindReproduced}, {Line: 12, Command: "b", Kind: KindStale}, {Line: 20, Command: "b", Kind: KindUnrun}}
	if !laterReproduces(all, all[0]) || laterReproduces(all, all[2]) || laterReproduces(all, all[1]) {
		t.Error("laterReproduces")
	}
}

func seg(argv ...string) Segment {
	wk := walkSegment(strings.Join(argv, " "), argv, true, func(string) bool { return true })
	return segments([]segWalk{wk})[0]
}

func TestAskedWords(t *testing.T) {
	cases := []struct {
		segs []Segment
		want []string
	}{
		{[]Segment{seg("grep", "-n", "pat", "a/b.md")}, []string{"pat", "a/b.md"}},
		{[]Segment{seg("grep", "-f", "pats.txt", "a.md")}, []string{"pats.txt", "a.md"}},
		{[]Segment{seg("grep", "-e", "pat", "a.md")}, []string{"a.md"}},
		{[]Segment{seg("grep", "-c", "x", "a.md"), seg("wc", "-l")}, []string{"x", "a.md"}},
		{[]Segment{seg("git", "show", "HEAD:a/b.md")}, []string{"HEAD:a/b.md"}},
		// A -C segment: the directory is where it runs and is never asked; its operands are read under it.
		{[]Segment{seg("git", "-C", "sub", "log", "--oneline", "x.md")}, []string{"sub/x.md"}},
		{[]Segment{seg("git", "-C", "sub", "show", "HEAD:a/b.md")}, []string{"a/b.md"}},
		{[]Segment{seg("git", "-C", "sub", "show", "HEAD:./b.md")}, []string{"sub/b.md"}},
		{[]Segment{seg("git", "-C", "sub/deep", "show", "HEAD:../b.md")}, []string{"sub/b.md"}},
		{[]Segment{seg("git", "-C", "sub", "show", ":2:a.md", ":b.md")}, []string{"a.md", "b.md"}},
		{[]Segment{seg("git", "-C", "sub", "diff", "--stat", "../a.md")}, []string{"a.md"}},
		{[]Segment{seg("git", "-C", "/abs/dir", "ls-files", "x")}, []string{"/abs/dir/x"}},
		{[]Segment{seg("git", "-C", "sub")}, nil},
	}
	for _, tc := range cases {
		if got := PathWords(tc.segs); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %q, want %q", tc.segs[0].Argv, got, tc.want)
		}
	}
	// A collapsed seg/.. that crosses a link forces the answer: git resolves .. physically.
	isLink := func(rel string) bool { return rel == "sub/link" }
	if _, forced := askedWords([]Segment{seg("git", "-C", "sub/link", "diff", "../a.md")}, isLink); !forced {
		t.Error("a .. past a linked segment was read as text")
	}
	if _, forced := askedWords([]Segment{seg("git", "-C", "sub/dir", "diff", "../a.md")}, isLink); forced {
		t.Error("a .. past a plain directory was forced")
	}
	for in, want := range map[string]string{"HEAD:a/b": "a/b", ":2:a": "a", ":a": "a", "a/b": "a/b", "x:y:z": "y:z", ":7:a": "7:a"} {
		if got := revPath(in); got != want {
			t.Errorf("revPath(%s) = %s", in, got)
		}
	}
	for in, want := range map[string]string{"a/./b//c": "a/b/c", "a/../b": "b", "": "", "./": "", "a/b/..": "a"} {
		if got, ok := cdNorm(in); !ok || got != want {
			t.Errorf("cdNorm(%q) = %q %v", in, got, ok)
		}
	}
	if _, ok := cdNorm("a/../.."); ok {
		t.Error("a path above the root was normalised")
	}
}

func TestReadsCore(t *testing.T) {
	globs := []string{".claude/skills/ai-dlc/SKILL.md", ".claude/skills/ai-dlc/steps/*.md", "scripts/ai-dlc/*", ".claude/hooks/*"}
	in := map[string]bool{".claude/skills/ai-dlc/SKILL.md": true, ".claude/skills/ai-dlc/steps/a.md": true, "scripts/ai-dlc/x": true}
	isCore := func(p string) bool { return in[p] }
	cases := []struct {
		words []string
		want  bool
	}{
		{[]string{"pat", "src/app.go"}, false},
		{[]string{"pat", ".claude/skills/ai-dlc/SKILL.md"}, true},
		{[]string{"HEAD:.claude/skills/ai-dlc/steps/a.md"}, true},
		{[]string{"/root/scripts/ai-dlc/x"}, true},
		{[]string{"scripts/ai-dlc"}, true}, // a directory that opens a pattern
		{[]string{"scripts/ai-dlc/"}, true},
		{[]string{".claude"}, false}, // slashless: skipped, as every pattern has a slash
		{[]string{"scripts"}, false},
		{[]string{"scripts/other"}, false},
		{[]string{"SKILL.md"}, false}, // a slashless word names no core file when every pattern has a slash
		{[]string{"-n", ""}, false},
	}
	for _, tc := range cases {
		if got := readsCore(tc.words, "/root", globs, isCore); got != tc.want {
			t.Errorf("readsCore(%q) = %v", tc.words, got)
		}
	}
	// A set with a slashless pattern: a slashless word is asked.
	if !readsCore([]string{"VERSION"}, "/root", []string{"VERSION", "a/[/]b"}, func(p string) bool { return p == "VERSION" }) {
		t.Error("a slashless word was skipped though a pattern has no slash")
	}
	if readsCore([]string{"VERSION"}, "/root", []string{"a/b", "[/]c/d"}, func(string) bool { return true }) {
		t.Error("a slashless word was asked though every pattern has a slash outside a class")
	}
}
