package release

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// one is a member that lays files on a parent; its subject is name.
func (l *leadLab) one(parent, name string, files map[string]string) string {
	l.t.Helper()
	return l.commit(parent, name+"\n\n"+name+" body\n", files)
}

// A restack of a release of which a member landed on its own is refused and changes nothing, and what the refusal says to
// type makes a release of the other members.
func TestLeadRestackNamesALandedMember(t *testing.T) {
	t.Parallel()
	first := map[string]string{"tool.txt": "A\nb\nc\nd\ne\n"}
	second := map[string]string{"tool.txt": "Z\nb\nc\nd\ne\n"}
	other := map[string]string{"z": "z\n"}
	discharged, named := "PC-S"+"12-ONE", "PC-S"+"13-TWO"
	both := []string{"--consumer-candidate", discharged, "--not-discharged", named}
	last := map[string]string{"tool.txt": "A\nb\nc\nd\nE\n"}
	for _, c := range []struct {
		name    string
		version string
		onA     map[string]string   // what B changes when it stands on A
		chain   bool                // C stands on B
		main    []map[string]string // the commits that main gets, in their order
		landed  string              // the subjects that are named
		moves   string              // the members that their owners move first
		again   string              // what the stamp of the others answers
		options []string            // the candidates that the release is stamped with
		subject string              // the text of its subject file
	}{
		{name: "it is main's last commit", main: []map[string]string{first}, landed: "A"},
		{name: "another commit is on it", main: []map[string]string{first, other}, landed: "A"},
		{name: "the release records a candidate of each kind", main: []map[string]string{first}, landed: "A", options: both},
		{name: "the release has a subject of its own", main: []map[string]string{first}, landed: "A", subject: "Three in one"},
		{name: "the release has a version", version: "1.6.0", main: []map[string]string{first, other}, landed: "A"},
		{name: "one stands on it", onA: last, main: []map[string]string{first}, landed: "A", moves: "B"},
		{name: "a chain stands on it", onA: last, chain: true, main: []map[string]string{first, other}, landed: "A", moves: "BC"},
		// A member whose lines main changed again is not named, and its stamp says that it does not apply.
		{name: "two that change one line", onA: second, main: []map[string]string{first, second}, landed: "B", again: "S2"},
		// No commit of main has the release's tree.
		{name: "every member", main: []map[string]string{first, other, {"b": "b\n"}, {"c": "c\n"}}, landed: "ABC", options: both},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			l := newLeadLab(t)
			a := l.one(l.base, "A", first)
			b := l.one(l.base, "B", map[string]string{"b": "b\n"})
			if c.onA != nil {
				b = l.one(a, "B", c.onA)
			}
			under := l.base
			if c.chain {
				under = b
			}
			members := []string{a, b, l.one(under, "C", map[string]string{"c": "c\n"})}
			var version []string
			if c.version != "" {
				version = []string{"--version", c.version}
				members[2] = l.member("C", "", "", map[string]string{"c": "c\n"})
			}
			var given []string
			if c.subject != "" {
				dir := t.TempDir()
				put(t, base.World{Root: dir}, "subject", c.subject+"\n")
				given = []string{"--subject-file", dir + "/subject"}
			}
			l.want(LeadStamp, 0, "", append(append(append(append(version, "--branch", "r"), given...), c.options...), members...)...)
			main := l.base
			for _, files := range c.main {
				main = l.commit(main, "landed (#5)\n", files)
			}
			l.moveMain(main)
			state := func() string {
				return l.state("r/stamp") + l.state("r/branch") + l.state("r/base") + l.state("r/members") + l.git("-C", l.home+"/r/tree", "rev-parse", "HEAD")
			}
			was, at := state(), len(l.c.Stderr())
			l.want(LeadRestack, 1, "R1", "--branch", "s")
			said := l.c.Stderr()[at:]
			if state() != was || l.there(l.home+"/s") {
				t.Errorf("the refusal changed the release: %q, it was %q", state(), was)
			}
			var left []string // the others as the command names them
			for i, m := range members {
				name := "ABC"[i : i+1]
				is := strings.Contains(said, "  | "+leadShort(m)+" "+name+"\n")
				if c.version != "" && i == 2 {
					is = strings.Contains(said, "  | "+leadShort(m))
				}
				if is != strings.Contains(c.landed, name) {
					t.Errorf("member %s is named: %v\n%s", name, is, said)
				}
				if !strings.Contains(c.landed, name) {
					if strings.Contains(c.moves, name) {
						m = "<new sha of " + leadShort(m) + ">"
					}
					left = append(left, m)
				}
			}
			told := "  | the release records candidates; give each one that still holds for the remaining members to that stamp again, before the members:\n" +
				"  |   --consumer-candidate " + discharged + "\n  |   --not-discharged " + named + "\n"
			if shown := len(c.options) > 0 && len(left) > 0; strings.Contains(said, told) != shown || strings.Contains(said, "candidate") != shown {
				t.Errorf("the candidates are shown, want %v:\n%s", shown, said)
			}

			keep := "  | --subject-file gives that stamp the recorded subject again; without it the first remaining member's is taken. The recorded one: " + c.subject + "\n"
			if shown := c.subject != ""; strings.Contains(said, keep) != shown || strings.Contains(said, "--subject-file") != shown {
				t.Errorf("the recorded subject is shown, want %v:\n%s", shown, said)
			}
			steps, wait := "", ""
			if c.moves != "" {
				wait = "after the new shas are there: "
				steps = "  | a remaining member stands on one that landed, so these move first, in this order; the void waits until the new shas are there:\n" +
					"  |   git rebase --onto " + main + " " + a + " " + b + "   (run by the owner of " + leadShort(b) + ")\n"
			}
			if c.moves == "BC" {
				steps += "  |   git rebase --onto <new sha of " + leadShort(b) + "> " + b + " " + members[2] + "   (run by the owner of " + leadShort(members[2]) + ")\n"
			}
			if !strings.Contains(said, steps) || strings.Count(said, "git rebase") != len(c.moves) {
				t.Errorf("the moves of %q are not told as\n%s\nbut\n%s", c.moves, steps, said)
			}

			// The remedy, typed, with the options that are shown.
			var moved []string // a place in the command, and the sha that comes there
			for _, s := range strings.Split(said, "\n") {
				if s, ok := strings.CutPrefix(s, "  |   git "); ok {
					s, _, _ = strings.Cut(s, "   (")
					words := strings.Fields(strings.NewReplacer(moved...).Replace(s))
					l.git(words...)
					moved = append(moved, "<new sha of "+leadShort(words[len(words)-1])+">", l.rev("HEAD"))
					l.git("checkout", "-q", "--detach", l.base)
				}
			}
			_, fix, _ := strings.Cut(said, "remedy: ")
			void, stamp, more := strings.Cut(strings.TrimSuffix(fix, "\n"), ", then ")
			if void != wait+LeadVoidVerb+" --release r" || more != (len(left) > 0) {
				t.Fatalf("the remedy: %q", fix)
			}
			l.want(LeadVoid, 0, "", strings.Fields(strings.TrimPrefix(void, wait+LeadVoidVerb))...)
			if !more {
				return
			}
			if !strings.HasSuffix(stamp, " --branch <new name> "+strings.Join(left, " ")) {
				t.Fatalf("the remedy: %q", fix)
			}
			words := strings.Fields(strings.NewReplacer(append(moved, "<new name>", "s")...).Replace(strings.TrimPrefix(stamp, LeadStampVerb)))
			var options []string
			for _, s := range strings.Split(said, "\n") {
				if o, ok := strings.CutPrefix(s, "  |   --"); ok {
					options = append(options, strings.Fields("--"+o)...)
				}
			}
			words = append(append(options, given...), words...)
			if c.again != "" {
				l.want(LeadStamp, 1, c.again, words...)
				return
			}
			sha := l.want(LeadStamp, 0, "", words...).Values["stamp"]
			message := l.git("log", "-1", "--format=%B", sha)
			if c.subject != "" && !strings.HasPrefix(message, c.subject+"\n") {
				t.Errorf("the recorded subject was given again, and the message is %q", message)
			}
			for _, line := range []string{"Consumer candidate: " + discharged, "Not-discharged: " + named} {
				if strings.Contains("\n"+message+"\n", "\n"+line+"\n") != (len(c.options) > 0) {
					t.Errorf("the message of the new stamp and the line %q: %q", line, message)
				}
			}
			if l.rev(sha+"^") != main || l.file(sha, "c") != "c\n" || !strings.Contains(message, "== C ==") || strings.Contains(message, "== A ==") {
				t.Errorf("the new stamp stands on %s, want %s; its message is %q", l.rev(sha+"^"), main, message)
			}
		})
	}
}

