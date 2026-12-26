package shard

import (
	"errors"
	"io/fs"
	"strings"
	"sync"

	"ai-dlc/internal/base"
)

// failing answers a World's questions until one is asked for the from-th time, and fails that one from then on.
// A question is an operation and its path, or the words of a command.
type failing struct {
	base.FS
	mu    sync.Mutex
	order []string
	fails func(question string) bool
	asked int // how often a question that fails was asked
	from  int
}

func (f *failing) ask(op, path string) error {
	q := op + " " + path
	f.mu.Lock()
	defer f.mu.Unlock()
	f.order = append(f.order, q)
	if !f.fails(q) {
		return nil
	}
	if f.asked++; f.asked >= f.from {
		return &fs.PathError{Op: op, Path: path, Err: errors.New("input/output error")}
	}
	return nil
}

func (f *failing) ReadFile(p string) ([]byte, error) {
	if err := f.ask("read", p); err != nil {
		return nil, err
	}
	return f.FS.ReadFile(p)
}

func (f *failing) Stat(p string) (base.Info, error) {
	if err := f.ask("stat", p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Stat(p)
}

func (f *failing) Lstat(p string) (base.Info, error) {
	if err := f.ask("lstat", p); err != nil {
		return base.Info{}, err
	}
	return f.FS.Lstat(p)
}

func (f *failing) ReadDir(p string) ([]string, error) {
	if err := f.ask("list", p); err != nil {
		return nil, err
	}
	return f.FS.ReadDir(p)
}

func (f *failing) SameFile(a, b string) (bool, error) {
	if err := f.ask("same", a+" "+b); err != nil {
		return false, err
	}
	return f.FS.SameFile(a, b)
}

// failAt gives the World with the questions that fails names failing from the from-th asking on. A command fails
// as git does, with exit 128, or does not run at all when notRun is set.
func failAt(w base.World, fails func(question string) bool, from int, notRun bool) (base.World, *failing) {
	f := &failing{FS: w.FS, fails: fails, from: from}
	run := w.Run
	w.FS = f
	w.Run = func(c base.Cmd) base.Out {
		if err := f.ask("run", strings.Join(c.Argv, " ")); err != nil {
			if notRun {
				return base.Out{Exit: -1, Err: err}
			}
			return base.Out{Exit: 128, Stderr: []byte("fatal: failed\n")}
		}
		return run(c)
	}
	return w, f
}
