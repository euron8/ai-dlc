package checks

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

const (
	// ConserveFloor is the number of destroyed lines at which the rule refuses.
	ConserveFloor = 40

	conserveShown     = 12  // destroyed lines a refusal quotes
	conserveShownWide = 110 // bytes of each
)

var conserveShaFieldRE = regexp.MustCompile(`"sha"[ \t\n\v\f\r]*:[ \t\n\v\f\r]*"([0-9a-f]{7,40})"`)

// conserveSet is a set of trimmed lines.
type conserveSet map[string]bool

// conserveLine is a line as the rule compares it: its bytes less the ASCII white space at both ends, so that a
// line indented again still counts as kept.
func conserveLine(l []byte) string { return string(bytes.Trim(l, base.SpacesC)) }

// conserveLines is the set of lines of at least min bytes.
func conserveLines(text []byte, min int64) conserveSet {
	set := conserveSet{}
	conserveEach(text, func(l []byte) {
		if s := conserveLine(l); int64(len(s)) >= min {
			set[s] = true
		}
	})
	return set
}

// conserveEach hands over each line; the last needs no line end.
func conserveEach(text []byte, f func(l []byte)) {
	for len(text) > 0 {
		l, rest, _ := bytes.Cut(text, []byte("\n"))
		f(l)
		text = rest
	}
}

// conserveMark adds to kept every line of keys that text holds, and counts the lines it read.
func conserveMark(keys, kept conserveSet, text []byte) (lines int) {
	conserveEach(text, func(l []byte) {
		lines++
		if s := conserveLine(l); keys[s] {
			kept[s] = true
		}
	})
	return lines
}

// conserveMinus is a less b.
func conserveMinus(a, b conserveSet) conserveSet {
	out := conserveSet{}
	for l := range a {
		if !b[l] {
			out[l] = true
		}
	}
	return out
}

// conserveRemoved takes the removed lines out of a diff of one file. The header goes by its place, up to the
// first hunk, because a removed line can look like one.
func conserveRemoved(diff []byte) []byte {
	var out []byte
	hunk := false
	conserveEach(diff, func(l []byte) {
		switch {
		case !hunk:
			hunk = bytes.HasPrefix(l, []byte("@@"))
		case len(l) > 0 && l[0] == '-':
			out = append(append(out, l[1:]...), '\n')
		}
	})
	return out
}

// conserveShas is every commit the gate metrics name, the newest first and each once, at its newest place. The
// lines are read as text: a line that is no whole row still gives the commit it names, and one that names several
// gives each, the last as the newest.
func conserveShas(metrics []byte) []string {
	var all []string
	conserveEach(metrics, func(l []byte) {
		for _, m := range conserveShaFieldRE.FindAllSubmatch(l, -1) {
			all = append(all, string(m[1]))
		}
	})
	var out []string
	seen := conserveSet{}
	for i := len(all) - 1; i >= 0; i-- {
		if !seen[all[i]] {
			seen[all[i]] = true
			out = append(out, all[i])
		}
	}
	return out
}

// conserveCommits reads git's answers to one question a line, "is this a commit": the commit's full name, or ""
// for no. ok is false when the answers are not one for each question.
func conserveCommits(out []byte, asked int) (commits []string, ok bool) {
	conserveEach(out, func(l []byte) {
		f := strings.Split(string(l), " ")
		if len(f) == 3 && f[1] == "commit" {
			commits = append(commits, f[0])
		} else {
			commits = append(commits, "")
		}
	})
	return commits, len(commits) == asked
}

// conserveBlob reads one entry of a tree listing. there is false for an empty listing; plain is false when the
// entry is no plain file.
func conserveBlob(listing []byte) (id string, there, plain bool) {
	if len(listing) == 0 {
		return "", false, false
	}
	head, _, _ := strings.Cut(string(listing), "\t")
	f := strings.Split(head, " ")
	if len(f) != 3 || f[1] != "blob" || !strings.HasPrefix(f[0], "100") {
		return "", true, false
	}
	return f[2], true, true
}

// conserveCorpus is the markdown files among git's tracked names.
func conserveCorpus(listing []byte) []string {
	var out []string
	for _, n := range strings.Split(string(listing), "\x00") {
		if strings.HasSuffix(n, ".md") {
			out = append(out, n)
		}
	}
	return out
}

// conserveQuote is the first of the destroyed lines, in order, as a refusal shows them.
func conserveQuote(gone conserveSet) string {
	lines := make([]string, 0, len(gone))
	for l := range gone {
		lines = append(lines, l)
	}
	sort.Strings(lines)
	var b strings.Builder
	for i, l := range lines {
		if i == conserveShown {
			fmt.Fprintf(&b, "        ... and %d more.\n", len(lines)-conserveShown)
			break
		}
		if len(l) > conserveShownWide {
			l = l[:conserveShownWide]
		}
		b.WriteString("        " + strings.ToValidUTF8(l, "?") + "\n")
	}
	return b.String()
}
