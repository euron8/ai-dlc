// The shell engine's answers in this directory's parent were taken with this file in place of
// internal/update/classify_old_test.go, on the tree at 0.1461.0, whose scripts it runs:
//
//	mkdir <out>; echo '{"Replace":{"<module>/internal/update/classify_old_test.go":"<this file>"}}' > <overlay>
//	KEPT_OUT=<out> go test -overlay <overlay> -count 1 -run 'TestClassify(.*AgainstTheShell|RetiredNames|RetiredTests)$' ./internal/update
//
// The three tests that lay the real layer contract were recorded again, with their own names in -run, on the tree that
// took it to version 21. Every row, status and exit is the same. What moved is the digest in the question, the ids of the
// test release's two commits, and the subject digest of each override that names such a commit as its base_sha.
//
// Every test writes <out>/<test>.tsv; those files are the answers. Go does not build a testdata directory.
package update

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

type classifyOldFile struct{}

type classifyOld struct{ tokens *[]string }

func classifyRecorded(t *testing.T, count int) classifyOldFile { return classifyOldFile{} }

func (f classifyOldFile) of(t *testing.T, dist, root string) classifyOld {
	return classifyOld{&[]string{"{DIST}", dist, "{ROOT}", root, "{OUT}", record.OutputName, "{SH}", "scripts/ai-dlc/"}}
}

func (o classifyOld) token(name, at string) { *o.tokens = append(*o.tokens, name, at) }

