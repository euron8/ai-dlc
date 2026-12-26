package prov

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{
		Name:  CheckVerb,
		Usage: "<artifact> [--require-skill <skill> | --allow-missing]",
		Run:   func(w base.World, args []string) base.Result { return Check(w, args) },
	})
}

// asTyped is the name the caller wrote, read from the project root, for the rules that go by a name. It is
// never opened. The path is taken against where the caller stands; an empty step and a `.` step are
// dropped, which names the same file; a `..` step takes back the step before it, and where that step is a
// link it first becomes the place the link leads to, as the system would take it. So the name still names
// the file the path leads to, with only the links a `..` crossed followed. "" comes back when a step cannot
// be looked at, and the file's real name alone decides. A path outside the root comes back absolute.
func asTyped(w base.World, p string) string { return asTypedBy(w, p, storedPath(w)) }

// resolve is how a path is resolved: storedPath gives every name as its directory holds it, askedPath as
// it was asked for.
type resolve func(cwd, p string) (string, error)

func storedPath(w base.World) resolve {
	return func(cwd, p string) (string, error) { return base.PhysicalPath(w.FS, cwd, p) }
}

func askedPath(w base.World) resolve {
	return func(cwd, p string) (string, error) {
		_, asked, err := base.PhysicalPathAsked(w.FS, cwd, p)
		return asked, err
	}
}

// asTypedBy is asTyped with the way a link a `..` crossed is resolved.
func asTypedBy(w base.World, p string, by resolve) string {
	if !strings.HasPrefix(p, "/") {
		p = strings.TrimRight(w.Cwd, "/") + "/" + p
	}
	var steps []string
	for _, step := range strings.Split(p, "/") {
		switch step {
		case "", ".":
		case "..":
			if len(steps) == 0 {
				continue
			}
			before := "/" + strings.Join(steps, "/")
			st, err := w.FS.Lstat(before)
			if err != nil {
				return ""
			}
			if st.IsLink {
				// Stepping back out of a link leaves from where the link leads.
				if before, err = by("/", before); err != nil {
					return ""
				}
				steps = strings.Split(strings.Trim(before, "/"), "/")
			}
			steps = steps[:len(steps)-1]
		default:
			steps = append(steps, step)
		}
	}
	p = "/" + strings.Join(steps, "/")
	if rel, ok := strings.CutPrefix(p, strings.TrimRight(w.Root, "/")+"/"); ok {
		return rel
	}
	return p
}

// namesRetro says whether an artifact is a retro by its name: as the caller gave it, or as phys, the path it
// leads to, reads from the root, each resolved by the way given.
func namesRetro(w base.World, phys, artifact string, by resolve) (bool, error) {
	if IsRetroPath(asTypedBy(w, artifact, by)) {
		return true, nil
	}
	name, err := artifactNameBy(w, phys, artifact, by)
	return IsRetroPath(name), err
}

// Check is the verb `provenance check`: every block of one artifact is well-formed, and a required one is
// there. Exit 0 pass; 1 a finding, or no artifact; 2 usage, no schema, a broken schema or extension file,
// an artifact that is there and cannot be read.
func Check(w base.World, args []string, opts ...Option) base.Result {
	var artifact, require string
	allow := false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--require-skill":
			if i+1 >= len(args) || args[i+1] == "" {
				return refuse(w, CheckVerb, "--require-skill needs a skill name")
			}
			i++
			require = args[i]
		case a == "--allow-missing":
			allow = true
		case i == 0 && !strings.HasPrefix(a, "--"):
			artifact = a
		default:
			return refuse(w, CheckVerb, "unknown argument: %s", a)
		}
	}
	if artifact == "" {
		return base.Usage(w, CheckVerb)
	}
	if require != "" && allow {
		return refuse(w, CheckVerb, "--allow-missing contradicts --require-skill %s: one says this artifact may carry no block, the other says it must carry one. Pass exactly one", require)
	}
	s, err := LoadSchema(w)
	if err != nil {
		return refuse(w, CheckVerb, "%v", err)
	}
	o := gather(w, opts)
	if data, p, found, err := extension(w, o); err != nil {
		return refuse(w, CheckVerb, "the known-skills extension %s cannot be read: %v", p, err)
	} else if found {
		extra, err := extSkills(data)
		if err != nil {
			return refuse(w, CheckVerb, "the known-skills extension %s %v. Fix or remove it: a broken extension is never read as an empty one", p, err)
		}
		s = s.withSkills(extra)
	}

	// The artifact's path is resolved once, links followed as the system follows them, and that one path is
	// the file read and judged: a path that steps back out of a linked directory names the file beside the
	// link's target, which is the one the caller's other tools open.
	phys, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, artifact)
	var st base.Info
	if err == nil {
		st, err = w.FS.Stat(phys)
	}
	if errors.Is(err, fs.ErrNotExist) {
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: RuleAbsent, Path: artifact, Text: "artifact not found"}}}
	}
	if err != nil {
		return refuse(w, CheckVerb, "%s: %v", artifact, err)
	}
	if st.IsDir {
		return refuse(w, CheckVerb, "%s is a directory, not an artifact", artifact)
	}
	raw, err := w.FS.ReadFile(phys)
	if err != nil {
		return refuse(w, CheckVerb, "%s cannot be read: %v", artifact, err)
	}
	text, ok := Text(raw)
	if !ok {
		return refuse(w, CheckVerb, "%s is not UTF-8 text", artifact)
	}

	// A retro or a fold residue is known by its name, as the caller gave it or as the file is really
	// called: reaching one through a link does not take it out of its rule.
	retro, err := namesRetro(w, phys, artifact, storedPath(w))
	if err == nil && !retro {
		// A retro by the names the path, or a link on its way, was asked for by is held to the rule too, also
		// where the file it ends at was asked for by its stored one.
		retro, err = namesRetro(w, asked, artifact, askedPath(w))
	}
	if err != nil {
		return refuse(w, CheckVerb, "%s: %v", artifact, err)
	}
	ans := decideCheck(checkInput{
		Schema: s, Path: artifact, Text: text,
		Retro:        retro,
		Residue:      isResidueName(path.Base(artifact)) || isResidueName(path.Base(phys)),
		RequireSkill: require, AllowMissing: allow,
	})
	switch ans.Exit {
	case 2:
		return refuse(w, CheckVerb, "%s", ans.Note)
	case 1:
		return base.Result{Exit: 1, Findings: ans.Findings}
	}
	fmt.Fprintf(w.Stdout, "%s: %s\n", CheckVerb, ans.Note)
	return base.Result{}
}
