package checks

import (
	"errors"
	"fmt"
	"io/fs"

	"ai-dlc/internal/base"
)

func init() {
	base.Register(base.Verb{Name: DraftsVerb, Usage: "", Run: Drafts})
}

// draftsLayerDirs are the consumer layer's two directories, from the project's root.
func draftsLayerDirs() []string {
	const skill = ".claude/skills/ai-dlc/"
	return []string{skill + "extensions", skill + "overrides"}
}

// draftsFiles lists the plain files under a directory, as paths from the root, sorted. A link to a
// directory is not entered; a link to a plain file is listed.
func draftsFiles(w base.World, rel string) ([]string, error) {
	names, err := w.FS.ReadDir(w.Root + "/" + rel)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, n := range names {
		p := rel + "/" + n
		lst, err := w.FS.Lstat(w.Root + "/" + p)
		if err != nil {
			return nil, err
		}
		if lst.IsDir && !lst.IsLink {
			below, err := draftsFiles(w, p)
			if err != nil {
				return nil, err
			}
			files = append(files, below...)
			continue
		}
		there, err := specFile(w, w.Root+"/"+p)
		if err != nil {
			return nil, err
		}
		if there {
			files = append(files, p)
		}
	}
	return files, nil
}

// Drafts is `check draft-stamps`: no planning artifact that is written once a sprint lies in the planning
// directory itself, and no file of the consumer layer names such a path. Exit 0 says what it looked at,
// also for a project with no planning directory and no layer; Exit 1 with the findings; Exit 2 when it
// could not run.
func Drafts(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return base.Usage(w, DraftsVerb)
	}
	errorsFound, diskChecked, layerFiles := 0, 0, 0
	skips := ""
	say := func(lines []string) {
		for _, l := range lines {
			fmt.Fprintln(w.Stdout, l)
		}
	}

	area := w.Root + "/" + draftsArea()
	st, err := w.FS.Stat(area)
	switch {
	case err == nil && st.IsDir:
		for _, name := range DraftsNames() {
			diskChecked++
			fst, err := w.FS.Stat(w.Root + "/" + DraftsUnstamped(name))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return base.Refuse(w, "%s: %s could not be looked at: %v", DraftsVerb, DraftsUnstamped(name), err)
			}
			if err == nil && fst.IsRegular {
				say(DraftsDiskLines(name))
				errorsFound++
			}
		}
	case err == nil || errors.Is(err, fs.ErrNotExist):
		skips += " disk(no " + draftsArea() + ")"
	default:
		return base.Refuse(w, "%s: %s could not be looked at: %v", DraftsVerb, draftsArea(), err)
	}

	layersSeen := 0
	for _, dir := range draftsLayerDirs() {
		st, err := w.FS.Stat(w.Root + "/" + dir)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !st.IsDir {
			continue
		}
		if err != nil {
			return base.Refuse(w, "%s: %s could not be looked at: %v", DraftsVerb, dir, err)
		}
		layersSeen++
		files, err := draftsFiles(w, dir)
		if err != nil {
			return base.Refuse(w, "%s: %s could not be listed: %v", DraftsVerb, dir, err)
		}
		layerFiles += len(files)
		texts := make([][]byte, len(files))
		for i, f := range files {
			if texts[i], err = w.FS.ReadFile(w.Root + "/" + f); err != nil {
				return base.Refuse(w, "%s: %s could not be read: %v", DraftsVerb, base.ShownName(f), err)
			}
		}
		for _, name := range DraftsNames() {
			var hits []string
			for i, f := range files {
				for _, h := range DraftsHits(texts[i], name) {
					hits = append(hits, base.ShownName(f)+":"+h)
				}
			}
			if hits != nil {
				say(DraftsLayerLines(name, hits))
				errorsFound++
			}
		}
	}
	if layersSeen == 0 {
		skips += " layer(no extensions/ or overrides/)"
	}

	if errorsFound > 0 {
		fmt.Fprintln(w.Stdout, "")
		fmt.Fprintf(w.Stdout, "FAIL: %d unstamped per-sprint planning-artifact write path(s).\n", errorsFound)
		return base.Result{Exit: 1}
	}
	if skips != "" {
		fmt.Fprintf(w.Stdout, "PASS WITH SKIPS: %d artifact name(s) checked on disk, %d layer file(s) scanned; SKIPPED:%s\n", diskChecked, layerFiles, skips)
		return base.Result{}
	}
	fmt.Fprintf(w.Stdout, "PASS: all per-sprint planning artifacts are sprint-stamped (%d artifact name(s) checked on disk, %d layer file(s) scanned).\n", diskChecked, layerFiles)
	return base.Result{}
}
