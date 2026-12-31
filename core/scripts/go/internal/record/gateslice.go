package record

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// GatesliceVerb prints the read plan for a gate type: which lines of the gate file to Read, never their text.
const GatesliceVerb = "record gate-slice"

const gatesliceStepFile = "core/skills/ai-dlc/steps/gate-validation.md"

// Gateslice is the verb: the plan on Stdout, what is said beside it on Stderr; exit 2 when no whole plan can
// be made.
func Gateslice(w base.World, args []string) base.Result {
	req, format, err := gatesliceArgs(args)
	if errors.Is(err, errGatesliceHelp) {
		return base.Usage(w, GatesliceVerb)
	}
	if err != nil {
		return base.Refuse(w, "%v", err)
	}
	file, text, err := gatesliceOpen(w, req)
	if err == nil {
		err = gatesliceFormatKnown(format)
	}
	if err != nil {
		return base.Refuse(w, "%v", err)
	}
	p, err := gatesliceBuild(w, file, text, req)
	if err != nil {
		return base.Refuse(w, "%v", err)
	}
	out := gatesliceRows(p)
	if format == "json" {
		if out, err = gatesliceEncode(p); err != nil {
			return base.Refuse(w, "gate-slice: FAIL -- %v", err)
		}
	}
	if _, err := io.WriteString(w.Stdout, out); err != nil {
		return base.Refuse(w, "gate-slice: FAIL -- the plan could not be printed: %v", err)
	}
	fmt.Fprint(w.Stderr, gatesliceNotes(p))
	return base.Result{}
}

// GateslicePlan is the plan for a Go caller. An error means there is no plan; its text is what the verb
// prints when it refuses.
func GateslicePlan(w base.World, req GatesliceRequest) (GateslicePlanResult, error) {
	file, text, err := gatesliceOpen(w, req)
	if err != nil {
		return GateslicePlanResult{}, err
	}
	return gatesliceBuild(w, file, text, req)
}

// gatesliceOpen finds and reads the gate file, and refuses a request with no type.
func gatesliceOpen(w base.World, req GatesliceRequest) (file, text string, err error) {
	root := req.Root
	if root == "" {
		root = w.Root
	}
	candidates := []string{req.File}
	if req.File == "" {
		candidates = nil
		for _, l := range []base.Layout{base.Installed, base.Distribution} {
			if p, ok := base.InLayout(l, gatesliceStepFile); ok {
				candidates = append(candidates, root+"/"+p)
			}
		}
	}
	for _, c := range candidates {
		if data, rerr := w.FS.ReadFile(c); rerr == nil {
			return c, gatesliceText(data), gatesliceTypeGiven(req.Type)
		}
	}
	return "", "", fmt.Errorf("gate-slice: FAIL -- gate-validation.md is not readable in either layout under %s.\n"+
		"  Looked for .claude/skills/ai-dlc/steps/ and core/skills/ai-dlc/steps/.", base.ShownName(root))
}

// gatesliceBuild reads the layers beside the gate file, wherever it is, and makes the plan.
func gatesliceBuild(w base.World, file, text string, req GatesliceRequest) (GateslicePlanResult, error) {
	skill := gatesliceSkill(w, file)
	extensions, err := gatesliceLayers(w, skill, "extensions")
	if err != nil {
		return GateslicePlanResult{}, err
	}
	overrides, err := gatesliceLayers(w, skill, "overrides")
	if err != nil {
		return GateslicePlanResult{}, err
	}
	return gateslicePlan(file, text, req.Type, req.Done, extensions, overrides)
}

// gatesliceSkill is the directory the layers are under: the one above the gate file's own directory, as the
// system resolves it. It is spelled as the path was given, cut as text, when that names that directory;
// through a link, or after a "..", the text names another one, and then it is the file's directory
// followed by "..", which the system resolves.
func gatesliceSkill(w base.World, file string) string {
	spelled, up := gatesliceDirname(gatesliceDirname(file)), gatesliceJoin(gatesliceDirname(file), "..")
	if same, err := w.FS.SameFile(spelled, up); err != nil || !same {
		return up
	}
	return spelled
}

// gatesliceLayers reads every *.md file but README.md under one layer directory, in path order. A link to a
// file is read; a link to a directory is not entered. No such directory is no layer; anything there that
// cannot be read is an error, because a layer left out would shorten the plan unseen.
func gatesliceLayers(w base.World, skill, name string) ([]gatesliceLayer, error) {
	st, err := w.FS.Stat(gatesliceJoin(skill, name))
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !st.IsDir) {
		return nil, nil
	}
	fail := func(p string, err error) error {
		return fmt.Errorf("gate-slice: FAIL -- %s cannot be read: %w\n"+
			"  Its checks would be missing from the plan unseen.", base.ShownName(p), err)
	}
	if err != nil {
		return nil, fail(gatesliceJoin(skill, name), err)
	}
	var out []gatesliceLayer
	var walk func(entry string) error
	walk = func(entry string) error {
		dir := gatesliceJoin(skill, entry)
		names, err := w.FS.ReadDir(dir)
		if err != nil {
			return fail(dir, err)
		}
		for _, n := range names {
			sub := entry + "/" + n
			p := gatesliceJoin(skill, sub)
			st, err := w.FS.Lstat(p)
			if err != nil {
				return fail(p, err)
			}
			if st.IsDir {
				if err := walk(sub); err != nil {
					return err
				}
				continue
			}
			if !strings.HasSuffix(n, ".md") || n == "README.md" {
				continue
			}
			if st.IsLink {
				if to, err := w.FS.Stat(p); err == nil && to.IsDir {
					continue
				}
			}
			data, err := base.ReadPlain(w.FS, p)
			if err != nil {
				return fail(p, err)
			}
			out = append(out, gatesliceLayer{Path: p, Entry: sub, Text: gatesliceText(data)})
		}
		return nil
	}
	if err := walk(name); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func init() {
	base.Register(base.Verb{
		Name:  GatesliceVerb,
		Usage: "--type <gate type> [--root <path>] [--file <path>] [--done <id>[,<id>...]] [--format plan|json]",
		Run:   Gateslice,
	})
}
