package base

import (
	_ "embed"
	"fmt"
	"strings"
)

// WithinSource is this file, for a record whose worth rests on what Within answers.
//
//go:embed within.go
var WithinSource string

// Place is where a name leads.
type Place struct {
	At     string // the path with no link in it
	There  bool
	Near   string   // for a name that is not there: the nearest thing above it that is
	Inside bool     // it lies in the tree, or would if it were there
	Rel    string   // inside: its path from the tree's top, "" for the top itself, each name as its directory holds it
	Links  []string // the links on the way that lie in the tree, by their paths from its top
}

// Within says which names lead into one tree. Whether a directory is the tree's top is asked of the file system, never read off a path.
// Unlike PhysicalPath it has an answer for a name that is not there and for one below it: names of places that a test has removed since.
// It keeps what it found, so it is made anew for each look.
type Within struct {
	fs    FS
	top   string
	known map[string]Place
}

func NewWithin(fsys FS, top string) *Within {
	return &Within{fs: fsys, top: top, known: map[string]Place{}}
}

// Find is where the absolute path p leads. It errs for what it cannot tell of a name in the tree; what cannot be read outside is outside.
func (t *Within) Find(p string) (Place, error) { return t.find(p, 0) }

func (t *Within) find(p string, hops int) (Place, error) {
	if known, ok := t.known[p]; ok {
		return known, nil
	}
	got, err := t.look(p, hops)
	if err == nil {
		t.known[p] = got
	}
	return got, err
}

func (t *Within) look(p string, hops int) (Place, error) {
	cut := strings.LastIndex(p, "/")
	if cut < 0 {
		return Place{}, fmt.Errorf("%s: not an absolute path", ShownName(p))
	}
	name := p[cut+1:]
	if name == "" && cut == 0 {
		top, err := t.fs.SameFile("/", t.top)
		return Place{At: "", There: true, Inside: top}, err
	}
	dir := p[:cut]
	if dir == "" {
		dir = "/"
	}
	up, err := t.find(dir, hops)
	if err != nil || name == "" || name == "." {
		return up, err
	}
	if name == ".." {
		back, err := t.find(up.At[:max(strings.LastIndex(up.At, "/"), 0)]+"/", hops)
		back.Links = append(up.Links[:len(up.Links):len(up.Links)], back.Links...)
		return back, err
	}
	here := Place{At: up.At + "/" + name, Inside: up.Inside, Rel: strings.TrimPrefix(up.Rel+"/"+name, "/"), Links: up.Links, Near: up.Near}
	if !up.There {
		return here, nil
	}
	here.Near = up.At
	st, err := t.fs.Lstat(here.At)
	switch {
	case err != nil && (NothingThere(err) || !up.Inside):
		return here, nil
	case err != nil:
		return Place{}, err
	case st.IsLink:
		if hops++; hops > 255 && !up.Inside {
			return here, nil
		} else if hops > 255 {
			return Place{}, fmt.Errorf("%s: %w", ShownName(p), linkLoop)
		}
		to, err := t.fs.Readlink(here.At)
		if err != nil && !up.Inside {
			return here, nil
		} else if err != nil {
			return Place{}, err
		}
		if !strings.HasPrefix(to, "/") {
			to = up.At + "/" + to
		}
		links := up.Links[:len(up.Links):len(up.Links)]
		if up.Inside {
			links = append(links, here.Rel)
		}
		end, err := t.find(to, hops)
		end.Links = append(links, end.Links...)
		return end, err
	}
	here.There, here.Near = true, ""
	if st.IsDir {
		if top, err := t.fs.SameFile(here.At, t.top); err != nil && !NothingThere(err) {
			return Place{}, err
		} else if top {
			here.Inside, here.Rel = true, ""
			return here, nil
		}
	}
	if up.Inside {
		stored, err := storedName(t.fs, up.At, name, false)
		if err != nil {
			return Place{}, err
		}
		here.At, here.Rel = up.At+"/"+stored, strings.TrimPrefix(up.Rel+"/"+stored, "/")
	}
	return here, nil
}
