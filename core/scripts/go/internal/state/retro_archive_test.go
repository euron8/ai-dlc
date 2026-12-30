package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

var (
	backlogRule = retroArchiveRule{label: "backlog", min: 2, max: 3, head: "CO-"}
	pendingRule = retroArchiveRule{label: "escalations", min: 2, max: 2}
)

func TestRetroArchiveDecide(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name                 string
		rule                 retroArchiveRule
		live, archive, ids   string
		keep, moved, dropped string
		unknown, done, both  string
	}{
		{"an entry", backlogRule, "# B\n\n## CO-1 a\nx\n\n## CO-2 b\ny\n", "", "CO-1", "# B\n\n## CO-2 b\ny\n", "## CO-1 a\nx\n\n", "", "", "", ""},
		{"a plain subheading travels", backlogRule, "## CO-1 a\n### Notes\nx\n## CO-2 b\n", "", "CO-1", "## CO-2 b\n", "## CO-1 a\n### Notes\nx\n", "", "", "", ""},
		{"an item one level down does not", backlogRule, "## CO-1 a\n### CO-2 b\nx\n", "", "CO-1", "### CO-2 b\nx\n", "## CO-1 a\n", "", "", "", ""},
		{"nor one in brackets", backlogRule, "## CO-1 a\n### [CO-2] b\nx\n", "", "CO-1", "### [CO-2] b\nx\n", "## CO-1 a\n", "", "", "", ""},
		{"a deeper heading with an id travels", backlogRule, "## CO-1 a\n#### CO-2 b\nx\n", "", "CO-1", "", "## CO-1 a\n#### CO-2 b\nx\n", "", "", "", ""},
		{"a heading above ends it", backlogRule, "### CO-1 a\nx\n## Later\ny\n", "", "CO-1", "## Later\ny\n", "### CO-1 a\nx\n", "", "", "", ""},
		{"an id inside a longer one", backlogRule, "## CO-10 a\n## CO-1-b c\n## CO-1.2\n", "", "CO-1", "## CO-10 a\n## CO-1-b c\n## CO-1.2\n", "", "", "CO-1", "", ""},
		{"an id in the heading's text", backlogRule, "## [CO-1] (was CO-9)\nx\n", "", "CO-9", "", "## [CO-1] (was CO-9)\nx\n", "", "", "", ""},
		{"an id in the body only", backlogRule, "## CO-2 a\nsee CO-1\n", "", "CO-1", "## CO-2 a\nsee CO-1\n", "", "", "CO-1", "", ""},
		{"a tag is no heading", backlogRule, "## CO-1 a\n##CO-2\n#\n", "", "CO-1", "", "## CO-1 a\n##CO-2\n#\n", "", "", "", ""},
		{"no closing line end", backlogRule, "## CO-2 b\n## CO-1 a\nx", "", "CO-1", "## CO-2 b\n", "## CO-1 a\nx", "", "", "", ""},
		{"bytes that are no text, and a NUL", backlogRule, "## CO-1 \xff\n\x00\xfe\r\n## CO-2\n", "", "CO-1", "## CO-2\n", "## CO-1 \xff\n\x00\xfe\r\n", "", "", "", ""},
		{"archived already", backlogRule, "## CO-2 b\n", "## CO-1 a\nx\n", "CO-1", "## CO-2 b\n", "", "", "", "CO-1", ""},
		{"in both, the same", backlogRule, "## CO-1 a\nx\n\n## CO-2 b\n", "## CO-1 a\nx\n", "CO-1", "## CO-2 b\n", "", "## CO-1 a\nx\n\n", "", "", ""},
		{"in both, not the same", backlogRule, "## CO-1 a\ny\n", "## CO-1 a\nx\n", "CO-1", "", "", "", "", "", "CO-1"},
		{"one id, two entries", backlogRule, "## CO-1 a\n## CO-2 b\n## CO-1 c\n", "", "CO-1", "## CO-2 b\n", "## CO-1 a\n## CO-1 c\n", "", "", "", ""},
		{"escalations end at any heading of level two", pendingRule, "# P\n## E-1 a\n### n\nx\n## other\ny\n", "", "E-1", "# P\n## other\ny\n", "## E-1 a\n### n\nx\n", "", "", "", ""},
		{"escalations take no level three", pendingRule, "# P\n### E-1 a\n", "", "E-1", "# P\n### E-1 a\n", "", "", "E-1", "", ""},
	} {
		p := retroArchiveDecide([]byte(c.live), []byte(c.archive), c.rule, retroIDList([]byte(c.ids)))
		j := func(s []string) string { return strings.Join(s, " ") }
		if j(p.unknown) != c.unknown || j(p.done) != c.done || j(p.both) != c.both || string(p.moved) != c.moved || string(p.dropped) != c.dropped {
			t.Errorf("%s: %+v", c.name, p)
		}
		if c.both == "" && string(p.keep) != c.keep {
			t.Errorf("%s: keeps %q, want %q", c.name, p.keep, c.keep)
		}
		if c.both == "" && len(p.keep)+len(p.moved)+len(p.dropped) != len(c.live) {
			t.Errorf("%s: the parts are not the file", c.name)
		}
		var whole []byte
		for _, b := range retroBlocks([]byte(c.live), c.rule, map[string]bool{"CO-1": true, "E-1": true}) {
			whole = append(whole, b.text...)
		}
		if string(whole) != c.live {
			t.Errorf("%s: the blocks are not the file: %q", c.name, whole)
		}
	}
	if got := strings.Join(retroIDList([]byte("CO-1\n\nCO-1\r\n CO-2\nCO-1\nCO-3")), "|"); got != "CO-1|CO-1\r| CO-2|CO-3" {
		t.Errorf("ids %s", got)
	}
}

