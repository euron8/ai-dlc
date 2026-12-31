package state

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
)

// The words story integrate prints, one finding or note a line.
const (
	StoryIntegrateAncestor      = "ANCESTOR"
	StoryIntegrateMerged        = "MERGED"
	StoryIntegrateConflict      = "CONFLICT"
	StoryIntegrateNoRef         = "NO-REF"
	StoryIntegrateLostLine      = "LOST-LINE"
	StoryIntegrateAbsentAtBase  = "ABSENT-AT-BASE"
	StoryIntegrateDupRecord     = "DUP-RECORD"
	StoryIntegrateNoRecord      = "NO-RECORD"
	StoryIntegrateNoRegistry    = "NO-REGISTRY"
	StoryIntegrateUnregistered  = "UNREGISTERED"
	StoryIntegrateSuiteSummary  = "SUITE-SUMMARY"
	StoryIntegrateSuiteOpen     = "SUITE-NOT-FINISHED"
	StoryIntegrateSuiteFail     = "SUITE-FAIL"
	StoryIntegrateSuiteSilent   = "SUITE-SILENT"
	StoryIntegrateSuiteNotReg   = "SUITE-NOT-REGISTRY"
	StoryIntegrateSuiteVacuous  = "SUITE-VACUOUS"
	StoryIntegrateResultPass    = "RESULT PASS"
	StoryIntegrateResultFail    = "RESULT FAIL"
	StoryIntegrateExaminedNone  = "EXAMINED NOTHING"
	StoryIntegrateFindingsKey   = "findings"
	StoryIntegrateExaminedKey   = "examined"
	storyIntegrateRecordHeading = "## Dev Agent Record"
)

// storyIntegrateArgs is what the caller asked for.
type storyIntegrateArgs struct {
	Onto, Base, Registry    string
	Suite, Summary, Sprint  string
	Logs, Stories, Branches []string
}

// storyIntegrateParse reads the arguments. why is the refusal, "" when they can be taken. Of an option given
// twice that takes one value the last counts.
func storyIntegrateParse(args []string) (a storyIntegrateArgs, why string) {
	single := map[string]*string{"--onto": &a.Onto, "--base": &a.Base, "--registry": &a.Registry, "--suite": &a.Suite, "--suite-summary": &a.Summary, "--sprint": &a.Sprint}
	many := map[string]*[]string{"--append-only": &a.Logs, "--story-file": &a.Stories}
	branch := func(v string) string {
		if v == "" || strings.Contains(v, "\n") {
			return "a story branch is empty or holds a line break"
		}
		a.Branches = append(a.Branches, v)
		return ""
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		one, list := single[arg], many[arg]
		switch {
		case arg == "--":
			for _, v := range args[i+1:] {
				if why := branch(v); why != "" {
					return a, why
				}
			}
			i = len(args)
		case one != nil || list != nil:
			if i++; i >= len(args) {
				return a, arg + " needs a value"
			}
			v := args[i]
			if v == "" || strings.Contains(v, "\n") && arg != "--suite" {
				return a, "the value of " + arg + " is empty or holds a line break"
			}
			if (arg == "--story-file" || arg == "--suite-summary") && strings.HasPrefix(v, "-") {
				return a, "the value of " + arg + " starts with a hyphen; give a file of that name as " + base.ShownName("./"+v)
			}
			if one != nil {
				*one = v
			} else {
				*list = append(*list, v)
			}
		case strings.HasPrefix(arg, "-"):
			return a, "unknown option " + base.ShownName(arg)
		default:
			if why := branch(arg); why != "" {
				return a, why
			}
		}
	}
	switch {
	case a.Sprint != "" && !sessionDigits(a.Sprint):
		return a, "--sprint takes a number"
	case a.Base == "" && (len(a.Logs) > 0 || a.Registry != ""):
		return a, "--append-only and --registry need --base"
	case len(a.Branches) == 0 && len(a.Stories) == 0 && len(a.Logs) == 0 && a.Registry == "":
		return a, StoryIntegrateExaminedNone + ": no story branch, --story-file, --append-only or --registry was given; a PASS here would have looked at nothing"
	case (a.Suite == "") != (a.Summary == ""):
		return a, "--suite and --suite-summary <path> are given together"
	case len(a.Branches) > 0 && a.Onto == "":
		return a, "merging story branches needs --onto <sprint-branch|sha>"
	}
	for _, p := range a.Logs {
		if strings.HasPrefix(p, "/") {
			return a, "--append-only takes a path from the top of the tree, not " + base.ShownName(p)
		}
	}
	return a, ""
}

