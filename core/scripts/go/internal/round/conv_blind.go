package round

import (
	"io/fs"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// convBlindFS is a file system on which a name that cannot be looked at or read is not there. A directory that
// cannot be listed holds the names found in it so far, so that a path through it still leads somewhere; with none
// it is not there. The state verb judges a series on it when the rule could not run, and believes nothing but a
// stop it finds.
type convBlindFS struct {
	base.FS
	found map[string][]string // the names looked at and found, by directory
}

func (f convBlindFS) note(p string, err error) {
	i := strings.LastIndexByte(p, '/')
	if err != nil || i < 0 || i == len(p)-1 {
		return
	}
	if dir := p[:i]; !slices.Contains(f.found[dir], p[i+1:]) {
		f.found[dir] = append(f.found[dir], p[i+1:])
	}
}

func convBlindErr(op, p string, err error) error {
	if err == nil || mergePathGone(err) {
		return err
	}
	return &fs.PathError{Op: op, Path: p, Err: fs.ErrNotExist}
}

func (f convBlindFS) Stat(p string) (base.Info, error) {
	st, err := f.FS.Stat(p)
	f.note(p, err)
	return st, convBlindErr("stat", p, err)
}

func (f convBlindFS) Lstat(p string) (base.Info, error) {
	st, err := f.FS.Lstat(p)
	f.note(p, err)
	return st, convBlindErr("lstat", p, err)
}

func (f convBlindFS) ReadFile(p string) ([]byte, error) {
	data, err := f.FS.ReadFile(p)
	return data, convBlindErr("open", p, err)
}

func (f convBlindFS) ReadDir(p string) ([]string, error) {
	names, err := f.FS.ReadDir(p)
	if found := f.found[strings.TrimRight(p, "/")]; err != nil && len(found) > 0 {
		return slices.Sorted(slices.Values(found)), nil
	}
	return names, convBlindErr("open", p, err)
}

// convBlind says whether a run judges on such a file system.
func convBlind(w base.World) bool {
	_, blind := w.FS.(convBlindFS)
	return blind
}

// convStateBlind is the answer for a series the rule could not run on: the stop it stands at when what cannot be
// read is taken as not there, or else the answer it already has. A pass that is there and cannot be read leaves it.
// Its second result is convStateOnce's: the readings name two directories.
func convStateBlind(w base.World, args []string, reading convReading, could base.Result) (base.Result, bool) {
	var line strings.Builder
	b := w
	b.FS, b.Stdout = convBlindFS{w.FS, map[string][]string{}}, &line
	convTell(w, "%s: the series is judged once more, with what could not be read taken as not there; only a stop found so is an answer", ConvergeStateVerb)
	res, two := convStateOnce(b, args, reading)
	if res.Exit != 1 || res.Values[ConvValueState] == "" {
		return could, two
	}
	_, _ = w.Stdout.Write([]byte(line.String()))
	return res, two
}