func TestRetroArchiveVerb(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	live, archive := retroBacklogRel(), strings.Replace(retroBacklogRel(), ".md", "-archive"+".md", 1)
	run := func(label string, exit int, outcome string, prints ...string) {
		t.Helper()
		k.want(label, exit, outcome, RetroArchiveBacklog, []string{"ids"}, prints...)
	}
	files := func(label, wantLive, wantArchive string) {
		t.Helper()
		if l, a := k.get(live), k.get(archive); l != wantLive || a != wantArchive {
			t.Errorf("%s: live %q archive %q", label, l, a)
		}
	}
	run("no ids file", 1, "no-ids-file", "ARCHIVE: HARD_BLOCK backlog — ids file ids is absent")
	k.put("ids", "\n")
	run("an empty list", 0, "nothing", "ARCHIVE: backlog — empty id list, nothing moved")
	k.put("ids", "CO-1\n")
	run("neither file", 1, "unknown-id")
	k.put(live, "# B\n\n## CO-1 a\nx\n\n## CO-2 b\ny")
	run("no archive yet", 0, "moved", "ARCHIVE: backlog — moved 3 line(s) to "+archive)
	files("moved", "# B\n\n## CO-2 b\ny", "## CO-1 a\nx\n\n")
	run("again", 0, "nothing", "already archived in "+archive+": CO-1", "every listed id is already archived, nothing moved")
	k.put("ids", "CO-2\nCO-7\n")
	run("one id is unknown", 1, "unknown-id", "CO-7; nothing written")
	files("unknown", "# B\n\n## CO-2 b\ny", "## CO-1 a\nx\n\n")
	k.put("ids", "CO-2\n")
	run("no closing line end", 0, "moved")
	files("the last entry", "# B\n\n", "## CO-1 a\nx\n\n## CO-2 b\ny\n")
	// A move cut short after its first write: the entry stands in both.
	k.put(live, "# B\n\n## CO-2 b\ny\n\n## CO-3 c\n")
	run("the same entry in both", 0, "moved", "that "+archive+" already held were taken out of "+live)
	files("finished", "# B\n\n## CO-3 c\n", "## CO-1 a\nx\n\n## CO-2 b\ny\n")
	k.put(live, "## CO-2 b\nother\n")
	run("another text in both", 1, "in-both", "CO-2; nothing written")
	files("untouched", "## CO-2 b\nother\n", "## CO-1 a\nx\n\n## CO-2 b\ny\n")
	if err := os.Remove(filepath.Join(k.w.Root, live)); err != nil {
		t.Fatal(err)
	}
	run("no live file", 0, "nothing", live+" is absent, nothing moved")
	for _, bad := range []string{"\xff", "\x00"} {
		k.put(live, "## CO-9 z\n"+bad+"\n")
		k.put("ids", "CO-9\n")
		run("a live file that is no text", 2, "", "line 2 holds")
		k.put(live, "## CO-9 z\n")
		k.put("ids", "CO-9\n"+bad)
		run("a list that is no text", 2, "", "line 2 holds")
	}
	k.put("ids", "CO-9\r\n")
	run("an id with a carriage return", 1, "unknown-id")
	k.want("no argument", 2, "", RetroArchiveBacklog, nil)
	k.put(live, "## CO-9 z\n")
	k.put("ids", "CO-9\n")
	syncTestChmod(t, k.w, archive, 0)
	run("an archive that cannot be read", 2, "")
	syncTestChmod(t, k.w, archive, 0o644)
	if k.get(live) != "## CO-9 z\n" {
		t.Error("the entry left the live file")
	}
	paths := record.DecPendingPaths(k.w)
	pending := strings.TrimPrefix(paths[0], k.w.Root+"/")
	k.put(pending, "# P\n\n## E-1 a\nx\n\n## E-2 b\n")
	k.put("ids", "E-1\n")
	k.want("escalations", 0, "moved", RetroArchiveEscalations, []string{"ids"}, "ARCHIVE: escalations — moved 3 line(s)")
	if k.get(pending) != "# P\n\n## E-2 b\n" || k.get(strings.TrimPrefix(paths[1], k.w.Root+"/")) != "## E-1 a\nx\n\n" {
		t.Error("the escalation files")
	}
}

