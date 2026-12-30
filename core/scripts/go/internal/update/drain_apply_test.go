package update

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	fileTestDigest = "5f02ea4acd5a92ecc2f8c01bfd5de1b33a1476e2" // of "## One\nbody", as in TestLedgerDrain
	fileTestBlock  = "---\npush_candidate: true\n---\n## One\nbody\n"
)

// A block is filed once: the entry it gets is open, is judged by hand, and leaves whole when it is closed.
func TestLedgerDrainApply(t *testing.T) {
	basetest.Beside(t)
	w, ctl, refs := ledgerTestWorld(t)
	ledger, archive := filepath.Join(w.Root, LedgerFile), filepath.Join(w.Root, LedgerArchiveFile)
	read := func(at string) string {
		b, err := os.ReadFile(at)
		if os.IsNotExist(err) {
			return ""
		}
		must(t, err)
		return string(b)
	}
	run := func(args ...string) (base.Result, string, string) {
		out, said := len(ctl.Stdout()), len(ctl.Stderr())
		r := ledgerDrainApplyRun(w, append([]string{refs.Theirs, "--dist", refs.Dist}, args...))
		return r, ctl.Stdout()[out:], ctl.Stderr()[said:]
	}
	put(t, w.Root, ledgerExtDir+"/x.md", fileTestBlock)
	put(t, w.Root, ledgerExtDir+"/y.md", "---\npush_candidate: true\n---\n## Other\ntext\n\n## One\nbody\n")

	const old = "# Ledger\n\n## PC-S1-OLD\n\ntext\n\nverify: manual\n"
	const archived = "# Archive\n\n## PC-S1-GONE\n\n**WITHDRAWN (2026-01-01) — no**\n"
	filed := func(entry string) string { return LedgerAlreadyFiled + "\t" + fileTestDigest + "\t" + entry + "\n" }
	for _, c := range []struct {
		name, ledger, archive, digest, id string
		exit                              int
		out, err                          string
	}{
		{"a new block", old, archived, fileTestDigest, "PC-S2-ONE", 0, LedgerFiled + "\t" + fileTestDigest + "\tPC-S2-ONE\n", ""},
		{"a ledger with no line end", strings.TrimSuffix(old, "\n"), "", fileTestDigest, "PC-S2-ONE", 0, LedgerFiled + "\t" + fileTestDigest + "\tPC-S2-ONE\n", ""},
		{"no ledger yet", "", "", fileTestDigest, "PC-S2-ONE", 0, LedgerFiled + "\t" + fileTestDigest + "\tPC-S2-ONE\n", ""},
		{"an id that begins as a filed one", old, archived, fileTestDigest, "PC-S1-OLD-TOO", 0, LedgerFiled + "\t" + fileTestDigest + "\tPC-S1-OLD-TOO\n", ""},
		{"a ledger with CRLF line ends", strings.ReplaceAll(old, "\n", "\r\n"), "", fileTestDigest, "PC-S2-ONE", 0, LedgerFiled + "\t" + fileTestDigest + "\tPC-S2-ONE\n", ""},
		{"the id stands second in a title", "# L\n\n## PC-S1-A, PC-S2-ONE\n", "", fileTestDigest, "PC-S2-ONE", 1, "", "is filed already"},
		{"the id stands second in a title, in other letters", "# L\n\n## PC-S1-A, PC-S2-One\n", "", fileTestDigest, "PC-S2-ONE", 1, "", "is filed already"},
		{"the id is only in an entry's text", "# L\n\n## PC-S1-A\n\nsee PC-S2-ONE\n", "", fileTestDigest, "PC-S2-ONE", 0, LedgerFiled + "\t" + fileTestDigest + "\tPC-S2-ONE\n", ""},
		{"the id is in the ledger", old, archived, fileTestDigest, "PC-S1-OLD", 1, "", "PC-S1-OLD is filed already"},
		{"the id in other letters", old, archived, fileTestDigest, "PC-S1-Old", 1, "", "is filed already"},
		{"the id is in the archive", old, archived, fileTestDigest, "PC-S1-GONE", 1, "", "archive.md; choose another"},
		{"the block is in the ledger", old + "\n" + ledgerDigestLine(fileTestDigest) + "\n", archived, fileTestDigest, "PC-S2-ONE", 0, filed("PC-S1-OLD"), ""},
		{"the block is in the archive", old, archived + ledgerDigestLine(fileTestDigest) + "\r\n", fileTestDigest, "PC-S2-ONE", 0, filed("PC-S1-GONE"), ""},
		{"the block is in the ledger and the id in the archive", old + "\n" + ledgerDigestLine(fileTestDigest) + "\n", archived, fileTestDigest, "PC-S1-GONE", 0, filed("PC-S1-OLD"), ""},
		{"the digest line is above every entry", ledgerDigestLine(fileTestDigest) + "\n\n" + old, "", fileTestDigest, "PC-S2-ONE", 0, LedgerFiled + "\t" + fileTestDigest + "\tPC-S2-ONE\n", ""},
		{"the digest is only mentioned", old + "\nsee " + ledgerDigestLine(fileTestDigest) + "\n", "", fileTestDigest, "PC-S2-ONE", 0, LedgerFiled + "\t" + fileTestDigest + "\tPC-S2-ONE\n", ""},
		{"no such block", old, archived, strings.Repeat("0", 40), "PC-S2-ONE", 1, "", "no block has the digest"},
		{"a digest cut short", old, archived, fileTestDigest[:39], "PC-S2-ONE", 2, "", "is no digest"},
		{"no id", old, archived, fileTestDigest, "", 2, "", "--id needs a value"},
		{"an id that ends in a dash", old, archived, fileTestDigest, "PC-S2-ONE-", 2, "", "is no id"},
		{"a bare sprint", old, archived, fileTestDigest, "PC-S2", 2, "", "is no id"},
		{"an id that ends in a dot", old, archived, fileTestDigest, "PC-S2-ONE.", 2, "", "is no id"},
		{"an id of the backlog", old, archived, fileTestDigest, "BL-12", 2, "", "is no id"},
		{"a ledger that is not text", old + "\x00", archived, fileTestDigest, "PC-S2-ONE", 2, "", "NUL"},
		{"an archive that is not text", old, archived + "\xff", fileTestDigest, "PC-S2-ONE", 2, "", "archive.md"},
	} {
		must(t, os.RemoveAll(ledger))
		must(t, os.RemoveAll(archive))
		must(t, os.MkdirAll(filepath.Dir(ledger), 0o755))
		for name, text := range map[string]string{LedgerFile: c.ledger, LedgerArchiveFile: c.archive} {
			if text != "" {
				put(t, w.Root, name, text)
			}
		}
		r, out, said := run("--digest", c.digest, "--id", c.id)
		if r.Exit != c.exit || out != c.out || !strings.Contains(said, c.err) || (c.exit != 0) != strings.Contains(said, "Nothing was written.") {
			t.Errorf("%s: exit %d\n%q\n%s", c.name, r.Exit, out, said)
		}
		now := read(ledger)
		if !strings.HasPrefix(out, LedgerFiled+"\t") {
			if now != c.ledger {
				t.Errorf("%s: the ledger changed:\n%s", c.name, now)
			}
		} else if !strings.HasPrefix(now, c.ledger) || !strings.Contains(now, "/x.md, block 1, ## One\n") || !strings.Contains(now, "/y.md, block 2, ## One\n") {
			t.Errorf("%s: the ledger reads\n%s", c.name, now)
		}
		if read(archive) != c.archive {
			t.Errorf("%s: the archive changed", c.name)
		}
	}

	// The command that a refusal of the digest prints is typed as it stands, and gives the digest.
	for _, digest := range []string{strings.Repeat("0", 40), "none"} {
		r, _, said := run("--digest", digest, "--id", "PC-S2-ONE")
		drain := []string{refs.Theirs, "--dist", refs.Dist}
		if r.Exit == 0 {
			t.Errorf("the digest %s is taken", digest)
		}
		for _, fault := range (typedProject{t: t, w: w}).typed(said, append([]string{LedgerDrainVerb}, drain...), []string{typedBare, LedgerDrainApplyVerb}) {
			t.Error(fault)
		}
		was := len(ctl.Stdout())
		if r := ledgerDrainRun(w, drain); r.Exit != 0 || !strings.Contains(ctl.Stdout()[was:], fileTestDigest) {
			t.Errorf("the drain: %+v\n%s", r, ctl.Stdout()[was:])
		}
	}

	// Run again it names the entry and writes nothing; the entry is re-verified by hand; closed, it leaves whole.
	put(t, w.Root, LedgerFile, old)
	must(t, os.RemoveAll(archive))
	run("--digest", fileTestDigest, "--id", "PC-S2-ONE")
	once := read(ledger)
	if r, out, _ := run("--digest", fileTestDigest, "--id", "PC-S2-TWICE"); r.Exit != 0 || out != filed("PC-S2-ONE") || read(ledger) != once {
		t.Errorf("a second run: %+v %q\n%s", r, out, read(ledger))
	}
	if rows, _ := ledgerTestRows(t, w, refs, once); strings.Join(rows, "\n") != LedgerHandReview+" PC-S1-OLD\n"+LedgerHandReview+" PC-S2-ONE" {
		t.Errorf("re-verified: %q", rows)
	}
	put(t, w.Root, LedgerFile, once+"\n**WITHDRAWN (2026-01-01) — no**\n")
	if m, err := LedgerRotate(w, "", "", true); err != nil || m.Outcome != LedgerMoved || read(ledger) != old+"\n" {
		t.Errorf("closed and rotated: %+v %v\n%s", m, err, read(ledger))
	}
	if r, out, _ := run("--digest", fileTestDigest, "--id", "PC-S2-TWICE"); r.Exit != 0 || out != filed("PC-S2-ONE") {
		t.Errorf("after the rotation: %+v %q", r, out)
	}

	// A heading that is not text is quoted, and the ledger can still be read; one with other letters stays as it is.
	put(t, w.Root, LedgerFile, old)
	must(t, os.RemoveAll(archive))
	put(t, w.Root, ledgerExtDir+"/x.md", "---\npush_candidate: true\n---\n## Caf\xe9\nbody\n")
	put(t, w.Root, ledgerExtDir+"/y.md", "---\npush_candidate: true\n---\n## Café\nbody\n")
	rows, err := LedgerDrain(w, refs.Dist, refs.Theirs)
	if err != nil || len(rows) != 2 {
		t.Fatalf("two blocks: %v %v", rows, err)
	}
	for i, id := range []string{"PC-S2-RAW", "PC-S2-PLAIN"} {
		if r, _, said := run("--digest", rows[i].Digest, "--id", id); r.Exit != 0 {
			t.Errorf("%s: exit %d\n%s", id, r.Exit, said)
		}
	}
	if now := read(ledger); !strings.Contains(now, `block 1, "## Caf\xe9"`+"\n") || !strings.Contains(now, "block 1, ## Café\n") || ledgerTextOK([]byte(now)) != nil {
		t.Errorf("the ledger reads\n%q", now)
	}
	put(t, w.Root, ledgerExtDir+"/x.md", fileTestBlock)

	// A block upstream declined is not filed.
	put(t, w.Root, LedgerFile, old)
	must(t, os.RemoveAll(archive))
	put(t, refs.Dist, ledgerRefusalRec, ledgerTestRec+fileTestDigest+"\tPC-S1-A\tnot general\n")
	git(t, w, refs.Dist, "commit", "-qam", "refuse")
	refs.Theirs = "main"
	if r, _, said := run("--digest", fileTestDigest, "--id", "PC-S2-ONE"); r.Exit != 1 || !strings.Contains(said, LedgerPushRefused) || read(ledger) != old {
		t.Errorf("a declined block: %+v\n%s", r, said)
	}
}