// The nearest misses: no member landed, so the release goes onto main with all of them, moved or stamped again.
func TestLeadRestackWithNoLandedMember(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		members func(l *leadLab) []string
		main    map[string]string
		moved   string
		dir     string // where the release stands then
	}{
		{"main changed something else", func(l *leadLab) []string { return []string{l.one(l.base, "A", map[string]string{"a": "a\n"})} }, map[string]string{"z": "z\n"}, "no", "s"},
		{"a member that changes nothing on the old base either", func(l *leadLab) []string {
			a := l.one(l.base, "A", map[string]string{"tool.txt": "A\nb\nc\nd\ne\n"})
			return []string{a, l.one(a, "B", map[string]string{"tool.txt": "a\nb\nc\nd\ne\n"}), l.one(l.base, "C", map[string]string{"c": "c\n"})}
		}, map[string]string{"z": "z\n"}, "no", "s"},
		{"one of a member's two paths is on main", func(l *leadLab) []string {
			return []string{l.one(l.base, "A", map[string]string{"a": "a\n", "b": "b\n"})}
		}, map[string]string{"a": "a\n"}, "yes", "r"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			l := newLeadLab(t)
			members := c.members(l)
			l.want(LeadStamp, 0, "", append([]string{"--branch", "r"}, members...)...)
			main := l.commit(l.base, "main\n", c.main)
			l.moveMain(main)
			r := l.want(LeadRestack, 0, "", "--branch", "s")
			if r.Values["moved"] != c.moved || l.rev(r.Values["stamp"]+"^") != main || l.state(c.dir+"/members") != strings.Join(members, "\n")+"\n" {
				t.Errorf("%v on %s, members %q", r.Values, main, l.state(c.dir+"/members"))
			}
		})
	}
}

