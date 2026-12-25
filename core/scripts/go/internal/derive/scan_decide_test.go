package derive

import (
	"reflect"
	"strings"
	"testing"
)

// Each refusal class fires on its own shape and stays quiet on the nearest shape bash leaves literal.
func TestScanCommand(t *testing.T) {
	bs := `\`
	for _, c := range []struct {
		name, cmd string
		class     int
		segs      []string
	}{
		{"plain", "grep -c x f", scanClean, []string{"grep -c x f"}},
		{"pipe splits", "grep x f | wc -l", scanClean, []string{"grep x f ", " wc -l"}},
		{"quoted bar is text", "grep -cE 'a|b' f", scanClean, []string{"grep -cE 'a|b' f"}},
		{"double-quoted bar is text", `grep -cE "a|b" f`, scanClean, []string{`grep -cE "a|b" f`}},
		{"end anchor is literal", `grep -c "^x$" f`, scanClean, []string{`grep -c "^x$" f`}},
		{"dollar before a slash is literal", "grep -c a$/b f", scanClean, []string{"grep -c a$/b f"}},
		{"a name expands", "grep -c $HOME f", scanDollar, nil},
		{"a name expands in double quotes", `grep -c "$HOME" f`, scanDollar, nil},
		{"a name in single quotes is text", "grep -c '$HOME' f", scanClean, []string{"grep -c '$HOME' f"}},
		{"a positional expands", "grep -c $1 f", scanDollar, nil},
		{"a special parameter expands", "grep -c $? f", scanDollar, nil},
		{"arithmetic expands", "echo $[1+1]", scanDollar, nil},
		{"a locale string expands", `echo $"x"`, scanDollar, nil},
		{"a dollar before a quote inside double quotes is literal", `grep -c "x$" f`, scanClean, []string{`grep -c "x$" f`}},
		{"quoted semicolon is text", "grep -c 'a;b' f", scanClean, []string{"grep -c 'a;b' f"}},
		{"bare semicolon chains", "grep -c a f; wc -l f", scanChain, nil},
		{"quoted redirect is text", "grep -c '<a' f", scanClean, []string{"grep -c '<a' f"}},
		{"bare redirect in", "grep -c a < f", scanChain, nil},
		{"bare redirect out", "grep -c a f > g", scanChain, nil},
		{"quoted or-list is text", "grep -c 'a||b' f", scanClean, []string{"grep -c 'a||b' f"}},
		{"double-quoted or-list is text", `grep -c "a||b" f`, scanClean, []string{`grep -c "a||b" f`}},
		{"bare or-list", "grep -c a f || true", scanChain, nil},
		{"background", "grep -c a f &", scanChain, nil},
		{"and-list", "grep -c a f && wc -l f", scanChain, nil},
		{"command substitution", "echo $(id)", scanChain, nil},
		{"command substitution in double quotes", `echo "$(id)"`, scanChain, nil},
		{"command substitution in single quotes is text", "echo '$(id)'", scanClean, []string{"echo '$(id)'"}},
		{"escaped substitution opener is refused too", "echo " + bs + "$(id)", scanChain, nil},
		{"parameter braces", "echo ${HOME}", scanChain, nil},
		{"backtick", "echo `id`", scanBacktick, nil},
		{"backtick in double quotes", "echo \"`id`\"", scanBacktick, nil},
		{"backtick in single quotes is text", "grep -c -F 'a`b' f", scanClean, []string{"grep -c -F 'a`b' f"}},
		{"ANSI-C quote", "grep -c $'a' f", scanAnsiC, nil},
		{"open single quote", "grep -c 'a f", scanQuote, nil},
		{"open double quote", `grep -c "a f`, scanQuote, nil},
		{"an open quote beside an operator is a chain", "grep -c 'a f; id", scanChain, nil},
		{"an expanding dollar beside an operator is a chain", "grep -c $HOME f > g", scanChain, nil},
		{"comment ends the command", "grep -c x f # it's a note", scanClean, []string{"grep -c x f "}},
		{"a hash inside a word is text", "grep -c x#y f", scanClean, []string{"grep -c x#y f"}},
		{"a comment carrying a substitution is refused", "grep -c x f # $(id)", scanChain, nil},
		{"brace form that makes a dollar", "echo {$,x}[0]", scanChain, nil},
		{"brace list without a dollar", "echo {a,x}", scanClean, []string{"echo {a,x}"}},
		{"letter range across both cases", "echo {Z..a}", scanChain, nil},
		{"letter range in one case", "echo {a..c}", scanClean, []string{"echo {a..c}"}},
		{"escaped pipe is text", "grep -c a" + bs + "|b f", scanClean, []string{"grep -c a" + bs + "|b f"}},
		{"backslash-newline", "grep -c a f" + bs + "\n#|id", scanChain, nil},
		{"a second line", "grep -c a f\nid", scanChain, nil},
		{"empty", "", scanClean, []string{""}},
	} {
		segs, class := scanCommand(c.cmd)
		if class != c.class {
			t.Errorf("%s: %q: class %d, want %d", c.name, c.cmd, class, c.class)
			continue
		}
		if c.class == scanClean && !reflect.DeepEqual(segs, c.segs) {
			t.Errorf("%s: %q: segments %q, want %q", c.name, c.cmd, segs, c.segs)
		}
		if c.class != scanClean && scanRefusal(class) == "" {
			t.Errorf("%s: class %d has no sentence", c.name, class)
		}
	}
}

// The chain reading splits on control operators, keeps a pipe inside its segment, and reads an operator
// inside a substitution as text.
func TestScanChains(t *testing.T) {
	type seg = chainSeg
	for _, c := range []struct {
		cmd  string
		ok   bool
		want []seg
	}{
		{"cd web && cat f | wc -l", true, []seg{{Op: "&&", Text: "cd web "}, {Text: " cat f | wc -l"}}},
		{"a ; b || c & d", true, []seg{{Op: ";", Text: "a "}, {Op: "||", Text: " b "}, {Op: "&", Text: " c "}, {Text: " d"}}},
		{"cat 'a;b' ; wc -l *.md", true, []seg{{Op: ";", Text: "cat 'a;b' "}, {Glob: true, Text: " wc -l *.md"}}},
		{"echo $(a; b) ; cat f", true, []seg{{Status: scanOpener, Op: ";", Text: "echo $(a; b) "}, {Text: " cat f"}}},
		{"cat $HOME && cat f", true, []seg{{Status: scanDollar, Op: "&&", Text: "cat $HOME "}, {Text: " cat f"}}},
		{"cat f 2>&1 ; cat g", true, []seg{{Op: ";", Text: "cat f 2>&1 "}, {Text: " cat g"}}},
		{"cat f |& wc", false, nil},
		{"cat 'f ; cat g", false, nil},
		{"echo $(a ; cat g", false, nil},
	} {
		got, ok := scanChains(c.cmd)
		if ok != c.ok || (ok && !reflect.DeepEqual(got, c.want)) {
			t.Errorf("%q: %+v %v, want %+v %v", c.cmd, got, ok, c.want, c.ok)
		}
	}
}

func TestScanRefusalNamesTheOperators(t *testing.T) {
	if s := scanRefusal(scanChain); !strings.Contains(s, "; & > < $( ${ ||") {
		t.Errorf("the chain sentence does not list the operators: %s", s)
	}
}
