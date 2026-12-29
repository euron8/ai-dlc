package update

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/checks"
)

const registerCore = "# Tea\nintro\n\n## Voice\nspeak {tone} now\nbe kind\n\n## Escalation Protocol\nask first\nthen wait\n\n" +
	"## Review Process\nread\n\n## Review\ncheck it\n\n### Depth\ndeep {level}\nand {a_1} with {b}\nsteady\n\n## Last\nend\n"

// registerTree is every file below root but git's, with its mode.
func registerTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	must(t, filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return fs.SkipDir
			}
			out[p[len(root):]+"/"] = ""
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			to, err := os.Readlink(p)
			out[p[len(root):]] = "-> " + to
			return err
		}
		text, err := os.ReadFile(p)
		out[p[len(root):]] = fmt.Sprintf("%v %s", info.Mode(), text)
		return err
	}))
	return out
}

// registerKeeps marks a line of the project's beside a filled-in value: the shell calls it part of the value, and its
// write loses it or it refuses; here the whole section is registered.
const registerKeeps = "takes the line for part of the value"

// Each text of a core file, beside register-drift.sh: whether it is registered, and every byte written but the line of
// the reason and the extension's kind.
func TestClassifyRegisterAgainstTheShell(t *testing.T) {
	sub := func(from, to string) string {
		if !strings.Contains(registerCore, from) {
			t.Fatalf("%q is not in the text", from)
		}
		return strings.Replace(registerCore, from, to, 1)
	}
	const done, same, no = ClassifyRegisterDone, ClassifyNoDifference, ClassifyNotConserved
	rows := []struct {
		name, core, project, want string
		differs                   string // what the shell does where it is not the same
	}{
		{"nothing changed", "", registerCore, same, ""},
		{"one section", "", sub("be kind", "be brief"), done, ""},
		{"two sections", "", strings.Replace(sub("be kind", "be brief"), "end", "END", 1), done, ""},
		{"a value filled", "", sub("{tone}", "softly"), same, ""},
		{"a value filled and a line added beside it", "", sub("speak {tone} now\n", "speak up now\nand mine\n"), done, registerKeeps},
		{"a value filled and its neighbour edited", "", sub("speak {tone} now\nbe kind", "speak up now\nbe brief"), done, ""},
		{"the line of a value taken away", "", sub("speak {tone} now\n", ""), done, registerKeeps},
		{"two tokens filled", "", sub("deep {level}\nand {a_1} with {b}", "deep down\nand x with y"), same, ""},
		{"a value filled in one section, another edited", "", strings.Replace(sub("{tone}", "softly"), "end", "END", 1), done, ""},
		{"a value filled in one section, another edited, a line added beside the value", "",
			strings.Replace(sub("speak {tone} now\n", "speak up now\nand mine\n"), "end", "END", 1), done, registerKeeps},
		{"the line after a filled value doubled, another section edited", "",
			strings.Replace(sub("speak {tone} now\nbe kind\n", "speak up now\nbe kind\nbe kind\n"), "end", "END", 1), done, registerKeeps},
		{"the line before a filled value doubled, another section edited", strings.Replace(registerCore, "speak {tone} now\n", "say\n{tone}\n", 1),
			strings.Replace(sub("speak {tone} now\n", "say\nsay\nup\n"), "end", "END", 1), done, registerKeeps},
		{"an empty line after a filled value doubled, another section edited", strings.Replace(registerCore, "now\nbe kind\n", "now\n", 1),
			strings.Replace(sub("speak {tone} now\nbe kind\n", "speak up now\n\n"), "end", "END", 1), done, ""},
		{"a value filled with two paragraphs, another section edited", strings.Replace(registerCore, "speak {tone} now\n", "{tone}\n\n", 1),
			strings.Replace(sub("speak {tone} now\n", "one\n\ntwo\n\n"), "end", "END", 1), done, registerKeeps},
		{"a section added", "", strings.Replace(sub("be kind", "be brief"), "## Last", "## Mine\nmore\n\n## Last", 1), done, ""},
		{"a section added at the end", "", sub("be kind", "be brief") + "\n## Mine\nmore\n", done, ""},
		{"only a section added", "", registerCore + "\n## Mine\nmore\n", no, ""},
		{"a line before every heading", "", sub("intro", "INTRO"), no, ""},
		{"a line before every heading and a section", "", strings.Replace(sub("intro", "INTRO"), "end", "END", 1), no, ""},
		{"a section taken away", "", strings.Replace(sub("## Last\nend\n", ""), "be kind", "be brief", 1), no, ""},
		{"a heading renamed", "", sub("## Escalation Protocol\nask first", "## Escalation\nask nobody"), done, ""},
		{"a heading another one holds", "", sub("check it", "check it twice"), no, ""},
		{"a section below another", "", sub("steady", "shaky"), done, ""},
		{"a line in a section taken away", "", sub("then wait\n", ""), done, ""},
		{"an empty line added in a section", "", strings.Replace(sub("read\n", "read\n\n"), "end", "END", 1), done, ""},
		{"an empty line taken away", "", strings.Replace(sub("read\n\n", "read\n"), "end", "END", 1), no, ""},
		{"a section moved and edited", "", strings.Replace(sub("## Last\nend\n", ""), "## Voice", "## Last\nEND\n\n## Voice", 1), done, ""},
		{"no final newline", "", strings.TrimSuffix(sub("end", "END"), "\n"), done, ""},
		{"only the final newline gone", "", strings.TrimSuffix(registerCore, "\n"), no, ""},
		{"line ends of the other kind", "", strings.ReplaceAll(registerCore, "\n", "\r\n"), no, ""},
		{"a carriage return in a section", "", sub("be kind", "be kind\r"), done, ""},
		{"a no-break space", "", sub("be kind", "be\u00a0kind"), done, ""},
		{"a wide space", "", sub("be kind", "be\u3000kind"), done, ""},
		{"a tab", "", sub("be kind", "be\tkind"), done, ""},
		{"a control byte", "", sub("be kind", "be\x01kind"), done, ""},
		{"a byte-order mark", "", "\ufeff" + sub("be kind", "be brief"), no, ""},
		{"a heading that is no words", "", strings.Replace(registerCore, "be kind", "be brief", 1) + "\n## ***\nx\n", no, ""},
		{"a NUL", "", sub("be kind", "be\x00kind"), no, ""},
		{"not UTF-8", "", sub("be kind", "be \xff"), no, "registers in one locale"},
		{"a heading with a tab after its marks", strings.Replace(registerCore, "## Voice", "##\tVoice", 1),
			strings.Replace(sub("## Voice", "##\tVoice"), "be kind", "be brief", 1), no, ""},
		{"a comma in a heading", strings.Replace(registerCore, "## Voice", "## Zeal, voice", 1),
			strings.Replace(sub("## Voice", "## Zeal, voice"), "be kind", "be brief", 1), done, "writes an anchor that names a second file"},
		{"a comma after words another heading holds", strings.Replace(registerCore, "## Review\n", "## Review, last\n", 1),
			strings.Replace(sub("## Review\n", "## Review, last\n"), "check it", "check it twice", 1), no, "registers"},
		{"an at sign in a heading", strings.Replace(registerCore, "## Voice", "## Ask @lead", 1),
			strings.Replace(sub("## Voice", "## Ask @lead"), "be kind", "be brief", 1), done, "writes the heading as two anchors"},
		{"a Kelvin sign in a heading", strings.Replace(registerCore, "## Voice", "## Calm\u212avoice", 1),
			strings.Replace(sub("## Voice", "## Calm\u212avoice"), "be kind", "be brief", 1), done, ""},
		{"a dotted capital in a heading", strings.Replace(registerCore, "## Voice", "## Calm\u0130voice", 1),
			strings.Replace(sub("## Voice", "## Calm\u0130voice"), "be kind", "be brief", 1), done, ""},
		{"a Kelvin sign in a heading below its plain spelling", strings.Replace(registerCore, "## Last\n", "## Calm zebra\none\n\n## Calm\u212azebra\ntwo\n\n## Last\n", 1),
			sub("## Last\n", "## Calm zebra\none\n\n## Calm\u212azebra\nTWO\n\n## Last\n"), no, ""},
		{"a dotted capital in a heading below its plain spelling", strings.Replace(registerCore, "## Last\n", "## Calm zebra\none\n\n## Calm\u0130zebra\ntwo\n\n## Last\n", 1),
			sub("## Last\n", "## Calm zebra\nONE\n\n## Calm\u0130zebra\nTWO\n\n## Last\n"), no, ""},
		{"a heading put before the one that holds it", "", sub("## Escalation Protocol", "## Escalation\nmine\n\n## Escalation Protocol"), no, "registers"},
	}
	from := classifyFiles{}
	name := func(i int) string { return fmt.Sprintf("team-roles/r%02d.md", i) }
	project := classifyFiles{}
	for i, c := range rows {
		if from["core/"+name(i)] = c.core; c.core == "" {
			from["core/"+name(i)] = registerCore
		}
		project[".claude/"+name(i)] = c.project
	}
	w, _, r := classifyPair(t, from, nil, project)
	root := r.Proj.Root()
	before := registerTree(t, root)
	reason := regexp.MustCompile(`(?m)^(reason: TODO|kind: ).*$`)
	said := make([]ClassifyRegistered, len(rows))
	for i, c := range rows {
		dry, err := ClassifyRegister(w, r, "core/"+name(i), false)
		must(t, err)
		if !maps.Equal(registerTree(t, root), before) {
			t.Fatalf("%s: a dry run changed the project", c.name)
		}
		got, err := ClassifyRegister(w, r, "core/"+name(i), true)
		must(t, err)
		if said[i] = got; got.Outcome != c.want {
			t.Errorf("%s: %s, want %s: %q", c.name, got.Outcome, c.want, got.Lines)
		}
		if got.Outcome == done && dry.Outcome == ClassifyWouldRegister && got.Override == dry.Override && got.Extension == dry.Extension && got.Reverted == dry.Reverted {
			before = registerTree(t, root)
		} else if got.Outcome != dry.Outcome || !maps.Equal(registerTree(t, root), before) {
			t.Errorf("%s: the dry run says %+v, the run %+v", c.name, dry, got)
		}
	}
	read := func(root, rel string) string {
		if rel == "" {
			return ""
		}
		text, err := os.ReadFile(root + "/" + rel)
		if err != nil {
			return err.Error()
		}
		return reason.ReplaceAllString(string(text), "$1")
	}
	answers := classifyRecorded(t, 2*len(rows))
	classifyBoth(t, func(t *testing.T, env []string) {
		old := answers.of(t, r.Dist.Dir(), root)
		for i, c := range rows {
			out := old.ask(t, env[0], "", "register-drift.sh", r.Dist.Dir(), r.Base, name(i), c.project)
			shell, left := out.Exit == 0, map[string]string{} // the files it left in a project that held this one
			for _, f := range strings.Split(string(out.Stdout), "\x1e") {
				if at, text, is := strings.Cut(f, "\x1f"); is {
					left[at] = reason.ReplaceAllString(text, "$1")
				}
			}
			got := said[i]
			if kept := left[".claude/"+name(i)]; shell != (kept == reason.ReplaceAllString(from["core/"+name(i)], "$1") && c.want != same) {
				t.Errorf("%s: the shell ended with %d and left\n%s", c.name, out.Exit, kept)
			}
			if c.differs != "" {
				t.Logf("%s: the shell %s: exit %d, %q\nthe Go: %+v", c.name, c.differs, out.Exit, left[".claude/skills/ai-dlc/overrides/team-roles__"+fmt.Sprintf("r%02d", i)+"__consumer-drift.md"], got)
				if got.Outcome == done && !shell && c.differs != registerKeeps {
					t.Errorf("%s: only the shell may register what the other does not", c.name)
				}
				if c.differs == registerKeeps { // the section with the project's line is in the Go's override and not in the shell's
					section, there := SectText([]byte(c.project), "Voice")
					mine := strings.TrimRight(string(section), "\n")
					if theirs := left[got.Override]; !there || !strings.Contains(read(root, got.Override), mine) || shell && strings.Contains(theirs, mine) {
						t.Errorf("%s: %q\nthe Go: %q\nthe shell, exit %d: %q", c.name, mine, read(root, got.Override), out.Exit, theirs)
					}
				}
				continue
			}
			if shell != (got.Outcome == done) {
				t.Errorf("%s: the shell ended with %d, the Go says %s %q\n%s%s", c.name, out.Exit, got.Outcome, got.Lines, out.Stdout, out.Stderr)
				continue
			}
			for _, rel := range []string{got.Override, got.Extension, got.Reverted} {
				if a, b := read(root, rel), left[rel]; a != b {
					t.Errorf("%s: %s\n%q\nthe shell's\n%q", c.name, rel, a, b)
				}
			}
			if shell && got.Extension == "" {
				if _, is := left[fmt.Sprintf(".claude/skills/ai-dlc/extensions/roles/r%02d-consumer.md", i)]; is {
					t.Errorf("%s: only the shell wrote an extension", c.name)
				}
			}
		}
	})
}

