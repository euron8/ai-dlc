package round

import (
	"errors"
	"fmt"
	"io/fs"
	"sync"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// A wait that is running says so in two files under the root's output directory, whatever directory the
// counters are kept in: the reader of the lease knows that place alone. The lease (record.Lease) is one for the
// project and names one wait. Beside it every running wait keeps a registration of its own, stamped at every
// poll, so that the wait the lease names can hand it to another when it ends.
//
// Every write of either file is one section under a mutex, and so is the ending. The ending sets closing first:
// a wait told to stop writes nothing after it. Nothing in a section starts a command through the World, takes a
// lock or sleeps.

// waitLease is one wait's hold on the lease.
type waitLease struct {
	w    base.World
	poll int64 // seconds between two stamps

	mu      sync.Mutex
	closing bool
	said    map[string]bool // the files said to be unreadable, each once
}

// unread says once that a lease or a registration cannot be read. It is another wait's for all this one knows, and
// is left alone.
func (l *waitLease) unread(w base.World, path string, err error) {
	if l.said[path] {
		return
	}
	if l.said == nil {
		l.said = map[string]bool{}
	}
	l.said[path] = true
	waitLeaseWarn(w, "%s cannot be read, so it is left as it is: %v", base.ShownName(path), err)
}

// waitLeaseDir is where the registrations are kept.
func waitLeaseDir(w base.World) string { return record.OutputPath(w, waitBeatsName) }

// waitLeaseOpen says that this process is waiting: it gives the World's AtExit the function that ends the hold,
// then writes the registration and the lease. poll is the seconds between two stamps, above 0. What cannot be
// written is said on the standard error and costs the wait nothing else.
func waitLeaseOpen(w base.World, poll int64) *waitLease {
	l := &waitLease{w: w, poll: poll}
	w.AtExit(l.end)
	l.Stamp()
	return l
}

// Stamp says it again: the registration, and the lease when it is this wait's or no other wait's. Once the hold
// has ended it does nothing.
func (l *waitLease) Stamp() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return
	}
	w := l.w
	dir := waitLeaseDir(w)
	if err := w.FS.Mkdir(dir, 0o755); err != nil {
		waitLeaseWarn(w, "cannot make %s: %v", base.ShownName(dir), err)
	}
	until := waitLeaseUntil(w.Now().Unix(), l.poll)
	if err := w.FS.WriteFile(dir+"/"+waitLeaseRegName(w.Pid), waitLeaseRegText(until), 0o644); err != nil {
		waitLeaseWarn(w, "cannot write this wait's registration: %v", err)
	}
	found, pidless, err := waitLeaseFound(w)
	if err != nil {
		l.unread(w, record.LeasePath(w), err)
		return
	}
	switch waitLeaseStampWhat(found, pidless, w.Pid, w.Now()) {
	case waitLeaseLeave:
		return
	case waitLeaseAsk:
		reg, err := waitLeaseRegRead(w, found.Pid)
		if err != nil {
			l.unread(w, waitLeaseDir(w)+"/"+waitLeaseRegName(found.Pid), err)
			return
		}
		if waitLeaseRegLive(reg, w.Now().Unix()) {
			return
		}
	}
	if err := record.LeaseWrite(w, record.Lease{Until: until, Pid: w.Pid}); err != nil {
		waitLeaseWarn(w, "cannot write the lease, so the end of this turn will not see this wait: %v", err)
	}
}

// Close ends the hold: a lease that names this wait goes to another wait that is still running, or away, and
// the registration goes. A second call does nothing.
func (l *waitLease) Close() { l.end(l.w) }

// end is Close with the World to work through: the runner hands an exit function its own.
func (l *waitLease) end(w base.World) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closing {
		return
	}
	l.closing = true
	found, _, err := waitLeaseFound(w)
	if err != nil {
		l.unread(w, record.LeasePath(w), err)
	} else if found.Pid == w.Pid {
		heir, ok := l.heir(w)
		if ok {
			if err := record.LeaseWrite(w, heir); err != nil {
				waitLeaseWarn(w, "cannot hand the lease to process %d: %v", heir.Pid, err)
				ok = false
			}
		}
		if !ok {
			if _, err := record.LeaseRemove(w, w.Pid); err != nil {
				waitLeaseWarn(w, "cannot take the lease away: %v", err)
			}
		}
	}
	if err := w.FS.Remove(waitLeaseDir(w) + "/" + waitLeaseRegName(w.Pid)); err != nil {
		waitLeaseWarn(w, "cannot take this wait's registration away: %v", err)
	}
}

// waitLeaseFound reads the lease; pidless says it holds nothing after its first field. One that is there and is no
// plain file, or cannot be read, is an error; what is no plain file is not opened, since that can wait for ever.
func waitLeaseFound(w base.World) (found record.Lease, pidless bool, err error) {
	data, _, there, err := waitWatched(w, record.LeasePath(w))
	if err != nil || !there {
		return record.Lease{}, true, err
	}
	if found, err = record.LeaseRead(w); err != nil {
		return record.Lease{}, true, err
	}
	return found, found.Pid <= 0 && waitLeasePidless(data), nil
}

// waitLeaseRegRead reads what is known of a process's registration. The process is asked for only when the
// registration has not run out.
func waitLeaseRegRead(w base.World, pid int) (waitLeaseReg, error) {
	path := waitLeaseDir(w) + "/" + waitLeaseRegName(pid)
	st, err := w.FS.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsRegular {
		return waitLeaseReg{}, nil
	}
	if err != nil {
		return waitLeaseReg{}, err
	}
	data, err := w.FS.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return waitLeaseReg{}, nil
	}
	if err != nil {
		return waitLeaseReg{}, err
	}
	r := waitLeaseReg{Until: waitLeaseRegUntil(data), Written: st.ModTime}
	if r.Until > w.Now().Unix() {
		r.Started, r.Alive = w.Alive(pid)
	}
	return r, nil
}

// heir finds another wait that is still running, the first in the order of the names, and the lease it gets:
// until the second its own registration gives. A registration no wait stands behind is taken away on the way; one
// that cannot be read is said, inherits nothing and stays.
func (l *waitLease) heir(w base.World) (heir record.Lease, ok bool) {
	dir := waitLeaseDir(w)
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			l.unread(w, dir, err)
		}
		return record.Lease{}, false
	}
	for _, name := range names {
		if !waitHasPrefix(name, waitLeaseRegHead) || name == waitLeaseRegName(w.Pid) {
			continue
		}
		path := dir + "/" + name
		st, err := w.FS.Stat(path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			l.unread(w, path, err)
		}
		if err != nil || !st.IsRegular {
			continue
		}
		if pid, named := waitLeaseRegPid(name); named {
			r, err := waitLeaseRegRead(w, pid)
			if err != nil {
				l.unread(w, path, err)
				continue
			}
			if waitLeaseRegLive(r, w.Now().Unix()) {
				return record.Lease{Until: r.Until, Pid: pid}, true
			}
		}
		if err := w.FS.Remove(path); err != nil {
			waitLeaseWarn(w, "cannot take away %s, which no wait stands behind: %v", base.ShownName(name), err)
		}
	}
	return record.Lease{}, false
}

func waitLeaseWarn(w base.World, format string, a ...any) {
	fmt.Fprintf(w.Stderr, "WARN: %s: %s\n", WaitVerb, fmt.Sprintf(format, a...))
}
