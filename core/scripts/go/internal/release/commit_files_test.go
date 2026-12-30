package release

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// commitFilesLab is a reader over a lab's main checkout, and the git commands it starts from here on.
func commitFilesLab(l *leadLab) (*commitFiles, *[]string) {
	all := l.asked()
	return &commitFiles{leadRepo: leadRepo{l.w, l.w.Root}}, all
}

// TestCommitFiles runs over one repository: its parts name their commits in full, and the one that moves HEAD puts it back.
func TestCommitFiles(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	for path, text := range map[string]string{leadVersionPath: "1.5.0\n", leadChangelogPath: leadLabLog, leadBacklogPath: leadLabLive, leadArchivePath: leadLabArch, "tool.txt": "a\nb\nc\nd\ne\n", effStep: "# R\n"} {
		put(t, w, path, text)
	}
	git(t, w, "add", "-A")
	git(t, w, "commit", "-q", "-m", "1.5.0: base")
	git(t, w, "checkout", "-q", "--detach")
	base := strings.TrimSpace(git(t, w, "rev-parse", "HEAD"))
	for _, p := range []struct {
		name string
		run  func(*testing.T, *leadLab)
	}{
		{"read once", commitFilesReadOnce},
		{"one listing", commitFilesOfOneListing},
		{"a name", commitFilesOfAName},
		{"a failed read", commitFilesFailedRead},
		{"a missing object", commitFilesMissingObject},
		{"a claim's ledgers", claimLedgersAreThemselves},
		{"a receipts run", backlogRunReadsACommitOnce},
	} {
		t.Run(p.name, func(t *testing.T) { p.run(t, &leadLab{t: t, w: w, c: c, base: base}) })
	}
}

// commitFilesAsked counts the listings and the blobs read. A blob comes through a batch; one read by itself counts for a hundred.
func commitFilesAsked(all []string) (lists, blobs int) {
	for _, a := range all {
		if strings.Contains(a, " ls-tree ") {
			lists++
		} else if words, ids, ok := strings.Cut(a, "\n"); ok && strings.HasSuffix(words, "cat-file --batch") {
			blobs += len(strings.Fields(ids))
		} else if strings.Contains(a, "cat-file blob ") {
			blobs += 100
		}
	}
	return lists, blobs
}

// A file of a commit is read once, and the bytes that two commits share are read once. Other bytes, and another path, are read.
func commitFilesReadOnce(t *testing.T, l *leadLab) {
	same := l.commit(l.base, "same\n", map[string]string{"tool.txt": "other\n"})
	f, all := commitFilesLab(l)
	for _, c := range []struct {
		what, rev, path, want string
		lists, blobs          int // in all, after this read
	}{
		{"the first", l.base, leadChangelogPath, leadLabLog, 1, 1},
		{"the same again", l.base, leadChangelogPath, leadLabLog, 1, 1},
		{"another commit with the same bytes", same, leadChangelogPath, leadLabLog, 2, 1},
		{"another path", l.base, "tool.txt", "a\nb\nc\nd\ne\n", 3, 2},
		{"another commit with other bytes", same, "tool.txt", "other\n", 4, 3},
	} {
		data, ok, err := f.at(c.rev, c.path)
		lists, blobs := commitFilesAsked(*all)
		if err != nil || !ok || string(data) != c.want || lists != c.lists || blobs != c.blobs {
			t.Errorf("%s: %q %v %v; %d listings and %d blobs, want %d and %d", c.what, data, ok, err, lists, blobs, c.lists, c.blobs)
		}
	}
	data, _, _ := f.at(l.base, "tool.txt")
	_ = append(data, "more"...)
	if again, _, _ := f.at(l.base, "tool.txt"); string(again[:cap(again)]) != "a\nb\nc\nd\ne\n" {
		t.Errorf("a reader's append reaches the held bytes: %q", again[:cap(again)])
	}
}

// Several files come from one listing, each under its own name whatever order git lists them in; one that is not there does
// not move the others, and the answer that it is not there is held as well.
func commitFilesOfOneListing(t *testing.T, l *leadLab) {
	bare := l.commit(l.base, "no archive\n", map[string]string{leadArchivePath: leadLabGone})
	f, all := commitFilesLab(l)
	paths := []string{leadBacklogPath, leadArchivePath, leadChangelogPath} // git lists the changelog first
	for round := 1; round <= 2; round++ {
		got, err := f.all(bare, paths...)
		if err != nil || len(got) != 3 {
			t.Fatalf("%v %v", got, err)
		}
		if string(got[0].data) != leadLabLive || got[1].there || len(got[1].data) != 0 || string(got[2].data) != leadLabLog {
			t.Errorf("round %d: %q, archive there %v, %q", round, got[0].data, got[1].there, got[2].data)
		}
		if lists, blobs := commitFilesAsked(*all); lists != 1 || blobs != 2 || len(*all) != 2 {
			t.Errorf("round %d: %d listings and %d blobs", round, lists, blobs)
		}
	}
	// What is held is not listed again beside what is not.
	if _, err := f.all(bare, leadBacklogPath, leadVersionPath); err != nil {
		t.Fatal(err)
	}
	if last := (*all)[len(*all)-2]; !strings.Contains(last, " ls-tree ") || strings.Contains(last, leadBacklogPath) || !strings.HasSuffix(last, " -- "+leadVersionPath) {
		t.Errorf("the listing asks %q", last)
	}
}