func (o classifyOld) ask(t *testing.T, locale, about, script string, args ...string) base.Out {
	t.Helper()
	question := append([]string{locale, classifyDigest(t, about), script}, args...)
	var out base.Out
	switch script {
	case "register-drift.sh": // the release, its commit, the file, the project's text of it; the answer is what it left
		root := t.TempDir()
		put(t, root, ".claude/"+args[2], args[3])
		out = classifyOldRun(t, locale, root, script, args[0], args[1], root, args[2], "--apply")
		out.Stdout, out.Stderr = []byte(classifyOldTree(t, root)), nil
	case "derivation-differential.sh": // it runs the project's own validator; its record stands in the errors' place
		validator, err := os.ReadFile("../../../validate-artifact-derivations.sh")
		must(t, err)
		put(t, about, "scripts/ai-dlc/validate-artifact-derivations.sh", string(validator))
		out = classifyOldRun(t, locale, about, script, args...)
		owed := args[5]
		text, err := os.ReadFile(owed)
		must(t, err)
		must(t, os.Remove(owed))
		must(t, os.RemoveAll(filepath.Join(about, "scripts/ai-dlc/validate-artifact-derivations.sh")))
		out.Stderr = text
	case "register-drift.sh substitution_only": // pairs of texts: a line of answers through a pipe, one on files
		dir := t.TempDir()
		for i, text := range args {
			must(t, os.WriteFile(dir+"/"+strconv.Itoa(i/2)+[]string{".a", ".b"}[i%2], []byte(text), 0o644))
		}
		out = classifyOldStart(t, locale, dir, "-c", classifyTokenShell, "x", classifyReconcile(t), dir, strconv.Itoa(len(args)/2))
	case "lib.sh span_of": // pairs of a heading and an anchor: a line of answers for each
		out = classifyOldStart(t, locale, t.TempDir(), append([]string{"-c", classifySpanShell, "x", classifyReconcile(t)}, args...)...)
	default:
		out = classifyOldRun(t, locale, about, script, args...)
		if script == "layer-drift.sh" && len(args) == 4 { // its details are long, and the test compares their keys
			out.Stdout = []byte(strings.Join(classifyLayerCut(strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")), "\n") + "\n")
		}
	}
	classifyOldKeep(t, *o.tokens, question, out)
	return out
}

func classifyOldRun(t *testing.T, locale, dir, script string, args ...string) base.Out {
	return classifyOldStart(t, locale, dir, append([]string{classifyReconcile(t) + "/" + script}, args...)...)
}

func classifyOldStart(t *testing.T, locale, dir string, args ...string) (out base.Out) {
	t.Helper()
	var said, wrong strings.Builder
	c := exec.Command("/bin/bash", args...)
	c.Dir, c.Env, c.Stdout, c.Stderr = dir, append(basetest.CleanEnv(), "HOME="+t.TempDir(), locale), &said, &wrong
	if err := c.Run(); c.ProcessState == nil {
		t.Fatal(err)
	}
	return base.Out{Exit: c.ProcessState.ExitCode(), Stdout: []byte(said.String()), Stderr: []byte(wrong.String())}
}

func classifyOldTree(t *testing.T, root string) string {
	var files []string
	must(t, filepath.WalkDir(root, func(at string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, at)
		}
		return err
	}))
	slices.Sort(files)
	var b strings.Builder
	for _, at := range files {
		text, err := os.ReadFile(at)
		must(t, err)
		fmt.Fprintf(&b, "%s\x1f%s\x1e", strings.TrimPrefix(at, root+"/"), text)
	}
	return b.String()
}

// classifyOldScratch is a directory a script made for itself: its name is another in each run.
var classifyOldScratch = regexp.MustCompile(`/[^ \t\n]*/([a-z-]+)\.[A-Za-z0-9]{6}\b`)

func classifyOldKeep(t *testing.T, tokens, inputs []string, out base.Out) {
	t.Helper()
	var pairs, asked []string
	for i := 0; i < len(tokens); i += 2 {
		pairs = append(pairs, tokens[i+1], tokens[i])
	}
	names := strings.NewReplacer(pairs...)
	cut := func(s string) string {
		return classifyOldScratch.ReplaceAllString(names.Replace(s), "/scratch/$1.XXXXXX")
	}
	for _, s := range inputs {
		asked = append(asked, strconv.Quote(cut(s)))
	}
	row := strings.Join([]string{t.Name(), strings.Join(asked, " "), strconv.Itoa(out.Exit), strconv.Quote(cut(string(out.Stdout))), strconv.Quote(cut(string(out.Stderr)))}, "\t") + "\n"
	top, _, _ := strings.Cut(t.Name(), "/")
	f, err := os.OpenFile(filepath.Join(os.Getenv("KEPT_OUT"), top+".tsv"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	must(t, err)
	_, err = f.WriteString(row)
	must(t, err)
	must(t, f.Close())
}

const classifySpanShell = `
eval "$(awk '/^nrm_awk\(\)/,/^}/; /^span_of\(\)/,/^}/' "$1/lib.sh")"
shift
while [ $# -gt 1 ]; do
  printf '## Zero\nz\n## %s\nx\n## Last\ny\n' "$1" > doc
  at="$(span_of "$2" < doc)" || exit 3
  printf '%s\n' "$at"
  shift 2
done
`

// classifyTokenShell runs register-drift.sh's own rule on pairs of texts, core's first: once as the script runs it,
// one side through a pipe, and once on two files, as its last check does.
const classifyTokenShell = `
set -uo pipefail
eval "$(awk '/^rd_pdiff\(\) \{/,/^\}/; /^substitution_only\(\) \{/,/^\}/' "$1/register-drift.sh")"
SO_TMP="$2"
cd "$2" || exit 2
all() {
  for ((i = 0; i < $1; i++)); do
    a="$(cat "$i.a"; echo x)"; b="$(cat "$i.b"; echo x)"
    a="${a%x}"; a="${a%$'\n'}"; b="${b%x}"; b="${b%$'\n'}"
    printf '%s ' "$(substitution_only "$b" "$a")"
  done
  echo
}
all "$3"
rd_pdiff() { diff "$1" "$2"; }
all "$3"
`

var classifyLayerKeyed = regexp.MustCompile(` ?\[adjudication-key clause=(.*) subject_digest=(\S*) read=(\S*)\]$`)

// classifyLayerCut is the rows sorted, each with the key of its detail in the detail's place.
func classifyLayerCut(rows []string) (out []string) {
	for _, l := range rows {
		f := strings.SplitN(l, "\t", 4)
		if len(f) != 4 {
			out = append(out, "bad row: "+l)
			continue
		}
		key := "-"
		if m := classifyLayerKeyed.FindStringSubmatch(f[3]); m != nil {
			key = strings.Join(m[1:], " ")
		}
		if strings.HasPrefix(f[3], ClassifyAdjudicatedToken+"=") {
			verdict, _, _ := strings.Cut(f[3], " ")
			key += " " + verdict
		}
		out = append(out, strings.Join([]string{f[1], f[0], f[2], key}, " | "))
	}
	slices.Sort(out)
	return out
}
