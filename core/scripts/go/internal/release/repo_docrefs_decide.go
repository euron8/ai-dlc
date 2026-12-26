package release

import (
	"errors"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

const (
	repoSchemasDir = "core/schemas"
)

// repoShips says whether install names a document, by its path from the root, on a line that is no comment.
func repoShips(install, doc string) bool {
	for _, l := range repoLines(install) {
		if strings.HasPrefix(base.TrimLeftSpaceC(l), "#") {
			continue
		}
		for _, after := range strings.Split(l, doc)[1:] {
			if after == "" || !base.IsAlnumC(after[0]) && !strings.Contains("._-/", after[:1]) {
				return true
			}
		}
	}
	return false
}

// repoDeadDocs finds each citation, in a file under core/, of a document of this repository that install does
// not ship. A consumer has no such file. A path that names no document here is the consumer's own.
func repoDeadDocs(docs []string, install string, core []repoFile) (out []base.Finding, err error) {
	if len(docs) == 0 || len(core) == 0 {
		return nil, errors.New("DEAD-DOC-REF: no document or no file under core/ was read")
	}
	var dead []string
	for _, d := range docs {
		if !repoShips(install, d) {
			dead = append(dead, d)
		}
	}
	for _, f := range core {
		for i, l := range repoLines(f.Text) {
			for _, d := range dead {
				if strings.Contains(l, d) {
					out = append(out, repoFind("DEAD-DOC-REF", f.Path, i+1, "cites %s, which %s does not ship: no consumer has it", base.ShownName(d), repoInstall))
				}
			}
		}
	}
	return out, nil
}

// repoDeadSchemas finds each citation of a core schema, in a markdown file under core/, that does not name the
// directory the schema is in: .claude/schemas/ for a consumer, core/schemas/ here.
func repoDeadSchemas(core []repoFile) (out []base.Finding, err error) {
	var schemas []string
	md := 0
	for _, f := range core {
		if n, ok := strings.CutPrefix(f.Path, repoSchemasDir+"/"); ok && strings.HasSuffix(n, ".json") {
			schemas = append(schemas, n)
		}
		if strings.HasSuffix(f.Path, repoMD) {
			md++
		}
	}
	if len(schemas) == 0 || md == 0 {
		return nil, errors.New("DEAD-SCHEMA-REF: no schema or no markdown file under core/ was read")
	}
	const dir = "schemas/"
	for _, f := range core {
		if !strings.HasSuffix(f.Path, repoMD) {
			continue
		}
		for i, l := range repoLines(f.Text) {
			parts := strings.Split(l, dir)
			for k, after := range parts[1:] {
				before := parts[k]
				placed := strings.HasSuffix(before, ".claude/") || strings.HasSuffix(before, "core/") ||
					before != "" && base.IsLowerC(before[len(before)-1])
				for _, s := range schemas {
					if !placed && strings.HasPrefix(after, s) {
						out = append(out, repoFind("DEAD-SCHEMA-REF", f.Path, i+1, "cites %s with no directory a consumer has: write %s", base.ShownName(dir+s), base.ShownName(".claude/"+dir+s)))
					}
				}
			}
		}
	}
	return out, nil
}

// repoCorePaths finds each line of the prose a consumer reads that cites a directory under core/. Install puts
// those directories elsewhere. The core manifest is about this repository's own layout and is not judged.
func repoCorePaths(core []repoFile) (out []base.Finding, err error) {
	var dirs []string
	read := map[string]int{}
	for _, f := range core {
		if p := strings.SplitN(f.Path, "/", 3); len(p) == 3 && !slices.Contains(dirs, "core/"+p[1]+"/") {
			dirs = append(dirs, "core/"+p[1]+"/")
		}
	}
	for _, f := range core {
		root := ""
		for _, r := range []string{repoSkillDir, repoRolesDir} {
			if strings.HasPrefix(f.Path, r+"/") && strings.HasSuffix(f.Path, repoMD) {
				root = r
			}
		}
		if root == "" || f.Path == repoManifestFile {
			continue
		}
		read[root]++
		for i, l := range repoLines(f.Text) {
			if d := slices.IndexFunc(dirs, func(d string) bool { return strings.Contains(l, d) }); d >= 0 {
				out = append(out, repoFind("I16", f.Path, i+1, "cites %s, which no consumer has: cite the path install puts it at", base.ShownName(dirs[d])))
			}
		}
	}
	if read[repoSkillDir] == 0 || read[repoRolesDir] == 0 {
		err = errors.New("I16: no prose was read under " + repoSkillDir + " or under " + repoRolesDir)
	}
	return out, err
}
