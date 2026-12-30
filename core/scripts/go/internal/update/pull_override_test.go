package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestPullOverridesRead(t *testing.T) {
	basetest.Beside(t)
	w, p := openProj(t)
	gd := p.Root() + "/.git"
	id := strings.Repeat("a", 40)
	snap := pullSnapshot{Version: "2", Theirs: id, Run: "r"}
	if rows, err := pullOverridesRead(w, gd, snap); err != nil || rows != nil {
		t.Errorf("no sidecar: %v %v", rows, err)
	}
	for text, want := range map[string]int{"ai-dlc-dirty-overrides 1 " + id + " r\np\ttaken\t-\n": 1, "ai-dlc-dirty-overrides 1 " + id + " other\np\ttaken\t-\n": 0,
		"ai-dlc-dirty-overrides 1 " + strings.Repeat("b", 40) + " r\np\ttaken\t-\n": 0, "damaged\n": -1} {
		put(t, gd, "ai-dlc-pull/dirty-snapshot.overrides", text)
		if rows, err := pullOverridesRead(w, gd, snap); (err != nil) != (want < 0) || len(rows) != max(want, 0) {
			t.Errorf("%q: %v %v", text, rows, err)
		}
	}
}

// Overrides in every state, in one project: which join the commit, which are held, what the merge starts from.
func TestPullOverridesJudged(t *testing.T) {
	basetest.Beside(t)
	g := openPullRig(t)
	at := func(name string) string { return ".claude/skills/k/overrides/" + name }
	write := func(kind OvrKind, name, now string) {
		t.Helper()
		before, err := OvrBefore(g.p, at(name))
		must(t, err)
		g.lay(at(name), now)
		must(t, OvrRecord(g.p, kind, filepath.Join(g.r, at(name)), before))
	}
	x := ovrText
	all := []string{"taken", "left", "left then found", "retired", "retired, a link now", "later", "later, a NUL", "later, a version gone", "later, put back", "later, lost", "later, a link now", "unsure", "never stamped"}
	for _, n := range all {
		g.lay(at(n), x("H"))
	}
	g.commitAll()
	for _, n := range all {
		if !strings.HasPrefix(n, "retired") {
			g.lay(at(n), x("O"))
		}
	}
	g.lay(at("later, a NUL"), x("O")+"\x00")
	write(OvrMerge, "taken", x("MO"))
	write(OvrStamp, "taken", x("SMO"))
	write(OvrRetire, "retired", "")
	write(OvrRetire, "retired, a link now", "")
	snap := *g.snapshot()
	// The snapshot of a taken one holds the operator's side.
	for i, r := range snap.Rows {
		if r.Path == at("taken") {
			snap.Rows[i].Work = projBlobID([]byte(x("O")))
		}
	}
	var side []pullOverride
	for n, state := range map[string]string{"taken": pullTaken, "left": pullLeft, "left then found": pullLeft, "retired": pullTaken, "retired, a link now": pullTaken, "void": pullLate} {
		head, err := ovrHead(g.p, at(n))
		must(t, err)
		side = append(side, pullOverride{at(n), state, head})
	}
	for _, n := range []string{"left then found", "later", "later, a version gone", "later, put back", "later, lost", "later, a link now", "never stamped"} {
		write(OvrMerge, n, x("MO"))
	}
	for _, n := range []string{"left then found", "later", "later, a version gone", "later, put back", "later, lost", "later, a link now"} {
		write(OvrStamp, n, x("SMO"))
	}
	write(OvrStamp, "later, a NUL", x("SO")+"\x00")
	write(OvrStamp, "unsure", x("SO"))
	write(OvrStamp, "left", x("SO"))
	g.lay(at("later, put back"), x("CO"))
	g.lay(at("later, lost"), x("O"))
	g.lay(at("later, a version gone"), x("SMO")+"more\n")
	g.lay(at("retired, a link now"), "->nowhere")
	put(t, g.r, "elsewhere", x("SMO"))
	g.lay(at("later, a link now"), "->"+g.r+"/elsewhere")
	rows, err := OvrLive(g.p)
	must(t, err)
	// The version is shared by the overrides of one text, so this one gets a text of its own.
	for i, r := range rows {
		if r.Path == at("later, a version gone") {
			rows[i].Ours = strings.Repeat("c", 40)
		}
	}
	var text strings.Builder
	for _, r := range rows {
		line, err := keyLine(r.Path, r.Ours, r.Resolved, r.Head, r.State, r.Index)
		must(t, err)
		text.WriteString(line)
	}
	put(t, g.r, ".git/ai-dlc-pull/override-resolutions", text.String())

	got, err := pullOverrides(g.p, snap, side, g.status(false))
	must(t, err)
	take := map[string]bool{"taken": true, "left then found": true, "retired": true, "later": true}
	for _, n := range append(all, "void") {
		held := !take[n] && n != "never stamped"
		if got.Take[at(n)] != take[n] || got.Hold[at(n)] != held {
			t.Errorf("%s: take %v hold %v", n, got.Take[at(n)], got.Hold[at(n)])
		}
	}
	if len(got.Base) != 1 || got.Base[at("left then found")] != projBlobID([]byte(x("O"))) {
		t.Errorf("the merge bases: %v", got.Base)
	}
	late := ""
	for _, o := range got.Late {
		late += strings.TrimPrefix(o.Path, at("")) + "; "
	}
	if late != "later; later, a version gone; later, a link now; later, a NUL; unsure; " {
		t.Errorf("to be named: %s", late)
	}
	// The notes read what the commit takes from the merge, the work tree or HEAD.
	in := g.ask(&snap)
	in.Overrides = got
	var chosen []pullStatusRow
	for _, r := range in.Take {
		if got.Take[r.Path] {
			chosen = append(chosen, r)
		}
	}
	in.Take = chosen
	m, err := pullMerge(g.p, in)
	must(t, err)
	blobs := map[string]string{}
	for _, e := range m.Entries {
		blobs[e.Path] = e.Blob
	}
	if len(m.Refused) != 0 || blobs[at("later")] != projBlobID([]byte(x("SM"))) || blobs[at("left then found")] != projBlobID([]byte(x("SM"))) || blobs[at("taken")] == "" || blobs[at("retired")] != "" {
		t.Errorf("the merge: %v %v", m.Refused, blobs)
	}
	if !m.Same[at("left")] {
		t.Error("a held override is not among those the commit takes nothing of")
	}
	noted, err := pullOverrideNotes(g.p, pullOverrideNotesIn{Base: "b", Theirs: "t", Snapshot: snap, Overrides: got, Merged: m.Entries, Now: g.status(false), Take: chosen})
	must(t, err)
	said := strings.Join(noted.Notes, "\n")
	for name, want := range map[string]string{"taken": "resolved", "retired": "resolved", "later": "resolved", "left": "uncommitted", "unsure": "uncommitted", "later, a version gone": "uncommitted"} {
		if !strings.Contains(said, "NOTE deliver-override-"+want+" "+at(name)+" ") {
			t.Errorf("%s: no %s note", name, want)
		}
	}
	_, tail, found := strings.Cut(said, ") and run ")
	if !found {
		t.Fatal(said)
	}
	tail, _, _ = strings.Cut(tail, ";")
	for _, fault := range (typedProject{t: t, w: g.w}).typed(tail, []string{PullDeliverVerb, "b", "t"}) {
		t.Error(fault)
	}
	if noted.Before != 2 || len(noted.Join) != 1 || noted.Join[0].Path != at("later") {
		t.Errorf("before %d, to join %v", noted.Before, noted.Join)
	}
}

