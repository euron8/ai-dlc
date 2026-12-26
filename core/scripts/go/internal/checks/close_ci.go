package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// What a project sets when its retros, its CI or its alias table are elsewhere. A relative value is taken
// against where the caller stands.
const (
	closeCIRetroEnv   = "AI_DLC_RETRO_DIR"
	closeCISurfaceEnv = "AI_DLC_CI_SURFACE"
	closeCIAliasEnv   = "AI_DLC_CI_ALIAS_TABLE"
)

// CloseCIGates checks that every CI gate a retro declares is enforced: named by a non-comment line of the CI
// surface, or by an alias row that holds on both legs. Every dormant gate is a finding. No retro directory or
// no declared gate is SKIP empty. Gates declared with neither a surface nor an alias table to judge them by
// answer exit 1 with Values["outcome"] "unjudged".
func CloseCIGates(w base.World, args []string) base.Result {
	if len(args) > 0 {
		return base.Usage(w, CloseCIGatesVerb)
	}
	from := func(name, def string) string {
		if v := w.Env(name); v != "" {
			return closeAbs(w, v)
		}
		return def
	}
	retros := from(closeCIRetroEnv, w.Root+"/docs/retro")
	surface := from(closeCISurfaceEnv, w.Root+"/.github/workflows")
	table := from(closeCIAliasEnv, "")
	refuse := func(what string, err error) base.Result {
		return base.Refuse(w, "%s: %s cannot be read, so there is no verdict: %v", CloseCIGatesVerb, what, err)
	}
	report := func(scanned, gates, dormant int) {
		shown := base.ShownName(table)
		if shown == "" {
			shown = "(none set)"
		}
		fmt.Fprintf(w.Stdout, "Scanned %d retros, %d gates declared, %d dormant\n  retro dir:            %s\n  enforcement surface:  %s\n  alias table:          %s\n",
			scanned, gates, dormant, base.ShownName(retros), base.ShownName(surface), shown)
	}

	in, there, err := closeCIStat(w, retros)
	if err == nil && there && !in.IsDir {
		err = errors.New(base.ShownName(retros) + " is not a directory")
	}
	if err != nil {
		return refuse("the retro directory", err)
	}
	var files []string
	if there {
		all, err := closeBmadFiles(w, retros, true)
		if err != nil {
			return refuse("the retro directory", err)
		}
		for _, f := range all {
			if strings.HasSuffix(f, ".md") {
				files = append(files, f)
			}
		}
	}
	var gates []closeCIGate
	for _, f := range files {
		text, err := closeCIText(w, f)
		if err != nil {
			return refuse("a retro", err)
		}
		gates = append(gates, closeCIDeclared(closeBmadShow(w.Root, f), text)...)
	}
	gates = closeCIUnique(gates)
	if len(gates) == 0 {
		report(len(files), 0, 0)
		return base.Result{Status: "SKIP", Reason: "empty"}
	}

	surfaceIn, surfaceThere, err := closeCIStat(w, surface)
	if err != nil {
		return refuse("the enforcement surface", err)
	}
	var tableIn base.Info
	if table != "" {
		if tableIn, _, err = closeCIStat(w, table); err != nil {
			return refuse("the alias table", err)
		}
	}
	if !surfaceIn.IsDir && !tableIn.IsRegular {
		fmt.Fprintf(w.Stderr, "EXAMINED NOTHING: %d retros scanned, %d CI gate(s) declared, 0 judged.\n"+
			"  A project whose gates live elsewhere sets %s to that directory.\n"+
			"  A project with no CI declares its local enforcers in an alias table, rows of 'gate|enforcer_id|file|anchor',\n"+
			"  and points %s at it.\n", len(files), len(gates), closeCISurfaceEnv, closeCIAliasEnv)
		return base.Result{Exit: 1, Findings: closeCIUnjudged(gates, base.ShownName(surface)), Values: map[string]string{"outcome": "unjudged"}}
	}

	var texts []string
	if surfaceThere {
		held := []string{surface}
		if surfaceIn.IsDir {
			if held, err = closeBmadFiles(w, surface, false); err != nil {
				return refuse("the enforcement surface", err)
			}
		} else if !surfaceIn.IsRegular {
			held = nil
		}
		for _, f := range held {
			text, err := closeCIText(w, f)
			if err != nil {
				return refuse("a file of the enforcement surface", err)
			}
			texts = append(texts, text)
		}
	}
	var rows []closeCIAlias
	enforcing := map[string]string{}
	if tableIn.IsRegular {
		text, err := closeCIText(w, table)
		if err != nil {
			return refuse("the alias table", err)
		}
		var unended bool
		if rows, unended = closeCIAliases(text); unended {
			fmt.Fprintf(w.Stderr, "%s: the last row of %s has no line end and is not taken\n", CloseCIGatesVerb, base.ShownName(table))
		}
		for _, r := range rows {
			p := r.File
			if !strings.HasPrefix(p, "/") {
				p = w.Root + "/" + p
			}
			look := &closeLook{w: w}
			if !look.isFile(p) {
				if look.err != nil {
					return refuse("an enforcing file of the alias table", look.err)
				}
				continue
			}
			// The table is no enforcer: a row that names it would be held up by its own text.
			if same, err := w.FS.SameFile(p, table); err != nil {
				return refuse("an enforcing file of the alias table", err)
			} else if same {
				continue
			}
			text, err := closeCIText(w, p)
			if err != nil {
				return refuse("an enforcing file of the alias table", err)
			}
			enforcing[r.File] = text
		}
	}
	res := base.Result{Findings: closeCIJudge(gates, texts, rows, enforcing, base.ShownName(surface))}
	report(len(files), len(gates), len(res.Findings))
	if len(res.Findings) > 0 {
		res.Exit = 1
	}
	return res
}

// closeCIText reads a file that must be text: one with a NUL or a byte that is not UTF-8 is an error naming it.
func closeCIText(w base.World, p string) (string, error) {
	data, err := w.FS.ReadFile(p)
	if err == nil && !closeBmadPlain(data) {
		err = fmt.Errorf("%s is not UTF-8 text", base.ShownName(p))
	}
	return string(data), err
}

// closeCIStat looks at a path: there is false when nothing is at it, and err is set when it cannot be told.
func closeCIStat(w base.World, p string) (in base.Info, there bool, err error) {
	in, err = w.FS.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return base.Info{}, false, nil
	}
	return in, err == nil, err
}
