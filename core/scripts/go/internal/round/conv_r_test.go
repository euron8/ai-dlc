package round

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Must-not: a repair-introduced count or key list that differs from the derivation passes.
func TestConvRiJudge(t *testing.T) {
	got := mergeAdvRepairOut{Introduced: 2, Keys: []string{"01.md#F-1", "02.md#F-2"}}
	for _, c := range []struct {
		name, digits, keys string
		ok                 bool
	}{
		{"both", "2", "01.md#F-1 02.md#F-2", true},
		{"spaced otherwise", "2", " 01.md#F-1 \t 02.md#F-2\t", true},
		{"a count too low", "1", "01.md#F-1 02.md#F-2", false},
		{"a count too high", "3", "01.md#F-1 02.md#F-2", false},
		{"a leading zero", "02", "01.md#F-1 02.md#F-2", false},
		{"no digits", "-", "01.md#F-1 02.md#F-2", false},
		{"no keys", "2", "", false},
		{"a key short", "2", "01.md#F-1", false},
		{"another key", "2", "01.md#F-1 02.md#F-3", false},
		{"another order", "2", "02.md#F-2 01.md#F-1", false},
		{"another case", "2", "01.md#f-1 02.md#F-2", false},
		{"a vertical tab between", "2", "01.md#F-1\v02.md#F-2", false},
		{"a no-break space between", "2", "01.md#F-1\u00a002.md#F-2", false},
		{"a letter more", "2", "01.md#F-1 02.md#F-2é", false},
	} {
		if text := convRiJudge("p2.md", c.digits, c.keys, got); (text == "") != c.ok || (!c.ok && strings.Count(text, "Fix:") != 1) {
			t.Errorf("%s: %q", c.name, text)
		}
	}
	if text := convRiJudge("p2.md", "0", "", mergeAdvRepairOut{}); text != "" {
		t.Errorf("none of either: %q", text)
	}
}