// What the commit would hold is read in the repository's form, a link as a link.
func TestPullWorkBlob(t *testing.T) {
	basetest.Beside(t)
	g := openPullRig(t)
	g.lay(".gitattributes", "f text eol=crlf\n")
	g.lay("f", "a\r\nb\r\n")
	g.lay("l", "->f")
	must(t, os.Mkdir(g.r+"/d", 0o755))
	for path, want := range map[string]string{"f": projBlobID([]byte("a\nb\n")), "l": projBlobID([]byte("f")), "none": "-"} {
		if got, err := pullWorkBlob(g.p, path); err != nil || got != want {
			t.Errorf("%s: %s %v", path, got, err)
		}
	}
	if got, err := pullWorkBlob(g.p, "d"); err == nil {
		t.Errorf("a directory: %s", got)
	}
	if ok, err := pullBlobsThere(g.p, "-"); ok || err != nil {
		t.Errorf("no id: %v %v", ok, err)
	}
	if ok, err := pullBlobsThere(g.p, strings.Repeat("a", 40)); ok || err != nil {
		t.Errorf("not there: %v %v", ok, err)
	}
}

// A merge that no longer comes out of the file is the pull's, unless git put the file back after it.
func TestPullOwnPutBack(t *testing.T) {
	basetest.Beside(t)
	g := openPullRig(t)
	x := ovrText
	merged, back := ".claude/skills/k/overrides/merged", ".claude/skills/k/overrides/back"
	for _, f := range []string{merged, back} {
		g.lay(f, x("H"))
	}
	g.commitAll()
	for _, f := range []string{merged, back} {
		g.lay(f, x("O"))
		before, err := OvrBefore(g.p, f)
		must(t, err)
		g.lay(f, x("MO"))
		must(t, OvrRecord(g.p, OvrMerge, filepath.Join(g.r, f), before))
	}
	git(t, g.w, g.r, "checkout", "--", back)
	for _, f := range []string{merged, back} {
		g.lay(f, x("CO"))
	}
	_, side, err := pullOwn(g.p, g.snapshot().Rows)
	must(t, err)
	got := map[string]string{}
	for _, s := range side {
		got[s.Path] = s.State
	}
	if len(got) != 2 || got[merged] != pullTaken || got[back] != pullLeft {
		t.Errorf("%v", got)
	}
}
