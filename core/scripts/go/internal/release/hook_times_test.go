package release

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type hookTook struct {
	Hook, Commit string
	Gate         *string
	Width        *int
	Stages       []struct {
		Stage        string
		Exit, Wall   int
		User, System *float64
	}
}

// What the stages of a push took, as the hook prints it and as it adds it to the gate's record. No figure is held against a bound: that the
// piece of work of go-gate's stand-in took any time at all shows that a stage's programs are counted, and the sums are held on figures
// that the test gives.
func TestHookStageTimes(t *testing.T) {
	t.Parallel()
	l := newHookLab(t)
	head, record := l.rev("HEAD"), l.w.Root+"/.git/"+goGateFile
	line := func(what any) string {
		text, err := json.Marshal(what)
		if err != nil {
			t.Fatal(err)
		}
		return string(text) + "\n"
	}
	whole := goGateWhole{Gate: "2001-01-01T00:00:00Z 1", Commit: head, Width: 9, Packages: 3}
	old := line(whole) // of an earlier gate on the same commit
	write := func(file, text string, mode os.FileMode) {
		if err := os.WriteFile(file, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	whole.Gate, whole.Width = "NOW", 7
	other, late := whole, whole // a gate of another commit, and one of this commit that ends when the tests are over
	other.Commit, other.Width, late.Width = strings.Repeat("a", 40), 24, 25
	write(l.log+"/whole", line(gateRead("NOW", "./a", 0, 5, 1, 1))+line(whole)+line(other), 0o644)
	write(l.log+"/late", strings.Replace(line(late), "NOW", "2999-01-01T00:00:00Z 1", 1), 0o644)
	write(l.log+"/fake-gate", "echo \"$(date -u +%Y-%m-%dT%H:%M:%SZ) $$\" > '"+l.log+"/gate'\nsed \"s/NOW/$(cat '"+l.log+"/gate')/\" '"+l.log+"/whole' >> '"+record+"'\n", 0o644)
	program := l.w.Root + "/core/scripts/go/ai-dlc-release"
	text, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	write(program, string(text)+"for n in 3 8 9; do ( eval \": <&$n\" ) 2> /dev/null && echo \"descriptor $n is open\"; done\n"+
		"[ \"$name\" != go-gate ] || { i=0; while [ $i -lt 20000 ]; do i=$((i+1)); done; echo said on standard error 12 34 >&2; [ ! -f '"+l.log+"/fake-gate' ] || . '"+l.log+"/fake-gate'; }\n"+
		"[ \"$2\" != pushed-tree ] || [ ! -f '"+l.log+"/late' ] || cat '"+l.log+"/late' >> '"+record+"'\n", 0o755)

	// last reads the record's last line and holds what all pushes have in common; torn is how many lines before it are cut.
	torn := 0
	last := func(exits ...int) (k hookTook) {
		t.Helper()
		all, err := os.ReadFile(record)
		if err != nil {
			t.Fatalf("%v: %s", err, l.said)
		}
		if _, bad := goGateReadings(all); bad != torn {
			t.Errorf("go-gate cannot read %d line(s) of %s", bad, all)
		}
		lines := strings.Split(strings.TrimSuffix(string(all), "\n"), "\n")
		d := json.NewDecoder(strings.NewReader(lines[len(lines)-1]))
		d.DisallowUnknownFields()
		if err := d.Decode(&k); err != nil {
			t.Fatalf("%v: %s", err, all)
		}
		var names []string
		var got []int
		for _, s := range k.Stages {
			names, got = append(names, s.Stage), append(got, s.Exit)
		}
		if want := []string{"ai-dlc-push", "ai-dlc-release check", "go vet", "go test", "ai-dlc-release check pushed-tree"}; !slices.Equal(names, want) || !slices.Equal(got, exits) {
			t.Errorf("stages %q, exits %v, want %v", names, got, exits)
		}
		if k.Commit != head || !regexp.MustCompile(`^20[0-9-]{8}T[0-9:]{8}Z [0-9]+$`).MatchString(k.Hook) {
			t.Errorf("commit %s, hook %q", k.Commit, k.Hook)
		}
		return k
	}

	write(record, old, 0o644)
	if !l.pushed("HEAD:refs/heads/one") {
		t.Fatalf("a push every stage passes: %s", l.said)
	}
	k := last(0, 0, 0, 0, 0)
	if !strings.Contains(l.said, "said on standard error 12 34") {
		t.Errorf("what a stage says on standard error does not come out: %s", l.said)
	}
	if strings.Contains(l.said, " is open") {
		t.Errorf("a stage gets a descriptor of the hook's own: %s", l.said)
	}
	if k.Gate == nil || *k.Gate+"\n" != l.kept("gate") || k.Width == nil || *k.Width != 7 {
		t.Errorf("the gate %v and width %v are not those of %q", k.Gate, k.Width, l.kept("gate"))
	}
	if u := k.Stages[3].User; u == nil || *u <= 0 {
		t.Errorf("the work of the tests' stage is not counted: %v", u)
	}

	// Refused, by a stage that is red, with no line from go-gate: the earlier gate's is not taken for this push's. The figures are the test's own,
	// user before system, and the record ended inside a line.
	os.Remove(l.log + "/late")
	write(record, old+`{"gate":"2`, 0o644)
	torn = 1
	file := l.w.Root + "/" + leadHook
	hook, err := os.ReadFile(file)
	if err != nil || strings.Count(string(hook), "'%3U %3S'") != 1 {
		t.Fatalf("the hook reads user and system in another way: %v", err)
	}
	write(file, strings.Replace(string(hook), "%3U %3S", "0.007 0.002", 1), 0o755)
	os.Remove(l.log + "/fake-gate")
	write(l.log+"/fail.go", "", 0o644)
	if l.pushed("HEAD:refs/heads/two") || !regexp.MustCompile(`(?s)go vet: did not pass, [0-9]+ s, 0\.007 s user, 0\.002 s system.*all stages: 0\.035 s user \(78%\), 0\.010 s system.*REFUSED: did not pass: go vet`).MatchString(l.said) {
		t.Errorf("a red push: %s", l.said)
	}
	if k = last(0, 0, 4, 0, 0); k.Gate != nil || k.Width != nil {
		t.Errorf("the line names a gate that wrote nothing: %v %v", *k.Gate, k.Width)
	}
	if s := k.Stages[2]; s.User == nil || *s.User != 0.007 || s.System == nil || *s.System != 0.002 {
		t.Errorf("user and system are kept as %v and %v", s.User, s.System)
	}
	write(file, string(hook), 0o755)
	os.Remove(l.log + "/fail.go")

	// Nothing can be measured: every stage runs, and the push goes out.
	write(l.log+"/bin/mktemp", testSh+"case \"$*\" in *hook-times*) exit 1 ;; esac\nexec /usr/bin/mktemp \"$@\"\n", 0o755)
	if !l.pushed("HEAD:refs/heads/three") || strings.Count(l.said, "its processor time is not known") != 5 || !strings.Contains(l.said, "of 5 stage(s) is not known") {
		t.Errorf("nothing measured: %s", l.said)
	}
	if k = last(0, 0, 0, 0, 0); k.Stages[3].User != nil {
		t.Errorf("a figure that was not taken: %v", *k.Stages[3].User)
	}
	os.Remove(l.log + "/bin/mktemp")

	// Nothing can be kept: the push goes out too.
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(record, 0o755); err != nil {
		t.Fatal(err)
	}
	if !l.pushed("HEAD:refs/heads/four") || !strings.Contains(l.said, "what the stages took is not written down") || !strings.Contains(l.said, "all stages: ") {
		t.Errorf("nothing kept: %s", l.said)
	}
}