// A setup site filled with more lines than core holds there is setup's, and nothing of it goes to an override.
func TestClassifyRegisterLeavesASetupSite(t *testing.T) {
	basetest.Beside(t)
	const core, at = "core/team-roles/dev.md", ".claude/team-roles/dev.md"
	text, err := os.ReadFile("../../../../team-roles/dev.md")
	must(t, err)
	filled := strings.Replace(string(text), "\n- {ownership_paths}\n", "\n- `src/`\n- `tests/`\n- `docs/`\n", 1)
	w, _, r := classifyPair(t, classifyFiles{core: string(text)}, nil, classifyFiles{at: filled})
	got, err := ClassifyRegister(w, r, core, false)
	must(t, err)
	if filled == string(text) || got.Outcome != ClassifyNoDifference {
		t.Errorf("a site filled with three lines: %+v", got)
	}
	put(t, w.Root, at, strings.Replace(filled, "\n## Responsibilities\n", "\n## Responsibilities\n\n- Mine.\n", 1))
	got, err = ClassifyRegister(w, r, core, false)
	must(t, err)
	if said := strings.Join(got.Lines, "\n"); got.Outcome != ClassifyWouldRegister || !strings.Contains(said, "\n- Mine.\n") || strings.Contains(said, "- `src/`") || !strings.Contains(said, "put each value back in its place") {
		t.Errorf("and a line of the project's elsewhere: %+v", got)
	}
	put(t, w.Root, got.Override, "other\n")
	got, err = ClassifyRegister(w, r, core, false)
	must(t, err)
	if said := strings.Join(got.Lines, "\n"); got.Outcome != ClassifyLayerExists || !strings.Contains(said, "keep each value in it") {
		t.Errorf("and a layer file in the way: %+v", got)
	}
}