// Whatever the ledger ends in and the block's heading says, the entry reads back open and the others as they were.
func TestLedgerWithBlock(t *testing.T) {
	const closed = "## PC-S1-A\n\n**WITHDRAWN (2026-01-01) — no**\n"
	for _, c := range []struct{ name, doc, heading, want string }{
		{"plain", "# L\n", "## One", "[{PC-S2-B false}]"},
		{"behind a fence left open", "## PC-S1-A\n\n```\ntext\n", "## One", "[{PC-S1-A false} {PC-S2-B false}]"},
		{"behind a closed entry", closed, "## One", "[{PC-S1-A true} {PC-S2-B false}]"},
		{"a heading that reads as a close", closed, "## **WITHDRAWN (2026-01-01) — no**", "[{PC-S1-A true} {PC-S2-B false}]"},
		{"a heading that holds an id", closed, "## PC-S9-Z — text", "[{PC-S1-A true} {PC-S2-B false}]"},
	} {
		next := ledgerWithBlock([]byte(c.doc), "PC-S2-B", "abc", []LedgerBlock{{Path: "a.md", Index: 1, Digest: fileTestDigest, Heading: c.heading}})
		ids := ledgerIDs(next, ledgerGrammarSays(next))
		if got := fmt.Sprint(ids.Listed); got != c.want || len(ids.NoID)+len(ids.Stray) != 0 || !strings.HasPrefix(string(next), c.doc) {
			t.Errorf("%s: %s, %v\n%s", c.name, got, ids, next)
		}
	}
}