// storyIntegrateSha says whether git's answer is one plain object name.
func storyIntegrateSha(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if (s[i] < '0' || s[i] > '9') && (s[i] < 'a' || s[i] > 'f') {
			return false
		}
	}
	return true
}

// storyIntegrateOnto says whether the merges may land here. short and full are the checked-out branch's two
// names, "" when HEAD is detached; head is HEAD's commit; ontoSha and ontoRef are the commit and the full ref
// name --onto stands for, "" for none. A value that names another branch is refused even at the same commit:
// the merges would land on the branch that is checked out.
func storyIntegrateOnto(onto, short, full, head, ontoSha, ontoRef string) bool {
	if head == "" {
		return false
	}
	if short != "" && short == onto {
		return true
	}
	if ontoSha != head {
		return false
	}
	return !strings.HasPrefix(ontoRef, "refs/heads/") || ontoRef == full
}

// storyIntegrateLines is a text's lines without their ends. A last line with no end is a line.
func storyIntegrateLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// storyIntegrateFields is a NUL-ended list's entries.
func storyIntegrateFields(list string) []string {
	if list == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(list, "\x00"), "\x00")
}

// storyIntegrateChanged is the names in git's NUL-ended short status with no renames: two letters, a blank, the name.
func storyIntegrateChanged(status string) []string {
	var names []string
	for _, s := range storyIntegrateFields(status) {
		names = append(names, s[min(3, len(s)):])
	}
	return names
}

// storyIntegrateRefs is the full names of the refs git looks for under a name, what follows the ref in it left out.
func storyIntegrateRefs(name string) []string {
	if i := strings.IndexAny(name, "^~:"); i >= 0 {
		name = name[:i]
	}
	name, _, _ = strings.Cut(name, "@{")
	if name == "" {
		return nil
	}
	return []string{name, "refs/" + name, "refs/tags/" + name, "refs/heads/" + name, "refs/remotes/" + name, "refs/remotes/" + name + "/HEAD"}
}

// storyIntegrateEntry is a file of git's index: Is is its mode, its object and its stage.
type storyIntegrateEntry struct{ Is, Name string }

func (e storyIntegrateEntry) module() bool { return strings.HasPrefix(e.Is, storyIntegrateModule+" ") }

// storyIntegrateOnDisk is the entries in git's NUL-ended tagged list of its index that have one of the names and that
// a checkout writes: S is one it leaves out.
func storyIntegrateOnDisk(listed string, names []string) []storyIntegrateEntry {
	of := map[string]bool{}
	for _, n := range names {
		of[n] = true
	}
	var entries []storyIntegrateEntry
	for _, l := range storyIntegrateFields(listed) {
		is, name, _ := strings.Cut(l, "\t")
		if tag, is, ok := strings.Cut(is, " "); ok && tag != "S" && of[name] {
			entries = append(entries, storyIntegrateEntry{is, name})
		}
	}
	return entries
}

// storyIntegrateLeftOut is the names in git's NUL-ended tagged list that the index flags as left out of the tree.
func storyIntegrateLeftOut(listed string) map[string]bool {
	out := map[string]bool{}
	for _, l := range storyIntegrateFields(listed) {
		if name, ok := strings.CutPrefix(l, "S "); ok {
			out[name] = true
		}
	}
	return out
}

// storyIntegratePrefixes is the directories a path goes through, the top one first, and then the path.
func storyIntegratePrefixes(p string) []string {
	var out []string
	for i := 0; i < len(p); i++ {
		if p[i] == '/' {
			out = append(out, p[:i])
		}
	}
	return append(out, p)
}

// storyIntegrateChange is one path that differs between two trees.
type storyIntegrateChange struct {
	Path     string
	Status   byte   // git's letter: A added, D deleted, any other is there on both sides
	Old, New string // the two sides' modes
	Blob     string // the new side's object
}

// storyIntegrateModule is the mode of another repository's commit, which has a directory in the working tree that
// a merge makes empty and does not fill.
const storyIntegrateModule = "160000"

// replacesModule says whether the new side has a file or a link where the old one has another repository.
func (c storyIntegrateChange) replacesModule() bool {
	return c.Old == storyIntegrateModule && c.New != storyIntegrateModule && c.Status != 'D'
}

