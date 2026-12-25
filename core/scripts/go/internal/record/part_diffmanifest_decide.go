package record

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

// PartDiffManifestName is the diff manifest's file name inside a shard directory.
const PartDiffManifestName = ".manifest"

// PartDiffRow is one part of a story diff: one line of the map.
type PartDiffRow struct {
	Ordinal string // zero-padded to the width of the part count
	Groups  string // the part's key: compared whole, never split
	Files   []string
}

// Line is the row as the map prints it, without a newline.
func (r PartDiffRow) Line() string {
	return strings.Join(append([]string{r.Ordinal, r.Groups}, r.Files...), "\t")
}

// PartDiffRowParse reads one map line. ok is false for a line with no ordinal, no key or no file.
func PartDiffRowParse(line string) (r PartDiffRow, ok bool) {
	f := strings.Split(line, "\t")
	if len(f) < 3 || f[0] == "" || strings.Trim(f[0], "0123456789") != "" || f[1] == "" {
		return r, false
	}
	return PartDiffRow{Ordinal: f[0], Groups: f[1], Files: f[2:]}, true
}

// PartDiffManifest is the record of one partition of a story diff: what the map was made from, and the map.
type PartDiffManifest struct {
	Worktree   string // physical path
	Base, Sha  string // full object names
	MinFiles   int
	MaxParts   int
	NarrowFrom string // the prior review file, relative to its own work tree; "" for a map that was not narrowed
	Parts      []PartDiffRow
}

// PartDiffManifestEncode is the manifest's bytes.
func PartDiffManifestEncode(m PartDiffManifest) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "worktree\t%s\nbase\t%s\nsha\t%s\nmin-files\t%d\nmax-parts\t%d\n",
		m.Worktree, m.Base, m.Sha, m.MinFiles, m.MaxParts)
	if m.NarrowFrom != "" {
		fmt.Fprintf(&b, "narrow-from\t%s\n", m.NarrowFrom)
	}
	for _, r := range m.Parts {
		fmt.Fprintf(&b, "part\t%s\n", r.Line())
	}
	return b.Bytes()
}

// PartDiffManifestText is a manifest as it was read, before anything is asked of it. A reader that needs only
// some of the fields asks for those with Field; one that needs them all calls Manifest.
type PartDiffManifestText struct {
	lines []string
}

// PartDiffManifestParse splits the manifest's bytes. It judges nothing.
func PartDiffManifestParse(data []byte) PartDiffManifestText {
	s := strings.TrimSuffix(string(data), "\n")
	if s == "" {
		return PartDiffManifestText{}
	}
	return PartDiffManifestText{lines: strings.Split(s, "\n")}
}

// Field is the value on the first line of that key, and how many lines carry the key. A reader takes the value
// only when the count is the one it wants.
func (t PartDiffManifestText) Field(key string) (value string, count int) {
	for _, l := range t.lines {
		k, v, _ := strings.Cut(l, "\t")
		if k != key {
			continue
		}
		if count++; count == 1 {
			value = v
		}
	}
	return value, count
}

// PartLines is every map line the manifest records, in order, byte for byte.
func (t PartDiffManifestText) PartLines() []string {
	var out []string
	for _, l := range t.lines {
		if k, v, tab := strings.Cut(l, "\t"); tab && k == "part" {
			out = append(out, v)
		}
	}
	return out
}

// Manifest is the whole record. The error names the first thing wrong with it.
func (t PartDiffManifestText) Manifest() (m PartDiffManifest, err error) {
	one := map[string]string{}
	for _, k := range []string{"worktree", "base", "sha", "min-files", "max-parts"} {
		v, n := t.Field(k)
		if n != 1 {
			return m, fmt.Errorf("carries %d '%s' line(s); want exactly 1", n, k)
		}
		one[k] = v
	}
	narrow, n := t.Field("narrow-from")
	if n > 1 {
		return m, fmt.Errorf("carries %d 'narrow-from' line(s); want at most 1", n)
	}
	if n == 1 && narrow == "" {
		return m, fmt.Errorf("carries an empty 'narrow-from' line")
	}
	for _, k := range []string{"base", "sha"} {
		if !PartDiffFullSha(one[k]) {
			return m, fmt.Errorf("%s '%s' is not a FULL object name (40 or 64)", k, one[k])
		}
	}
	m = PartDiffManifest{Worktree: one["worktree"], Base: one["base"], Sha: one["sha"], NarrowFrom: narrow}
	for _, f := range []struct {
		key string
		to  *int
	}{{"min-files", &m.MinFiles}, {"max-parts", &m.MaxParts}} {
		v := one[f.key]
		n, cerr := strconv.Atoi(v)
		if cerr != nil || strings.Trim(v, "0123456789") != "" {
			return PartDiffManifest{}, fmt.Errorf("%s '%s' is not a non-negative integer", f.key, v)
		}
		*f.to = n
	}
	for _, l := range t.PartLines() {
		r, ok := PartDiffRowParse(l)
		if !ok {
			return PartDiffManifest{}, fmt.Errorf("part line '%s' is not a map line", l)
		}
		m.Parts = append(m.Parts, r)
	}
	if len(m.Parts) == 0 {
		return PartDiffManifest{}, fmt.Errorf("lists no part")
	}
	return m, nil
}

// PartDiffFullSha says whether s is a full lowercase hex object name.
func PartDiffFullSha(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}

// PartDiffManifestAction is what a run that made a partition does about the manifest.
type PartDiffManifestAction int

const (
	PartDiffManifestWrites  PartDiffManifestAction = iota // none is there
	PartDiffManifestKeeps                                 // the one there has the same bytes
	PartDiffManifestRefuses                               // the one there records another partition
)

// PartDiffManifestDecide never answers with an overwrite.
func PartDiffManifestDecide(there bool, have, want []byte) PartDiffManifestAction {
	switch {
	case !there:
		return PartDiffManifestWrites
	case bytes.Equal(have, want):
		return PartDiffManifestKeeps
	}
	return PartDiffManifestRefuses
}
