package update

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
)

// The verbs that work on a settings file.
const (
	SettingsCheckVerb   = "settings check"
	SettingsMergeVerb   = "settings merge"
	SettingsUnmergeVerb = "settings unmerge"
)

// settingsFrom: the template is a file, or the release's at a ref; with neither --dist nor a file, of the clone the
// last pull left. Without --settings it is the project's own file.
const settingsFrom = "[--settings <file>] (--template <file> [--prior-template <file>] | [--dist <dir>] --theirs <ref> [--base <ref>])"

// Where a project keeps its settings, where a release keeps the template, and where an install puts the files it
// found: one directory for each install, named by its time.
const (
	settingsPath         = ".claude/settings.json"
	settingsTemplatePath = "templates/settings.json.template"
	settingsArchives     = "docs/pre-ai-dlc"
	settingsArchived     = "_divergence/" + settingsPath
)

func init() {
	for _, v := range []base.Verb{
		{Name: SettingsCheckVerb, Usage: settingsFrom, Run: settingsCheck},
		{Name: SettingsMergeVerb, Usage: settingsFrom, Run: settingsMergeRun},
		{Name: SettingsUnmergeVerb, Usage: "--settings <file> --template <file>", Run: settingsUnmergeRun},
	} {
		base.Register(v)
	}
}

// settingsCheck reports what a merge would do. It writes nothing.
func settingsCheck(w base.World, args []string) base.Result {
	_, _, m, err := settingsDecide(w, args)
	if err != nil {
		return base.Refuse(w, "%s: %v", SettingsCheckVerb, err)
	}
	outcome := "current"
	if m.Changed {
		outcome = "changes"
	}
	settingsPrint(w, settingsCheckLines(m))
	return base.Result{Values: settingsValues(m, outcome)}
}

func settingsMergeRun(w base.World, args []string) base.Result {
	file, was, m, err := settingsDecide(w, args)
	outcome := "current"
	if err == nil && m.Changed {
		if outcome = "merged"; m.Created {
			outcome = "created"
		}
		err = settingsWrite(w, file, was, m.Data)
	}
	if err != nil {
		return base.Refuse(w, "%s: %v", SettingsMergeVerb, err)
	}
	settingsPrint(w, settingsMergeLines(m, settingsNext(w.Root, w.Cwd, args)))
	return base.Result{Values: settingsValues(m, outcome)}
}

func settingsUnmergeRun(w base.World, args []string) base.Result {
	outcome, u, err := settingsUnmergeDo(w, args)
	if err != nil {
		return base.Refuse(w, "%s: %v", SettingsUnmergeVerb, err)
	}
	settingsPrint(w, settingsUnmergeLines(outcome, u))
	return base.Result{Values: map[string]string{"outcome": outcome, "kept": strings.Join(u.Kept, "\n")}}
}

func settingsUnmergeDo(w base.World, args []string) (outcome string, u settingsUnmerged, err error) {
	a, problem := settingsParseArgs(args, true)
	if problem != "" {
		return "", u, errors.New(problem)
	}
	settings, err := settingsRead(w, a.settings)
	if err != nil {
		return "", u, err
	}
	template, err := settingsNeed(w, a.template)
	if err != nil {
		return "", u, err
	}
	if !settings.Present {
		return settingsAbsent, u, nil
	}
	// The archive is this project's, so it can speak for this project's file alone.
	if same, err := w.FS.SameFile(a.settings, w.Root+"/"+settingsPath); err != nil || !same {
		return "", u, fmt.Errorf("%s is not the settings file of the project at %s", base.ShownName(a.settings),
			base.ShownName(w.Root))
	}
	archive, err := settingsOldest(w)
	if err != nil {
		return "", u, err
	}
	if u, err = settingsUnmerge(settings.Data, template, archive); err != nil {
		return "", u, err
	}
	switch {
	case u.Remove:
		if err = settingsStill(w, a.settings, settings); err != nil {
			return "", u, err
		}
		if err = w.FS.Remove(a.settings); err == nil {
			if _, gone := w.FS.Lstat(a.settings); !errors.Is(gone, fs.ErrNotExist) {
				err = fmt.Errorf("%s is still there after it was removed", base.ShownName(a.settings))
			}
		}
		return settingsRemoved, u, err
	case u.Changed:
		return "unmerged", u, settingsWrite(w, a.settings, settings, u.Data)
	}
	return "current", u, nil
}

// settingsDecide reads what the arguments name and decides the merge.
func settingsDecide(w base.World, args []string) (file string, was settingsFile, m settingsMerged, err error) {
	a, problem := settingsParseArgs(args, false)
	if problem != "" {
		return "", was, m, errors.New(problem)
	}
	if file = a.settings; file == "" {
		file = w.Root + "/" + settingsPath
	}
	var template []byte
	var prior settingsFile
	if a.theirs != "" {
		template, prior, err = settingsRelease(w, a)
	} else if template, err = settingsNeed(w, a.template); err == nil && a.prior != "" {
		prior.Present = true
		prior.Data, err = settingsNeed(w, a.prior)
	}
	if err != nil {
		return "", was, m, err
	}
	if was, err = settingsRead(w, file); err != nil {
		return "", was, m, err
	}
	m, err = settingsMerge(was, template, prior)
	return file, was, m, err
}

