package record

import (
	"errors"
	"io/fs"
	"time"

	"ai-dlc/internal/base"
)

// ProvenancePath is the store of nonces: a line "<UTC> <hex>" for each one minted. The lead reads it by hand.
func ProvenancePath(w base.World) string { return OutputPath(w, provenanceName) }

// ProvenanceLock is held around the read and the write of the store.
func ProvenanceLock(w base.World) base.LockSpec {
	return base.LockSpec{Dir: ProvenancePath(w) + ".lock", Wait: 10 * time.Second}
}

// ProvenanceMint makes one new nonce and puts it in the store. It is called once at a session's start. The
// nonce is returned with an error too: it could then not be stored, and a hook still marks its output.
func ProvenanceMint(w base.World) (string, error) { return provenanceStore(w, true) }

// ProvenanceNonce is the nonce that is current: the store's newest, or a new one when it holds none.
func ProvenanceNonce(w base.World) (string, error) {
	data, err := w.FS.ReadFile(ProvenancePath(w))
	if err == nil {
		if n := provenanceNewest(data); n != "" {
			return n, nil
		}
	}
	return provenanceStore(w, false)
}

// ProvenanceWrap puts the marker alone on the first line and the body after it as it is. The text is whole
// with an error too; the error says that the marker's nonce is not in the store.
func ProvenanceWrap(w base.World, hook, event, body string) (string, error) {
	nonce, err := ProvenanceNonce(w)
	return ProvenanceMarker(hook, event, nonce) + "\n" + body, err
}

// provenanceStore adds a nonce under the lock. Unless rotate is set, one that another process stored first is
// taken instead.
func provenanceStore(w base.World, rotate bool) (string, error) {
	fresh := provenanceFrom(provenanceRandom(w), w.Pid, w.Now())
	if err := w.FS.Mkdir(OutputDir(w), 0o755); err != nil {
		return fresh, err
	}
	unlock, err := w.Lock(ProvenanceLock(w))
	if err != nil {
		return fresh, err
	}
	defer unlock()
	store, err := w.FS.ReadFile(ProvenancePath(w))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fresh, err
	}
	if n := provenanceNewest(store); n != "" && !rotate {
		return n, nil
	}
	return fresh, w.FS.WriteFile(ProvenancePath(w), provenanceAdded(store, w.Now(), fresh), 0o644)
}

// provenanceRandom is random bytes, or nil where there are none.
func provenanceRandom(w base.World) []byte {
	b, _ := w.RandomBytes(provenanceBytes)
	return b
}

// ProvenanceUnstored says whether text opens with a provenance marker whose nonce the store does not hold. A
// store that cannot be read holds none, and one that is neither a plain file nor a directory is not opened. A text
// that opens with no marker has nothing to hold.
func ProvenanceUnstored(w base.World, text string) bool {
	nonce, ok := provenanceMarked(text)
	if !ok {
		return false
	}
	store, err := base.ReadPlain(w.FS, ProvenancePath(w))
	return err != nil || !provenanceHolds(store, nonce)
}