// registerStop is a disk on which writing ends: after done writes in the project the next one
// fails, before it lands or after.
type registerStop struct {
	base.FS
	root         string
	done, writes int
	lands        bool
}

func (f *registerStop) WriteFile(p string, data []byte, mode uint32) error {
	if !strings.HasPrefix(p, f.root+"/") {
		return f.FS.WriteFile(p, data, mode)
	}
	if f.writes++; f.writes <= f.done {
		return f.FS.WriteFile(p, data, mode)
	}
	if f.lands {
		must2(f.FS.WriteFile(p, data, mode))
	}
	return errors.New("stopped")
}

func must2(err error) {
	if err != nil {
		panic(err)
	}
}

const registerEdited = "## Mine\nmy own\n"

func registerOne(t *testing.T) (base.World, ClassifyRefs, string) {
	t.Helper()
	w, _, r := classifyPair(t, classifyFiles{"core/skills/ai-dlc/steps/retro.md": registerCore, "core/team-roles/x": "1"}, nil,
		classifyFiles{".claude/skills/ai-dlc/steps/retro.md": strings.Replace(registerCore, "be kind", "be brief", 1) + "\n" + registerEdited})
	return w, r, "core/skills/ai-dlc/steps/retro.md"
}

// A stop at each write leaves every edit in some file, and a second run ends where a run without a stop does.
func TestClassifyRegisterStopped(t *testing.T) {
	basetest.Beside(t)
	w, r, core := registerOne(t)
	root := r.Proj.Root()
	installed := root + "/.claude/skills/ai-dlc/steps/retro.md"
	edited, err := os.ReadFile(installed)
	must(t, err)
	must(t, os.Chmod(installed, 0o640))
	start := registerTree(t, root)
	got, err := ClassifyRegister(w, r, core, true)
	must(t, err)
	whole := registerTree(t, root)
	if want := (ClassifyRegistered{Outcome: ClassifyRegisterDone, Override: ".claude/skills/ai-dlc/overrides/steps__retro__consumer-drift.md",
		Extension: ".claude/skills/ai-dlc/extensions/steps-domain/retro-consumer.md", Reverted: ".claude/skills/ai-dlc/steps/retro.md", Lines: got.Lines}); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %+v", got)
	}
	if text := whole["/"+got.Reverted]; text != "-rw-r----- "+registerCore {
		t.Errorf("core was put back as %q", text)
	}
	for done := 0; done < 3; done++ {
		for _, lands := range []bool{false, true} {
			for _, p := range []string{got.Override, got.Extension} {
				must(t, os.Remove(root+"/"+p))
			}
			must(t, os.WriteFile(installed, edited, 0o640))
			stopped := w
			stopped.FS = &registerStop{FS: w.FS, root: root, done: done, lands: lands}
			part, err := ClassifyRegister(stopped, r, core, true)
			if err == nil || part.Outcome != "" || part.Reverted != "" || (part.Override != "") != (done > 0) || (part.Extension != "") != (done > 1) {
				t.Errorf("stopped after %d: %+v, %v", done, part, err)
			}
			tree, all := registerTree(t, root), ""
			for name, text := range tree {
				if done+map[bool]int{true: 1}[lands] < 3 && name == "/"+got.Reverted && text != start[name] {
					t.Errorf("stopped after %d: core was touched", done)
				}
				all += text
			}
			if !strings.Contains(all, "be brief") || !strings.Contains(all, registerEdited) {
				t.Errorf("stopped after %d (landed %v): an edit is nowhere", done, lands)
			}
			again, err := ClassifyRegister(w, r, core, true)
			if want := map[bool]string{true: ClassifyNoDifference, false: ClassifyRegisterDone}[done == 2 && lands]; err != nil || again.Outcome != want {
				t.Errorf("the second run after %d: %+v, %v", done, again, err)
			}
			if !maps.Equal(registerTree(t, root), whole) {
				t.Errorf("stopped after %d (landed %v), then run again: another tree", done, lands)
			}
		}
	}
}