// storyIntegrateChanges reads git's raw list of changes, NUL-ended; ok is false when it is not one.
func storyIntegrateChanges(raw string) (changes []storyIntegrateChange, ok bool) {
	fields := storyIntegrateFields(raw)
	if len(fields)%2 != 0 {
		return nil, false
	}
	for i := 0; i < len(fields); i += 2 {
		is := strings.Split(fields[i], " ") // :<old mode> <new mode> <old name> <new name> <letter>
		if len(is) != 5 || !strings.HasPrefix(is[0], ":") || len(is[4]) != 1 || fields[i+1] == "" {
			return nil, false
		}
		changes = append(changes, storyIntegrateChange{Path: fields[i+1], Status: is[4][0], Old: is[0][1:], New: is[1], Blob: is[3]})
	}
	return changes, true
}

// storyIntegrateStrategy is the setting, as `<key> <value>`, that has git merge into the checked-out branch by a
// strategy or a strategy option, "" for none. settings is git's NUL-ended list, a key, a line end and its value
// each; full is the branch's full ref name. Of pull.twohead the last value counts, of the branch's options every
// one. A word of a value in quotes counts as an option of its own, so a text that only holds one is a strategy too.
func storyIntegrateStrategy(settings, full string) string {
	own := "branch." + strings.TrimPrefix(full, "refs/heads/") + ".mergeoptions"
	bare := strings.NewReplacer("\"", "", "'", "", "\\", "")
	twohead := ""
	for _, s := range storyIntegrateFields(settings) {
		key, value, _ := strings.Cut(s, "\n")
		switch {
		case key == "pull.twohead":
			twohead = value
		case key == own && full != "":
			for _, word := range strings.FieldsFunc(bare.Replace(value), func(c rune) bool { return strings.ContainsRune(base.SpacesC, c) }) {
				if storyIntegrateStrategyWord(word) {
					return key + " " + value
				}
			}
		}
	}
	if twohead != "" && twohead != "ort" && twohead != "recursive" {
		return "pull.twohead " + twohead
	}
	return ""
}

// storyIntegrateStrategyWord says whether an option of git merge names a strategy or a strategy option, cut short
// (`--strat`) or behind other letters (`-ns`) too.
func storyIntegrateStrategyWord(word string) bool {
	if strings.HasPrefix(word, "--") {
		return strings.HasPrefix(word, "--str")
	}
	letters, ok := strings.CutPrefix(word, "-")
	if i := strings.IndexAny(letters, "SmF"); i >= 0 {
		letters = letters[:i] // what follows is that letter's own value
	}
	return ok && strings.ContainsAny(letters, "sX")
}

// storyIntegrateSplit is the entries of a that b holds too, and those it does not, in a's order.
func storyIntegrateSplit(a, b []string) (both, others []string) {
	in := map[string]bool{}
	for _, s := range b {
		in[s] = true
	}
	for _, s := range a {
		if in[s] {
			both = append(both, s)
		} else {
			others = append(others, s)
		}
	}
	return both, others
}

// storyIntegrateBlank says whether a character reads as blank after a heading. A line that ends in one outside ASCII
// looks like the heading and is none.
func storyIntegrateBlank(r rune) bool { return base.IsSpaceEither(r) || r == 0x85 }

// storyIntegrateRecords counts the record headings of a story file: exact, the heading with nothing but plain
// blanks after it, and alike, those and the lines that only look like it.
func storyIntegrateRecords(text string) (exact, alike int) {
	for _, l := range storyIntegrateLines(text) {
		rest, ok := strings.CutPrefix(l, storyIntegrateRecordHeading)
		if !ok {
			continue
		}
		if base.TrimSpaceC(rest) == "" {
			exact++
		}
		rest, _, _ = strings.Cut(rest, "\x00")
		if strings.TrimFunc(rest, storyIntegrateBlank) == "" {
			alike++
		}
	}
	return exact, alike
}

// storyIntegrateRecord is the finding on one story file, "" for none.
func storyIntegrateRecord(file, text string) string {
	exact, alike := storyIntegrateRecords(text)
	switch {
	case alike > 1:
		return fmt.Sprintf("%s %s %d", StoryIntegrateDupRecord, base.ShownName(file), alike)
	case exact == 0:
		return StoryIntegrateNoRecord + " " + base.ShownName(file)
	}
	return ""
}

// storyIntegrateBase is a path's last name.
func storyIntegrateBase(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }

// storyIntegrateIsTest says whether an added path, as git prints it (in quotes when it holds an unusual
// character), is a test file by its name.
func storyIntegrateIsTest(p string) bool {
	b := storyIntegrateBase(strings.TrimPrefix(p, `"`))
	return strings.HasPrefix(b, "test_") || strings.Contains(b, "_test.") || strings.Contains(b, ".test.") || strings.Contains(b, ".spec.")
}

func storyIntegrateNameByte(c byte) bool {
	return base.IsAlnumC(c) || c == '_' || c == '-' || c >= 0x80
}

