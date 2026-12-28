package round

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A joined record that was changed through a channel that records no seal is refused. The refusal says to restore its
// bytes and gives no program to run, and the restored record is accepted.
func TestJoinSealRefusalIsFollowed(t *testing.T) {
	for _, opt := range [][]basetest.Option{nil, {basetest.Installed()}} {
		s := joinTestNew(t, opt...)
		if res, out, errs := s.join(); res.Exit != 0 {
			t.Fatalf("exit %d\nout %s\nerr %s", res.Exit, out, errs)
		}
		rec := s.slot + "/stories-repair-p1.md"
		reads := func() (base.Result, string) {
			res := JoinRecordEscalations(s.w, []string{rec})
			s.c.Stdout()
			return res, s.c.Stderr()
		}
		body, err := s.w.FS.ReadFile(rec)
		if err != nil {
			t.Fatal(err)
		}
		put := func(text string) {
			if err := s.w.FS.WriteFile(rec, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		put(string(body) + "changed\n")
		res, errs := reads()
		_, way, ok := strings.Cut(errs, "has not landed yet; ")
		if res.Exit != 1 || !ok || way != "re-run; restore its bytes with Edit, which seals them again\n" {
			t.Fatalf("the changed record: exit %d err %s", res.Exit, errs)
		}
		put(string(body))
		if res, errs := reads(); res.Exit != 0 {
			t.Errorf("the restored record: exit %d err %s", res.Exit, errs)
		}
	}
}