// What the run may not write over, and what it cannot read.
func TestClassifyRegisterHolds(t *testing.T) {
	basetest.Beside(t)
	w, r, core := registerOne(t)
	root := r.Proj.Root()
	const override, extension = "/.claude/skills/ai-dlc/overrides/steps__retro__consumer-drift.md", "/.claude/skills/ai-dlc/extensions/steps-domain/retro-consumer.md"
	installed := root + "/.claude/skills/ai-dlc/steps/retro.md"
	edited, err := os.ReadFile(installed)
	must(t, err)
	would, err := ClassifyRegister(w, r, core, false)
	must(t, err)
	if would.Outcome != ClassifyWouldRegister {
		t.Fatalf("%+v", would)
	}
	hold := func(name, want string, is bool) {
		t.Helper()
		before := registerTree(t, root)
		for _, write := range []bool{false, true} {
			got, err := ClassifyRegister(w, r, core, write)
			if want == "" && err == nil || want != "" && (err != nil || got.Outcome != want || got.Override+got.Extension+got.Reverted != "") {
				t.Errorf("%s: %+v, %v", name, got, err)
			}
		}
		if is && !maps.Equal(registerTree(t, root), before) {
			t.Errorf("%s: something was written", name)
		}
	}
	for _, p := range []string{override, extension} {
		put(t, root, p, "mine\n")
		hold("a layer file with other bytes", ClassifyLayerExists, true)
		must(t, os.Remove(root+p))
		must(t, os.Symlink("nowhere", root+p))
		hold("a link in a layer file's place", ClassifyLayerExists, true)
		must(t, os.Remove(root+p))
		must(t, os.Mkdir(root+p, 0o755))
		hold("a directory in a layer file's place", ClassifyLayerExists, true)
		must(t, os.Remove(root+p))
		put(t, root, p, "mine\n")
		must(t, os.Chmod(root+p, 0))
		if got, err := ClassifyRegister(w, r, core, true); err == nil {
			t.Errorf("a layer file nobody may read: %+v", got)
		}
		must(t, os.Remove(root+p))
	}
	must(t, os.Chmod(installed, 0))
	if got, err := ClassifyRegister(w, r, core, true); err == nil {
		t.Errorf("a file nobody may read: %+v", got)
	}
	must(t, os.Remove(installed))
	hold("no file", ClassifyRegisterNotThere, true)
	put(t, root, "elsewhere.md", string(edited))
	must(t, os.Symlink(root+"/elsewhere.md", installed))
	hold("a link", "", true)
	must(t, os.Remove(installed))
	must(t, os.Mkdir(installed, 0o755))
	hold("a directory", "", true)
	must(t, os.Remove(installed))
	put(t, root, ".claude/skills/ai-dlc/steps/retro.md", string(edited))

	for _, c := range []struct{ core, want string }{
		{"core/hooks/ai-dlc-x.sh", ClassifyNoLayerGrain}, {"core/schemas/x.json", ClassifyNoLayerGrain},
		{"core/skills/ai-dlc-setup/SKILL.md", ClassifyNoLayerGrain}, {"core/skills/ai-dlc/none.md", ClassifyRegisterNotThere},
		{"core/nothing/x", ""}, {"team-roles/x", ""}, {"", ""}, {"core/skills/ai-dlc/../../team-roles/x", ""}, {"core/skills/ai-dlc/a\tb.md", ""},
		{"core/skills/ai-dlc/steps", ""}, {"core/skills/ai-dlc//steps/retro.md", ClassifyRegisterNotThere}, {"core/skills/ai-dlc/steps/retro.md/", ClassifyRegisterNotThere},
	} {
		if got, err := ClassifyRegister(w, r, c.core, true); got.Outcome != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%q: %+v, %v", c.core, got, err)
		}
	}

	// A file that changes under the run is not put back.
	changing := w
	changing.FS = registerChanging{w.FS, root, installed}
	if got, err := ClassifyRegister(changing, r, core, true); err == nil || got.Override == "" || got.Reverted != "" {
		t.Errorf("changed under the run: %+v, %v", got, err)
	}
	if text, _ := os.ReadFile(installed); string(text) != "newer\n" {
		t.Errorf("the newer text is gone: %q", text)
	}
	bad := r
	bad.Base = "none"
	if got, err := ClassifyRegister(w, bad, core, true); err == nil {
		t.Errorf("a base that is none: %+v", got)
	}
}

