package release

import (
	"strings"

	"ai-dlc/internal/base"
)

// repoDocRefs judges what core/ cites: documents, schemas, and this repository's own directories.
func repoDocRefs(w base.World) base.Result {
	t := newRepoTree(w)
	var a repoAnswer
	paths, err := t.under("core")
	a.add(nil, err)
	var core []repoFile
	for _, p := range paths {
		// The Go module is this repository's own program; what its source says is for who builds it.
		if strings.HasPrefix(p, "core/scripts/go/") {
			core = append(core, repoFile{Path: p})
			continue
		}
		if strings.HasSuffix(p, repoMD) {
			s, err := t.text(p)
			a.add(nil, err)
			if err == nil {
				core = append(core, repoFile{Path: p, Text: s})
			}
			continue
		}
		// Any other file may hold any bytes. A cited path is ASCII, so it is found among them all the same.
		b, err := t.data(p)
		a.add(nil, err)
		if err == nil {
			core = append(core, repoFile{Path: p, Text: string(b)})
		}
	}
	all, err := t.under("docs")
	a.add(nil, err)
	var docs []string
	for _, p := range all {
		if strings.HasSuffix(p, repoMD) {
			docs = append(docs, p)
		}
	}
	if install, err := t.text(repoInstall); err != nil {
		a.add(nil, err)
	} else {
		a.add(repoDeadDocs(docs, install, core))
	}
	a.add(repoDeadSchemas(core))
	a.add(repoCorePaths(core))
	return a.result(w, RepoVerbDocRefs)
}
