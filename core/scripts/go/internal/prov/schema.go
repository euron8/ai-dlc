package prov

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

// Verb names.
const (
	CheckVerb  = "provenance check"
	StraysVerb = "provenance strays"
	StampVerb  = "provenance stamp"
)

// extEnv names the file a project registers its own skills and party-mode homes in, when the caller says
// where it is. The verbs read it; a caller in Go passes ExtFile instead.
const extEnv = "AI_DLC_KNOWN_SKILLS_EXT"

// extTail is where that file sits under a skill root when nobody says.
const extTail = "skills/ai-dlc/extensions/known-skills.json"

// Option changes how Check and Strays find the extension file.
type Option func(*options)

type options struct {
	extGiven bool
	extPath  string
}

// ExtFile says which extension file to read, and that no other is looked for. ExtFile("") is "there is no
// extension": the caller that compares two trees must not have one tree's file found for the other.
func ExtFile(path string) Option {
	return func(o *options) { o.extGiven, o.extPath = true, path }
}

func gather(w base.World, opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if !o.extGiven {
		if p := w.Env(extEnv); p != "" {
			o.extGiven, o.extPath = true, p
		}
	}
	return o
}

// isFile reports whether a path leads to something that is not a directory.
func isFile(w base.World, p string) bool {
	st, err := w.FS.Stat(p)
	return err == nil && !st.IsDir
}

// schemaCandidates is where the schema is looked for, in order: the project root in each layout, then the
// tree our own programs run from in each layout. The root comes first so a root that carries its own
// schema is judged by it, and the check and the stamp always pick the same file.
func schemaCandidates(w base.World) []string {
	roots := []string{w.Root}
	if in := base.InstallRoot(w); in != "" && in != w.Root {
		roots = append(roots, in)
	}
	var out []string
	for _, r := range roots {
		for _, l := range []base.Layout{base.Distribution, base.Installed} {
			if p, ok := base.InLayout(l, "core/schemas/"+SchemaFile); ok {
				out = append(out, r+"/"+p)
			}
		}
	}
	return out
}

// SchemaPath is the schema file this World resolves; ok is false when none of the places holds one.
func SchemaPath(w base.World) (path string, ok bool) {
	for _, c := range schemaCandidates(w) {
		if isFile(w, c) {
			return c, true
		}
	}
	return "", false
}

// LoadSchema reads and parses the schema. There is no built-in copy: an error means no reader may answer.
func LoadSchema(w base.World) (Schema, error) {
	p, ok := SchemaPath(w)
	if !ok {
		return Schema{}, fmt.Errorf("%s not found under %s (core/schemas or .claude/schemas). The schema is the source of truth; nothing here holds a copy of it", SchemaFile, base.ShownName(w.Root))
	}
	data, err := w.FS.ReadFile(p)
	if err != nil {
		return Schema{}, fmt.Errorf("%s: %v", base.ShownName(p), err)
	}
	s, err := ParseSchema(data)
	if err != nil {
		return Schema{}, fmt.Errorf("%s: %v", base.ShownName(p), err)
	}
	s.Path = p
	return s, nil
}

// extension returns the extension file's bytes. found is false when there is none: the caller named none,
// named one that is not there, or the search found none.
func extension(w base.World, o options) (data []byte, path string, found bool, err error) {
	path = o.extPath
	if !o.extGiven {
		cands := []string{w.Root + "/.claude/" + extTail, w.Root + "/" + extTail}
		if in := base.InstallRoot(w); in != "" {
			cands = append(cands, in+"/core/"+extTail)
		}
		for _, c := range cands {
			if isFile(w, c) {
				path = c
				break
			}
		}
	}
	if path == "" {
		return nil, "", false, nil
	}
	// One file: the one the path leads to with its links followed, the file the system opens under it.
	phys, perr := base.PhysicalPath(w.FS, w.Cwd, path)
	if perr != nil && !base.NothingThere(perr) {
		return nil, path, false, perr // a name that cannot be resolved does not say there is no file
	}
	if perr != nil || !isFile(w, phys) {
		return nil, "", false, nil
	}
	data, err = w.FS.ReadFile(phys)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "", false, nil
	}
	return data, path, err == nil, err
}

// refuse answers exit 2 with one line on Stderr, the verb's name first. A message that holds a line end, from a file's
// name or from the system's own words about it, is quoted whole.
func refuse(w base.World, verb, format string, a ...any) base.Result {
	return base.Refuse(w, "%s", base.ShownName(fmt.Sprintf(verb+": "+format, a...)))
}
