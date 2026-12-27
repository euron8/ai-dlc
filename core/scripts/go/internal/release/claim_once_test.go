package release

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// A claim of one bundle reads each file of a commit once, however many of its rules look. A file of another commit is
// another question even when both commits hold the same bytes, and the next claim reads for itself.
func TestClaimReadsAFileOfACommitOnce(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a, b := l.member("First", "one text", "**PARTIAL (v"+leadPH+").** x", nil), l.member("Second", "two text", "y", nil)
	stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", a, b).Values["stamp"]
	w := l.at(stamp)
	run, looks, blobs := w.Run, map[string]int{}, map[string]int{}
	w.Run = func(c base.Cmd) base.Out {
		all := strings.Join(c.Argv, " ")
		if strings.Contains(all, " ls-tree ") {
			looks[all]++
		} else if strings.Contains(all, " cat-file blob ") {
			blobs[all]++
		}
		return run(c)
	}
	for claim := 1; claim <= 2; claim++ {
		if got, r := l.claimed(w, "--range", l.base+"..HEAD"); got != "" || r.Values["arm_g"] != claimJudged {
			t.Fatalf("claim %d: %q %+v", claim, got, r)
		}
		read, same := 0, 0
		for what, n := range looks {
			if n != claim {
				t.Errorf("claim %d: %d times %s", claim, n, what)
			}
			read++
		}
		for _, n := range blobs {
			if n > claim {
				same++
			}
		}
		// Four commits (the release, its parent, two members) hold the three ledgers, and the version file is read at one.
		if read != 13 || same == 0 {
			t.Errorf("claim %d: %d files read, %d blobs read for two commits: %v", claim, read, same, looks)
		}
	}
}

// A bundle's members go once it is compared, and a commit of the range once its names are judged.
func TestClaimLetsFilesGo(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a, b := l.member("First", "one text", "**PARTIAL (v"+leadPH+").** x", nil), l.member("Second", "two text", "y", nil)
	stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", a, b).Values["stamp"]
	files := &claimFiles{leadRepo: leadRepo{l.w, l.w.Root}}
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
