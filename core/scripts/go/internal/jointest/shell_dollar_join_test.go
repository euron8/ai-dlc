package jointest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/gate"
)

// The shell's $'...' is written so that a command naming a file is one line that bash reads back to the same
// name. These two tests hold who writes the form and what the exported writers of it answer.

// dollarQuoteFiles is every non-test file of the module that holds the string literal "$'".
//
// The narrowing: a whole string literal whose value is the two characters, in quotes or raw. The bare two
// characters anywhere in a file were not used: over this list's tree they match 23 non-test files, of which 3
// hold the literal, 1 of those a writer of the form, so most matches are not writers.
//
// The false positives, three readers that escape nothing:
//   - internal/record/brief_lines_decide.go: BriefEngine reads a brief's engine line, and takes it only where base.ShellWord
//     would write that very text.
//   - internal/hooks/frame_shell_decide.go: a parser of a shell word. It tests for the form, and writes back an
//     input word's own opening where the form does not close.
//   - internal/update/report_text_decide.go: reportWordLen measures a word nextQuote has already written.
//
// The limit: the scan does not see the form built by concatenation ("$" + "'"), nor one that opens a longer
// literal ("$'%s'"). A writer that cites base.ShellControlWord holds no literal, so the scan does not see it, by
// design. No encoder written either of the first two ways was found, but that search is weaker than the scan, so the
// narrowing is checked against the known encoders and is not proved to find every one that could be written.
var dollarQuoteFiles = []string{
	"internal/base/command_decide.go",
	"internal/hooks/frame_shell_decide.go",
	"internal/record/brief_lines_decide.go",
	"internal/update/report_text_decide.go",
}

// A file that begins to write the form, or a listed one that no longer holds it, fails; so does a scan that
// finds no file.
func TestDollarQuoteWritersAreListed(t *testing.T) {
	root := moduleRoot(t)
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		holds := false
		ast.Inspect(f, func(n ast.Node) bool {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if v, err := strconv.Unquote(lit.Value); err == nil && v == "$'" {
					holds = true
				}
			}
			return !holds
		})
		if holds {
			found = append(found, filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator))))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) == 0 {
		t.Fatal("the scan found no file that holds the literal: it has not looked")
	}
	for _, f := range found {
		if !slices.Contains(dollarQuoteFiles, f) {
			t.Errorf("%s holds the literal \"$'\" and is not listed: cite base.ShellControlWord, or list it and hold its answer", f)
		}
	}
	for _, f := range dollarQuoteFiles {
		if !slices.Contains(found, f) {
			t.Errorf("%s is listed and does not hold the literal", f)
		}
	}
}

// Every exported writer of a shell word keeps it on one line, and bash reads it back to the same bytes. The
// writers need not spell a word the same way where one does not take the dollar quotes. gate.ShellWord and
// checks.MutateQuote are here because each chooses by its own guard when to take them. state.lookQuoted is not
// exported and is held by state/look_out_decide_test.go. The test starts bash because only bash says what a word
// reads as; /bin/bash is named so that it is the system's. It runs a command string, where history expansion is off,
// so the word that holds a single quote and a ! is also held by its bytes: no backslash-quote.
func TestDollarQuoteWritersReadBack(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	const historyWord = "a'b!zz\n1"
	writers := []struct {
		name  string
		quote func(string) string
	}{
		{"base.ShellWord", base.ShellWord},
		{"base.ShellControlWord", base.ShellControlWord},
		{"checks.MutateQuote", checks.MutateQuote},
		{"gate.ShellWord", gate.ShellWord},
	}
	for _, writer := range writers {
		for _, name := range []string{"a\nb", "a\u2028b", "a\u0085b", "\xff", "a'\\\nb", "a\n1", historyWord} {
			word := writer.quote(name)
			if name == historyWord && strings.Contains(word, `\'`) {
				t.Errorf("%s(%q): the word %q holds a backslash-quote", writer.name, name, word)
			}
			if base.ShownName(word) != word {
				t.Errorf("%s(%q): the word %q does not stand on one line", writer.name, name, word)
			}
			out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/bash", "-c", `printf '%s\0' ` + word}})
			if got := string(out.Stdout); out.Err != nil || out.Exit != 0 || got != name+"\x00" {
				t.Errorf("%s(%q): bash is given %q by %q (exit %d, %v, %s)", writer.name, name, got, word, out.Exit, out.Err, out.Stderr)
			}
		}
	}
}
