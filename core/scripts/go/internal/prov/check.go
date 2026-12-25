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

// fromRoot is a path as it reads from the project root, after taking it against where the caller stands;
// a path outside the root comes back absolute.
func fromRoot(w base.World, p string) string {
	abs := base.Abs(w.Cwd, p)
	if rel, ok := strings.CutPrefix(abs, strings.TrimRight(w.Root, "/")+"/"); ok {
		return rel
	}
	return abs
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

	st, err := w.FS.Stat(artifact)
	if errors.Is(err, fs.ErrNotExist) {
		return base.Result{Exit: 1, Findings: []base.Finding{{Rule: RuleAbsent, Path: artifact, Text: "artifact not found"}}}
	}
	if err != nil {
		return refuse(w, CheckVerb, "%s: %v", artifact, err)
	}
	if st.IsDir {
		return refuse(w, CheckVerb, "%s is a directory, not an artifact", artifact)
	}
	raw, err := w.FS.ReadFile(artifact)
	if err != nil {
		return refuse(w, CheckVerb, "%s cannot be read: %v", artifact, err)
	}
	text, ok := Text(raw)
	if !ok {
		return refuse(w, CheckVerb, "%s is not UTF-8 text", artifact)
	}

	ans := decideCheck(checkInput{
		Schema: s, Path: artifact, Text: text,
		Retro:        IsRetroPath(fromRoot(w, artifact)),
		Residue:      isResidueName(path.Base(artifact)),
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