// registerChanging writes the project's file anew when a layer file is written.
type registerChanging struct {
	base.FS
	root, at string
}

func (f registerChanging) WriteFile(p string, data []byte, mode uint32) error {
	if p != f.at && strings.HasPrefix(p, f.root+"/") {
		must2(f.FS.WriteFile(f.at, []byte("newer\n"), 0o644))
	}
	return f.FS.WriteFile(p, data, mode)
}

// The layer readers find what was written: the kind is one they load, and every anchor leads to its section.
func TestClassifyRegisterIsReadBack(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct{ core, target, kind, override, extension string }{
		{"core/skills/ai-dlc/SKILL.md", "SKILL.md", "step-domain", "SKILL", "steps-domain/SKILL-consumer"},
		{"core/skills/ai-dlc/steps/a.md", "steps/a.md", "step-domain", "steps__a", "steps-domain/a-consumer"},
		{"core/team-roles/tea.md", "team-roles/tea.md", "role", "team-roles__tea", "roles/tea-consumer"},
	} {
		p, ok := classifyRegisterPlaces(c.core)
		if !ok || p.target != c.target || p.kind != c.kind || !slices.Contains(checks.LayerKinds, p.kind) ||
			p.override != ".claude/skills/ai-dlc/overrides/"+c.override+"__consumer-drift.md" || p.extension != ".claude/skills/ai-dlc/extensions/"+c.extension+".md" {
			t.Errorf("%s: %+v", c.core, p)
		}
		changed := []string{"Voice", "Depth"}
		shadows, _, _ := strings.Cut(strings.SplitN(string(classifyRegisterOverride(p, "abc", changed, changed, []byte(registerCore))), "shadows: ", 2)[1], "\n")
		parts := classifyLayerParts(shadows)
		for i, h := range changed {
			if len(parts) != 2 || parts[i].File != c.target || classifySpanOf([]byte(registerCore), parts[i].Anchor) != classifySpanOf([]byte(registerCore), h) {
				t.Errorf("%s: %q reads back as %+v", c.core, shadows, parts)
			}
		}
	}
}

