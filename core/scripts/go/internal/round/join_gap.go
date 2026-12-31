package round

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// joinGapWhere is the text a GAPFILL: line ends with, for its edit's cite: where the edit landed, or that the
// place is unresolved; "" for no cite. A relative cite is looked up under the project root, then under
// stateParent, the directory the state directory lies in ("" for the root). A section copy an assembly removed is
// found through the split's manifest, as the lines of the document it was cut from. Nothing here refuses.
func joinGapWhere(w base.World, stateParent, cite string) string {
	if cite == "" {
		return ""
	}
	// Each file name, and each piece cut from one, is quoted by itself when it would end the line.
	shown := base.ShownName(cite)
	file, nr, ok := joinGapCite(cite)
	if !ok {
		return " -- location unresolved (" + shown + ", no line)"
	}
	if stateParent == "" {
		stateParent = w.Root
	}
	places := []string{file}
	if !strings.HasPrefix(file, "/") {
		places = []string{w.Root + "/" + file, stateParent + "/" + file}
	}
	unread := func(at string) string {
		return " -- location unresolved (" + shown + ", " + base.ShownName(at) + " cannot be read)"
	}
	path := ""
	for _, p := range places {
		is, err := joinIsFile(w, p)
		if err != nil {
			return unread(p)
		}
		if is {
			path = p
			break
		}
	}
	line, numbered := joinGapNumber(nr)
	lo, hi, where := 1, joinGapEnd, shown
	if path == "" {
		var row record.PartSectionRow
		var span bool
		var bad string
		if path, row, span, bad = joinGapCopy(w, places); bad != "" {
			return unread(bad)
		} else if span {
			line += row.First - 1
			lo, hi, nr = row.First, row.Last, strconv.Itoa(line)
			where = base.ShownName(path) + ":" + nr + " (span of " + shown + ", lines may have moved)"
		}
	}
	if path == "" {
		return " -- location unresolved (" + shown + ")"
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return unread(path)
	}
	heading, token, found := joinGapSection(data, line, lo, hi)
	if !numbered || !found {
		return " -- location unresolved (" + shown + ", line " + base.ShownName(nr) + " is outside the file)"
	}
	return joinGapLands(where, heading, token)
}

// joinGapCopy finds a section copy by its part number in the manifest beside it: the copy itself under the
// name the manifest gives it, or (span) the document and the part's lines in it. path is "" when neither is there.
// unread is the file that could not be read, and then nothing else is said.
func joinGapCopy(w base.World, places []string) (path string, row record.PartSectionRow, span bool, unread string) {
	for _, p := range places {
		dir, part, ok := joinGapOrdinal(p)
		if !ok {
			return "", row, false, ""
		}
		manifest := dir + "/.manifest"
		is, err := joinIsFile(w, manifest)
		if err != nil {
			return "", row, false, manifest
		}
		if !is {
			continue
		}
		data, err := w.FS.ReadFile(manifest)
		if err != nil {
			return "", row, false, manifest
		}
		m, err := record.PartSectionManifestParse(data)
		if err != nil {
			return "", row, false, manifest
		}
		for _, r := range m.Parts() {
			if n, ok := joinGapNumber(r.Ordinal); !ok || n != part {
				continue
			}
			c := dir + "/" + r.Ordinal + ".md"
			if is, err := joinIsFile(w, c); err != nil {
				return "", r, false, c
			} else if is {
				return c, r, false, ""
			}
			if m.Document == "" {
				return "", r, false, ""
			}
			if is, err := joinIsFile(w, m.Document); err != nil {
				return "", r, false, m.Document
			} else if is {
				return m.Document, r, true, ""
			}
			return "", r, false, ""
		}
		return "", row, false, ""
	}
	return "", row, false, ""
}
