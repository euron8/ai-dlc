package base

import "fmt"

// VersionVerb prints the installed version.
const VersionVerb = "version"

// versionFile is where each layout keeps its version, from the root.
func versionFile(l Layout) string {
	if l == Distribution {
		return "VERSION"
	}
	return ".claude/.ai-dlc-version"
}

// ReadVersion returns the version of the tree the World stands in.
func ReadVersion(w World) (string, error) {
	p := w.Root + "/" + versionFile(w.Layout)
	b, err := w.FS.ReadFile(p)
	if err != nil {
		return "", err
	}
	v, ok := versionFrom(w.Layout, string(b))
	if !ok {
		return "", fmt.Errorf("%s holds no version", ShownName(p))
	}
	return v, nil
}

// Version is the verb: one line, the version; exit 2 when the file that carries it is missing or holds none.
func Version(w World, args []string) Result {
	if len(args) != 0 {
		return Usage(w, VersionVerb)
	}
	v, err := ReadVersion(w)
	if err != nil {
		return Refuse(w, "version: %v", err)
	}
	fmt.Fprintln(w.Stdout, v)
	return Result{}
}

func init() {
	Register(Verb{Name: VersionVerb, Usage: "", Run: Version})
}
