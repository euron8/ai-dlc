package release

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	goCacheEvery = time.Hour       // between two trims, in all worktrees together
	goCacheOld   = 24 * time.Hour  // an entry whose time is longer ago goes: by the lag told at goCacheKept it was used 23 h ago at the latest
	goCacheCap   = int64(60) << 30 // above this size the entries that were not used for the longest time go too
	goCacheLimit = time.Minute     // how long one trim takes at most: the caller waits for it with its tests' answer decided

	// goCacheKept: an entry changed more recently than this stays, above the cap too. Go sets the time of an entry on use only when
	// that time is an hour old already, so an entry can have been used up to one hour later than its time says. Three hours by the file's
	// time are two hours without use: a go command that runs beside the trim may still open what it found by then.
	goCacheKept = 3 * time.Hour
)

// goCacheEntry is one file of Go's build cache: its path below the cache, its size, and its time of change, which Go sets on use.
type goCacheEntry struct {
	Path string
	Size int64
	Time time.Time
}

// goCacheChoice is what a trim removes, oldest first, with the size of all entries before it and after it. The size after it is above
// goCacheCap when what is left is too recent to go.
func goCacheChoice(all []goCacheEntry, now time.Time) (gone []goCacheEntry, before, after int64) {
	all = slices.Clone(all)
	slices.SortFunc(all, func(a, b goCacheEntry) int {
		return cmp.Or(a.Time.Compare(b.Time), strings.Compare(a.Path, b.Path))
	})
	for _, e := range all {
		before += e.Size
	}
	after = before
	for _, e := range all {
		age := now.Sub(e.Time)
		if age < goCacheKept || age <= goCacheOld && after <= goCacheCap {
			break // every later one is as recent or more so
		}
		gone = append(gone, e)
		after -= e.Size
	}
	return gone, before, after
}

// goCacheDue is whether a trim is due after the one that wrote this stamp. A stamp from more than goCacheEvery ahead is a clock that was
// set back: due.
func goCacheDue(stamp []byte, now time.Time) (bool, error) {
	n, err := strconv.ParseInt(strings.TrimSuffix(string(stamp), "\n"), 10, 64)
	if err != nil {
		return false, fmt.Errorf("it holds no time: %.40q (%d bytes)", stamp, len(stamp))
	}
	age := now.Sub(time.Unix(n, 0))
	return age >= goCacheEvery || age < -goCacheEvery, nil
}

func goCacheStampText(now time.Time) string { return strconv.FormatInt(now.Unix(), 10) + "\n" }

// goCacheDirName is whether Go keeps entries in a directory of this name: two of 0-9a-f.
func goCacheDirName(name string) bool {
	return len(name) == 2 && strings.Trim(name, "0123456789abcdef") == ""
}

// goCacheFileName is whether a file of this name is an entry: an action or an output.
func goCacheFileName(name string) bool {
	return strings.HasSuffix(name, "-a") || strings.HasSuffix(name, "-d")
}

// goCacheNamed is whether a path is one that Go gives its cache by default. A cache that somebody placed elsewhere is theirs to keep.
func goCacheNamed(path string) bool {
	return strings.HasPrefix(path, "/") && strings.HasSuffix(path, "/go-build")
}
