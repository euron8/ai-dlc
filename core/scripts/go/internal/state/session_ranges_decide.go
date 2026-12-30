package state

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

var (
	sessionValueRE     = regexp.MustCompile(`^([A-Za-z0-9._-]+\.md)#([A-Za-z0-9._-]+)$`)
	sessionResumeRE    = regexp.MustCompile(`^## Resume[ \t\n\v\f\r]*$`)
	sessionRowRE       = regexp.MustCompile("^\\|[ \t\n\v\f\r]*`([^`]+)`[ \t\n\v\f\r]*\\|")
	sessionHigherRE    = regexp.MustCompile(`^##?[ \t\n\v\f\r]`)
	sessionFenceRE     = regexp.MustCompile("^[ \t\n\v\f\r]*(```|~~~)")
	sessionFenceOpenRE = regexp.MustCompile("^[ \t\n\v\f\r]*(`{3,}|~{3,})(.*)$")
)

// sessionValue splits the snapshot's sub_step value into the step file it names and the row in it.
func sessionValue(value string) (file, row string, ok bool) {
	m := sessionValueRE.FindStringSubmatch(value)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// SessionResumeRanges is the lines of a step file that a lead resuming at value has to read, as the line
// "1-<b1> <a2>-<b2>": the head of the file through its Resume section, and the one section the value names.
// It is empty when the value names no single section, and then the whole file is to be read. With headings,
// every third-level heading outside a fence follows as "<line>: <heading>". value is <file>.md#<row>; the
// caller has checked that stepFile is the file it names. An error is a value of another shape, or a step
// file that is not text.
func SessionResumeRanges(value string, stepFile []byte, headings bool) (string, error) {
	_, row, ok := sessionValue(value)
	if !ok {
		return "", fmt.Errorf("'%s' is not <file>.md#<value>", value)
	}
	text := string(stepFile)
	if strings.IndexByte(text, 0) >= 0 {
		return "", errors.New("the step file holds a NUL byte, so it is not text")
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	// A fence is read two ways: every fence line turns it on or off, as the shell read it, and by the kind
	// and length of the mark that opened it. Where the two give different ranges none is printed, since a
	// heading read out of a fence would end the section too early.
	fenced, strict := sessionFences(lines), sessionFencesStrict(lines)
	out := sessionRanges(lines, fenced, row)
	if out != sessionRanges(lines, strict, row) {
		out = ""
	}
	if headings {
		for i, l := range lines {
			if !fenced[i] && strings.HasPrefix(l, "### ") {
				out += fmt.Sprintf("%d: %s\n", i+1, l)
			}
		}
	}
	return out, nil
}

func sessionFences(lines []string) []bool {
	in := make([]bool, len(lines))
	open := false
	for i, l := range lines {
		if sessionFenceRE.MatchString(l) {
			open, in[i] = !open, true
		} else {
			in[i] = open
		}
	}
	return in
}

func sessionFencesStrict(lines []string) []bool {
	in := make([]bool, len(lines))
	mark := ""
	for i, l := range lines {
		m := sessionFenceOpenRE.FindStringSubmatch(l)
		switch {
		case mark == "" && m != nil:
			mark, in[i] = m[1], true
		case mark != "":
			in[i] = true
			if m != nil && m[1][0] == mark[0] && len(m[1]) >= len(mark) && base.TrimSpaceC(m[2]) == "" {
				mark = ""
			}
		}
	}
	return in
}

// sessionRanges is the ranges line, or "". Lines are numbered from 0 here and from 1 in the answer.
func sessionRanges(lines []string, fenced []bool, row string) string {
	at := -1
	for i, l := range lines {
		if !fenced[i] && sessionResumeRE.MatchString(l) {
			at = i
			break
		}
	}
	if at < 0 {
		return ""
	}
	headEnd := len(lines) - 1
	for i := at + 1; i < len(lines); i++ {
		if !fenced[i] && strings.HasPrefix(lines[i], "## ") {
			headEnd = i - 1
			break
		}
	}
	rows := map[string]bool{}
	for i := at + 1; i <= headEnd; i++ {
		if m := sessionRowRE.FindStringSubmatch(lines[i]); m != nil && !fenced[i] {
			rows[m[1]] = true
		}
	}
	if !rows[row] {
		return ""
	}
	// title is the word after a third-level heading's marks.
	title := func(i int) (string, bool) {
		if fenced[i] || !strings.HasPrefix(lines[i], "### ") {
			return "", false
		}
		if f := base.FieldsAwk(lines[i]); len(f) > 1 {
			return f[1], true
		}
		return "", true
	}
	start, count := 0, 0
	for i := range lines {
		if t, is := title(i); is && t == row+"." {
			start = i
			count++
		}
	}
	if count != 1 || start <= headEnd {
		return ""
	}
	end := len(lines) - 1
	for i := start + 1; i < len(lines); i++ {
		if fenced[i] {
			continue
		}
		t, is := title(i)
		if sessionHigherRE.MatchString(lines[i]) || is && strings.HasSuffix(t, ".") && rows[strings.TrimSuffix(t, ".")] {
			end = i - 1
			break
		}
	}
	return fmt.Sprintf("1-%d %d-%d\n", headEnd+1, start+1, end+1)
}
