package update

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// applyMarker is the content of the marker a pull holds from its first write until its stamp.
type applyMarker struct {
	Base, Theirs string // refs, as the pull was given them
	Classify     applyMarkerSet
	Template     applyMarkerSet
	Filled       applyMarkerSet // of the merges, the files that hold values filled in at setup
	Open         []applyMarkerOpen
}

// applyMarkerOpen is something the finish waits for. The shell's readers pick their lines by name and pass these over.
type applyMarkerOpen struct {
	Word string
	Path string // from the project's root; of a deletion alone
}

// applyMarkerState says what a marker knows of one kind of owed merge.
type applyMarkerState int

const (
	// applyMarkerUnrecorded: the marker has no count line. An older engine wrote it, so nothing is known of
	// these merges; it is not the same as a count of 0.
	applyMarkerUnrecorded applyMarkerState = iota
	// applyMarkerRefused: the scan did not complete, so which files owe a merge was never decided. Only the
	// template record has this state.
	applyMarkerRefused
	// applyMarkerRecorded: Files is every file that was handed back.
	applyMarkerRecorded
)

// applyMarkerSet is one of the marker's records.
type applyMarkerSet struct {
	State applyMarkerState
	Files []applyMarkerFile
}

// applyMarkerFile is a file handed back for a merge, as it was before the pull wrote anything.
type applyMarkerFile struct {
	Blob string // its blob id; "-" when it could not be read
	Mode string // "644" or "755"; "" when the line holds none
	Path string // from the project's root
}

const (
	applyMarkerBase     = "base: "
	applyMarkerTheirs   = "theirs: "
	applyMarkerClassify = "classify"
	applyMarkerTemplate = "template"
	applyMarkerFilled   = "filled"
	applyMarkerNoScan   = "refused"

	applyMarkerOpens  = "open: "
	applyOpenApply    = "apply"       // the apply has not reached its end
	applyOpenDerive   = "derivations" // what the pull broke was not measured
	applyOpenDeletion = "deletion"    // a file the release dropped was left in place
)

