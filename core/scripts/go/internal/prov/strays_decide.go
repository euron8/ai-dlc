package prov

import (
	"bytes"
	"fmt"
	"path"
	"strings"
)

// A home is written one of two ways: "<dir>/**", every file under a directory, or an exact file path.
const homeTree = "/**"

// normHome puts a home pattern in the one spelling paths from the root are compared with: no "./", no
// doubled slash, no "..". A pattern that comes out absolute, above the root or as the whole tree is an
// error, and so is any other use of "*": a home that silently matches nothing, or everything, would make
// the scan unable to fire.
func normHome(pattern string) (string, error) {
	body, suffix := pattern, ""
	if strings.HasSuffix(pattern, homeTree) {
		body, suffix = strings.TrimSuffix(pattern, homeTree), homeTree
	}
	if strings.Contains(body, "*") {
		return "", fmt.Errorf("unsupported home pattern %q: use '<dir>/**' or an exact file path", pattern)
	}
	n := path.Clean(body)
	if strings.HasPrefix(n, "/") || n == ".." || strings.HasPrefix(n, "../") || n == "." {
		return "", fmt.Errorf("home pattern %q comes to %q, which is not a path inside the project root", pattern, n)
	}
	return n + suffix, nil
}

// normHomes normalises every pattern, or returns the first error.
func normHomes(patterns []string) ([]string, error) {
	out := make([]string, 0, len(patterns))
	for _, p := range patterns {
		n, err := normHome(p)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// inHome reports whether a path from the root is inside one of the normalised homes.
func inHome(rel string, homes []string) bool {
	for _, h := range homes {
		if dir, tree := strings.CutSuffix(h, homeTree); tree {
			if strings.HasPrefix(rel, dir+"/") {
				return true
			}
		} else if rel == h {
			return true
		}
	}
	return false
}

// wholeTop is the names of the root's own directories that are homes whole: "<one name>/**". The walk does
// not enter them. A directory of the same name deeper in the tree is not one of them.
func wholeTop(homes []string) map[string]bool {
	out := map[string]bool{}
	for _, h := range homes {
		if dir, tree := strings.CutSuffix(h, homeTree); tree && !strings.Contains(dir, "/") {
			out[dir] = true
		}
	}
	return out
}

// binaryWindow is how much of a file is looked at to call it binary.
const binaryWindow = 32 * 1024

// isBinary reports whether a file's first bytes hold a NUL: such a file is not text and is not scanned.
func isBinary(data []byte) bool {
	if len(data) > binaryWindow {
		data = data[:binaryWindow]
	}
	return bytes.IndexByte(data, 0) >= 0
}

// strayIn looks for a party-mode block in one file's text. Lines between a generated region's opening and
// closing line are the rendered taught example and are cut first. What is left is read the loose way
// (LooseBlocks): a line that holds the marker opens a block, a line that holds the closing word closes it,
// and a block never closed runs to the end. The first "skill:" line inside a block whose value, less a
// trailing comment, is a party-mode skill is the answer.
func strayIn(s Schema, text string) (skill string, line int, hit bool) {
	genOpen := "BEGIN GENERATED: " + s.RegionSlug + "/"
	genClose := "END GENERATED: " + s.RegionSlug
	end := closeWord(s)
	cut, in := false, false
	for i, l := range lines(text) {
		switch {
		case strings.Contains(l, genOpen):
			cut = true
			continue
		case strings.Contains(l, genClose):
			cut = false
			continue
		case cut:
			continue
		}
		switch {
		case strings.Contains(l, s.Marker):
			in = true
		case strings.Contains(l, end):
			in = false
		case in:
			rest, ok := strings.CutPrefix(trim(l), "skill:")
			if !ok {
				continue
			}
			if v := trim(cutComment(rest, false)); contains(s.Stray.Skills, v) {
				return v, i + 1, true
			}
		}
	}
	return "", 0, false
}