// storyIntegrateIsText says whether a registry's bytes are text: UTF-8 with no NUL. No name is looked for in
// any other.
func storyIntegrateIsText(text string) bool {
	return utf8.ValidString(text) && !strings.Contains(text, "\x00")
}

// storyIntegrateNames says whether text names the file by its last name, as a whole name: `a_test.go` is not
// named by `aa_test.go`, `a_test.go.old` or `a_test.golden`.
func storyIntegrateNames(text, file string) bool {
	name := storyIntegrateBase(file)
	if name == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return false
		}
		at := from + i
		end := at + len(name)
		before := at == 0 || !storyIntegrateNameByte(text[at-1]) && text[at-1] != '.'
		after := end == len(text) || !storyIntegrateNameByte(text[end]) &&
			(text[end] != '.' || end+1 == len(text) || !storyIntegrateNameByte(text[end+1]))
		if before && after {
			return true
		}
		from = at + 1
	}
}

// storyIntegrateNotOurs says whether a path added to a branch is a file an install or an update put there: the
// installed engine, whose tests are not the project's, or an archived copy.
func storyIntegrateNotOurs(p string) bool {
	engine, _ := base.MapToInstalled("core/scripts/")
	return strings.HasPrefix(p, engine) || strings.HasPrefix(p, base.ArchiveDir+"/")
}

// storyIntegrateUnregistered is the test files among added, and those of them the registry does not name. A file an
// install or an update put there is not counted.
func storyIntegrateUnregistered(added []string, registry string) (tests int, missing []string) {
	for _, p := range added {
		if storyIntegrateNotOurs(p) || !storyIntegrateIsTest(p) {
			continue
		}
		tests++
		if !storyIntegrateNames(registry, p) {
			missing = append(missing, p)
		}
	}
	return tests, missing
}

// storyIntegrateExamined counts what a run looked at.
func storyIntegrateExamined(a storyIntegrateArgs, tests int) string {
	suites := 0
	if a.Suite != "" {
		suites = 1
	}
	return fmt.Sprintf("branches=%d story-files=%d logs=%d test-files=%d suites=%d", len(a.Branches), len(a.Stories), len(a.Logs), tests, suites)
}

// storyIntegrateResult is the last line and the exit.
func storyIntegrateResult(findings int, examined string) (line string, exit int) {
	if findings == 0 {
		return StoryIntegrateResultPass + " examined " + examined, 0
	}
	return fmt.Sprintf("%s %d examined %s", StoryIntegrateResultFail, findings, examined), 1
}

// storyIntegrateStamp opens a provenance block, which ends a story file's record as a heading does.
const storyIntegrateStamp = "<!-- " + prov.Marker

// storyIntegrateParts cuts a story file's records out: each runs from the record heading to the next heading of the
// first or second level, or to a provenance block. record is their lines, blank ones at the end gone, and rest every
// other line that is not blank.
func storyIntegrateParts(text string) (record, rest []string, records int) {
	in := false
	for _, l := range storyIntegrateLines(text) {
		switch after, heading := strings.CutPrefix(l, storyIntegrateRecordHeading); {
		case heading && base.TrimSpaceC(after) == "":
			records++
			in = true
		case strings.HasPrefix(l, "# ") || strings.HasPrefix(l, "## ") || strings.HasPrefix(l, storyIntegrateStamp):
			in = false
		}
		if in {
			record = append(record, l)
		} else if base.TrimSpaceC(l) != "" {
			rest = append(rest, l)
		}
	}
	for len(record) > 0 && base.TrimSpaceC(record[len(record)-1]) == "" {
		record = record[:len(record)-1]
	}
	return record, rest, records
}

// storyIntegrateCopied says whether all that the sprint branch changed of a story file is a copy of the story
// branch's record. was, sprint and tip are the file at the merge base, on the sprint branch and at the story
// branch's tip; held is the file at each commit of the story branch since the base. The tip has a record of its own,
// or the copy would be the only one left.
func storyIntegrateCopied(was, sprint, tip string, held []string) bool {
	for _, text := range []string{was, sprint, tip} {
		if !storyIntegrateIsText(text) {
			return false
		}
	}
	before, old, n := storyIntegrateParts(was)
	got, now, m := storyIntegrateParts(sprint)
	_, _, at := storyIntegrateParts(tip)
	if n > 1 || m != 1 || at != 1 || slices.Equal(before, got) || !slices.Equal(old, now) {
		return false
	}
	return slices.ContainsFunc(held, func(text string) bool {
		had, _, records := storyIntegrateParts(text)
		return records == 1 && slices.Equal(had, got)
	})
}
