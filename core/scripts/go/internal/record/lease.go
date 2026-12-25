package record

import (
	"errors"
	"io/fs"

	"ai-dlc/internal/base"
)

// LeasePath is the wait lease of the World's project.
func LeasePath(w base.World) string { return OutputPath(w, ".beat-inflight") }

// LeaseRead reads the lease. No file is the zero Lease; anything else that cannot be read is an error.
func LeaseRead(w base.World) (Lease, error) {
	data, err := w.FS.ReadFile(LeasePath(w))
	if errors.Is(err, fs.ErrNotExist) {
		return Lease{}, nil
	}
	if err != nil {
		return Lease{}, err
	}
	return leaseParse(data), nil
}

// LeaseLive says whether a wait is running now. A lease that cannot be read is not live.
func LeaseLive(w base.World) bool {
	l, err := LeaseRead(w)
	return err == nil && l.Live(w.Now())
}

// LeaseWrite puts the lease in place whole: a reader sees the old one or the new one.
func LeaseWrite(w base.World, l Lease) error {
	data, err := leaseText(l)
	if err != nil {
		return err
	}
	return w.FS.WriteFile(LeasePath(w), data, 0o644)
}

// LeaseRemove takes the lease away when it names the process, and says whether it did.
func LeaseRemove(w base.World, pid int) (bool, error) {
	l, err := LeaseRead(w)
	if err != nil || !leaseOwned(l, pid) {
		return false, err
	}
	if err := w.FS.Remove(LeasePath(w)); err != nil {
		return false, err
	}
	return true, nil
}
