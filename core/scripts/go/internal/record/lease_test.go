package record_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestLeaseOnDisk(t *testing.T) {
	w, c := basetest.World(t)
	file := filepath.Join(w.Root, "_bmad-output", ".beat-inflight")
	if l, err := record.LeaseRead(w); err != nil || l != (record.Lease{}) || record.LeaseLive(w) {
		t.Errorf("no file: %+v %v", l, err)
	}
	if did, err := record.LeaseRemove(w, 7); did || err != nil {
		t.Errorf("no file to remove: %v %v", did, err)
	}
	os.Mkdir(filepath.Dir(file), 0o755)
	c.SetNow(time.Unix(1000, 0))
	if err := record.LeaseWrite(w, record.Lease{Until: 1010, Pid: 7}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != "1010 7" {
		t.Errorf("the file holds %q", b)
	}
	if !record.LeaseLive(w) {
		t.Error("a live lease of two fields reads as not live")
	}
	if did, err := record.LeaseRemove(w, 8); did || err != nil || !record.LeaseLive(w) {
		t.Errorf("another process removed the lease: %v %v", did, err)
	}
	if record.LeaseWrite(w, record.Lease{Until: 5}) == nil || !record.LeaseLive(w) {
		t.Error("a refused write changed the lease")
	}
	c.Advance(10 * time.Second)
	if record.LeaseLive(w) {
		t.Error("a lease reads as live when it has run out")
	}
	if did, err := record.LeaseRemove(w, 7); !did || err != nil {
		t.Errorf("its own process could not remove it: %v %v", did, err)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the file is still there")
	}
	os.Mkdir(file, 0o755)
	if _, err := record.LeaseRead(w); err == nil || record.LeaseLive(w) {
		t.Error("a directory must be an error to read and not live")
	}
	if did, err := record.LeaseRemove(w, 7); did || err == nil {
		t.Errorf("a directory was removed: %v %v", did, err)
	}
}
