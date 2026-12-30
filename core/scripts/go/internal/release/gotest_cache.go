package release

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// goCacheStamp holds when the shared Go cache was last trimmed. It lies in the directory of goTestCacheEnv, not in Go's cache.
const goCacheStamp = "go-cache-trimmed"

// goCacheFaults counts what could not be read or removed, and keeps the first reason.
type goCacheFaults struct {
	n     int
	first error
}

func (f *goCacheFaults) add(err error) {
	if f.n++; f.first == nil {
		f.first = err
	}
}

// tellTrim trims Go's build cache and says what came of it. Nothing of it reaches the verb's answer.
func (r *goTestRun) tellTrim() {
	switch said, err := r.trimCache(); {
	case err != nil:
		r.tell("did not trim Go's build cache: %v", err)
	case said != "":
		r.tell("%s", said)
	}
}

// trimCache removes from the cache that `go env GOCACHE` names what goCacheChoice chooses, at most once in goCacheEvery for all worktrees
// together; between two trims it says nothing. Go itself removes only what was not used for five days, and knows no size.
//
// It counts and removes the entries alone: plain files whose names end in -a or -d, in the directories named by two hexadecimal digits.
// Go keeps the programs of `go run` and `go tool` there as directories: they are neither removed nor in the sizes.
//
// A walk costs one listing and one lstat for each of the 256 directories, one lstat for each entry, and one more for each that is to go.
//
// A push goes first: it does not begin beside a live gate, and looks for one before each directory, listing and removing. There it also
// stops once goCacheLimit has passed since its start. The stamp is written when removing begins. So a trim that stops while it removes
// has the next one go on with the rest an hour later; one that stops while it lists has removed nothing and left no stamp, and the next
// run of the verb lists again from the start.
//
// r.Common and r.Main.Dir were read from git before the tests ran, and a test may have moved them since. That fails safe: with the common
// directory gone the listing for gates fails, and with the main checkout gone SameFile does, so nothing is trimmed.
func (r *goTestRun) trimCache() (string, error) {
	begun := r.W.Now()
	goOn := func() error {
		if r.W.Now().Sub(begun) >= goCacheLimit {
			return fmt.Errorf("the trim has reached its limit of %d s", int(goCacheLimit/time.Second))
		}
		return r.noGate()
	}
	keep := goTestCacheDir(r.W)
	if !strings.HasPrefix(keep, "/") {
		return "", fmt.Errorf("%s is '%s', no absolute path, so there is no place for the time of the last trim", goTestCacheEnv, keep)
	}
	stamp := keep + "/" + goCacheStamp
	due := func() (bool, error) {
		f, err := r.read(stamp)
		if err != nil || !f.Has {
			return err == nil, err
		}
		is, err := goCacheDue(f.Data, r.W.Now())
		if err != nil {
			err = fmt.Errorf("%s: %v; remove that file", stamp, err)
		}
		return is, err
	}
	if is, err := due(); err != nil || !is {
		return "", err
	}
	if err := goOn(); err != nil {
		return "", err
	}
	cache, err := r.goCache()
	if err != nil {
		return "", err
	}
	unlock, err := r.W.Lock(base.LockSpec{Dir: stamp + ".lock"})
	if err != nil {
		return "", fmt.Errorf("another run is at it, or its lock cannot be taken: %v", err)
	}
	defer unlock()
	if is, err := due(); err != nil || !is { // asked again: another run may have trimmed it since
		return "", err
	}
	var faults goCacheFaults
	all, err := r.goCacheEntries(cache, goOn, &faults)
	if err != nil {
		return "", err
	}
	gone, before, planned := goCacheChoice(all, r.W.Now())
	if err := r.write(stamp, goCacheStampText(r.W.Now())); err != nil {
		return "", err
	}
	after, removed, stopped := before, 0, error(nil)
	slices.SortFunc(gone, func(a, b goCacheEntry) int { return strings.Compare(a.Path, b.Path) }) // directory by directory
	last := ""
	for _, e := range gone {
		if e.Path[:2] != last {
			if stopped = goOn(); stopped != nil {
				break
			}
			last = e.Path[:2]
		}
		at := cache + "/" + e.Path
		// Asked again: a go command may have used it since the listing. One that takes the path between this look and the Remove fails
		// once with "no such file"; Go's own trim has the same window.
		now, err := r.W.FS.Lstat(at)
		if err != nil && !base.NothingThere(err) {
			faults.add(err)
			continue
		}
		if err == nil {
			if !now.IsRegular || !now.ModTime.Equal(e.Time) {
				continue
			}
			if err := r.W.FS.Remove(at); err != nil {
				faults.add(err)
				continue
			}
			removed++
		}
		after -= e.Size
	}
	gib := func(n int64) string { return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30)) }
	said := fmt.Sprintf("Go's build cache %s: %s before, %s after, %d file(s) removed", cache, gib(before), gib(after), removed)
	if faults.n > 0 {
		said += fmt.Sprintf("; %d could not be read or removed, the first: %v", faults.n, faults.first)
	}
	if stopped != nil {
		said += fmt.Sprintf("; stopped before the end: %v", stopped)
	} else if planned > goCacheCap {
		said += fmt.Sprintf("; still above %s: what is left can have been used in the last 2 h", gib(goCacheCap))
	}
	return said, nil
}

