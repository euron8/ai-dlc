package seal

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A row goes into a ledger for a file outside its state directory only where the row given is that file's and the bytes
// are those of the hash; it names the file as the row given does.
func TestRecordFor(t *testing.T) {
	w, _ := basetest.World(t, basetest.Installed())
	state := tState(w)
	rel := record.OutputName + "/" + tPlan + "/s3/x-repair.md"
	seat, other := w.Root+"/seat", w.Root+"/other"
	file := tPut(t, filepath.Join(seat, rel), "a\n")
	tPut(t, filepath.Join(other, rel), "a\n")
	tPut(t, filepath.Join(state, tPlan, "keep.md"), "x\n")
	like := record.ArtifactSeal{TS: "2026-01-01T00:00:00Z", Path: rel, Root: seat, Actor: ActorAgent, SHA256: Sha([]byte("a\n"))}
	ledger := tPut(t, record.ArtifactLedgerPath(w), string(record.ArtifactSealEncode(like)))
	seed := string(record.ArtifactSealEncode(like))
	sha := Sha([]byte("a\n"))

	root := func(r string) record.ArtifactSeal { l := like; l.Root = r; return l }
	link := w.Root + "/link"
	if err := os.Symlink(seat, link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, sha string
		like      record.ArtifactSeal
		status    string
	}{
		{"another tree's row", sha, root(other), RecordNotRecorded},
		{"a row with no tree", sha, root(""), RecordNotRecorded},
		{"a tree named by no whole path", sha, root("seat"), RecordNotRecorded},
		{"other bytes", Sha([]byte("b\n")), like, RecordMoved},
		{"its row", sha, like, RecordAppended},
		{"its row by a link to the tree", sha, root(link), RecordAppended},
	} {
		tPut(t, ledger, seed)
		rec, err := RecordFor(w, state, ProgramWait, tc.sha, file, tc.like)
		if err != nil || rec.Status != tc.status {
			t.Errorf("%s: %+v %v", tc.name, rec, err)
		}
		got, err := os.ReadFile(ledger)
		if err != nil {
			t.Fatal(err)
		}
		if tc.status != RecordAppended {
			if string(got) != seed {
				t.Errorf("%s: the ledger changed:\n%s", tc.name, got)
			}
			continue
		}
		row, ok, err := NewestRow(w, state, file)
		if err != nil || !ok || row.Actor != ProgramActor+ProgramWait || row.Root != tc.like.Root || row.Path != rel || row.SHA256 != sha {
			t.Errorf("%s: the newest row is %+v, %v, %v", tc.name, row, ok, err)
		}
	}
	if _, err := RecordFor(w, state, ProgramWait, "no hash", file, like); err == nil {
		t.Error("a hash that is none was taken")
	}
	// the tree of the row holds no such file any more
	if err := os.RemoveAll(seat); err != nil {
		t.Fatal(err)
	}
	if rec, err := RecordFor(w, state, ProgramWait, sha, file, like); err == nil && rec.Status == RecordAppended {
		t.Errorf("a file that is gone: %+v", rec)
	}
}