// A SUPPRESSED entry stays in the escalation file, whatever its lifetime: no metrics file is here, so none of these
// is in force.
func TestRetroArchiveSuppressed(t *testing.T) {
	basetest.Beside(t)
	k := retroNew(t)
	paths := record.DecPendingPaths(k.w)
	pending, archive := strings.TrimPrefix(paths[0], k.w.Root+"/"), strings.TrimPrefix(paths[1], k.w.Root+"/")
	status := func(s string) string { return "**Status:** " + s + "\n" }
	fields := "**Suppresses:** [core] 7 — a check\n**Expires after:** 1 gates\n**Operator authorization:** 2026-01-02T03:04:05Z | \"go past check seven for now\"\n"
	done := "## E-1 2026-01-01 a\n" + status("RESOLVED") + "The SUPPRESSED entry below is another one.\n\n"
	held := "## E-2 2026-01-02 b\n" + status("SUPPRESSED") + fields + "\n"
	for _, c := range []struct {
		name, live, archive, ids string
		exit                     int
		outcome, prints          string
		keep, arch               string // after a move; a refusal leaves both files as they were
	}{
		{"listed second", "# P\n\n" + done + held, "", "E-1\nE-2\n", 1, "suppressed",
			"ARCHIVE: HARD_BLOCK escalations — listed id(s) name a SUPPRESSED entry, which stays in " + pending + ": E-2 (line 7); nothing written", "", ""},
		{"beside one that is not listed", "# P\n\n" + done + held, "", "E-1\n", 0, "moved", "moved 4 line(s)", "# P\n\n" + held, done},
		{"a record that would travel", "## E-3 c\n" + status("RESOLVED") + "### part\n" + status("SUPPRESSED"), "", "E-3\n", 1, "suppressed", ": E-3 (line 3);", "", ""},
		{"a record of the next entry", "## E-3 c\n" + status("RESOLVED") + "## E-4 d\n### part\n" + status("SUPPRESSED"), "", "E-3\n", 0, "moved", "moved 2 line(s)",
			"## E-4 d\n### part\n" + status("SUPPRESSED"), "## E-3 c\n" + status("RESOLVED")},
		{"a status below a title line", "## E-3 c\n# T\n" + status("SUPPRESSED"), "", "E-3\n", 1, "suppressed", ": E-3 (line 1);", "", ""},
		{"another status below one", "## E-3 c\n" + status("SUPPRESSED") + "# T\n" + status("RESOLVED"), "", "E-3\n", 1, "cut-entry",
			"ARCHIVE: HARD_BLOCK escalations — listed id(s) name an entry with a status line below a `# ` heading, which ends the entry: E-3 (line 4); nothing written", "", ""},
		{"one that would fall to the entry above", "## E-2 b\n" + status("SUPPRESSED") + "## E-3 c\n# T\n" + status("RESOLVED"), "", "E-3\n", 1, "cut-entry", ": E-3 (line 5);", "", ""},
		{"a title line with no status below", "## E-3 c\n" + status("RESOLVED") + "# T\nx\n", "", "E-3\n", 0, "moved", "moved 2 line(s)", "# T\nx\n", "## E-3 c\n" + status("RESOLVED")},
		{"a status inside a line", "## E-3 c\nDecided; **Status:** SUPPRESSED\n", "", "E-3\n", 1, "suppressed", ": E-3 (line 1);", "", ""},
		{"a status on an inline entry's line", "## E-3 c\n**[I-1]** Status: OPEN **Status:** SUPPRESSED\n", "", "E-3\n", 0, "moved", "moved 2 line(s)", "", "## E-3 c\n**[I-1]** Status: OPEN **Status:** SUPPRESSED\n"},
		{"closed since", "## E-3 c\n" + status("SUPPRESSED") + status("RESOLVED"), "", "E-3\n", 0, "moved", "moved 3 line(s)", "", "## E-3 c\n" + status("SUPPRESSED") + status("RESOLVED")},
		{"suppressed since", "## E-3 c\n" + status("RESOLVED") + status("SUPPRESSED"), "", "E-3\n", 1, "suppressed", ": E-3 (line 1);", "", ""},
		{"two entries of one id", "## E-3 c\n" + status("RESOLVED") + "## E-3 again\n" + status("SUPPRESSED") + "## (E-3) once more\n" + status("SUPPRESSED"), "", "E-3\n", 1, "suppressed", ": E-3 (line 3), E-3 (line 5);", "", ""},
		{"the same in both files", held, held, "E-2\n", 1, "suppressed", ": E-2 (line 1);", "", ""},
		{"not the same in both", held + "more\n", held, "E-2\n", 1, "suppressed", ": E-2 (line 1);", "", ""},
		{"in the archive only", done, held, "E-2\n", 0, "nothing", "already archived in " + archive + ": E-2", done, held},
		{"entries that cannot be told apart", done + "\x01\n", "", "E-1\n", 2, "", "line 5 holds the control byte 0x01", "", ""},
		{"nor need be", done + "\x01\n", held, "E-2\n", 0, "nothing", "already archived", done + "\x01\n", held},
	} {
		k.put(pending, c.live)
		k.put(archive, c.archive)
		k.put("ids", c.ids)
		k.want(c.name, c.exit, c.outcome, RetroArchiveEscalations, []string{"ids"}, c.prints)
		if c.exit != 0 {
			c.keep, c.arch = c.live, c.archive
		}
		if l, a := k.get(pending), k.get(archive); l != c.keep || a != c.arch {
			t.Errorf("%s: live %q archive %q", c.name, l, a)
		}
	}
	// The carry-over backlog knows no such status.
	k.put(retroBacklogRel(), "## CO-1 a\n"+status("SUPPRESSED"))
	k.put("ids", "CO-1\n")
	k.want("the backlog", 0, "moved", RetroArchiveBacklog, []string{"ids"}, "moved 2 line(s)")
}