// settingsRelease reads the template at the release, and at the one the project comes from. A base that had no
// template is no prior.
func settingsRelease(w base.World, a settingsArgs) (template []byte, prior settingsFile, err error) {
	d, err := applyDistOf(w, Proj{}, a.dist)
	if err != nil {
		return nil, prior, err
	}
	template, present, err := d.Show(a.theirs, settingsTemplatePath)
	if err == nil && !present {
		err = fmt.Errorf("the release %s has no %s", base.ShownName(a.theirs), settingsTemplatePath)
	}
	if err == nil && a.base != "" {
		prior.Data, prior.Present, err = d.Show(a.base, settingsTemplatePath)
	}
	return template, prior, err
}

// settingsRead reads a file that may be absent. Only a name that is not there is absent: a link to nothing, a
// directory and a file that cannot be read are errors.
func settingsRead(w base.World, path string) (settingsFile, error) {
	if _, err := w.FS.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return settingsFile{}, nil
	}
	data, err := settingsNeed(w, path)
	return settingsFile{Data: data, Present: err == nil}, err
}

// settingsNeed reads a file that must be there.
func settingsNeed(w base.World, path string) ([]byte, error) {
	st, err := w.FS.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", base.ShownName(path), err)
	}
	if !st.IsRegular {
		return nil, fmt.Errorf("cannot read %s: it is not a plain file", base.ShownName(path))
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", base.ShownName(path), err)
	}
	return data, nil
}

// settingsOldest is the oldest settings file an install archived in this project.
func settingsOldest(w base.World) (settingsFile, error) {
	at := w.Root + "/" + settingsArchives
	names, err := w.FS.ReadDir(at)
	if errors.Is(err, fs.ErrNotExist) {
		return settingsFile{}, nil
	}
	if err != nil {
		return settingsFile{}, fmt.Errorf("cannot list %s: %w", base.ShownName(at), err)
	}
	for _, name := range names {
		if strings.HasPrefix(name, ".") {
			continue
		}
		dir := at + "/" + name
		st, err := w.FS.Stat(dir)
		if err != nil && !base.NothingThere(err) {
			return settingsFile{}, fmt.Errorf("cannot read %s: %w", base.ShownName(dir), err)
		}
		if err != nil || !st.IsDir {
			continue
		}
		if f, err := settingsRead(w, dir+"/"+settingsArchived); err != nil || f.Present {
			return f, err
		}
	}
	return settingsFile{}, nil
}

// settingsStill says whether the file still holds what the decision was made from.
func settingsStill(w base.World, path string, was settingsFile) error {
	now, err := settingsRead(w, path)
	if err == nil && (now.Present != was.Present || !bytes.Equal(now.Data, was.Data)) {
		err = fmt.Errorf("%s changed while this was at work, so it was left as it is. Run the same command again", base.ShownName(path))
	}
	return err
}

// settingsWrite puts the new bytes in the file's place and reads them back. was is what the new bytes were made from. The
// file keeps its mode; one that its owner may not write is left alone.
func settingsWrite(w base.World, path string, was settingsFile, data []byte) error {
	mode := uint32(0o644)
	if !was.Present {
		dir := "."
		if cut := strings.LastIndex(path, "/"); cut >= 0 {
			dir = path[:cut+1]
		}
		made, err := base.PhysicalNew(w.FS, w.Cwd, dir)
		if err == nil {
			err = w.FS.Mkdir(made, 0o755)
		}
		if err != nil {
			return fmt.Errorf("cannot make the directory of %s: %w", base.ShownName(path), err)
		}
	} else {
		st, err := w.FS.Stat(path)
		if err != nil {
			return err
		}
		if mode = st.Mode; mode&0o200 == 0 {
			return fmt.Errorf("%s is write-protected; it was left as it was", base.ShownName(path))
		}
	}
	if err := settingsStill(w, path, was); err != nil {
		return err
	}
	if err := w.FS.WriteFile(path, data, mode); err != nil {
		return fmt.Errorf("cannot write %s; it was left as it was: %w", base.ShownName(path), err)
	}
	if back, err := w.FS.ReadFile(path); err != nil || !bytes.Equal(back, data) {
		return fmt.Errorf("%s was written and does not read back as written", base.ShownName(path))
	}
	return nil
}

func settingsPrint(w base.World, lines []string) {
	fmt.Fprintln(w.Stdout, strings.Join(lines, "\n"))
}
