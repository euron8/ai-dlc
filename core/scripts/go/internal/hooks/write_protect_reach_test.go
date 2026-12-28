package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

// writeProtectReachRows are commands for the shipped place, and the same for a declared one with P its directory, S one
// sprint's stories from there, U the directory above the stories and N their own name.
var writeProtectReachRows = []struct {
	command string
	deny    bool
}{
	// Gone to first.
	{"cd P/U && cat N/a.md", true},
	{"cd P/U && cat N/a.txt", false},
	{"cd P/U && cat N/a-archive.md", false},
	{"cd P/S && cat a.md", true},
	{"cd P/S; cat ./a.md", true},
	{"cd P/S\ncat a.md", true},
	{"cd P && cd U && cat N/a.md", true},
	{"pushd P/S && cat a.md", true},
	{"pushd P/S && popd && cat a.md", false},
	{"cd P/S && cd - && cat README.md", false},
	{"cd P/S && cat ../../../../../README.md", false},
	{"cd P/S && cat src/../a.md", true},
	{"cd P/S && cd ../../../../.. && cat README.md", false},
	{"(cd P/S && cat a.md)", true},
	{"(cd P/S && ls); cat README.md", false},
	{"sh -c 'cd P/S && cat a.md'", true},
	{"sh -c 'cd P/S'; cat README.md", false},
	{"cat $(cd P/S && ls a.md)", true},
	{"cd P/S || exit 1; cat a.md", true},
	{"test -d x || cd P/S; cat a.md", true},
	{"if test -d x; then cd P/S; fi; cat a.md", true},
	{"cd P/S | cat README.md", false},
	{"cd P/S; x || cd /tmp; cat a.md", true},
	{"cd P/S; x; cd /tmp; cat a.md", false},
	{"cd P/S; if x; then cd /tmp; fi; cat a.md", true},
	{"cd P/S && for f in *; do cat \"$f\"; done", true},
	{"cd P/S && f=a.md ./x", true},
	{"cd P/S && f=a.txt ./x", false},
	{"cd P/S && eval 'cat a.md | head'", true},
	{"cd P/S && eval 'cat a.txt | head'", false},
	{"cd P/S && cat < a.md", true},
	{"cd P/S && cat < a.txt", false},
	{"cd P/S && head --lines=3 --file=a.md", true},
	{"cd P/S && curl -d @a.md x", true},
	{"cd P/S && ls", false},
	{"cd P/S && git status", false},
	{"cd P/S && ls *.md", true},
	{"cd P/S && ls *.txt", false},
	{"cd P/S && cat *", true},
	{"cd P/S && grep 'a.*' x.txt", false},
	{"cd P/S && for f in *.md; do cat \"$f\"; done", true},
	{"cd P/S && for f in *.txt; do cat \"$f\"; done", false},
	{"cd P/S && git commit -m 'fix a.md'", true},
	{"cd P/S && git commit -m 'fix a'", false},
	{"cd P/S && cat /tmp/a.md", false},
	{"cd P/S && cat $DIR/a.md", false},
	{"cd P/S && cat $n.md", true},
	{"cd ROOT/P/S && cat a.md", true},
	{"cat ROOT/README.md && cd ROOT && cat README.md", false},
	{"D=P/S; cd $D && cat a.md", true},
	{"D=P; cd $D && cat a.md", false},
	{"cd P/$n/N && cat a.md", true},
	{"bash <<'EOF'\ncd P/S\ncat a.md\nEOF", true},
	{"cat <<'EOF'\nsee a.md\nEOF", false},
	// A directory given with -C.
	{"git -C P/U show HEAD:N/a.md", true},
	{"git -C P/S log -- a.md", true},
	{"git -C P -C S log -- a.md", true},
	{"git -C P log -- a.md", false},
	{"tar -CP/S -cf x.tar a.md", true},
	{"make -C P/S a.md", true},
	{"env -C P/S cat a.md", true},
	{"grep -C 3 x README.md", false},
	// A star outside the quotes, one inside them, and a shell inside a shell.
	{"cat \"P/S/\"*", true},
	{"cat P/S/\"a\"*", true},
	{"D=P/S; cat \"$D/\"*", true},
	{"cat \"P/S/*\"", false},
	{"cat P/S/a\\*", false},
	{"cd P/S && cat \"x\\\"*\"", false},
	{"cd P/S && cat \"x\\\"\"*", true},
	{"sh -c 'cd P/S; bash -c \"cat a.md\"'", true},
	{"sh -c 'cd P/S; bash -c \"cd /tmp; ls\"; cat a.md'", true},
	{"sh -c 'cd P/S; bash -c \"ls\"'; cat a.md", false},
	{"sh -c 'cd P/S'; sh -c 'cat a.md'", false},
	// A change of directory behind a test or in an arm.
	{"cd P/S; test -d x && cd /tmp; cat a.md", true},
	{"cd P/S; [ -d x ] && cd /tmp && cat a.md", false},
	{"cd P/S; ls && cd /tmp; cat a.md", false},
	{"case $1 in a) cd P/S;; b) cd /tmp;; esac; cat a.md", true},
	{"case $1 in a) cd docs;; b) cd /tmp;; esac; cat a.md", false},
	// Where popd goes.
	{"pushd P/S; pushd docs; pushd src; popd; popd; cat a.md", true},
	{"pushd P/S; pushd docs; pushd src; popd; popd; popd; cat a.md", false},
	{"cd P/S; pushd /tmp; cd /usr; popd; cat a.md", true},
	// -C behind other letters.
	{"tar -xC P/S a.md", true},
	{"env -iC P/S cat a.md", true},
	{"tar -xf P/S a.md", false},
	// A list in front of a path is a name in the directory gone to.
	{"cd P/U; cat {" + strings.Repeat("x,", 70) + "N}/a.md", true},
	{"cd P/U; cat {" + strings.Repeat("x,", 70) + "N}/a.txt", false},
	{"cd P/U; for d in " + writeProtectReachMany + "N; do cat $d/a.md; done", true},
	{"cd P/U; for d in " + writeProtectReachMany + "N; do cat $d/a.txt; done", false},
	{"cat P/U/*/\"*\"", false},
	{"cd P/S; test -d x; cd /tmp; cat a.md", false},
	{"cd P/S; test -d x && cd /tmp; (cat a.md)", true},
	{"cd P/S; test -d x && cd /tmp; (ls) && cat a.md", true},
	{"cd docs; test -d x && cd /tmp; (cat a.md)", false},
	// A branch ends where it is closed.
	{"cd P/S; if x; then echo b; cd /tmp; fi; cat a.md", true},
	{"cd P/S; if x; then echo b; fi; cd /tmp; cat a.md", false},
	{"cd P/S; x || { echo no; cd /tmp; }; cat a.md", true},
	{"cd P/S; { echo no; cd /tmp; }; cat a.md", false},
	{"cd P/S; [ -d x ] && { cd /tmp; }; cat a.md", true},
	{"cd P/S; ls | { cd /tmp; cat; }; cat a.md", true},
	{"cd P/S; f() { cd /tmp; }; cat a.md", true},
	{"f() { cd docs; }; cat README.md", false},
	{"case $1 in a) cd P/S;; b) cd /tmp;;esac; cat a.md", true},
	{"case $1 in a) ls;; esac; cd P/S; ls; cd /tmp; cat README.md", false},
	{"if x; then (cd P/S; ls; cd /tmp; cat README.md); fi", false},
	{"cd P/S; pushd /tmp; cd /usr; pushd; cat a.md", true},
	{"cd /tmp; pushd P/S; cd /usr; pushd; cat a.md", false},
	{"pushd P/S; pushd /tmp; pushd +1; cat a.md", true},
	{"pushd docs; pushd /tmp; pushd +1; cat a.md", false},
	// Quoted text with a bracket in it, and names that are not read to the last.
	{"cd P/S && node -e 'open(\"a.md\").read()[:9]'", true},
	{"cd P/S && node -e 'open(\"a.txt\").read()[:9]'", false},
	{"for f in " + writeProtectReachMany + "a.md; do cat P/S/$f; done", true},
	{"cat P/S/{" + strings.Repeat("x,", 70) + "a.md}", true},
	{"cd P/S; touch x{1..3}", false},
	{"cat {" + strings.Repeat("x,", 70) + "a.txt}", false},
	// Values that the command gives in another way.
	{"D=${1:-P/S}; cat $D/a.md", true},
	{"cd ${1:-P/S} && cat a.md", true},
	{"cd ${1:-docs} && cat a.md", false},
	{"X=; cd ${X:-P/S} && cat a.md", true},
	{"D=docs; D=P; D+=/U/N; cat $D/a.md", true},
	{": ${D:=P/S}; cd $D; cat a.md", true},
	{": ${D:-P/S}; cd $D; cat a.md", false},
	{"export D=P/S; cd $D; cat a.md", true},
	{"D=P/U; D+=/N; cat $D/a.md", true},
	{"D=P/U; D+=/x; cat $D/a.md", false},
	{"read D < P/S; cd $D; cat a.md", false},
	{"D=(docs P/S); cat ${D[1]}/a.md", true},
	{"D=(docs src); cat ${D[1]}/a.md", false},
	{"cd ${X:-P/S} && cat a.md", true},
	{"cd ${X:-docs} && cat a.md", false},
	{"printf -v D %s P/S; cd $D; cat a.md", true},
	{"read D <<< P/S; cd $D; cat a.md", true},
	{"read D <<< docs; cd $D; cat a.md", false},
	// A pattern in quotes is one for the program, and archives are no stories.
	{"cd P/S && find . -name '*.md' | wc -l", false},
	{"cd P/S && grep -rl x --include='*.md' .", false},
	{"npx prettier --check '*/**/*.md'", false},
	{"cat \"P/U/$d/a.md\"", true},
	{"cat \"P/U/\"*\"/a.md\"", true},
	{"cat P/S/*.archive.*", false},
	{"cat P/S/*.m*", true},
	{"cd P/S & cat README.md", false},
	{"cd -- P/S && cat a.md", true},
	// Patterns, quotes, lists and variables in a step.
	{"cat P/U/*/a.md", true},
	{"cat P/U/*/a.txt", false},
	{"cat P/U/x*/a.md", false},
	{"cat P/s12/*/a.md", true},
	{"cat P/x12/*/a.md", false},
	{"cat P/*/*/a.md", true},
	{"cat P/**/*.md", true},
	{"cat ROOT/P/U/*/a.md", true},
	{"cat ../other/P/U/*/a.md", true},
	{"cat $ROOT/P/U/*/a.md", true},
	{"cat P/U/$d/a.md", true},
	{"cat P/U/$(ls P/U)/a.md", true},
	{"d=N; cat P/U/$d/a.md", true},
	{"d=other; cat P/U/$d/a.md", false},
	{"for d in other N; do cat P/U/$d/a.md; done", true},
	{"for d in other notes; do cat P/U/$d/a.md; done", false},
	{"cat P/U/\"N\"/a.md", true},
	{"cat P/U/\"other\"/a.md", false},
	{"cat P/U/{other,N}/a.md", true},
	{"cat P/U/{other,notes}/a.md", false},
	{"cat {P/U/N,docs}/a.md", true},
	{"cat P/U/N/*", true},
	{"cat P/U/N/*.txt", false},
	{"cat P/U/other/*", false},
	{"cat */*/*/*/*.md", true},
	{"cat */*/*/*.md", false},
	{"git add P/U/N/*", true},
	{"cd docs && echo 'see N/a.txt'", false},
	{"git commit -m 'move P/U/N/* there'", false},
	// Ordinary ones.
	{"cat **/*.md", false},
	{"ls */*.md docs/*/README.md packages/*/*/README.md", false},
	{"for d in a b; do cat $d/README.md; done", false},
	{"cd docs && cat README.md && ls *", false},
	{"cd packages/a && cat */README.md", false},
	{"git commit -m \"don't read docs/*/README.md\"", false},
	{"awk '{print $1/2}' README.md", false},
	{"find . -name '*.md' | head", false},
}