// Main changed the line that the member takes out. A union merge keeps main's line and drops the member's change, by a
// setting or by an attribute; the member has not landed for that, and the stamp of it is refused in its own words.
func TestLeadRestackLandedByAUnion(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, attribute, config, row string }{
		{"by an attribute", "tool.txt merge=union\n", "text", "S3"},
		{"by a setting", "# none\n", "union", "S2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			l := newLeadLab(t)
			l.git("config", "merge.default", c.config)
			l.base = l.commit(l.base, "attributes\n", map[string]string{"." + "gitattributes": c.attribute})
			l.moveMain(l.base)
			l.git("checkout", "-q", "--detach", l.base)
			l.want(LeadStamp, 0, "", "--branch", "r", l.one(l.base, "A", map[string]string{"tool.txt": "b\nc\nd\ne\n"}))
			l.moveMain(l.commit(l.base, "main\n", map[string]string{"tool.txt": "M\nb\nc\nd\ne\n"}))
			l.want(LeadRestack, 1, c.row, "--branch", "s")
		})
	}
}

// When git cannot say whether a member landed, the restack stops with exit 2, and the release stands as it was.
func TestLeadRestackCannotAskOfAMember(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a := l.one(l.base, "A", map[string]string{"a": "a\n"})
	stamp := l.want(LeadStamp, 0, "", "--branch", "r", a).Values["stamp"]
	l.moveMain(l.commit(l.base, "main\n", map[string]string{"z": "z\n"}))
	plain, asked := l.w.Run, 0
	l.w.Run = func(c base.Cmd) base.Out {
		if words := strings.Join(c.Argv, " "); strings.Contains(words, " merge-tree ") && strings.HasSuffix(words, " "+a) {
			asked++
			return base.Out{Exit: 128, Stderr: []byte("no such object\n")}
		}
		return plain(c)
	}
	at := len(l.c.Stderr())
	l.want(LeadRestack, 2, "", "--branch", "s")
	if said := l.c.Stderr()[at:]; asked != 1 || !strings.Contains(said, "git merge-tree of member "+leadShort(a)+": exit 128: no such object") || l.state("r/stamp") != stamp+"\n" || l.there(l.home+"/s") {
		t.Errorf("asked %d time(s), the stamp %q\n%s", asked, l.state("r/stamp"), said)
	}
	l.w.Run = plain
	l.want(LeadRestack, 0, "", "--branch", "s")
}