// writeFS runs a step right after the live file is read, as another writer would.
type writeFS struct {
	base.FS
	path string
	step func(read int)
	n    *int
}

func (f writeFS) ReadFile(p string) ([]byte, error) {
	b, err := f.FS.ReadFile(p)
	if p == f.path {
		*f.n++
		f.step(*f.n)
	}
	return b, err
}

func TestRetroArchiveCrossed(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name    string
		step    func(k *retroKit, live string, read int)
		exit    int
		live    string
		archive string
	}{
		{"another entry is added", func(k *retroKit, live string, read int) {
			if read == 1 {
				k.put(live, "## E-1 a\nx\n\n## E-2 b\n\n## E-3 new\n")
			}
		}, 0, "## E-2 b\n\n## E-3 new\n", "## E-1 a\nx\n\n"},
		{"the entry itself is edited", func(k *retroKit, live string, read int) {
			if read == 1 {
				k.put(live, "## E-1 a\nx\n**Operator reply:** no\n\n## E-2 b\n")
			}
		}, 2, "## E-1 a\nx\n**Operator reply:** no\n\n## E-2 b\n", "## E-1 a\nx\n\n"},
		{"a writer that never stops", func(k *retroKit, live string, read int) {
			k.put(live, "## E-1 a\nx\n\n## E-2 b"+strings.Repeat("!", read)+"\n")
		}, 2, "## E-1 a\nx\n\n## E-2 b!!!!\n", "## E-1 a\nx\n\n"},
	} {
		k := retroNew(t)
		paths := record.DecPendingPaths(k.w)
		live, archive := strings.TrimPrefix(paths[0], k.w.Root+"/"), strings.TrimPrefix(paths[1], k.w.Root+"/")
		k.put(live, "## E-1 a\nx\n\n## E-2 b\n")
		k.put("ids", "E-1\n")
		plain := *k
		n := 0
		k.w.FS = writeFS{k.w.FS, paths[0], func(read int) { c.step(&plain, live, read) }, &n}
		r, out := k.run(RetroArchiveEscalations, "ids")
		if r.Exit != c.exit || plain.get(live) != c.live || plain.get(archive) != c.archive {
			t.Errorf("%s: exit %d live %q archive %q\n%s", c.name, r.Exit, plain.get(live), plain.get(archive), out)
		}
	}
}