// A name that can move is asked each time.
func commitFilesOfAName(t *testing.T, l *leadLab) {
	next := l.commit(l.base, "next\n", map[string]string{"tool.txt": "next\n"})
	f, _ := commitFilesLab(l)
	for _, rev := range []string{"HEAD", l.base[:12]} {
		if data, _, err := f.at(rev, "tool.txt"); err != nil || string(data) != "a\nb\nc\nd\ne\n" {
			t.Fatalf("%s: %q %v", rev, data, err)
		}
		if len(f.held) != 0 {
			t.Errorf("%s is held", rev)
		}
	}
	l.git("checkout", "-q", "--detach", next)
	defer l.git("checkout", "-q", "--detach", l.base)
	if data, _, err := f.at("HEAD", "tool.txt"); err != nil || string(data) != "next\n" {
		t.Errorf("after HEAD moved: %q %v", data, err)
	}
}

// A git that fails is an error and is asked again: at the listing, and at the bytes.
func commitFilesFailedRead(t *testing.T, l *leadLab) {
	for _, word := range []string{"ls-tree", "cat-file"} {
		f, _ := commitFilesLab(l)
		run, fail := f.W.Run, true
		f.W.Run = func(c base.Cmd) base.Out {
			if fail && slices.Contains(c.Argv, word) {
				return base.Out{Exit: 128, Stderr: []byte("fatal: broken\n")}
			}
			return run(c)
		}
		if data, ok, err := f.at(l.base, "tool.txt"); err == nil || ok || data != nil || !strings.Contains(err.Error(), "fatal: broken") {
			t.Errorf("%s fails: %q %v %v", word, data, ok, err)
		}
		fail = false
		if data, ok, err := f.at(l.base, "tool.txt"); err != nil || !ok || string(data) != "a\nb\nc\nd\ne\n" {
			t.Errorf("%s asked again: %q %v %v", word, data, ok, err)
		}
	}
}

// A blob that the commit names and the repository lacks is refused under its own path, and nothing of that listing is held.
func commitFilesMissingObject(t *testing.T, l *leadLab) {
	id := strings.TrimSpace(l.git("rev-parse", l.base+":tool.txt"))
	at := filepath.Join(l.w.Root, ".git", "objects", id[:2], id[2:])
	if err := os.Rename(at, at+".away"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Rename(at+".away", at); err != nil {
			t.Fatal(err)
		}
	}()
	f, _ := commitFilesLab(l)
	got, err := f.all(l.base, leadChangelogPath, "tool.txt")
	if err == nil || got != nil || !strings.HasPrefix(err.Error(), "tool.txt cannot be read from commit "+l.base+": ") || !strings.Contains(err.Error(), id) {
		t.Errorf("a missing blob: %v %v", got, err)
	}
	if len(f.held) != 0 {
		t.Errorf("held after the failure: %v", f.held)
	}
}

// A listing is taken by its names, and what is no plain file is refused.
func TestCommitFilesListed(t *testing.T) {
	t.Parallel()
	id, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
	asked := []string{"x", "y"}
	for _, c := range []struct {
		name, listing, x, y, err string
	}{
		{"none", "", "", "", ""},
		{"both, in another order", "100644 blob " + other + "\ty\x00100755 blob " + id + "\tx\x00", id, other, ""},
		{"one", "100644 blob " + other + "\ty\x00", "", other, ""},
		{"a link", "120000 blob " + id + "\tx\x00", "", "", "x is not a plain file"},
		{"a directory after a file", "100644 blob " + id + "\tx\x00040000 tree " + other + "\ty\x00", "", "", "y is not a plain file"},
		{"a submodule", "160000 commit " + id + "\tx\x00", "", "", "x is not a plain file"},
		{"a name not asked for", "100644 blob " + id + "\tx/z\x00", "", "", `"x/z"`},
		{"no name", "100644 blob " + id + "\x00", "", "", "not asked for"},
		{"no object", "100644 blob\tx\x00", "", "", "x is not a plain file"},
		{"a short id", "100644 blob " + id[:12] + "\tx\x00", "", "", "x is not a plain file"},
	} {
		got, err := commitFilesListed(c.listing, "R", asked)
		if c.err != "" {
			if err == nil || got != nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: %v %v, want an error with %q", c.name, got, err, c.err)
			}
			continue
		}
		if err != nil || got["x"] != c.x || got["y"] != c.y {
			t.Errorf("%s: %v %v", c.name, got, err)
		}
	}
}

// The rules of one receipts run share what they read of the ledger; the next run reads for itself.
func backlogRunReadsACommitOnce(t *testing.T, l *leadLab) {
	l.git("update-ref", "refs/remotes/"+backlogPushBase, l.base)
	all := l.asked()
	for run := 1; run <= 2; run++ {
		r, err := backlogRunOpen(l.w, backlogPushBase, backlogPushLimits)
		if err != nil {
			t.Fatal(err)
		}
		*all = nil
		if v := backlogTextRules(r); v.Err != nil {
			t.Fatal(v.Err)
		}
		if v := backlogCiteRule(r); v.Err != nil {
			t.Fatal(v.Err)
		}
		if v := backlogEffRules(r); v.Err != nil {
			t.Fatal(v.Err)
		}
		if v := backlogClosedRules(r); v.Err != nil {
			t.Fatal(v.Err)
		}
		// HEAD is the merge-base here: the ledger and the archive of one commit.
		if lists, blobs := commitFilesAsked(*all); lists != 2 || blobs != 2 {
			t.Errorf("run %d: %d listings and %d blobs, want 2 and 2: %q", run, lists, blobs, *all)
		}
	}
}
