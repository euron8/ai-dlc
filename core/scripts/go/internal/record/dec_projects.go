package record

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// ProjectAbove is the nearest directory, from dir upward, that holds the project's output directory; "" for none.
// isDir says whether a path is a directory, and its error ends the walk.
func ProjectAbove(dir string, isDir func(path string) (bool, error)) (string, error) {
	for {
		is, err := isDir(strings.TrimSuffix(dir, "/") + "/" + OutputName)
		if err != nil {
			return "", err
		}
		if is {
			return dir, nil
		}
		i := strings.LastIndexByte(dir, '/')
		if i <= 0 {
			return "", nil
		}
		dir = dir[:i]
	}
}

// DecQuotingProjects are the projects, the World's own left out, that escalation files stand in: for each file the
// nearest project above its path as it is spelled and the nearest above the path with no link in it. Their histories
// only mark which lines of a message are quoted. An error is a project that cannot be looked for.
func DecQuotingProjects(w base.World, files []string) ([]string, error) {
	isDir := func(path string) (bool, error) {
		st, err := w.FS.Stat(path)
		switch {
		case err == nil:
			return st.IsDir, nil
		case base.NothingThere(err):
			return false, nil
		}
		return false, err
	}
	var out []string
	for _, file := range files {
		if file == "" {
			continue
		}
		cannot := func(err error) error {
			return fmt.Errorf("the project of %s cannot be found: %w", base.ShownName(file), err)
		}
		spelled := file
		if !strings.HasPrefix(spelled, "/") {
			spelled = w.Cwd + "/" + spelled
		}
		paths := []string{spelled}
		physical, err := base.PhysicalPath(w.FS, w.Cwd, file)
		switch {
		case err == nil:
			paths = append(paths, physical)
		case !base.NothingThere(err):
			return nil, cannot(err)
		}
		for _, p := range paths {
			home, err := ProjectAbove(p[:max(strings.LastIndexByte(p, '/'), 0)], isDir)
			if err != nil {
				return nil, cannot(err)
			}
			if home == "" || slices.Contains(out, home) {
				continue
			}
			if same, err := w.FS.SameFile(home, w.Root); err == nil && same {
				continue
			}
			out = append(out, home)
		}
	}
	return out, nil
}