// ledgerDrainTestWorld is ledgerTestWorld with the one block that is filed.
func ledgerDrainTestWorld(t *testing.T) (base.World, *basetest.Control, LedgerRefs, []string) {
	t.Helper()
	w, ctl, refs := ledgerTestWorld(t)
	put(t, w.Root, ledgerExtDir+"/x.md", fileTestBlock)
	return w, ctl, refs, []string{refs.Theirs, "--dist", refs.Dist, "--digest", fileTestDigest, "--id", "PC-S2-ONE"}
}

// A rotation that could not write the ledger is finished by the next one, also when a block was filed in between.
func TestLedgerDrainApplyAfterFailedRotation(t *testing.T) {
	basetest.Beside(t)
	w, ctl, _, args := ledgerDrainTestWorld(t)
	const open, closed = "# Ledger\n\n## PC-S1-OLD\n\ntext\n\nverify: manual\n", "## PC-S1-GONE\n\n**WITHDRAWN (2026-01-01) — no**\n"
	put(t, w.Root, LedgerFile, open+"\n"+closed)

	failing := w
	failing.FS = ledgerFailFS{w.FS, LedgerFile, func() error { return errors.New("disk full") }}
	_, err := LedgerRotate(failing, "", "", true)
	archived := ledgerTestGet(t, w, LedgerArchiveFile)
	if err == nil || ledgerTestGet(t, w, LedgerFile) != open+"\n"+closed || strings.Count(archived, closed) != 1 {
		t.Fatalf("the rotation that fails: %v\n%q", err, archived)
	}
	if r := ledgerDrainApplyRun(w, args); r.Exit != 0 || r.Values["outcome"] != LedgerFiled {
		t.Fatalf("%+v\n%s", r, ctl.Stderr())
	}
	m, err := LedgerRotate(w, "", "", true)
	if err != nil || m.Outcome != LedgerCompleted {
		t.Errorf("the rotation after it: %+v %v", m, err)
	}
	if got := ledgerTestGet(t, w, LedgerArchiveFile); got != archived {
		t.Errorf("the archive reads\n%q\nwant\n%q", got, archived)
	}
	now := ledgerTestGet(t, w, LedgerFile)
	if !strings.HasPrefix(now, open) || !strings.Contains(now, "## PC-S2-ONE\n") || !strings.Contains(now, ledgerDigestLine(fileTestDigest)) || strings.Contains(now, "PC-S1-GONE") {
		t.Errorf("the ledger reads\n%q", now)
	}
}

