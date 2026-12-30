package record

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// sprintClosingFile is where a project declares the statuses beside `done` that close a story, from the root of
// the tree that is checked. Core ships none.
const sprintClosingFile = ".claude/skills/ai-dlc/extensions/closing-statuses.json"

const sprintClosingKey = "closing_statuses"

// sprintClosingUnder is where the file that defines a closing status lies: a step, or a text of the project's layer.
const sprintClosingUnder = ".claude/skills/ai-dlc/"

// sprintOpenStatuses are the words core itself writes or reads as the status of a story that is not closed. A
// project cannot declare one as closing. TestOpenStatusesAreTheTreesOwn holds the list to core's text and programs.
var sprintOpenStatuses = []string{"blocked", "deferred", "draft", "in-progress", "in_progress", "ready-for-dev", "review", "skipped"}

// sprintClosing is one declared closing status and the file that defines it, a path from the root of the tree.
type sprintClosing struct {
	Status, By string
}

// sprintClosingStatusRE is a status that a story file's header and a view's entry both give back whole.
var sprintClosingStatusRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// sprintClosingOf reads the declaration: one object whose one key holds an object of status to defining file. A
// repeated key, another key, a second value after the object and a value that is no text are each an error.
func sprintClosingOf(data []byte) ([]sprintClosing, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("it is not UTF-8 text")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	open := func(what string) error {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("it is not valid JSON: %v", err)
		}
		if tok != json.Delim('{') {
			return fmt.Errorf("%s is not an object", what)
		}
		return nil
	}
	if err := open("it"); err != nil {
		return nil, err
	}
	var out []sprintClosing
	found := false
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("it is not valid JSON: %v", err)
		}
		if key != sprintClosingKey {
			return nil, fmt.Errorf("it holds the key %q, and only %q is read", key, sprintClosingKey)
		}
		if found {
			return nil, fmt.Errorf("it holds %q twice", sprintClosingKey)
		}
		found = true
		if err := open(fmt.Sprintf("the value of %q", sprintClosingKey)); err != nil {
			return nil, err
		}
		for dec.More() {
			status, err := dec.Token()
			if err != nil {
				return nil, fmt.Errorf("it is not valid JSON: %v", err)
			}
			by, err := dec.Token()
			if err != nil {
				return nil, fmt.Errorf("it is not valid JSON: %v", err)
			}
			file, ok := by.(string)
			if !ok {
				return nil, fmt.Errorf("the status %q names no file: its value is not text", status)
			}
			one := sprintClosing{Status: status.(string), By: file}
			if err := sprintClosingFault(out, one); err != nil {
				return nil, err
			}
			out = append(out, one)
		}
		if _, err := dec.Token(); err != nil {
			return nil, fmt.Errorf("it is not valid JSON: %v", err)
		}
	}
	if _, err := dec.Token(); err != nil {
		return nil, fmt.Errorf("it is not valid JSON: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("something follows its object")
	}
	if !found {
		return nil, fmt.Errorf("it holds no %q", sprintClosingKey)
	}
	return out, nil
}

// sprintClosingFault judges one declared status beside those before it.
func sprintClosingFault(before []sprintClosing, one sprintClosing) error {
	switch {
	case !sprintClosingStatusRE.MatchString(one.Status):
		return fmt.Errorf("%q is no status: letters, digits, `-` and `_`, the first a letter or a digit", one.Status)
	case base.EqualFoldASCII(one.Status, "done"):
		return fmt.Errorf("`%s` is core's own closing status and is not declared", one.Status)
	case slices.ContainsFunc(sprintOpenStatuses, func(s string) bool { return sprintClosingSame(s, one.Status) }):
		return fmt.Errorf("`%s` is a status core gives a story that is not closed, so it cannot be declared as closing", one.Status)
	case slices.ContainsFunc(before, func(b sprintClosing) bool { return b.Status == one.Status }):
		return fmt.Errorf("it declares `%s` twice", one.Status)
	case !PlainSteps(one.By) || strings.ContainsFunc(one.By, protectedNoText):
		return fmt.Errorf("the file %q that defines `%s` is not a path from the project root", one.By, one.Status)
	case !strings.HasPrefix(one.By, sprintClosingUnder) || !strings.HasSuffix(one.By, ".md"):
		return fmt.Errorf("the file %q that defines `%s` is no step or extension file: a .md file under %s", one.By, one.Status, sprintClosingUnder)
	}
	return nil
}

// sprintClosingSame says whether two statuses are one word but for letter case and the choice of `-` or `_`.
func sprintClosingSame(a, b string) bool {
	return base.EqualFoldASCII(strings.ReplaceAll(a, "_", "-"), strings.ReplaceAll(b, "_", "-"))
}

// sprintClosingNamed says whether a text holds the status as a word of its own. A character outside ASCII beside it
// makes it part of another word. Bytes that are no UTF-8 text, or that hold a NUL, name nothing.
func sprintClosingNamed(text, status string) bool {
	if !utf8.ValidString(text) || strings.IndexByte(text, 0) >= 0 {
		return false
	}
	part := func(c byte) bool { return base.IsAlnumC(c) || c == '-' || c == '_' || c >= utf8.RuneSelf }
	for at := 0; ; {
		i := strings.Index(text[at:], status)
		if i < 0 {
			return false
		}
		i += at
		end := i + len(status)
		if (i == 0 || !part(text[i-1])) && (end == len(text) || !part(text[end])) {
			return true
		}
		at = i + 1
	}
}

// sprintClosingBy is the file that defines a declared status.
func sprintClosingBy(list []sprintClosing, status string) (by string, ok bool) {
	for _, c := range list {
		if c.Status == status {
			return c.By, true
		}
	}
	return "", false
}

// sprintClosingWants is what --require-done accepts, for a refusal.
func sprintClosingWants(list []sprintClosing) string {
	if len(list) == 0 {
		return "`done`"
	}
	parts := make([]string, len(list))
	for i, c := range list {
		parts[i] = fmt.Sprintf("`%s` (defined in %s)", c.Status, c.By)
	}
	return "`done` or a closing status that " + sprintClosingFile + " declares: " + strings.Join(parts, ", ")
}
