package update

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// applyOverride is an override file taken apart. Head and Body joined are the file's bytes.
type applyOverride struct {
	Head    []byte // the frontmatter, both fences included
	Body    []byte
	Shadows string
	BaseSHA string
	Reason  []string // the reason's lines, their indent taken off
}

// applyOverrideParse reads an override. Its frontmatter opens on the first line and is closed.
func applyOverrideParse(text []byte) (applyOverride, error) {
	if err := applyTextFault(text); err != nil {
		return applyOverride{}, err
	}
	lines := sectLines(text)
	if len(lines) == 0 || string(lines[0]) != "---\n" {
		return applyOverride{}, errors.New("its first line does not open a frontmatter")
	}
	var o applyOverride
	at := len(lines[0])
	inReason, seen := false, map[string]bool{}
	for _, l := range lines[1:] {
		at += len(l)
		line := strings.TrimSuffix(string(l), "\n")
		if line == "---" {
			o.Head, o.Body = text[:at], text[at:]
			if o.BaseSHA == "" {
				return o, errors.New("it has no `base_sha:`")
			}
			return o, nil
		}
		if key, value, ok := applyFrontKey(line); ok {
			if seen[key] && (key == "shadows" || key == "base_sha" || key == "reason") {
				return applyOverride{}, errors.New("its frontmatter states `" + key + ":` twice")
			}
			seen[key], inReason = true, key == "reason"
			switch key {
			case "shadows":
				// The shell reads one as it stands, as an escape, or as an escape twice, by the part of its work.
				if strings.Contains(value, `\`) {
					return applyOverride{}, errors.New("its `shadows:` holds a backslash, and no file or heading of core needs one: write the name without it (a heading is found by its letters and digits)")
				}
				o.Shadows = value
			case "base_sha":
				o.BaseSHA = value
			case "reason":
				if value != "" && !applyBlockMark(value) {
					o.Reason = append(o.Reason, value)
				}
			}
		} else if inReason {
			o.Reason = append(o.Reason, strings.TrimLeft(line, " \t"))
		}
	}
	return applyOverride{}, errors.New("its frontmatter is not closed")
}

// applyFrontKey reads a line that opens a key at the line's start. Any such line ends the value before it.
func applyFrontKey(line string) (key, value string, ok bool) {
	key, value, ok = strings.Cut(line, ":")
	if !ok || key == "" || base.IsDigitC(key[0]) {
		return "", "", false
	}
	for i := 0; i < len(key); i++ {
		if c := key[i]; c != '_' && !base.IsDigitC(c) && (c|0x20 < 'a' || c|0x20 > 'z') {
			return "", "", false
		}
	}
	return key, base.TrimSpaceC(value), true
}

// applyBlockMark says whether a value only announces a block of lines under it.
func applyBlockMark(v string) bool {
	return (v[0] == '|' || v[0] == '>') && strings.Trim(v[1:], "0123456789+-") == ""
}

// applyShadow is the one core file an override shadows and the headings it replaces there. Files holds every
// file named when there are several: such an entry can be neither compared nor merged.
type applyShadow struct {
	File    string
	Anchors []string
	Files   []string
}

// applyShadowOf reads the value as readopt-override.sh does, which is not as checks.LayerShadowParts does: a file name
// loses its spaces and keeps a tab, the entry's file is the first part's, even an empty one, and a heading is what follows
// the last "#" of its part. Stricter than the shell: every file named counts, and so does a "#" with nothing after it.
func applyShadowOf(value string) applyShadow {
	var s applyShadow
	file := ""
	for i, part := range strings.Split(value, ",") {
		if i > 0 && strings.Trim(part, " \t") == "" {
			continue
		}
		if named, _, _ := strings.Cut(part, "#"); strings.Trim(named, " \t") != "" {
			file = strings.ReplaceAll(named, " ", "")
		}
		if !slices.Contains(s.Files, file) {
			s.Files = append(s.Files, file)
		}
		if at := strings.LastIndexByte(part, '#'); at >= 0 {
			if a := strings.Trim(part[at+1:], " "); !slices.Contains(s.Anchors, a) {
				s.Anchors = append(s.Anchors, a)
			}
		}
	}
	if len(s.Files) == 1 {
		s.File = s.Files[0]
	}
	return s
}

// applyShadowCore is the distribution path of a shadowed file.
func applyShadowCore(file string) string {
	if strings.HasPrefix(file, "team-roles/") {
		return "core/" + file
	}
	return "core/skills/ai-dlc/" + file
}

// applyShown is text less its comments, for no session obeys a comment. A mark inside a code span that closes on
// its line opens none, and inside a comment of several lines a backtick is nothing.
func applyShown(text []byte) []string {
	var out []string
	in := false
	for _, l := range sectLines(text) {
		line, kept := strings.TrimSuffix(string(l), "\n"), ""
		for {
			if in {
				_, after, ok := strings.Cut(line, "-->")
				if !ok {
					line = ""
					break
				}
				line, in = after, false
				continue
			}
			c := strings.Index(line, "<!--")
			if c < 0 {
				break
			}
			if q := strings.IndexByte(line, '`'); q >= 0 && q < c {
				e := strings.IndexByte(line[q+1:], '`')
				if e < 0 {
					break
				}
				kept, line = kept+line[:q+e+2], line[q+e+2:]
				continue
			}
			kept += line[:c]
			_, after, ok := strings.Cut(line[c+4:], "-->")
			if !ok {
				line, in = "", true
				break
			}
			kept, line = kept+" ", after
		}
		out = append(out, strings.TrimFunc(kept+line, base.IsSpaceEither))
	}
	return out
}

func applySqueeze(s string) string {
	for strings.Contains(s, "  ") {
		s = strings.ReplaceAll(s, "  ", " ")
	}
	return s
}

// applyFlat is the shown text as one line, so words that were only wrapped at another column still match.
func applyFlat(shown []string) string { return applySqueeze(strings.Join(shown, " ")) }

// applyFloor is the length up to which a line is too common to say where it came from.
const applyFloor = 24

// applySection is one core section at one ref, ready to be compared.
type applySection struct {
	shown []string
	flat  string
}

func applySectionOf(section []byte) applySection {
	shown := applyShown(section)
	return applySection{shown, applyFlat(shown)}
}

func (s applySection) long() []string {
	var out []string
	for _, l := range s.shown {
		if len(l) > applyFloor {
			out = append(out, l)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// carrier says whether body holds, whole, a run of the section's lines that holds the words of line.
func (s applySection) carrier(line, body string) bool {
	var run []string
	for _, l := range s.shown {
		if l != "" {
			run = append(run, applySqueeze(l))
		}
	}
	for i := range run {
		win := run[i]
		for j := i + 1; ; j++ {
			if strings.Contains(win, line) {
				if strings.Contains(body, win) {
					return true
				}
				break
			}
			if j == len(run) {
				break
			}
			win += " " + run[j]
		}
	}
	return false
}

// applyChanged is the long lines of from[at] that the sections of to no longer say. A line whose words stand in
// a longer run at to is still said only when the body holds that run: upstream wraps text anew, and it also
// turns a rule round by adding a word. The line's own section decides while it holds the words, the other
// shadowed ones after it.
func applyChanged(from, to []applySection, at int, body string) []string {
	var out []string
	still := to[at].long()
	for _, l := range from[at].long() {
		if slices.Contains(still, l) {
			continue
		}
		words := applySqueeze(l)
		said := false
		if strings.Contains(to[at].flat, words) {
			said = to[at].carrier(words, body)
		} else {
			for i, s := range to {
				if i != at && strings.Contains(s.flat, words) && s.carrier(words, body) {
					said = true
					break
				}
			}
		}
		if !said {
			out = append(out, l)
		}
	}
	return out
}

// applyDrift compares an override's body with its sections at base and theirs, given in the same order. stale
// is what the body still says and theirs dropped; unadopted is what theirs added and the body lacks. A text
// that is not whole UTF-8 is an error, for its words cannot be compared.
func applyDrift(body []byte, atBase, atTheirs [][]byte) (stale, unadopted []string, err error) {
	for _, text := range slices.Concat([][]byte{body}, atBase, atTheirs) {
		if err := applyTextFault(text); err != nil {
			return nil, nil, err
		}
	}
	flat := applyFlat(applyShown(body))
	from, to := make([]applySection, len(atBase)), make([]applySection, len(atTheirs))
	for i := range atBase {
		from[i], to[i] = applySectionOf(atBase[i]), applySectionOf(atTheirs[i])
	}
	for i := range from {
		for _, l := range applyChanged(from, to, i, flat) {
			if strings.Contains(flat, applySqueeze(l)) {
				stale = append(stale, l)
			}
		}
		for _, l := range applyChanged(to, from, i, flat) {
			if !strings.Contains(flat, applySqueeze(l)) {
				unadopted = append(unadopted, l)
			}
		}
	}
	return stale, unadopted, nil
}

// applyConflictLines is the numbers of the lines a merge left its marks on, counted from 1.
func applyConflictLines(text []byte) []int {
	var out []int
	for i, l := range sectLines(text) {
		for _, m := range []string{"<<<<<<<", "=======", ">>>>>>>"} {
			if bytes.HasPrefix(l, []byte(m)) {
				out = append(out, i+1)
			}
		}
	}
	return out
}

// applyStamped is the override with its base moved to sha and, when note is not empty, the note as the last
// line of the reason. Every other byte stays.
func applyStamped(text []byte, sha, note string) ([]byte, error) {
	o, err := applyOverrideParse(text)
	if err != nil {
		return nil, err
	}
	if strings.ContainsAny(note, "\n\r\x00") {
		return nil, errors.New("a note is one line")
	}
	var out bytes.Buffer
	moved, noted, inReason := false, note == "", false
	add := func() {
		if inReason && !noted {
			out.WriteString("  " + note + "\n")
			noted = true
		}
	}
	for i, l := range sectLines(o.Head) {
		line := strings.TrimSuffix(string(l), "\n")
		key, _, isKey := applyFrontKey(line)
		if isKey || i > 0 && line == "---" {
			add()
			inReason = key == "reason"
		}
		if key == "base_sha" {
			out.WriteString("base_sha: " + sha + "\n")
			moved = true
			continue
		}
		out.Write(l)
	}
	switch {
	case !moved:
		return nil, errors.New("it has no `base_sha:` to move")
	case !noted:
		return nil, errors.New("it has no `reason:` to hold the note")
	}
	out.Write(o.Body)
	return out.Bytes(), nil
}

func applyTextFault(text []byte) error {
	switch {
	case bytes.IndexByte(text, 0) >= 0:
		return errors.New("it holds a NUL byte")
	case !utf8.Valid(text):
		return errors.New("it holds bytes that are not UTF-8")
	}
	return nil
}
