package checks

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// ManifestVerb resolves the gate manifest the lead loads against the check anchors, both ways.
const ManifestVerb = "check gate-manifest"

const (
	manifestStepName = "/steps/gate-validation.md"
	manifestSkill    = "skills/ai-dlc"
	manifestDist     = "core/" + manifestSkill + manifestStepName
)

// Manifest is the verb. Exit 0: every id the manifest names has an anchor, every anchor is claimed, and every
// check an extension defines can load. Exit 1: findings. Exit 2: the file or a layer cannot be read, or which
// manifest the lead loads cannot be told.
func Manifest(w base.World, args []string) base.Result {
	if len(args) > 1 {
		return base.Usage(w, ManifestVerb)
	}
	file := ""
	if len(args) == 1 {
		file = args[0]
	}
	in, err := manifestGather(w, file)
	if err != nil {
		return checksRefuse(w, "%s: FAIL — %v", ManifestVerb, err)
	}
	a := manifestDecide(in)
	if a.Refused != "" {
		return checksRefuse(w, "%s: FAIL — %s", ManifestVerb, a.Refused)
	}
	if _, err := fmt.Fprint(w.Stdout, manifestReport(a)); err != nil {
		return checksRefuse(w, "%s: FAIL — the report could not be printed: %v", ManifestVerb, err)
	}
	r := base.Result{Findings: a.Findings, Values: manifestValues(a)}
	if len(a.Findings) > 0 {
		r.Exit = 1
	}
	return r
}

// manifestFile is the gate file: the one named, else the project's own, the installed one first.
func manifestFile(w base.World, named string) (string, error) {
	if named != "" {
		return named, nil
	}
	for _, l := range []base.Layout{base.Installed, base.Distribution} {
		p, ok := base.InLayout(l, manifestDist)
		if !ok {
			continue
		}
		p = strings.TrimRight(w.Root, "/") + "/" + p
		if _, err := w.FS.Stat(p); err == nil {
			return p, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", checksErrorf("cannot read the gate file: %w", err)
		}
	}
	return "", checksErrorf("no gate-validation.md found in either layout under %s", w.Root)
}

// manifestSkillDir is the skill directory a gate file's own name places it in, as it is written: the layers are
// its siblings. ok is false for a file named any other way.
func manifestSkillDir(file string) (string, bool) {
	dir, ok := strings.CutSuffix(file, manifestStepName)
	if !ok || (dir != manifestSkill && !strings.HasSuffix(dir, "/"+manifestSkill)) {
		return "", false
	}
	return dir, true
}

func manifestGather(w base.World, named string) (manifestInput, error) {
	file, err := manifestFile(w, named)
	if err != nil {
		return manifestInput{}, err
	}
	data, err := checksReadFile(w, file)
	if err != nil {
		return manifestInput{}, checksErrorf("cannot read the gate file: %w", err)
	}
	if !utf8.Valid(data) {
		return manifestInput{}, checksErrorf("the gate file %s is not a UTF-8 text file", file)
	}
	in := manifestInput{Path: file, Text: manifestText(data)}
	skill, ok := manifestSkillDir(file)
	if !ok {
		return in, nil
	}
	in.Located = true
	if in.Extensions, err = manifestLayers(w, skill, "extensions"); err == nil {
		in.Overrides, err = manifestLayers(w, skill, "overrides")
	}
	return in, err
}

// manifestLayers reads every *.md file but README.md under one layer directory, in path order. A link to a file
// is read; a link to a directory is not entered. No such directory is no layer; anything there that cannot be
// read is an error, as is an extension that holds a NUL byte. In an override that byte is a character like others.
func manifestLayers(w base.World, skill, name string) ([]manifestLayer, error) {
	st, err := w.FS.Stat(skill + "/" + name)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !st.IsDir) {
		return nil, nil
	}
	fail := func(p string, err error) error { return checksErrorf("the layer %s cannot be read: %w", p, err) }
	if err != nil {
		return nil, fail(name, err)
	}
	var out []manifestLayer
	var walk func(dir string) error
	walk = func(dir string) error {
		names, err := w.FS.ReadDir(skill + "/" + dir)
		if err != nil {
			return fail(dir, err)
		}
		for _, n := range names {
			entry := dir + "/" + n
			st, err := w.FS.Lstat(skill + "/" + entry)
			if err != nil {
				return fail(entry, err)
			}
			if st.IsDir {
				if err := walk(entry); err != nil {
					return err
				}
				continue
			}
			if !strings.HasSuffix(n, ".md") || n == "README.md" {
				continue
			}
			if st.IsLink {
				if to, err := w.FS.Stat(skill + "/" + entry); err == nil && to.IsDir {
					continue
				}
			}
			data, err := checksReadFile(w, skill+"/"+entry)
			if err != nil {
				return fail(entry, err)
			}
			if !utf8.Valid(data) { // two ids that differ would read as one
				return fail(entry, errors.New("it is not a UTF-8 text file"))
			}
			if name == "extensions" && bytes.IndexByte(data, 0) >= 0 { // its check headings are not lines of plain text
				return fail(entry, errors.New("it holds a NUL byte"))
			}
			out = append(out, manifestLayer{Entry: entry, Raw: string(data), Text: manifestText(data)})
		}
		return nil
	}
	if err := walk(name); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Entry < out[j].Entry })
	return out, nil
}

func init() {
	base.Register(base.Verb{Name: ManifestVerb, Usage: "[<gate-validation.md>]", Run: Manifest})
}
