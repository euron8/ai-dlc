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
func TestConvRiStands(t *testing.T) {
	got := mergeAdvRepairOut{Introduced: 2, Keys: []string{"01.md#F-1", "02.md#F-2"}}
	for _, c := range []struct {
		name, digits, keys string
		want               convRiKind
	}{
		{"both", "2", "01.md#F-1 02.md#F-2", convRiAgrees},
		{"spaced otherwise", "2", " 01.md#F-1 \t 02.md#F-2\t", convRiAgrees},
		{"a count too low", "1", "01.md#F-1 02.md#F-2", convRiDiffers},
		{"a count too high", "3", "01.md#F-1 02.md#F-2", convRiDiffers},
		{"a leading zero", "02", "01.md#F-1 02.md#F-2", convRiDiffers},
		{"no digits", "-", "01.md#F-1 02.md#F-2", convRiDiffers},
		{"no keys", "2", "", convRiDiffers},
		{"a key short", "2", "01.md#F-1", convRiDiffers},
		{"another key", "2", "01.md#F-1 02.md#F-3", convRiDiffers},
		{"another order", "2", "02.md#F-2 01.md#F-1", convRiDiffers},
		{"another case", "2", "01.md#f-1 02.md#F-2", convRiDiffers},
		{"a vertical tab between", "2", "01.md#F-1\v02.md#F-2", convRiDiffers},
		{"a no-break space between", "2", "01.md#F-1\u00a002.md#F-2", convRiDiffers},
		{"a letter more", "2", "01.md#F-1 02.md#F-2é", convRiDiffers},
		{"none of them", "0", "", convRiFewer},
		{"the first alone", "1", "01.md#F-1", convRiFewer},
		{"the last alone", "1", "02.md#F-2", convRiFewer},
		{"one twice", "2", "02.md#F-2 02.md#F-2", convRiDiffers},
		{"none of them in two digits", "00", "", convRiDiffers},
		{"fewer, and a key that is not derived", "1", "03.md#F-1", convRiDiffers},
	} {
		if kind := convRiStands(c.digits, c.keys, got); kind != c.want {
			t.Errorf("%s: %d, want %d", c.name, kind, c.want)
		}
	}
	if kind := convRiStands("0", "", mergeAdvRepairOut{}); kind != convRiAgrees {
		t.Errorf("none of either: %d", kind)
	}
	was := got
	got = mergeAdvRepairOut{Old: &was}
	for _, c := range []struct {
		name, digits, keys string
		want               convRiKind
	}{
		{"the older answer", "2", "01.md#F-1 02.md#F-2", convRiOld},
		{"the answer of now", "0", "", convRiAgrees},
		{"the older one, a key short", "2", "01.md#F-1", convRiDiffers},
		{"the older one, a key and the count short", "1", "01.md#F-1", convRiDiffers},
		{"the older one, another count", "3", "01.md#F-1 02.md#F-2", convRiDiffers},
		{"the older one, another order", "2", "02.md#F-2 01.md#F-1", convRiDiffers},
	} {
		if kind := convRiStands(c.digits, c.keys, got); kind != c.want {
			t.Errorf("%s: %d, want %d", c.name, kind, c.want)
		}
	}
	// A pass with other bytes than the merge wrote: the count it is read with is the one that is judged.
	got = was
	for _, c := range []struct {
		name, digits, keys, read string
		want                     convRiKind
	}{
		{"both, and read so", "2", "01.md#F-1 02.md#F-2", "2", convRiAgrees},
		{"both, and read with none", "2", "01.md#F-1 02.md#F-2", "0", convRiAgrees},
		{"both, and read with more", "2", "01.md#F-1 02.md#F-2", "3", convRiDiffers},
		{"none, and read with more", "0", "", "3", convRiDiffers},
		{"none, and read with as many as are derived", "0", "", "2", convRiDiffers},
		{"none, and read with none", "0", "", "0", convRiDiffers},
	} {
		if kind := convRiEdited(c.digits, c.keys, c.read, got); kind != c.want {
			t.Errorf("edited, %s: %d, want %d", c.name, kind, c.want)
		}
	}
	if kind := convRiEdited("2", "01.md#F-1 02.md#F-2", "2", mergeAdvRepairOut{Old: &was}); kind != convRiDiffers {
		t.Errorf("edited, the older answer: %d", kind)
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
			case len(r.findings) != 1 || c.finding == "" || r.findings[0].Rule != "converge-r" || !strings.Contains(r.findings[0].Text, c.finding) || !strings.Contains(r.findings[0].Text, "Fix: move the file aside and merge the pass again from its shards with `scripts/ai-dlc/go/ai-dlc round merge adversarial <the arguments of this round's merge>`, while the reviewed files still hold the bytes it names."):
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