// ledgerNoMkdirFS makes no directory.
type ledgerNoMkdirFS struct{ base.FS }

func (ledgerNoMkdirFS) Mkdir(string, uint32) error { return errors.New("no room") }

// The ledger's directory is made for a block that is filed, and not for a call refused before the write.
func TestLedgerDrainApplyNoDirectory(t *testing.T) {
	basetest.Beside(t)
	w, ctl, _, args := ledgerDrainTestWorld(t)
	dir := filepath.Dir(filepath.Join(w.Root, LedgerFile))
	must(t, os.RemoveAll(dir))
	absent := func() bool {
		_, err := os.Stat(dir)
		return os.IsNotExist(err)
	}

	unknown := slices.Clone(args)
	unknown[4] = strings.Repeat("0", 40)
	if r := ledgerDrainApplyRun(w, unknown); r.Exit != 1 || !strings.Contains(ctl.Stderr(), "no block has the digest") || !absent() {
		t.Errorf("a refused call: %+v, directory absent %v\n%s", r, absent(), ctl.Stderr())
	}
	stuck := w
	stuck.FS = ledgerNoMkdirFS{w.FS}
	if r := ledgerDrainApplyRun(stuck, args); r.Exit != 2 || !strings.Contains(ctl.Stderr(), "could not be made: no room. Nothing was written.") || !absent() {
		t.Errorf("no directory can be made: %+v, directory absent %v\n%s", r, absent(), ctl.Stderr())
	}
	r := ledgerDrainApplyRun(w, args)
	if now := ledgerTestGet(t, w, LedgerFile); r.Exit != 0 || r.Values["outcome"] != LedgerFiled || !strings.Contains(now, ledgerDigestLine(fileTestDigest)) {
		t.Errorf("a filed block: %+v\n%q\n%s", r, now, ctl.Stderr())
	}
}

