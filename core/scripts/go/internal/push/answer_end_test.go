package push

import (
	"fmt"
	"testing"

	"ai-dlc/internal/basetest"
)

// A test of the project that commits moves HEAD: the record names the commit the push judged, for a later push of the
// new one would find a verdict nobody gave.
func TestTheRecordNamesTheJudgedCommit(t *testing.T) {
	standIn(t)
	w, ctl := project(t)
	judged := git(t, w, "rev-parse", "HEAD")
	ownTest(t, w, "mine", "git -c user.name=t -c user.email=t@example.invalid commit -q --allow-empty -m two\n")
	if exit := Main(w, nil); exit != 0 {
		t.Fatalf("exit %d\n%s", exit, ctl.Stdout())
	}
	if git(t, w, "rev-parse", "HEAD") == judged {
		t.Fatal("the test moved nothing")
	}
	if got, want := recorded(t, w), fmt.Sprintf("%d GREEN %s\n", basetest.Start.Unix(), judged); got != want {
		t.Errorf("the record is %q, want %q", got, want)
	}
}
