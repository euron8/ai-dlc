package release

import (
	"fmt"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// goCacheStamp is what the path of a cache of Go's is followed by in the path of its stamp: a file beside the cache, not in it, that holds
// the time from which goCacheEvery is counted to the next trim and where that trim begins.
const goCacheStamp = ".trimmed"

// goCacheSum is what came of the directories that a trim has done: their size before and after, the size that goCacheChoice meant to
// leave, the files removed, and how much could not be read or removed, with the first reason.
type goCacheSum struct {
	before, after, planned int64
	removed, faults        int
	first                  error
}

func (s *goCacheSum) fault(err error) {
	if s.faults++; s.first == nil {
		s.first = err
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

// trimCache removes from the cache that `go env GOCACHE` names what goCacheChoice chooses, at most once in goCacheEvery for each cache,
// but again goCacheRetry after a trim that stopped at its limit: all runs that use one cache share its stamp and its lock, whatever their HOME and worktree. Between two trims it says nothing. Go itself
// removes only what was not used for five days, and knows no size.
//
// goCache is asked first in every run, for the stamp lies beside the cache it finds. So a cache that it refuses is told in every run.
//
// It counts and removes the entries alone: plain files whose names end in -a or -d, in the directories named by two hexadecimal digits.
// Go keeps the programs of `go run` and `go tool` there as directories: they are neither removed nor in the sizes.
//
// One directory is listed, chosen from and cleared before the next is looked at. A large cache takes longer than goCacheLimit to list
// whole, for each entry costs an lstat that can go to the disk; a trim that listed all of it first would never remove anything.
//
// A push goes first: it does not begin beside a live gate, and looks for one before each directory. There it also stops once goCacheLimit
// has passed since its start. The next trim begins with the directory before which this one stopped, so in turn it comes to every one.
// The stamp is written before the first directory and again at the end: a trim that was stopped before a push gate, or killed, still
// counts for its hour, and no other run trims in that time. One that stopped at its limit is due again goCacheRetry after it ended.
// After a kill the next one begins where the killed one did.
//
// r.Common and r.Main.Dir were read from git before the tests ran, and a test may have moved them since. That fails safe: with the common
// directory gone the listing for gates fails, and with the main checkout gone SameFile does, so nothing is trimmed.
func (r *goTestRun) trimCache() (string, error) {
	begun := r.W.Now()
	goOn := func() (atLimit bool, err error) {
		if r.W.Now().Sub(begun) >= goCacheLimit {
			return true, fmt.Errorf("the trim has reached its limit of %d s", int(goCacheLimit/time.Second))
		}
		return false, r.noGate()
	}
	cache, err := r.goCache()
	if err != nil {
		return "", err
	}
	stamp := cache + goCacheStamp
	due := func() (is bool, from int, err error) {
		f, err := r.read(stamp)
		if err != nil || !f.Has {
			return err == nil, 0, err
		}
		is, from, err = goCacheDue(f.Data, r.W.Now())
		if err != nil {
			err = fmt.Errorf("%s: %v; remove that file", stamp, err)
		}
		return is, from, err
	}
	if is, _, err := due(); err != nil || !is {
		return "", err
	}
	unlock, err := r.W.Lock(base.LockSpec{Dir: stamp + ".lock"})
	if err != nil {
		return "", fmt.Errorf("another run is at it, or its lock cannot be taken: %v", err)
	}
	defer unlock()
	is, from, err := due() // asked again: another run may have trimmed it since
	if err != nil || !is {
		return "", err
	}
	// The gate alone, not the limit: when all before this took too long, the stamp must still be left, or the next run loses that time too.
	if err := r.noGate(); err != nil {
		return "", err
	}
	// The first field is when this trim began, so a trim killed during the walk still counts for its hour.
	if err := r.write(stamp, goCacheStampText(begun, from)); err != nil {
		return "", err
	}
	var sum goCacheSum
	done, stopped, atLimit := 0, error(nil), false
	for ; done < goCacheDirs; done++ {
		if atLimit, stopped = goOn(); stopped != nil {
			break
		}
		r.trimCacheDir(cache, goCacheDirName(from+done), &sum)
	}
	took := r.W.Now().Sub(begun)
	gib := func(n int64) string { return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30)) }
	said := fmt.Sprintf("Go's build cache %s: %d of its %d directories done, from %s on: they held %s before, %s after, %d file(s) removed in %d s",
		cache, done, goCacheDirs, goCacheDirName(from), gib(sum.before), gib(sum.after), sum.removed, int(took/time.Second))
	if sum.faults > 0 {
		said += fmt.Sprintf("; %d could not be read or removed, the first: %v", sum.faults, sum.first)
	}
	if stopped != nil {
		said += fmt.Sprintf("; stopped before the end: %v", stopped)
	} else if sum.planned > goCacheCap {
		said += fmt.Sprintf("; still above %s: what a directory holds above its share can have been used in the last 2 h", gib(goCacheCap))
	}
	// After a stop at the limit the first field is not the time the trim began but goCacheEvery less goCacheRetry before its end, so that the unchanged goCacheDue finds the next trim due goCacheRetry after that end.
	stampAt := begun
	if atLimit {
		stampAt = r.W.Now().Add(goCacheRetry - goCacheEvery)
	}
	if err := r.write(stamp, goCacheStampText(stampAt, from+done)); err != nil {
		said += fmt.Sprintf("; the next trim begins at %s again: %v", goCacheDirName(from), err)
	}
	return said, nil
}

// trimCacheDir trims one directory of the cache to its share and adds to sum what came of it. What is not there is passed over.
func (r *goTestRun) trimCacheDir(cache, dir string, sum *goCacheSum) {
	// look is what is there: not ok when nothing is any more, or it cannot be read, which is counted.
	look := func(path string) (st base.Info, ok bool) {
		st, err := r.W.FS.Lstat(path)
		if err != nil && !base.NothingThere(err) {
			sum.fault(err)
		}
		return st, err == nil
	}
	at := cache + "/" + dir
	if st, ok := look(at); !ok || !st.IsDir {
		return // a link to a directory leads out of the cache
	}
	names, err := r.W.FS.ReadDir(at)
	if err != nil {
		if !base.NothingThere(err) {
			sum.fault(err)
		}
		return
	}
	var all []goCacheEntry
	for _, name := range names {
		if !goCacheFileName(name) {
			continue
		}
		if st, ok := look(at + "/" + name); ok && st.IsRegular {
			all = append(all, goCacheEntry{at + "/" + name, st.Size, st.ModTime})
		}
	}
	gone, before, planned := goCacheChoice(all, r.W.Now(), goCacheCap/goCacheDirs)
	sum.before += before
	sum.after += before
	sum.planned += planned
	for _, e := range gone {
		// Asked again: a go command may have used it since the listing. One that takes the path between this look and the Remove fails
		// once with "no such file"; Go's own trim has the same window.
		now, err := r.W.FS.Lstat(e.Path)
		if err != nil && !base.NothingThere(err) {
			sum.fault(err)
			continue
		}
		if err == nil {
			if !now.IsRegular || !now.ModTime.Equal(e.Time) {
				continue
			}
			if err := r.W.FS.Remove(e.Path); err != nil {
				sum.fault(err)
				continue
			}
			sum.removed++
		}
		sum.after -= e.Size
	}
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
	out := goTestWith(r.W, goTestWhole(r.W), "go", "env", "GOCACHE") // as the tests got it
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