// The drain that a refusal names reads the project's own clone when the call did, and gives the digest as it is typed.
func TestLedgerDrainApplyNamesTheProjectsClone(t *testing.T) {
	basetest.Beside(t)
	w, ctl, refs, _ := ledgerDrainTestWorld(t)
	if _, err := CloneFetch(w, CloneSpec{Project: w.Root, Upstream: "file://" + refs.Dist}); err != nil {
		t.Fatal(err)
	}
	for _, words := range [][]string{{refs.Theirs}, nil} {
		said := len(ctl.Stderr())
		if r := ledgerDrainApplyRun(w, append(slices.Clone(words), "--digest", "none", "--id", "PC-S2-ONE")); r.Exit != 2 {
			t.Errorf("%q: %+v", words, r)
		}
		for _, fault := range (typedProject{t: t, w: w}).typed(ctl.Stderr()[said:], append([]string{LedgerDrainVerb}, words...), []string{typedBare, LedgerDrainApplyVerb}) {
			t.Errorf("%q: %s", words, fault)
		}
		was := len(ctl.Stdout())
		if r := ledgerDrainRun(w, words); r.Exit != 0 || !strings.Contains(ctl.Stdout()[was:], fileTestDigest) {
			t.Errorf("the drain with %q: %+v\n%s%s", words, r, ctl.Stdout()[was:], ctl.Stderr())
		}
	}
	// Each of the two opens the project once, and the block that is filed reads the release by the one id it resolved.
	counted, count := startsOf(w)
	if r := ledgerDrainRun(counted, nil); r.Exit != 0 {
		t.Errorf("the drain, counted: %+v %s", r, ctl.Stderr())
	}
	placedOnce(t, w.Root, count)
	counted, count = startsOf(w)
	if r := ledgerDrainApplyRun(counted, []string{refs.Theirs, "--digest", fileTestDigest, "--id", "PC-S2-ONE"}); r.Exit != 0 || r.Values["outcome"] != LedgerFiled {
		t.Errorf("the block filed, counted: %+v %s", r, ctl.Stderr())
	}
	placedOnce(t, w.Root, count)
	if n := count(" git rev-parse -q --verify --end-of-options " + refs.Theirs + "^{commit}"); n != 1 {
		t.Errorf("the release's full id was asked for %d times", n)
	}
}

// A call that lacks a word it needs, or cannot take the rotation's lock, writes nothing.
func TestLedgerDrainApplyCannotRun(t *testing.T) {
	basetest.Beside(t)
	w, ctl, refs, args := ledgerDrainTestWorld(t)
	const old = "# Ledger\n\n## PC-S1-OLD\n\ntext\n\nverify: manual\n"
	put(t, w.Root, LedgerFile, old)

	for _, given := range [][]string{{"--id", "PC-S2-ONE"}, {"--digest", fileTestDigest}} {
		said := len(ctl.Stderr())
		r := ledgerDrainApplyRun(w, append([]string{refs.Theirs, "--dist", refs.Dist}, given...))
		if r.Exit != 2 || !strings.Contains(ctl.Stderr()[said:], "it needs --digest and --id. Nothing was written.") || ledgerTestGet(t, w, LedgerFile) != old {
			t.Errorf("%q: %+v\n%s", given, r, ctl.Stderr()[said:])
		}
	}

	var asked []base.LockSpec
	held := w
	held.Lock = func(s base.LockSpec) (func(), error) {
		asked = append(asked, s)
		return func() {}, errors.New("held")
	}
	said := len(ctl.Stderr())
	r := ledgerDrainApplyRun(held, args)
	if r.Exit != 2 || !strings.Contains(ctl.Stderr()[said:], "the ledger's lock could not be taken: held. Nothing was written.") || ledgerTestGet(t, w, LedgerFile) != old {
		t.Errorf("a held lock: %+v\n%s", r, ctl.Stderr()[said:])
	}
	if _, err := LedgerRotate(held, "", "", true); err == nil {
		t.Error("the rotation took a held lock")
	}
	if len(asked) != 2 || asked[0] != asked[1] || filepath.Base(asked[0].Dir) != ledgerRotateLock {
		t.Errorf("the locks asked for: %+v", asked)
	}
}