// writeProtectReachPlaces are places of the stories, each with P, U and N of the rows. The last two give U the sprint.
var writeProtectReachPlaces = []struct{ dir, p, u, n string }{
	{"", "_bmad-output/planning-artifacts", "s3", "stories"},
	{"_bmad-output/planning-artifacts/s{sprint}/stories", "_bmad-output/planning-artifacts", "s3", "stories"},
	{"work/plan/s{sprint}/cards", "work/plan", "s3", "cards"},
}

func writeProtectReachWorld(t *testing.T, dir string) (judge func(command string) string, root string) {
	t.Helper()
	w, _ := writeWorld(t)
	if dir != "" {
		schema := filepath.Join(w.Root, ".claude/schemas/sprint-status.json")
		if err := os.MkdirAll(filepath.Dir(schema), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(schema, []byte(`{"story_file":{"stories_dir":"`+dir+`","stories_dir_sprint_placeholder":"{sprint}"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return func(command string) string {
		in, err := json.Marshal(map[string][]string{"commands": {"true", command}})
		if err != nil {
			t.Fatal(err)
		}
		return writeProtect(w, writeProtectPayload(t, writeProtectBatch, string(in))).Deny
	}, w.Root
}

// A story that a command writes is refused from wherever the command reads it and however a step is spelled, and the
// nearest command that reaches none is let through.
func TestWriteProtectReach(t *testing.T) {
	for _, place := range writeProtectReachPlaces {
		judge, root := writeProtectReachWorld(t, place.dir)
		for _, r := range writeProtectReachRows {
			command := strings.NewReplacer("$ROOT", "$ROOT", "ROOT", root, "README", "README", "P/S", place.p+"/"+place.u+"/"+place.n,
				"-C S", "-C "+place.u+"/"+place.n, "P", place.p, "U", place.u, "N", place.n).Replace(r.command)
			if got := judge(command); (got != "") != r.deny {
				t.Errorf("%q: %q refused %q, want %v", place.dir, command, got, r.deny)
			}
		}
	}
}

// Places whose last directory names the sprint.
func TestWriteProtectReachSprintLast(t *testing.T) {
	for _, r := range []struct {
		dir, command string
		deny         bool
	}{
		{"work/items/s{sprint}", "cd work/items && cat s3/a.md", true},
		{"work/items/s{sprint}", "cd work/items && cat readme.md", false},
		{"work/items/s{sprint}", "cd work/items && cat x3/a.md", false},
		{"work/items/s{sprint}", "cd work/items && cat s[34]/a.md", true},
		{"work/items/s{sprint}", "cat work/it*/s3/a.md", true},
		{"work/items/s{sprint}", "cat work/x*/src/a.md", false},
		{"work/items/s{sprint}", "cat work/items/s3/*", true},
		{"work/items/s{sprint}", "cat work/items/src/*", false},
		{"work/items/s{sprint}", "for n in 3 4; do cd work/items/s$n; cat a.md; done", true},
		{"work/{sprint}", "cd work && cat 3/a.md", true},
		{"work/plan/s{sprint}/cards", "cd work/plan/s20261228 && cat cards/a.md", true},
		{"work/plan/s{sprint}/cards", "D=work/plan/s3; D=/cards; cat $D/a.md", false},
		{"work/plan/s{sprint}/cards", "cat work/plan/s20261228/*/a.md", true},
		{"work/plan/s{sprint}/cards", "cat work/plan/s20261228x/*/a.md", false},
		{"work/plan/y2-{sprint}/cards", "cat work/plan/y2-3/*/a.md", true},
		{"work/{sprint}", "cd work && cat [[:digit:]]/a.md", true},
		{"work/{sprint}", "cd work && cat [[:digit:]]/a.txt", false},
		{"work/{sprint}", "cd work && cat {3..5}/a.md", true},
		{"work/{sprint}", "cd work && cat {3..5}x/a.md", false},
		{"work/{sprint}", "cd work && cat x/a.md", false},
		{"work/{sprint}", "cd work && grep -C 3 x a.md", false},
		{"-a/s{sprint}", "cd -- -a && cat s3/a.md", true},
		{"-a/s{sprint}", "cd -- -a && cat x3/a.md", false},
		{"s{sprint}", "cd s3 && cat a.md", true},
		{"s{sprint}", "cd src && cat a.md", false},
		{"s{sprint}", "cd docs/s3 && cat a.md", false},
	} {
		judge, _ := writeProtectReachWorld(t, r.dir)
		if got := judge(r.command); (got != "") != r.deny {
			t.Errorf("%s: %q refused %q, want %v", r.dir, r.command, got, r.deny)
		}
	}
}

// The second look is for stories alone, names the path from the project root, and refuses a text it could not read.
func TestWriteProtectReachAnswer(t *testing.T) {
	judge, _ := writeProtectReachWorld(t, "")
	if got := judge("cd _bmad-output/planning-artifacts/s3/stories && cat x/../a.md"); !strings.Contains(got, "_bmad-output/planning-artifacts/s3/stories/a.md") {
		t.Errorf("the refusal names no path from the root: %q", got)
	}
	if got := judge("cd _bmad-output/planning-artifacts/s3 && cat stories/a.md"); !strings.Contains(got, "command 2 of 2") || !strings.Contains(got, "_bmad-output/planning-artifacts/s3/stories/a.md") {
		t.Errorf("the refusal is not the one of a path: %q", got)
	}
	for command, deny := range map[string]bool{
		"cd docs && cat coding-conventions.md":                           false, // protected, and no story
		strings.Repeat("echo $(", 70) + "true" + strings.Repeat(")", 70): true,
		strings.Repeat("echo $(", 10) + "true" + strings.Repeat(")", 10): false,
	} {
		if got := judge(command); (got != "") != deny {
			t.Errorf("%q refused %q, want %v", command, got, deny)
		}
	}
}

// Every bound of the second look keeps its answer: more readings, directories and members than are kept.
func TestWriteProtectReachBounds(t *testing.T) {
	judge, _ := writeProtectReachWorld(t, "")
	const place = "_bmad-output/planning-artifacts/s3/"
	many := strings.Repeat("x,", 100)
	values := writeProtectReachMany
	near, sets, sources := "", "", ""
	for i := range 70 {
		sets += fmt.Sprintf("D=x%d; ", i)
		sources += fmt.Sprintf("src/stories/A%d.tsx ", i)
		if i < 63 {
			near += fmt.Sprintf("x%d ", i)
		}
	}
	members := strings.ReplaceAll(strings.TrimSuffix(values, " "), " ", ",") + ","
	away, beside := "", []string{}
	for i := range 70 {
		away += fmt.Sprintf("x || cd /tmp/d%d; ", i)
		beside = append(beside, fmt.Sprintf("cd $ROOT/_bmad-output/d%d; ", i))
	}
	note := "cat <<E\nx\nE\n"
	for command, deny := range map[string]bool{
		"cat " + place + "{" + many + "stories}/a.md":                             true,
		"for d in " + values + "stories; do cat " + place + "$d/a.md; done":       true,
		"for d in " + values + "; do cat docs/$d/a.md; done":                      false,
		"x=$x/a; cat " + place + "$x/b.txt":                                       false,
		"cd " + place + "stories; " + strings.Repeat("cd ..; ", 50) + "cat a.md":  false,
		strings.Repeat("cd a; ", 5000) + "cat b.md":                               false,
		"cd " + place + "stories; cd " + strings.Repeat("x", 1100) + "; cat a.md": true, // too long to be gone to
		"cd " + strings.Repeat("{a,b}", 300) + "; cat a.md":                       false,
		// A directory near the stories is kept before others. Too many of them, and more paths than are judged, count as
		// not read.
		"cd " + place + "stories; x || cd a; x || cd b; x || cd c; x || cd d; x || cd e; x || cd f; x || cd g; cat b.txt":            true,
		"cd " + place + "stories; x || cd a; x || cd b; x || cd c; x || cd d; x || cd e; cat b.txt":                                  false,
		"x || cd a; x || cd b; x || cd c; x || cd d; x || cd e; x || cd f; x || cd g; cat a.md":                                      false,
		"cd " + place + "stories; " + away + "cat a.md":                                                                              true,
		"cd $ROOT; " + away + "cat " + place + "stories/a.md":                                                                        true,
		"cd /tmp; " + away + "x || cd $ROOT/_bmad-output/x; cat ../planning-artifacts/s3/st*/a.md":                                   true,
		"cd " + place + "stories; " + strings.Repeat("cd "+strings.Repeat("{a,b}", 6)+"; ", 400) + "ls":                              true,
		strings.Join(beside[:63], "") + "cd /tmp; " + note:                                                                           false,
		strings.Join(beside, "") + note:                                                                                              true,
		strings.Join(beside, "") + "ls":                                                                                              false,
		"cd docs; " + strings.Repeat("cd "+strings.Repeat("{a,b}", 6)+"; ", 400) + "ls":                                              true,
		"cd docs; " + strings.Repeat("cd "+strings.Repeat("{a,b}", 6)+"; ", 5) + "ls":                                                false,
		strings.Repeat("pushd a; ", 70) + "ls":                                                                                       true,
		strings.Repeat("pushd a; popd; ", 70) + "ls":                                                                                 false,
		"for d in " + values + place + "stories; do cat $d/a.md; done":                                                               true, // a whole directory among more values than are read
		"for d in " + values + place + "stories; do cd $d; cat a.md; done":                                                           true,
		"for d in " + values + "docs/x; do cat $d/a.md; done":                                                                        false,
		"cat {" + members + place + "stories}/a.md":                                                                                  true,
		"cat {" + strings.Repeat("a,", 40) + "{" + strings.Repeat("b,", 40) + place + "stories}}/a.md":                               true, // two lists, neither of them too long by itself
		"cat {" + strings.Repeat("a,", 40) + "{" + strings.Repeat("b,", 40) + "docs/x}}/a.md":                                        false,
		"for d in " + near + place + "stories; do cat $d/a.md; done":                                                                 true, // the first value that is not read
		"for d in " + near[3:] + place + "stories; do cat ${d:-y}/a.md; done":                                                        true,
		"for d in " + values + place + "stories/.; do cat $d/a.md; done":                                                             true,
		"for d in " + near[3:] + place + "stories; do cat $d/a.md; done":                                                             true,
		sets + "D=" + place + "stories; cat $D/a.md":                                                                                 true,
		sets + "D=docs/x; cat $D/a.md":                                                                                               false,
		"for f in " + sources + "; do npx eslint $f; done":                                                                           false,
		"cat {" + members + "src/stories}/index.ts":                                                                                  false,
		"touch src/stories/{A,B,C,D,E,F,G,H,I}/{a,b,c,d,e,f,g,h}.tsx":                                                                false,
		"cat {" + members + "docs/x}/a.md":                                                                                           false,
		"cd docs; " + away + "cat a.md":                                                                                              false,
		"cd _bmad-output/x; " + strings.Repeat("for p in a b c d e f g h; do cd $p; ls; cd ..; done; ", 1) + "ls":                    false,
		"cd _bmad-output/x; " + strings.Repeat("for p in a b c d e f g h; do cd $p; ls; cd ..; done; ", 2) + "ls":                    true,
		strings.Repeat("for p in a b c d e f g h; do cd $p; npm test; cd ..; done; ", 3) + "cat README.md":                           false,
		"x || cd a; x || cd b; x || cd c; x || cd d; x || cd e; cat a.md":                                                            false,
		"x || cd a; x || cd b; x || cd c; x || cd d; x || cd e; " + strings.Repeat("cat "+strings.Repeat("{a,b}", 6)+"/x.md; ", 120): true,
		"x || cd a; x || cd b; x || cd c; x || cd d; x || cd e; " + strings.Repeat("cat "+strings.Repeat("{a,b}", 6)+"/x.md; ", 20):  false,
	} {
		if got := judge(command); (got != "") != deny {
			t.Errorf("%.80q refused %q, want %v", command, got, deny)
		}
	}
}

// writeProtectReachMany is more values of a variable than are kept.
var writeProtectReachMany = func() (values string) {
	for i := range 100 {
		values += fmt.Sprintf("x%d ", i)
	}
	return values
}()

// The list of a loop is given beside the segments, at the place it stands.
func TestFrameShellFors(t *testing.T) {
	c := FrameShell("a; for f in x 'y z' $(for g in q; do b; done) w; do c $f; done\nfor h\ndo d; done; select k in 1; do e; done")
	var got []string
	for _, f := range c.Fors {
		words := []string{f.Name}
		for _, w := range f.Words {
			words = append(words, w.Text)
		}
		got = append(got, strings.Join(words, "|"))
	}
	if want := "f|x|y z|$(for g in q; do b; done)|w g|q k|1"; strings.Join(got, " ") != want {
		t.Errorf("%q, want %q", got, want)
	}
	if len(c.Fors) == 3 && c.Fors[0].At != 1 {
		t.Errorf("the first list stands at %d", c.Fors[0].At)
	}
}

// Branches counts what may not run around a command, within its own shell.
func TestFrameShellBranches(t *testing.T) {
	c := FrameShell("a; if b; then c; x && { d; }; { e; }; (f; g || { h; }); fi; case i in j) k;; esac; for l in m; do n; done; o; p | { q; }; r() { s; }; t")
	got := ""
	for _, s := range c.Segs {
		got += fmt.Sprintf("%s%d ", s.Prog(), s.Branches)
	}
	if want := "a0 b1 c1 x1 d2 e1 f0 g0 h1 k1 n1 o0 p0 q1 s1 t0 "; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestNear(t *testing.T) {
	set := record.ProtectedSet{Root: "/p", Stories: record.StoriesPlace{Template: "w/s{sprint}/c", Slot: "{sprint}"}}
	for dir, want := range map[string]bool{"": true, "/p": true, "/": false, "/p/w": true, "w/s3": true, "w/s*": true, "w/s3/c/d": true, "x/w/s3": true,
		"x/stories": true, "docs": false, "w/x": true, "w": true, "[vw]/x": true, "v*/x": false, "/tmp/d": false, "..": false, "x/s3": false} {
		if got := set.Near(dir); got != want {
			t.Errorf("%q: %v, want %v", dir, got, want)
		}
	}
}

func TestReachesNoPlace(t *testing.T) {
	set := record.ProtectedSet{}
	for path, want := range map[string]bool{"x/stories/a.md": true, "stories/a.md": false, "*/*/*/*/a.md": false, "": false, "/": false} {
		if got := set.Reaches(path, true); got != want {
			t.Errorf("%q: %v, want %v", path, got, want)
		}
	}
}
