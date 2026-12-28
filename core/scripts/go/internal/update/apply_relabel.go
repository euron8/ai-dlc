package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// applyRelabelRun reports the headings that need a label, or with write puts the labels in. Every file is read and
// its new text made before the first is written. fix is the command that writes them. Exit 0: there are none, or all
// are written. Exit 1: they are owed. A heading that only a hand can label is a row of the verb and no exit 1.
// Exit 2: a heading is not where it was read, or a file could not be read or written; each one written has its row.
func applyRelabelRun(w base.World, edits []applyRelabelEdit, write bool, fix string) base.Result {
	rows, err := applyRelabelWrite(w, edits, write, fix)
	for _, r := range rows {
		line, lerr := ApplyRowLine(r)
		if lerr != nil {
			return base.Refuse(w, "%s: a row about %s cannot be printed: %v", ApplyRelabelVerb, base.ShownName(r.Subject), lerr)
		}
		if _, perr := fmt.Fprintln(w.Stdout, line); perr != nil {
			return base.Refuse(w, "%s: the answer could not be printed: %v", ApplyRelabelVerb, perr)
		}
	}
	if err != nil {
		return base.Refuse(w, "%s: %v", ApplyRelabelVerb, err)
	}
	if len(edits) == 0 {
		if _, perr := fmt.Fprintf(w.Stdout, "%s: no extension heading has a number of core's without its label\n", ApplyRelabelVerb); perr != nil {
			return base.Refuse(w, "%s: the answer could not be printed: %v", ApplyRelabelVerb, perr)
		}
	}
	if len(edits) > 0 && !write {
		return base.Result{Exit: 1}
	}
	return base.Result{}
}

// applyRelabelWrite does the work. The rows are valid beside an error: they are the headings already written.
func applyRelabelWrite(w base.World, edits []applyRelabelEdit, write bool, fix string) ([]ApplyRow, error) {
	files, err := applyRelabelRead(w, edits, write)
	if err != nil {
		return nil, err
	}
	var rows []ApplyRow
	for _, f := range files {
		kind, detail := ApplyWorklist, "core has this number too. Run `"+fix+"`. The heading becomes: "
		if write {
			if err := applyAdoptPut(w, applyRelabelAt(w, f.entry), []byte(f.was), []byte(f.now)); err != nil {
				return rows, fmt.Errorf("%s is not written: %w", base.ShownName(f.entry), err)
			}
			kind, detail = ApplyResolved, "the heading is now: "
		}
		for _, e := range f.edits {
			rows = append(rows, ApplyRow{Kind: kind, Code: "relabel", Subject: fmt.Sprintf("%s:%d", base.ShownName(f.entry), e.Line),
				Detail: detail + base.ShownName(e.New)})
		}
	}
	return rows, nil
}

type applyRelabelFile struct {
	entry, was, now string
	edits           []applyRelabelEdit
}

// applyRelabelRead makes every new text and writes nothing. With write it also asks of each file whether it may be written.
func applyRelabelRead(w base.World, edits []applyRelabelEdit, write bool) (files []applyRelabelFile, err error) {
	for _, e := range edits {
		i := slices.IndexFunc(files, func(f applyRelabelFile) bool { return f.entry == e.Entry })
		if i < 0 {
			i, files = len(files), append(files, applyRelabelFile{entry: e.Entry})
		}
		files[i].edits = append(files[i].edits, e)
	}
	for i := range files {
		f := &files[i]
		data, err := []byte(nil), errors.New("it has no name")
		if f.entry != "" {
			data, err = w.FS.ReadFile(applyRelabelAt(w, f.entry))
		}
		if err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", base.ShownName(f.entry), err)
		}
		f.was = string(data)
		if f.now, err = applyRelabelText(f.was, f.edits); err != nil {
			return nil, fmt.Errorf("%s: %w. Nothing is written", base.ShownName(f.entry), err)
		}
		if !write {
			continue
		}
		if _, _, err := applyAdoptLook(w, applyRelabelAt(w, f.entry), data); err != nil {
			return nil, fmt.Errorf("%s cannot be written: %w. Nothing is written", base.ShownName(f.entry), err)
		}
	}
	return files, nil
}

func applyRelabelAt(w base.World, name string) string {
	return strings.TrimRight(w.Root, "/") + "/" + name
}

// applyRelabelOwn takes the new heading from each hit in an entry that is a link: a label is never written through one.
func applyRelabelOwn(p Proj, hits []ClassifyHit) ([]ClassifyHit, error) {
	out := slices.Clone(hits)
	for i, h := range out {
		info, _, err := p.Lstat(h.Entry)
		if err != nil {
			return nil, fmt.Errorf("%s cannot be looked at: %w", base.ShownName(h.Entry), err)
		}
		if info.IsLink {
			out[i].Relabelled = ""
		}
	}
	return out, nil
}
