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
	goCacheDirs  = 256             // the directories that hold entries. Go spreads them evenly by hash, so each has the same share of goCacheCap
	goCacheLimit = time.Minute     // after this a trim begins no further directory: the caller waits for it with its tests' answer decided

	// goCacheKept: an entry changed more recently than this stays, above the cap too. Go sets the time of an entry on use only when
	// that time is an hour old already, so an entry can have been used up to one hour later than its time says. Three hours by the file's
	// time are two hours without use: a go command that runs beside the trim may still open what it found by then.
	goCacheKept = 3 * time.Hour
)

// goCacheEntry is one file of Go's build cache: its path, its size, and its time of change, which Go sets on use.
type goCacheEntry struct {
	Path string
	Size int64
	Time time.Time
}

// goCacheChoice is what a trim removes of the entries of one directory, oldest first, with the size of all of them before it and after
// it. The size after it is above share when what is left is too recent to go.
func goCacheChoice(all []goCacheEntry, now time.Time, share int64) (gone []goCacheEntry, before, after int64) {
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
		if age < goCacheKept || age <= goCacheOld && after <= share {
			break // every later one is as recent or more so
		}
		gone = append(gone, e)
		after -= e.Size
	}
	return gone, before, after
}

// goCacheStampText is one line: when a trim began, in unix seconds, and the directory with which the next one begins.
func goCacheStampText(begun time.Time, next int) string {
	return strconv.FormatInt(begun.Unix(), 10) + " " + goCacheDirName(next) + "\n"
}

// goCacheDue is whether a trim is due after the one that wrote this stamp, and with which directory it begins. A stamp from more than
// goCacheEvery ahead is a clock that was set back: due.
//
// The first form of the stamp was the time alone; it begins at 00. A tree that still has the code of that form refuses this one before
// it lists anything. That is wanted: that code lists the whole cache first, and on a large one loses its whole limit in every run.
func goCacheDue(stamp []byte, now time.Time) (is bool, from int, err error) {
	when, place, placed := strings.Cut(strings.TrimSuffix(string(stamp), "\n"), " ")
	n, err := strconv.ParseInt(when, 10, 64)
	if placed && err == nil {
		var dir uint64
		if dir, err = strconv.ParseUint(place, 16, 8); err == nil && goCacheDirName(int(dir)) != place {
			err = strconv.ErrSyntax
		}
		from = int(dir)
	}
	if err != nil {
		return false, 0, fmt.Errorf("it holds no time and place: %.40q (%d bytes)", stamp, len(stamp))
	}
	age := now.Sub(time.Unix(n, 0))
	return age >= goCacheEvery || age < -goCacheEvery, from, nil
}

// goCacheDirName is the name of the n-th directory in which Go keeps entries, 00 to ff; after ff comes 00.
func goCacheDirName(n int) string { return fmt.Sprintf("%02x", n%goCacheDirs) }

// goCacheFileName is whether a file of this name is an entry: an action or an output.
func goCacheFileName(name string) bool {
	return strings.HasSuffix(name, "-a") || strings.HasSuffix(name, "-d")
}

// goCacheNamed is whether a path is one that Go gives its cache by default. A cache that somebody placed elsewhere is theirs to keep.
func goCacheNamed(path string) bool {
	return strings.HasPrefix(path, "/") && strings.HasSuffix(path, "/go-build")
}