func TestConvArmR(t *testing.T) {
	basetest.Beside(t)
	filler := strings.Join(mergeAdvRepairTestFiller(40), "\n")
	old, now := filler+"\n", filler+"\n"+mergeAdvRepairTestNew+"\n"
	const key = "doc-adversarial-p2.md#F-1"
	open := func(t *testing.T, w base.World, snapshots bool, lines ...string) *convRun {
		dir := w.Root + "/st/s1"
		put := func(k int, text string, extra ...string) {
			convTestWrite(t, w, fmt.Sprintf("%s/doc-adversarial-p%d.md", dir, k), mergeAdvDeriveTestPass(append([]string{
				"artifact_sha: " + mergeAdvDeriveTestSha(text), "repair_share_measure: words", "findings_major_repair_introduced: 9"}, extra...), nil,
				"### F-1 MAJOR x\nquote: "+mergeAdvRepairTestNew, "### F-2 MAJOR y"))
		}
		put(1, old, "shard_tool_use_ids: 1=toolu_a")
		put(2, now)
		p2 := dir + "/doc-adversarial-p2.md"
		convTestWrite(t, w, p2, mergeAdvDeriveTestPass(append([]string{"artifact_sha: " + mergeAdvDeriveTestSha(now), "repair_share_measure: words"}, lines...), nil,
			"### F-1 MAJOR x\nquote: "+mergeAdvRepairTestNew, "### F-2 MAJOR y"))
		if snapshots {
			if notes := mergeAdvSnapPublish(w, dir, map[string][]byte{mergeAdvDeriveTestSha(old): []byte(old), mergeAdvDeriveTestSha(now): []byte(now)}); len(notes) != 0 {
				t.Fatal(notes)
			}
		}
		return convTestOpen(t, w, convModeFull, "--series", dir+"/doc-adversarial-p")
	}
	const ids, one, keys = "shard_tool_use_ids: 1=toolu_a", "findings_major_repair_introduced: 1", "repair_introduced_keys: " + key
	for _, c := range []struct {
		name      string
		snapshots bool
		lines     []string
		finding   string
		unjudged  string
	}{
		{"the count and the key", true, []string{ids, one, keys}, "", ""},
		{"another count", true, []string{ids, "findings_major_repair_introduced: 2", keys}, "derive 1 with keys {" + key + "}", ""},
		{"no key", true, []string{ids, one}, "with keys {}, but", ""},
		{"no such line", true, []string{ids}, "", ""},
		{"a pass no merge wrote", true, []string{"findings_major_repair_introduced: 2"}, "", ""},
		{"no snapshot", false, []string{ids, "findings_major_repair_introduced: 2"}, "", "R\tno-record"},
	} {
		for _, opts := range [][]basetest.Option{nil, {basetest.Installed(), basetest.In("sub/dir")}} {
			w, _ := basetest.World(t, opts...)
			r := open(t, w, c.snapshots, c.lines...)
			if res := r.convArmR(); res != nil {
				t.Errorf("%s: %+v", c.name, *res)
			}
			if got := strings.Join(r.unjudged, " "); !strings.HasSuffix(got, c.unjudged) || (c.unjudged == "" && strings.Contains(got, "R\t")) {
				t.Errorf("%s: not judged %q", c.name, got)
			}
			switch {
			case c.finding == "" && len(r.findings) == 0:
			case len(r.findings) != 1 || c.finding == "" || r.findings[0].Rule != "converge-r" || !strings.Contains(r.findings[0].Text, c.finding) || !strings.Contains(r.findings[0].Text, "merge the pass again from its shards with `scripts/ai-dlc/go/ai-dlc round merge adversarial <the arguments of this round's merge>`, or"):
				t.Errorf("%s: %+v, want %q", c.name, r.findings, c.finding)
			}
		}
	}

	// A snapshot under a name its bytes do not have, this pass's or the one's before it, is a finding. One that is
	// there and cannot be read stops the arm; one that is absent leaves the pass not judged.
	for i, text := range []string{old, now, now} {
		w, _ := basetest.World(t)
		r := open(t, w, true, ids, "findings_major_repair_introduced: 2", "repair_introduced_keys: x")
		at := w.Root + "/st/s1/" + record.MergeSnapshotDir + "/" + mergeAdvDeriveTestSha(text)
		convTestWrite(t, w, at, text+"x")
		if i == 2 { // both passes notarized the same bytes
			p1 := strings.Replace(r.passes[1].File, "p2.md", "p1.md", 1)
			data, err := w.FS.ReadFile(p1)
			if err != nil {
				t.Fatal(err)
			}
			convTestWrite(t, w, p1, strings.Replace(string(data), mergeAdvDeriveTestSha(old), mergeAdvDeriveTestSha(now), 1))
		}
		if res := r.convArmR(); res != nil || len(r.findings) != 1 || r.findings[0].Rule != "converge-r" || !strings.Contains(r.failText, at) || strings.Count(r.failText, record.MergeSnapshotDir) != 1 || strings.Count(r.failText, "Fix:") != 1 || strings.Contains(strings.Join(r.unjudged, " "), "R\t") {
			t.Errorf("other bytes: %+v %+v %v", res, r.findings, r.unjudged)
		}
		r.findings, r.unjudged = nil, nil
		r.w.FS = convNTestFS{w.FS, at}
		if res := r.convArmR(); res == nil || res.Exit != 2 || len(r.findings)+len(r.unjudged) != 0 {
			t.Errorf("cannot be read: %+v %+v %v", res, r.findings, r.unjudged)
		}
		r.w.FS = w.FS
		if err := w.FS.Remove(at); err != nil {
			t.Fatal(err)
		}
		if res := r.convArmR(); res != nil || len(r.findings) != 0 || strings.Join(r.unjudged, " ") != "R\tno-record" {
			t.Errorf("absent: %+v %+v %v", res, r.findings, r.unjudged)
		}
	}

	w, _ := basetest.World(t)
	r := open(t, w, true, ids, "findings_major_repair_introduced: 2")
	good := w.FS
	r.w.FS = convNTestFS{good, r.passes[1].File}
	if res := r.convArmR(); res == nil || res.Exit != 2 || len(r.findings) != 0 {
		t.Errorf("a pass that cannot be read: %+v %+v", res, r.findings)
	}
	r.w.FS = convNTestFS{good, convDir(r.passes[1].File)}
	if res := r.convArmR(); res == nil || res.Exit != 2 || len(r.findings) != 0 {
		t.Errorf("a directory that cannot be listed: %+v %+v", res, r.findings)
	}
	r.w.FS = good
	r.passes[1].File = convDir(r.passes[1].File) + "/doc-adversarial-px.md"
	r.unjudged = nil
	if res := r.convArmR(); res != nil || len(r.findings) != 0 || strings.Join(r.unjudged, "") != "R\trefused" {
		t.Errorf("no pass: %+v %v %+v", res, r.unjudged, r.findings)
	}
}
