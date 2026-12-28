package jointest

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A project's commit hook may run a secret scanner, and one that reads a line we ship as a key refuses the commit of
// an install or an update. What follows is one rule of one such scanner: the pattern, the entropy limit and the
// exemption of generic-api-key as gitleaks 8.30.1 ships them, held against the bytes as they are written. It is not what
// that scanner finds: its other rules, its other exemptions, a project's own settings, and text that it decodes first
// (base64, percent signs, \u escapes) are not read here.

// keyShape is a word that means a key, an operator (a comma is one) and a value of 10 characters or more (12 different
// ones, by the limit below) that ends at a quote, a space, a semicolon, a line end or one written as \n or \r. The
// rule's pattern starts with up to 50 more characters before the word; they never decide whether there is a match, and
// are left out.
var keyShape = regexp.MustCompile(`(?i)(?:access|auth|(?-i:[Aa]pi|API)|credential|creds|key|passw(?:or)?d|secret|token)` +
	`(?:[ \t\w.-]{0,20})[\s'"]{0,3}(?:=|>|:{1,3}=|\|\||:|=>|\?=|,)[\x60'"\s=]{0,5}` +
	`([\w.=-]{10,150}|[a-z0-9][a-z0-9+/]{11,}={0,3})(?:[\x60'"\s;]|\\[nr]|$)`)

// keyShapeEntropy is the rule's limit, in bits for each character: a value at it or below is let off.
const keyShapeEntropy = 3.5

// keyShapePlain is the rule's exemption of a value with no digit and no sign but these.
var keyShapePlain = regexp.MustCompile(`^[a-zA-Z_.-]+$`)

// keyShapeWords are the words of the rule's long list that let off a value holding one. The rest of the list is left
// out, so this check refuses more than the rule does. Without these three words it named three places, each ordinary
// code, and with them none:
//   - "git_": the names of git's own variables, in internal/release/backlog_receipt.go;
//   - "cros": mergeAdvSetCross, in internal/round/merge_adv_set_decide.go;
//   - "last": LAST_VERDICT, set on the line after a name that ends in KEY, in validate-adversarial-convergence.sh.
//
// A new place that the rule's own list lets off is reworded, or its word is added here with the place.
var keyShapeWords = []string{"git_", "cros", "last"}

func keyShapeBits(s string) float64 {
	n := map[rune]int{}
	for _, r := range s {
		n[r]++
	}
	bits := 0.0
	for _, c := range n {
		p := float64(c) / float64(len(s))
		bits -= p * math.Log2(p)
	}
	return bits
}

// keyShapesIn returns the line of each value in text that the rule reads as a key.
func keyShapesIn(text string) (lines []int) {
next:
	for _, m := range keyShape.FindAllStringSubmatchIndex(text, -1) {
		value := text[m[2]:m[3]]
		if keyShapeBits(value) <= keyShapeEntropy || keyShapePlain.MatchString(value) {
			continue
		}
		for _, w := range keyShapeWords {
			if strings.Contains(strings.ToLower(value), w) {
				continue next
			}
		}
		lines = append(lines, 1+strings.Count(text[:m[2]], "\n"))
	}
	return lines
}

// keyShapesUnder reads every file of a project but git's own, and returns the places and how many files it read.
func keyShapesUnder(t *testing.T, proj string) (places []string, read int) {
	t.Helper()
	err := filepath.WalkDir(proj, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		read++
		for _, n := range keyShapesIn(string(b)) {
			places = append(places, fmt.Sprintf("%s:%d", strings.TrimPrefix(p, proj+"/"), n))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("reading %s: %v", proj, err)
	}
	return places, read
}

// TestKeyShape holds each shape beside its nearest neighbour that passes. The word is put in by the test, so that this
// file holds none of the shapes.
func TestKeyShape(t *testing.T) {
	const word = "tok" + "en"
	for _, c := range []struct {
		name, text string
		want       string
	}{
		{"a file name after a comma", "a\n{x: " + word + `, "prd-adversarial-p1.md": 1}`, "[2]"},
		{"the same after a brace", "a\n{x: " + word + `}, "prd-adversarial-p1.md": 1}`, "[]"},
		{"a sum that a quote ends", "\n\nput(" + word + `Rel, ApplyDecisionHead+"\n")`, "[3]"},
		{"the same sum with spaces", "\n\nput(" + word + `Rel, ApplyDecisionHead + "\n")`, "[]"},
		{"a value on the next line", word + "=\npass4-verification\n", "[2]"},
		{"words of a comment", "# " + word + " in the name: `...-pass4-verification`", "[1]"},
		{"letters only", "# " + word + " in the name: `...-pass-verification`", "[]"},
		{"eleven characters, all different", word + ": a1b2c3d4e5f;", "[]"},
		{"twelve, all different", word + ": a1b2c3d4e5fg;", "[1]"},
		{"few different characters", word + ": a1a1a1a1a1a1;", "[]"},
		{"a word that lets off", word + `: "GIT_CONFIG_VALUE_0"`, "[]"},
		{"the second of two", word + ": a1a1a1a1a1a1;\n" + word + ": a1b2c3d4e5fg;", "[2]"},
	} {
		if got := fmt.Sprint(keyShapesIn(c.text)); got != c.want {
			t.Errorf("%s: lines %s, want %s", c.name, got, c.want)
		}
	}
	for _, w := range []string{"access", "auth", "Api", "API", "credential", "creds", "key", "passwd", "password", "secret", word} {
		if got := fmt.Sprint(keyShapesIn(w + ": a1b2c3d4e5fg;")); got != "[1]" {
			t.Errorf("the word %s: lines %s, want [1]", w, got)
		}
	}
}
