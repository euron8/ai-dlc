package update

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// The enforcement map is written by the self-update; the anchors it is joined with are in the gate file, which
// the self-update does not write. A map that names an anchor the project does not have yet fails the project's
// own checks, so the two must arrive together.

const (
	selfupAnchorOpen  = "<!-- CHECK_LOADED: "
	selfupAnchorClose = " -->"
)

// selfupAnchors: the check ids a gate file anchors, each once, sorted. An anchor opens its line; its id runs to
// the first blank. A file with no anchor, or with bytes that are no text, is an error: an empty set would agree
// with anything.
func selfupAnchors(text []byte) ([]string, error) {
	if strings.IndexByte(string(text), 0) >= 0 || !utf8.Valid(text) {
		return nil, fmt.Errorf("it is no plain text")
	}
	seen := map[string]bool{}
	var out []string
	for _, l := range strings.Split(string(text), "\n") {
		rest, ok := strings.CutPrefix(l, selfupAnchorOpen)
		if !ok {
			continue
		}
		id, after, ok := strings.Cut(rest, " ")
		if !ok || id == "" || !strings.HasPrefix(" "+after, selfupAnchorClose) || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("it holds no CHECK_LOADED anchor")
	}
	sort.Strings(out)
	return out, nil
}

// selfupAnchorsLacking: the ids of theirs that ours does not have, in theirs' order.
func selfupAnchorsLacking(theirs, ours []string) []string {
	have := map[string]bool{}
	for _, id := range ours {
		have[id] = true
	}
	var out []string
	for _, id := range theirs {
		if !have[id] {
			out = append(out, id)
		}
	}
	return out
}
