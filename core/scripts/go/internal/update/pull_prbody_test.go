package update

import (
	"errors"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestPullBodyRead(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	approved := func(base.World) (ReportRecord, bool, error) { return ReportRecord{Region: "r"}, true, nil }
	none := func(base.World) (ReportRecord, bool, error) { return ReportRecord{}, false, nil }
	in, err := pullBodyRead(w, none)
	if err != nil || in.Notes != nil || in.Decisions != nil || in.ReportFound || in.Approved != "" {
		t.Fatalf("an empty project: %+v %v", in, err)
	}
	pullTestFiles(t, w, w.Root, map[string]string{
		".git/ai-dlc-pull/run-20260101T000000Z-1/apply.out": "NOTE\tk\tp\n",
		KeyDecisionsRel: "d\n", ReportRel: "",
	})
	in, err = pullBodyRead(w, approved)
	if err != nil || len(in.Notes) != 1 || string(in.Decisions) != "d\n" || !in.ReportFound || in.Approved != "r" {
		t.Fatalf("%+v %v", in, err)
	}
	if _, err := pullBodyRead(w, func(base.World) (ReportRecord, bool, error) { return ReportRecord{}, false, errors.New("x") }); err == nil {
		t.Error("a record that could not be read was taken for none")
	}
	refused := func(what string) {
		t.Helper()
		if _, err := pullBodyRead(w, none); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
	}
	// A directory where a file is read is not an absent file.
	for _, rel := range []string{ReportRel, KeyDecisionsRel} {
		if err := w.FS.Remove(w.Root + "/" + rel); err != nil {
			t.Fatal(err)
		}
		if err := w.FS.Mkdir(w.Root+"/"+rel, 0o755); err != nil {
			t.Fatal(err)
		}
		refused(rel)
	}
	pullTestFiles(t, w, w.Root, map[string]string{".git/ai-dlc-pull/dirty-snapshot": "x\n"})
	refused("dirty-snapshot")

	lost := w
	lost.Root = w.Root + "/nowhere"
	if _, err := pullPRBody(lost); err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Errorf("no git directory: %v", err)
	}
	if res := PullPRBody(w, []string{"x"}); res.Exit != 2 || c.Stderr() != "usage: scripts/ai-dlc/go/ai-dlc-update pull pr-body (it takes no argument)\n" {
		t.Errorf("an argument: %d %q", res.Exit, c.Stderr())
	}
	if res := PullPRBody(lost, nil); res.Exit != 2 || c.Stdout() != "" {
		t.Errorf("no git directory: %d", res.Exit)
	}
}

func TestPullBodyAnswer(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t)
	res := pullBodyAnswer(w, func() ([]byte, error) { return nil, &pullBodyFull{Bytes: 38501} })
	if res.Exit != 1 || res.Values["refused"] != "pr-body-oversize" || !strings.HasPrefix(c.Stderr(), "pull: the NOTE rows") {
		t.Errorf("too large: %d %v %q", res.Exit, res.Values, c.Stderr())
	}
	if res := pullBodyAnswer(w, func() ([]byte, error) { return nil, errors.New("lost") }); res.Exit != 2 || c.Stdout() != "" {
		t.Errorf("unreadable: %d", res.Exit)
	}
	res = pullBodyAnswer(w, func() ([]byte, error) { return []byte("body\n"), nil })
	if res.Exit != 0 || res.Values["outcome"] != "printed" || c.Stdout() != "body\n" {
		t.Errorf("printed: %d %q", res.Exit, c.Stdout())
	}
}
