package release

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A claim of one bundle reads each file of a commit once, however many of its rules look. A file of another commit is
// another question, but bytes that two commits share are read once, and the next claim reads for itself.
func TestClaimReadsAFileOfACommitOnce(t *testing.T) {
	t.Parallel()
	l := newLeadLabLinked(t, nil)
	a, b := l.member("First", "one text", "**PARTIAL (v"+leadPH+").** x", nil), l.member("Second", "two text", "y", nil)
	stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", a, b).Values["stamp"]
	w := l.at(stamp)
	run, looks, blobs := w.Run, map[string]int{}, map[string]int{}
	w.Run = func(c base.Cmd) base.Out {
		all := strings.Join(c.Argv, " ")
		if at, paths, ok := strings.Cut(all, " -- "); ok && strings.Contains(at, " ls-tree ") {
			for _, p := range strings.Fields(paths) {
				looks[at+" "+p]++
			}
		} else if strings.HasSuffix(all, " cat-file --batch") {
			for _, id := range strings.Fields(string(c.Stdin)) {
				blobs[id]++
			}
		} else if strings.Contains(all, " cat-file blob ") {
			t.Errorf("a blob read by itself: %s", all)
		}
		return run(c)
	}
	for claim := 1; claim <= 2; claim++ {
		if got, r := l.claimed(w, "--range", l.base+"..HEAD"); got != "" || r.Values["arm_g"] != claimJudged {
			t.Fatalf("claim %d: %q %+v", claim, got, r)
		}
		read := 0
		for what, n := range looks {
			if n != claim {
				t.Errorf("claim %d: %d times %s", claim, n, what)
			}
			read++
		}
		for what, n := range blobs {
			if n != claim {
				t.Errorf("claim %d: %d times %s", claim, n, what)
			}
		}
		// Four commits (the release, its parent, two members) hold the three ledgers, and the version file is read at one.
		if read != 13 || len(blobs) == 0 || len(blobs) >= read {
			t.Errorf("claim %d: %d files looked up and %d blobs read: %v", claim, read, len(blobs), looks)
		}
	}
}

// A bundle's members go once it is compared, and a commit of the range once its names are judged.
func TestClaimLetsFilesGo(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a, b := l.member("First", "one text", "**PARTIAL (v"+leadPH+").** x", nil), l.member("Second", "two text", "y", nil)
	stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", a, b).Values["stamp"]
	files := &commitFiles{leadRepo: leadRepo{l.w, l.w.Root}}
	commits, err := claimCommits(files.leadRepo, []string{stamp})
	if err != nil {
		t.Fatal(err)
	}
	if state, finds, err := claimArmG(files, commits); err != nil || state != claimJudged || len(finds) != 0 {
		t.Fatalf("%v %s %v", err, state, finds)
	}
	if len(files.held) != 1 || files.held[stamp] == nil {
		t.Errorf("after the bundle %d commits are held", len(files.held))
	}
	if _, err := claimArmNames(files, commits); err != nil || len(files.held) != 0 {
		t.Errorf("%v: after the names %d commits are held", err, len(files.held))
	}
}

// Each of a commit's three ledgers comes back as itself, one that is not there as nothing, and one that is no text is refused by its name.
func claimLedgersAreThemselves(t *testing.T, l *leadLab) {
	files := &commitFiles{leadRepo: leadRepo{l.w, l.w.Root}}
	got, err := claimLedgersAt(files, l.base)
	if err != nil || string(got.Backlog) != leadLabLive || string(got.Archive) != leadLabArch || string(got.Changelog) != leadLabLog {
		t.Errorf("%v: backlog %q, archive %q, changelog %q", err, got.Backlog, got.Archive, got.Changelog)
	}
	got, err = claimLedgersAt(files, l.commit(l.base, "x\n", map[string]string{leadArchivePath: leadLabGone}))
	if err != nil || string(got.Backlog) != leadLabLive || len(got.Archive) != 0 || string(got.Changelog) != leadLabLog {
		t.Errorf("no archive: %v: backlog %q, archive %q, changelog %q", err, got.Backlog, got.Archive, got.Changelog)
	}
	if _, err = claimLedgersAt(files, l.commit(l.base, "y\n", map[string]string{leadArchivePath: "a\x00b\n"})); err == nil || !strings.Contains(err.Error(), leadArchivePath+" of commit ") {
		t.Errorf("an archive with a NUL byte: %v", err)
	}
}
