package steer

import (
	"os"
	"path/filepath"
	"testing"

	"ai-dlc/internal/base"
)

func TestQuoteNormalLetters(t *testing.T) {
	cases := map[string]string{
		"STRIKE":        "strike",
		"STR\u0130KE":   "stri\u0307ke",
		"stri\u0307ke":  "stri\u0307ke",
		"str\u0131ke":   "str\u0131ke",
		"\u017fTOP":     "\u017ftop",
		"\u212aEEP":     "keep",
		"\u00c9T\u00c9": "\u00e9t\u00e9",
	}
	for in, want := range cases {
		if got := QuoteNormal(in); got != want {
			t.Errorf("QuoteNormal(%q) = %q, want %q", in, got, want)
		}
	}
	if got := QuoteNormal("\u039f\u03a3 A"); got != "\u03bf\u03a3 a" {
		t.Errorf("a capital sigma is changed: %q", got)
	}
	w, _ := world(t)
	if out := w.Run(base.Cmd{Argv: []string{"node", "--version"}}); out.Err != nil || out.Exit != 0 {
		t.Skip("node is not on the path; the letters are compared with it where it is")
	}
	for in, want := range cases {
		for _, l := range []string{"C", "en_US.UTF-8"} {
			out := w.Run(base.Cmd{Argv: []string{"node", "-e", "process.stdout.write(process.argv[1].toLowerCase())", in}, Env: []string{"LC_ALL=" + l}})
			if out.Err != nil || out.Exit != 0 || string(out.Stdout) != want {
				t.Errorf("node under %s lowers %q to %q, the table says %q (%v)", l, in, out.Stdout, want, out.Err)
			}
		}
	}
}

// A quote is carried only by words that are its own once both are lowered.
func TestCiteLetters(t *testing.T) {
	w, _ := world(t)
	for _, c := range []struct {
		name, said, quote string
		match             bool
	}{
		{"control", "STRIKE THE BLUE WIDGET", "strike the blue widget", true},
		{"a dotted capital said, a plain i cited", "STR\u0130KE THE BLUE WIDGET", "strike the blue widget", false},
		{"a dotted capital cited, a plain i said", "strike the blue widget", "STR\u0130KE the blue widget", false},
		{"a dotted capital in both", "STR\u0130KE THE BLUE WIDGET", "str\u0130ke the blue widget", true},
		{"a dotless i said", "str\u0131ke the blue widget", "strike the blue widget", false},
		{"a small sigma in both", "\u03bf\u03c3 the blue widget", "\u03bf\u03c3 the blue widget", true},
		{"a capital sigma cited", "\u039f\u03a3 the blue widget", "\u039f\u03a3 the blue widget", false},
		{"a capital sigma said, a small one cited", "\u039f\u03a3 the blue widget", "\u03bf\u03c3 the blue widget", false},
		{"a capital sigma said beside the words", "\u039f\u03a3 STRIKE THE BLUE WIDGET", "strike the blue widget", true},
	} {
		a := cited(w, oneFile(t, userText(5, c.said)), c.quote)
		if got := a.Exit == 0; got != c.match || !got && a.Answer != CiteNoMatch {
			t.Errorf("%s: %+v", c.name, a)
		}
	}
}

// A line that is not UTF-8 text gives no quote, so it is under the floor. The unquoted form is read by the
// shell program's own functions too, taken by name from its file, under the locale in which its trim reads
// characters.
func TestAuthRowQuoteNotText(t *testing.T) {
	const at = "2030-01-02T03:04:05Z | "
	long := "ship the blue widget"
	for line, want := range map[string]string{
		at + long:                                     "ship the blue widget",
		at + `"` + long + `"`:                         long,
		at + "\r\v\f " + long + " \r":                 long,
		at + long + "\x80":                            "",
		at + `"` + "0123456789\x80\x80" + `"`:         "",
		at + `"` + "\xff" + long + `" "` + long + `"`: "",
	} {
		if got := AuthRowQuote(line); got != want {
			t.Errorf("AuthRowQuote(%q) = %q, want %q", line, got, want)
		}
	}
	w, _ := world(t)
	lib, err := filepath.Abs(filepath.Join("..", "..", "..", "validate-escalation-resolution."+"sh"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lib); err != nil {
		t.Skip("the shell this compares with is not beside the module")
	}
	env := []string{"LC_ALL=en_US.UTF-8"}
	if out := w.Run(base.Cmd{Argv: []string{"sed", "s/[[:space:]]*$//"}, Stdin: []byte("a\x80\n"), Env: env}); out.Err != nil || out.Exit == 0 {
		t.Skip("this sed reads bytes that are no text; the shell program is compared where it refuses them")
	}
	const load = `for f in segments norm nlen quote; do eval "$(LC_ALL=C sed -n "/^cite_$f()/,/^}/p" "$1")"; done; cite_` + `quote "$2"`
	for _, line := range []string{at + long, at + long + "\x80"} {
		out := w.Run(base.Cmd{Argv: []string{"bash", "-c", load, "bash", lib, line}, Env: env})
		if out.Err != nil || string(out.Stdout) != AuthRowQuote(line) {
			t.Errorf("the shell reads %q from %q, the Go %q (%v %s)", out.Stdout, line, AuthRowQuote(line), out.Err, out.Stderr)
		}
	}
}