// noGate is an error while a push gate is live, or when that cannot be read.
func (r *goTestRun) noGate() error {
	live, _, err := r.liveGates()
	if err != nil {
		return fmt.Errorf("whether a push gate runs cannot be read: %v", err)
	}
	if len(live) > 0 {
		return fmt.Errorf("a push gate runs (pid %s)", strings.Join(live, " "))
	}
	return nil
}

// goCache is the path of Go's shared build cache with no link in it, or why what `go env GOCACHE` names is not taken for that.
func (r *goTestRun) goCache() (string, error) {
	out := r.W.Run(base.Cmd{Dir: r.W.Root + "/core/scripts/go", Argv: []string{"go", "env", "GOCACHE"}, Timeout: goCacheLimit})
	if out.Err != nil || out.Exit != 0 {
		return "", fmt.Errorf("go env GOCACHE: exit %d %v: %s", out.Exit, out.Err, base.TrimSpaceC(string(out.Stderr)))
	}
	said := strings.TrimSuffix(string(out.Stdout), "\n")
	if said == "" {
		return "", fmt.Errorf("go env GOCACHE printed nothing")
	}
	if !goCacheNamed(said) {
		return "", fmt.Errorf("%s is no absolute path that ends in /go-build", said)
	}
	at, err := base.PhysicalPath(r.W.FS, r.W.Cwd, said)
	if err != nil {
		return "", fmt.Errorf("%s cannot be resolved: %v", said, err)
	}
	if !goCacheNamed(at) {
		return "", fmt.Errorf("%s leads to %s, which does not end in /go-build", said, at)
	}
	for _, name := range []string{"trim.txt", "README", "00"} {
		st, err := r.W.FS.Lstat(at + "/" + name)
		if err != nil && !base.NothingThere(err) {
			return "", fmt.Errorf("%s/%s cannot be read: %v", at, name, err)
		}
		if err != nil || name == "00" && !st.IsDir || name != "00" && !st.IsRegular {
			return "", fmt.Errorf("%s is no cache of Go's: it has no %s", at, name)
		}
	}
	for _, dir := range []string{r.W.Root, r.Main.Dir} {
		repo, err := base.PhysicalPath(r.W.FS, r.W.Cwd, dir)
		if err != nil {
			return "", fmt.Errorf("%s cannot be resolved: %v", dir, err)
		}
		for _, p := range [][2]string{{at, repo}, {repo, at}} {
			if in, err := goCacheWithin(r.W.FS, p[0], p[1]); err != nil {
				return "", err
			} else if in {
				return "", fmt.Errorf("%s is in this repository, %s, or holds it", at, repo)
			}
		}
	}
	return at, nil
}

// goCacheWithin is whether path, which has no link in it, is dir or lies below it. The file system says which directories are one.
func goCacheWithin(files base.FS, path, dir string) (bool, error) {
	for {
		same, err := files.SameFile(path, dir)
		if err != nil {
			return false, fmt.Errorf("whether %s lies below %s cannot be read: %v", path, dir, err)
		}
		if same || path == "/" {
			return same, nil
		}
		if path = path[:strings.LastIndex(path, "/")]; path == "" {
			path = "/"
		}
	}
}

// goCacheEntries lists the entries, and asks goOn before each directory. What cannot be read is counted in faults; the error is for a
// trim that is not to go on.
func (r *goTestRun) goCacheEntries(cache string, goOn func() error, faults *goCacheFaults) (all []goCacheEntry, err error) {
	dirs, err := r.W.FS.ReadDir(cache)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be listed: %v", cache, err)
	}
	// look is what is there: not ok when nothing is any more, or it cannot be read, which is counted.
	look := func(path string) (st base.Info, ok bool) {
		st, err := r.W.FS.Lstat(cache + "/" + path)
		if err != nil && !base.NothingThere(err) {
			faults.add(err)
		}
		return st, err == nil
	}
	for _, dir := range dirs {
		if !goCacheDirName(dir) {
			continue
		}
		if err := goOn(); err != nil {
			return nil, fmt.Errorf("nothing was removed, for it stopped before the end of the listing: %v", err)
		}
		if st, ok := look(dir); !ok || !st.IsDir {
			continue // a link to a directory leads out of the cache
		}
		names, err := r.W.FS.ReadDir(cache + "/" + dir)
		if err != nil {
			if !base.NothingThere(err) {
				faults.add(err)
			}
			continue
		}
		for _, name := range names {
			if !goCacheFileName(name) {
				continue
			}
			if st, ok := look(dir + "/" + name); ok && st.IsRegular {
				all = append(all, goCacheEntry{dir + "/" + name, st.Size, st.ModTime})
			}
		}
	}
	return all, nil
}
