package state

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
)

// SyncTaughtSchemaVerb renders, or with --check compares, every example of the two taught schemas that an
// agent-read file shows, and reports every such example that was not rendered.
const SyncTaughtSchemaVerb = "sync taught-schema"

func init() {
	base.Register(base.Verb{Name: SyncTaughtSchemaVerb, Usage: "[--check]", Run: SyncTaughtSchema})
}

// syncTaughtWalk lists every .md file under a directory, as paths. A link to a directory is not entered.
// Anything that cannot be listed or asked about is an error.
func syncTaughtWalk(w base.World, dir string, out *[]string) error {
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("%s: %v", dir, err)
	}
	for _, n := range names {
		p := dir + "/" + n
		st, err := w.FS.Lstat(p)
		if err != nil {
			return fmt.Errorf("%s: %v", p, err)
		}
		if st.IsDir {
			if err := syncTaughtWalk(w, p, out); err != nil {
				return err
			}
			continue
		}
		if st.IsLink {
			to, err := w.FS.Stat(p)
			if err == nil && to.IsDir {
				continue
			}
		}
		if strings.HasSuffix(n, ".md") {
			*out = append(*out, p)
		}
	}
	return nil
}

// syncTaughtOne is one agent-read file.
type syncTaughtOne struct {
	path, rel string
	text      string
	mode      uint32
	regions   syncTaughtFile
}

// SyncTaughtSchema is the verb.
func SyncTaughtSchema(w base.World, args []string) base.Result {
	check := false
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "--check":
		check = true
	default:
		return base.Usage(w, SyncTaughtSchemaVerb)
	}
	refuse := func(format string, a ...any) base.Result {
		return base.Refuse(w, "%s: %s", SyncTaughtSchemaVerb, base.ShownName(fmt.Sprintf(format, a...)))
	}

	schema, err := prov.LoadSchema(w)
	if err != nil {
		return refuse("%v", err)
	}
	if !strings.HasPrefix(schema.Path, w.Root+"/") {
		return refuse("the schema found is %s, outside the project root %s: nothing under this root is rendered from another tree's schema", schema.Path, w.Root)
	}
	schemas := path.Dir(schema.Path)
	top := path.Dir(schemas)
	data, err := w.FS.ReadFile(schema.Path)
	if err != nil {
		return refuse("%s: %v", schema.Path, err)
	}
	p, err := syncTaughtProvOf(data)
	if err != nil {
		return refuse("%s: %v", schema.Path, err)
	}
	if p.Open != schema.Open || p.Close != schema.Close || p.Marker != schema.Marker || p.Slug != schema.RegionSlug {
		return refuse("%s: read twice, and the two readings differ", schema.Path)
	}

	var dirs []string
	for _, d := range []string{top + "/skills", top + "/team-roles"} {
		st, err := w.FS.Stat(d)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return refuse("%s: %v", d, err)
		}
		if err == nil && st.IsDir {
			dirs = append(dirs, d)
		}
	}
	if len(dirs) == 0 {
		fmt.Fprintf(w.Stderr, "%s: no agent-read directories under %s; nothing to render\n", SyncTaughtSchemaVerb, base.ShownName(top))
		return base.Result{Status: "SKIP", Reason: "empty"}
	}

	verdictPath := schemas + "/" + syncTaughtVerdictFile
	if is, err := syncRegular(w, verdictPath); err != nil || !is {
		return refuse("%s is not there beside %s: the two taught schemas ship as a set", syncTaughtVerdictFile, prov.SchemaFile)
	}
	vdata, err := w.FS.ReadFile(verdictPath)
	if err != nil {
		return refuse("%s: %v", verdictPath, err)
	}
	marker, example, err := syncTaughtVerdictOf(vdata)
	if err != nil {
		return refuse("%s: %v", verdictPath, err)
	}
	kinds := syncTaughtKinds(p, prov.SchemaFile, marker, example)

	var files []string
	for _, d := range dirs {
		if err := syncTaughtWalk(w, d, &files); err != nil {
			return refuse("%v", err)
		}
	}
	sort.Strings(files)

	// Every file is read and judged before one is written.
	var ones []syncTaughtOne
	broken := false
	for _, f := range files {
		rel := strings.TrimPrefix(f, w.Root+"/")
		st, err := w.FS.Stat(f)
		if err != nil {
			return refuse("%s: %v", rel, err)
		}
		if !st.IsRegular {
			return refuse("%s is not a plain file", rel)
		}
		raw, err := w.FS.ReadFile(f)
		if err != nil {
			return refuse("%s: %v", rel, err)
		}
		text, err := syncTaughtNormal(raw)
		if err != nil {
			return refuse("%s: %v", rel, err)
		}
		one := syncTaughtOne{path: f, rel: rel, text: text, mode: st.Mode & 0o777, regions: syncTaughtRegions(text, kinds)}
		broken = broken || len(one.regions.Broken) > 0
		ones = append(ones, one)
	}

	var findings []base.Finding
	add := func(rel string, notes []syncTaughtNote) {
		for _, n := range notes {
			findings = append(findings, base.Finding{Rule: n.Rule, Path: rel, Line: n.Line, Text: n.Text})
		}
	}
	rendered, written := 0, 0
	for _, one := range ones {
		rendered += one.regions.Rendered
		if len(one.regions.Broken) > 0 {
			add(one.rel, one.regions.Broken)
			continue
		}
		text := one.text
		switch {
		case check:
			add(one.rel, one.regions.Stale)
		case broken:
			// A region that cannot be rendered anywhere: no file is rewritten in this run.
			add(one.rel, one.regions.Stale)
		case len(one.regions.Stale) > 0:
			mode := one.mode
			if mode == 0 {
				mode = 0o644
			}
			// The file the system opens under the name: a file that is a link is written where it leads.
			to, err := base.PhysicalPath(w.FS, w.Cwd, one.path)
			if err == nil {
				err = w.FS.WriteFile(to, []byte(one.regions.Next), mode)
			}
			if err != nil {
				return refuse("cannot write %s: %v", one.rel, err)
			}
			written++
			text = one.regions.Next
		}
		add(one.rel, syncTaughtHand(text, kinds))
	}

	if len(findings) > 0 {
		if !check {
			fmt.Fprintf(w.Stderr, "%s: %d file(s) updated; what is reported is not repaired by rendering\n", SyncTaughtSchemaVerb, written)
		}
		return base.Result{Exit: 1, Findings: findings}
	}
	if check {
		fmt.Fprintf(w.Stdout, "%s: %d taught example(s), all rendered from their schemas; 0 hand-written\n", SyncTaughtSchemaVerb, rendered)
	} else {
		fmt.Fprintf(w.Stdout, "%s: %d example(s) rendered from the taught schemas; %d file(s) updated\n", SyncTaughtSchemaVerb, rendered, written)
	}
	return base.Result{}
}