// A heading with a backslash is written as it stands, and its escapes are read twice when it is looked for: once from the
// value, once from the anchor. It is refused where that leads elsewhere.
func TestClassifyRegisterAnchorsWithABackslash(t *testing.T) {
	basetest.Beside(t)
	for heading, kept := range map[string]bool{
		`Voice`: true, `Voice\of ours`: false, `Voice\new`: false, `Voice\ steps/a.md`: true, `Voice \062`: false, `Voice \\062`: false, `Voice\\nine`: false, `Voice\tone`: false,
	} {
		core := "## Other\nx\n## " + heading + "\nbe kind\n"
		_, lost := classifyRegisterAnchors("SKILL.md", []string{heading}, []byte(core))
		if (lost == "") != kept {
			t.Errorf("%q: %q", heading, lost)
		}
	}
}

// The landed check of the layer files finds two things in what a run writes, both for a person to say: which clauses
// it was read against (E17), and whether an extension is offered to core (E9). An extension of the shell engine's kind is one it finds more in.
func TestClassifyRegisterPassesTheLayerCheck(t *testing.T) {
	basetest.Beside(t)
	skill := classifyReconcile(t) + "/../../ai-dlc/"
	project := classifyFiles{}
	for _, name := range []string{"layer-contract.yaml", "core-manifest.md"} {
		text, err := os.ReadFile(skill + name)
		must(t, err)
		project[".claude/skills/ai-dlc/"+name] = string(text)
	}
	from := classifyFiles{}
	cores := []string{"skills/ai-dlc/SKILL.md", "skills/ai-dlc/steps/retro.md", "team-roles/tea.md"}
	for _, c := range cores {
		from["core/"+c] = registerCore
		project[".claude/"+c] = strings.Replace(registerCore, "be kind", "be brief", 1) + "\n" + registerEdited
	}
	w, _, r := classifyPair(t, from, nil, project)
	var last ClassifyRegistered
	for _, c := range cores {
		got, err := ClassifyRegister(w, r, "core/"+c, true)
		must(t, err)
		if last = got; got.Outcome != ClassifyRegisterDone || got.Extension == "" {
			t.Fatalf("%s: %+v", c, got)
		}
	}
	about := func() (found []string) {
		for _, f := range checks.LayerEntries(classifyWorld(w, r), nil).Findings {
			if strings.Contains(f.Path, "consumer-drift") || strings.Contains(f.Path, "-consumer.md") {
				found = append(found, fmt.Sprintf("%s %s: %s", f.Rule, f.Path, f.Text))
			}
		}
		return found
	}
	if found := about(); len(found) != 9 || slices.ContainsFunc(found, func(f string) bool { return !strings.HasPrefix(f, "E17 ") && !strings.HasPrefix(f, "E9 ") }) {
		t.Errorf("%s", strings.Join(found, "\n"))
	}
	text, err := os.ReadFile(r.Proj.Root() + "/" + last.Extension)
	must(t, err)
	put(t, r.Proj.Root(), last.Extension, strings.Replace(string(text), "kind: role", "kind: step", 1))
	if found := about(); !slices.ContainsFunc(found, func(f string) bool { return strings.HasPrefix(f, "E10 ") }) {
		t.Errorf("the control: %q", found)
	}
}
