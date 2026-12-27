package gate

import (
	"bytes"
	"fmt"
	"runtime/debug"
	"strings"

	"ai-dlc/internal/base"
)

// atRoot is w for a project that stands at root: its Root, and a Cwd that every relative path and
// every command with no directory goes by.
func atRoot(w base.World, root string) base.World {
	at := func(p string) string {
		switch {
		case strings.HasPrefix(p, "/"):
			return p
		case p == "":
			return root
		}
		return strings.TrimSuffix(root, "/") + "/" + p
	}
	run := w.Run
	out := w // at another root the caller sets the Layout
	out.Root, out.Cwd = root, root
	out.FS = rootFS{FS: w.FS, at: at}
	out.Run = func(c base.Cmd) base.Out {
		c.Dir = at(c.Dir)
		return run(c)
	}
	return out
}

// rootFS is a file system whose relative paths start at a root of its own.
type rootFS struct {
	base.FS
	at func(string) string
}

func (f rootFS) named(p string) string {
	if p == "" {
		return p // no file has an empty name: the file system under this one says so
	}
	return f.at(p)
}

func (f rootFS) ReadFile(p string) ([]byte, error)          { return f.FS.ReadFile(f.named(p)) }
func (f rootFS) ReadTail(p string, n int64) ([]byte, error) { return f.FS.ReadTail(f.named(p), n) }
func (f rootFS) Stat(p string) (base.Info, error)           { return f.FS.Stat(f.named(p)) }
func (f rootFS) Lstat(p string) (base.Info, error)          { return f.FS.Lstat(f.named(p)) }
func (f rootFS) Readlink(p string) (string, error)          { return f.FS.Readlink(f.named(p)) }
func (f rootFS) ReadDir(p string) ([]string, error)         { return f.FS.ReadDir(f.named(p)) }
func (f rootFS) WriteFile(p string, b []byte, m uint32) error {
	return f.FS.WriteFile(f.named(p), b, m)
}
func (f rootFS) Append(p string, b []byte, m uint32) error { return f.FS.Append(f.named(p), b, m) }
func (f rootFS) Remove(p string) error                     { return f.FS.Remove(f.named(p)) }
func (f rootFS) Mkdir(p string, m uint32) error            { return f.FS.Mkdir(f.named(p), m) }
func (f rootFS) Rename(from, to string) error              { return f.FS.Rename(f.named(from), f.named(to)) }
func (f rootFS) SameFile(a, b string) (bool, error)        { return f.FS.SameFile(f.named(a), f.named(b)) }

// Glob answers a relative pattern with relative names, as the file system under it does.
func (f rootFS) Glob(pattern string) ([]string, error) {
	if pattern == "" || strings.HasPrefix(pattern, "/") {
		return f.FS.Glob(pattern)
	}
	hits, err := f.FS.Glob(f.at(pattern))
	for i, h := range hits {
		hits[i] = strings.TrimPrefix(h, f.at("")+"/")
	}
	return hits, err
}

// namedRoot is the World a verb's --root names: w itself, set at its own root, when none is given.
func namedRoot(w base.World, given string) (base.World, error) {
	if given == "" {
		return atRoot(w, w.Root), nil
	}
	root, err := base.PhysicalPath(w.FS, w.Cwd, given)
	if err != nil {
		return w, fmt.Errorf("--root %s does not resolve: %w", base.ShownName(given), err)
	}
	if st, err := w.FS.Stat(root); err != nil || !st.IsDir {
		return w, fmt.Errorf("--root %s is not a directory", base.ShownName(given))
	}
	at := atRoot(w, root)
	var unread error
	at.Layout = base.LayoutOf(root, func(p string) (exists, isDir bool) {
		st, err := w.FS.Stat(p)
		if err != nil && !base.NothingThere(err) {
			unread = err
		}
		return err == nil, err == nil && st.IsDir
	})
	if unread != nil {
		return w, fmt.Errorf("how --root %s is laid out cannot be read: %w", base.ShownName(given), unread)
	}
	return at, nil
}

// runRule runs one rule as a row runs it: from the project's root, with nothing on its standard input. What
// it prints comes back with its answer, and a rule that panics is a run that says so. A command it starts without a
// limit gets the gate's: a project's own program can leave a child that holds its output open for ever.
func runRule(w base.World, f ruleFunc, args []string) (r ruleRun) {
	var out, errs bytes.Buffer
	in := w
	in.Stdin, in.Stdout, in.Stderr = strings.NewReader(""), &out, &errs
	in.Run = func(c base.Cmd) base.Out {
		if c.Timeout == 0 {
			c.Timeout = armsLimit
		}
		return w.Run(c)
	}
	func() {
		defer func() {
			if p := recover(); p != nil {
				r.Panic = oneLine(fmt.Sprint(p))
				fmt.Fprintf(&errs, "panic: %v\n%s", p, debug.Stack())
			}
		}()
		r.Result = f(in, args)
	}()
	r.Result.Printed, r.Result.PrintedErr = out.Bytes(), errs.Bytes()
	r.Lines = append(linesOf(out.String()), linesOf(errs.String())...)
	if r.Result.Exit == 2 {
		// Could not run: the reason is a finding, else on the error output, below what was printed before.
		for i := len(linesOf(out.String())); i < len(r.Lines) && r.First == 0; i++ {
			if trimBlanks(r.Lines[i]) != "" {
				r.First = i + 1
			}
		}
	}
	for i, f := range r.Result.Findings {
		if i == 0 {
			r.First = len(r.Lines) + 1
		}
		r.Lines = append(r.Lines, oneLine(base.FindingLine(f)))
	}
	return r
}

// keepRun writes what a run said to the file the row's evidence names, from the root.
func keepRun(w base.World, r ruleRun, file string) (ruleRun, error) {
	text := ""
	if len(r.Lines) > 0 {
		text = strings.Join(r.Lines, "\n") + "\n"
	}
	if err := w.FS.WriteFile(w.Root+"/"+file, []byte(text), 0o644); err != nil {
		return r, err
	}
	r.File = file
	return r, nil
}

// linesOf is a text's lines, without an empty last one.
func linesOf(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}