// applyMarkerFiles is the record of a run that found one of the same pull already there: a file the earlier
// run recorded keeps its line, whatever the file holds now. The order is that of the paths' bytes.
func applyMarkerFiles(kept, found []applyMarkerFile) []applyMarkerFile {
	var out []applyMarkerFile
	seen := map[string]bool{}
	for _, f := range append(append([]applyMarkerFile{}, kept...), found...) {
		if !seen[f.Path] {
			seen[f.Path] = true
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// applyMarkerPrint is the marker's bytes, the files in the order given. One that applyMarkerParse would not
// read back is an error.
func applyMarkerPrint(m applyMarker) ([]byte, error) {
	var b strings.Builder
	b.WriteString(applyMarkerBase + m.Base + "\n" + applyMarkerTheirs + m.Theirs + "\n")
	for _, s := range []struct {
		word string
		set  applyMarkerSet
	}{{applyMarkerClassify, m.Classify}, {applyMarkerTemplate, m.Template}, {applyMarkerFilled, m.Filled}} {
		if s.set.State != applyMarkerRecorded && len(s.set.Files) > 0 {
			return nil, fmt.Errorf("files stand in a `%s:` record that is not made", s.word)
		}
		switch s.set.State {
		case applyMarkerRefused:
			b.WriteString(s.word + "-hashes: " + applyMarkerNoScan + "\n")
		case applyMarkerRecorded:
			b.WriteString(s.word + "-hashes: " + strconv.Itoa(len(s.set.Files)) + "\n")
			for _, f := range s.set.Files {
				b.WriteString(s.word + ": " + f.Blob)
				if f.Mode != "" {
					b.WriteString(" " + f.Mode)
				}
				b.WriteString("\t" + f.Path + "\n")
			}
		}
	}
	for _, o := range m.Open {
		b.WriteString(applyMarkerOpens + o.Word)
		if o.Path != "" {
			b.WriteString("\t" + o.Path)
		}
		b.WriteString("\n")
	}
	out := []byte(b.String())
	if _, err := applyMarkerParse(out); err != nil {
		return nil, err
	}
	return out, nil
}

// applyMarkerParse reads the marker's bytes. Every line must be one the engine writes, in the engine's order.
func applyMarkerParse(data []byte) (applyMarker, error) {
	var m applyMarker
	if len(data) == 0 {
		return m, errors.New("it is empty")
	}
	if !bytes.HasSuffix(data, []byte("\n")) {
		return m, errors.New("its last line has no line end, so it may be cut short")
	}
	r := applyMarkerLines{lines: strings.Split(string(data[:len(data)-1]), "\n")}
	var err error
	if m.Base, err = r.ref(applyMarkerBase); err != nil {
		return applyMarker{}, err
	}
	if m.Theirs, err = r.ref(applyMarkerTheirs); err != nil {
		return applyMarker{}, err
	}
	if m.Classify, err = r.set(applyMarkerClassify); err != nil {
		return applyMarker{}, err
	}
	if m.Template, err = r.set(applyMarkerTemplate); err != nil {
		return applyMarker{}, err
	}
	if m.Filled, err = r.set(applyMarkerFilled); err != nil {
		return applyMarker{}, err
	}
	for {
		l, ok := r.next(applyMarkerOpens)
		if !ok {
			break
		}
		o, err := applyMarkerOpenRow(l)
		if err != nil {
			return applyMarker{}, fmt.Errorf("line %d: %w", r.at, err)
		}
		if slices.Contains(m.Open, o) {
			return applyMarker{}, fmt.Errorf("line %d says a second time: %q", r.at, l)
		}
		m.Open = append(m.Open, o)
	}
	if r.at < len(r.lines) {
		return applyMarker{}, fmt.Errorf("line %d is not one the engine writes there: %q", r.at+1, r.lines[r.at])
	}
	return m, nil
}

type applyMarkerLines struct {
	lines []string
	at    int
}

// next takes the line when it opens with label and gives what follows.
func (r *applyMarkerLines) next(label string) (rest string, ok bool) {
	if r.at < len(r.lines) {
		if rest, ok = strings.CutPrefix(r.lines[r.at], label); ok {
			r.at++
		}
	}
	return rest, ok
}

func (r *applyMarkerLines) ref(label string) (string, error) {
	v, ok := r.next(label)
	if !ok {
		return "", fmt.Errorf("line %d is not its `%s` line", r.at+1, strings.TrimSuffix(label, " "))
	}
	first, _ := utf8.DecodeRuneInString(v)
	last, _ := utf8.DecodeLastRuneInString(v)
	if v == "" || applyControl(v) || !utf8.ValidString(v) || base.IsSpaceEither(first) || base.IsSpaceEither(last) {
		return "", fmt.Errorf("line %d names no ref: %q", r.at, v)
	}
	return v, nil
}

func (r *applyMarkerLines) set(word string) (applyMarkerSet, error) {
	label := word + "-hashes:"
	v, ok := r.next(label + " ")
	if !ok {
		return applyMarkerSet{}, nil
	}
	if v == applyMarkerNoScan && word == applyMarkerTemplate {
		return applyMarkerSet{State: applyMarkerRefused}, nil
	}
	want, err := strconv.Atoi(v)
	if err != nil || want < 0 || strconv.Itoa(want) != v {
		return applyMarkerSet{}, fmt.Errorf("line %d holds no count: %q", r.at, label+" "+v)
	}
	s := applyMarkerSet{State: applyMarkerRecorded}
	seen := map[string]bool{}
	for {
		l, ok := r.next(word + ": ")
		if !ok {
			break
		}
		f, err := applyMarkerRow(l)
		if err != nil {
			return applyMarkerSet{}, fmt.Errorf("line %d: %w", r.at, err)
		}
		if seen[f.Path] {
			return applyMarkerSet{}, fmt.Errorf("line %d names %s a second time", r.at, base.ShownName(f.Path))
		}
		seen[f.Path] = true
		s.Files = append(s.Files, f)
	}
	switch got := len(s.Files); {
	case got < want:
		return applyMarkerSet{}, fmt.Errorf("its `%s` line states %d and the number of `%s:` lines after it is %d: put back what is missing or, where a line was taken out on purpose, write %d in place of %d",
			label, want, word, got, got, want)
	case got > want:
		return applyMarkerSet{}, fmt.Errorf("its `%s` line states %d and the number of `%s:` lines after it is %d, more than the engine wrote",
			label, want, word, got)
	}
	return s, nil
}

func applyMarkerOpenRow(l string) (applyMarkerOpen, error) {
	word, path, named := strings.Cut(l, "\t")
	o := applyMarkerOpen{word, path}
	switch {
	case (word == applyOpenApply || word == applyOpenDerive) && !named:
		return o, nil
	case word == applyOpenDeletion && named:
		return o, applyPathFault(path)
	}
	return o, fmt.Errorf("not something a pull leaves open: %q", l)
}

func applyMarkerRow(l string) (applyMarkerFile, error) {
	head, path, ok := strings.Cut(l, "\t")
	if !ok {
		return applyMarkerFile{}, fmt.Errorf("no tab before a path: %q", l)
	}
	f := applyMarkerFile{Path: path}
	var moded bool
	f.Blob, f.Mode, moded = strings.Cut(head, " ")
	if moded && f.Mode != "644" && f.Mode != "755" {
		return applyMarkerFile{}, fmt.Errorf("a mode that is not 644 or 755: %q", f.Mode)
	}
	if f.Blob != "-" && !(len(f.Blob) == 40 || len(f.Blob) == 64) || f.Blob != "-" && !applyHex(f.Blob) {
		return applyMarkerFile{}, fmt.Errorf("neither a blob id nor `-`: %q", f.Blob)
	}
	return f, applyPathFault(path)
}

// applyPathFault says why a path is not a plain name below the project's root, spelled one way only.
func applyPathFault(p string) error {
	if applyControl(p) {
		return fmt.Errorf("a control character in the path %q", p)
	}
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return fmt.Errorf("not a path below the project's root, written plainly: %q", p)
		}
	}
	return nil
}

func applyControl(s string) bool {
	for i := 0; i < len(s); i++ {
		if base.IsCntrlC(s[i]) {
			return true
		}
	}
	return false
}

// applyHex: s is lower-case hex digits alone.
func applyHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if !(base.IsDigitC(s[i]) || s[i] >= 'a' && s[i] <= 'f') {
			return false
		}
	}
	return s != ""
}
