package record

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// SprintTimeOK says whether s is YYYY-MM-DDTHH:MM:SSZ with a month 01 to 12, a day 01 to 31, an hour to
// 23, minutes and seconds to 59. Two such texts compare as their times do.
func SprintTimeOK(s string) bool {
	const shape = "dddd-dd-ddTdd:dd:ddZ"
	if len(s) != len(shape) {
		return false
	}
	for i := 0; i < len(shape); i++ {
		if shape[i] == 'd' && !base.IsDigitC(s[i]) || shape[i] != 'd' && s[i] != shape[i] {
			return false
		}
	}
	two := func(at int) int { return int(s[at]-'0')*10 + int(s[at+1]-'0') }
	mo, dd, hh, mi, ss := two(5), two(8), two(11), two(14), two(17)
	return mo >= 1 && mo <= 12 && dd >= 1 && dd <= 31 && hh <= 23 && mi <= 59 && ss <= 59
}

// SprintVariantOK says whether s is a variant `sprint set` writes: one word of letters, digits, `.`, `_` and `-` that
// begins with a letter or a digit, so that it is read back whole with no quotes and can stand in a command as it is.
// `none` is what a snapshot holds before it has a variant, and is no variant.
func SprintVariantOK(s string) bool { return sprintSetKeyRE.MatchString(s) && s != "none" }

// sprintSetAsk is what the caller of `sprint set` asked for, and what was read of the story it names.
type sprintSetAsk struct {
	Tree      string
	Root      string // the --root of a printed command, "" for none
	Sprint    int
	HasSprint bool // --sprint was given: a printed command repeats it

	Planned string
	Variant string
	Story   string // the --story argument, "" for none
	Add     bool
	Key     string
	Refile  bool // --refile: the entry under the key gets this story's file
	HasAcs  bool
	Acs     []string // the new list; nil for `none`
	Clear   string
	Listed  bool // --listed-in-error: the id goes only when it is proved to be none of the story's, or met

	Stories  string   // the sprint's stories directory, from the root of the tree
	Name     string   // the story file --story leads to, by its name in that directory; "" for none
	Selected []string // the entry keys --story selects by name
	Status   string   // the story file's status, "" for none
	NoStatus string   // why it states none
}

// sprintSetResolve finds an entry's story file: one path, or every candidate; is says that the one is the story
// file asked for, by the file system and not by its name.
type sprintSetResolve func(view string, e SprintEntry) (one string, many []string, is bool)

// sprintSetPlan is the answer. With a refusal nothing is written.
type sprintSetPlan struct {
	Key     string // the entry the story has or gets
	Exit    int
	Refusal []string // each on a line of its own
	Lines   []string
	Writes  []sprintDeriveWrite
}

func sprintSetRefuse(lines ...string) sprintSetPlan {
	return sprintSetPlan{Exit: 1, Refusal: append(lines, "Nothing was written.")}
}

var (
	sprintSetPlain   = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+,-]+$`)
	sprintSetKeyRE   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	sprintSetIndexRE = regexp.MustCompile(`^story-([0-9]+(?:-[0-9]+)*)(?:-.*)?\.md$`)
)

// sprintSetWord is one word of a printed command, quoted unless a shell reads it as it stands.
func sprintSetWord(value string) string {
	if sprintSetPlain.MatchString(value) {
		return value
	}
	if base.ShownName(value) != value {
		return base.ShellControlWord(value)
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// command is the whole line that does what was asked for, after change has changed it.
func (a sprintSetAsk) command(change func(*sprintSetAsk)) string {
	change(&a)
	words := []string{base.Command(SprintSetVerb)}
	add := func(flag, value string) {
		if value != "<id>" && value != "<ids>" {
			value = sprintSetWord(value)
		}
		words = append(words, flag, value)
	}
	if a.Planned != "" {
		add("--planned-close", a.Planned)
	}
	if a.Variant != "" {
		add("--variant", a.Variant)
	}
	if a.Name != "" {
		add("--story", a.Name)
	} else if a.Story != "" {
		add("--story", a.Story)
	}
	if a.Add {
		words = append(words, "--add")
	}
	if a.Key != "" {
		add("--key", a.Key)
	}
	if a.Refile {
		words = append(words, "--refile")
	}
	if a.HasAcs && len(a.Acs) == 0 {
		add("--deferred-acs", "none")
	} else if a.HasAcs {
		add("--deferred-acs", strings.Join(a.Acs, ","))
	}
	if a.Clear != "" {
		add("--clear-ac", a.Clear)
	}
	if a.Listed {
		words = append(words, "--listed-in-error")
	}
	if a.HasSprint {
		add("--sprint", fmt.Sprint(a.Sprint))
	}
	if a.Root != "" {
		add("--root", a.Root)
	}
	return "  " + strings.Join(words, " ")
}

// sprintSetAcs reads the value of --deferred-acs.
func sprintSetAcs(s *SprintSchema, value string) (ids []string, why string) {
	if value == "none" {
		return nil, ""
	}
	for _, id := range strings.Split(value, ",") {
		switch {
		case base.EqualFoldASCII(id, "none"):
			return nil, "`none` is written alone and in small letters; it stands for no id"
		case !s.DeferredIDRE.MatchString(id):
			return nil, fmt.Sprintf("%q is not an AC id. Give the ids with a comma and no space between them, or the word `none`", id)
		case slices.Contains(ids, id):
			return nil, "the id " + id + " is given twice"
		}
		ids = append(ids, id)
	}
	return ids, ""
}

// sprintSetKey is the entry key a story file's name gives: the index is the leading run of all-digit components
// after `story-`. "" for a name with no such run.
func sprintSetKey(sprint int, name string) string {
	m := sprintSetIndexRE.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return fmt.Sprintf("story-%d-%s", sprint, m[1])
}

// sprintSetText is a view being edited: its lines, each with its own line end.
type sprintSetText struct{ lines, ends []string }

// insert puts lines before line at, with the line end of the file's first line. The state of the last line end
// stays.
func (x *sprintSetText) insert(at int, add ...string) {
	style := x.ends[0]
	if style == "" {
		style = "\n"
	}
	ends := make([]string, len(add))
	for i := range ends {
		ends[i] = style
	}
	if at == len(x.lines) {
		x.ends[at-1], ends[len(ends)-1] = style, ""
	}
	x.lines, x.ends = slices.Insert(x.lines, at, add...), slices.Insert(x.ends, at, ends...)
}

func (x *sprintSetText) remove(at int) {
	x.lines, x.ends = slices.Delete(x.lines, at, at+1), slices.Delete(x.ends, at, at+1)
	x.ends[len(x.ends)-1] = ""
}

func sprintSetBlank(ln string) bool {
	t := sprintLStrip(ln)
	return t == "" || t[0] == '#'
}

func sprintSetIndent(ln string) string { return ln[:len(ln)-len(sprintLStrip(ln))] }

// sprintSetComment is the comment of a value and the blanks before it; "" and "" for a value with none.
func sprintSetComment(value string) (blanks, comment string) {
	i := 0
	if value != "" && (value[0] == '"' || value[0] == '\'') {
		if end := strings.IndexByte(value[1:], value[0]); end >= 0 {
			i = end + 2
		}
	}
	for ; i < len(value); i++ {
		if value[i] == '#' && (i == 0 || base.IsBlank(value[i-1])) {
			from := i
			for from > 0 && base.IsBlank(value[from-1]) {
				from--
			}
			return value[from:i], value[i:]
		}
	}
	return "", ""
}

// sprintSetTop writes a top-level field, the planned close or the variant: over the one line at column 0, or directly
// after the top status line.
func sprintSetTop(s *SprintSchema, x *sprintSetText, name, value string) (note, refusal string) {
	field := name + ":"
	at, status := -1, -1
	for i, ln := range x.lines {
		if x.ends[i] == "\r" {
			return "", fmt.Sprintf("line %d ends in a carriage return alone, and the check that reads `%s` does not end a line there. Give the file line feeds", i+1, field)
		}
		if strings.HasPrefix(ln, field) {
			if at >= 0 {
				return "", fmt.Sprintf("`%s` stands at column 0 on lines %d and %d. Take one away", field, at+1, i+1)
			}
			at = i
		}
		if status < 0 && s.StatusRE.MatchString(ln) {
			status = i
		}
	}
	line := field + " " + value
	if at < 0 {
		if status < 0 {
			return "", "there is no top-level `status:` line to write `" + field + "` after"
		}
		x.insert(status+1, line)
		return field + " (absent) -> " + value, ""
	}
	old := x.lines[at]
	rest, same := strings.CutPrefix(old, line)
	if blanks, comment := sprintSetComment(rest); same && (base.TrimBlank(rest) == "" || comment != "" && strings.HasSuffix(blanks, " ") && len(blanks)+len(comment) == len(rest)) {
		return "", ""
	}
	if _, comment := sprintSetComment(base.TrimBlank(old[len(field):])); comment != "" {
		line += " " + comment
	}
	x.lines[at] = line
	return field + " was `" + base.TrimBlank(old[len(field):]) + "`, now " + value, ""
}

// sprintSetBody is one entry's lines as the reader takes them, by line number from 0.
type sprintSetBody struct {
	Key    string // the white space before the key
	Field  string // the white space before a field: the first field's own, else the key's and two spaces
	Status int    // the line a new field goes after: the status line, else the key's
	Heads  []int  // every deferred_acs line, at any indent
	Old    []int  // those and every line their values go on over
	Files  []int  // every file line at the entry's field indent
	Last   int    // the entry's last line, a comment deeper than the key included
}

func sprintSetBodyOf(s *SprintSchema, lines []string, key int) sprintSetBody {
	ws := sprintSetIndent(lines[key])
	b := sprintSetBody{Key: ws, Field: ws + "  ", Status: key, Last: key}
	entry, field := sprintIndent(lines[key]), -1
	in, flow, at := false, false, 0 // inside the value of the deferred_acs line at indent at
	for i := key + 1; i < len(lines); i++ {
		ln := lines[i]
		if sprintSetBlank(ln) {
			if sprintStrip(ln) != "" && sprintIndent(ln) > entry {
				b.Last = i
			}
			continue
		}
		t, indent := sprintLStrip(ln), sprintIndent(ln)
		if in && (t[0] == '-' && (len(t) == 1 || base.IsBlank(t[1]))) {
			b.Old, b.Last = append(b.Old, i), i
			continue
		}
		if in && flow && indent == 0 && !sprintTopScalarRE.MatchString(ln) {
			b.Old = append(b.Old, i) // the guard then refuses: a line at column 0 ends the block for every reader
			in = !strings.Contains(ln, "]")
			continue
		}
		if indent == 0 || indent == entry && s.StoryKeyRE.MatchString(ln) {
			break
		}
		b.Last = i
		fm := s.StoryFieldRE.FindStringSubmatch(ln)
		if fm != nil && field < 0 && indent > entry {
			field, b.Field = indent, sprintSetIndent(ln)
		}
		if fm != nil && fm[2] == "deferred_acs" {
			b.Heads, b.Old = append(b.Heads, i), append(b.Old, i)
			v := sprintStripValue(fm[3])
			flow, at = strings.HasPrefix(v, "["), indent
			in = !flow || !strings.Contains(v, "]")
			continue
		}
		if in && (fm == nil && (flow || indent > at) || !flow && indent > at && indent != field) {
			b.Old = append(b.Old, i)
			in = !flow || !strings.Contains(ln, "]")
			continue
		}
		in = false
		if fm != nil && indent == field && fm[2] == "status" && b.Status == key {
			b.Status = i
		}
		if fm != nil && indent == field && fm[2] == "file" {
			b.Files = append(b.Files, i)
		}
	}
	return b
}

// sprintSetDeferral writes the list as one line and takes every line of the old value away. The new line stands
// where the old one did, with its comment, when that was at the entry's field indent; else after the status line.
func sprintSetDeferral(s *SprintSchema, x *sprintSetText, key int, list string) (old []string) {
	b := sprintSetBodyOf(s, x.lines, key)
	for _, i := range b.Old {
		old = append(old, x.lines[i])
	}
	place := len(b.Old) > 0 && sprintIndent(x.lines[b.Old[0]]) == sprintIndent(b.Field+"x")
	for i := len(b.Old) - 1; i >= 0; i-- {
		if i > 0 || !place {
			x.remove(b.Old[i])
		}
	}
	if !place {
		b = sprintSetBodyOf(s, x.lines, key)
		x.insert(b.Status+1, b.Field+"deferred_acs: "+list)
		return old
	}
	at := b.Old[0]
	blanks, comment := sprintSetComment(s.StoryFieldRE.FindStringSubmatch(x.lines[at])[3])
	if !strings.HasSuffix(blanks, " ") {
		blanks = " "
	}
	line := sprintSetIndent(x.lines[at]) + "deferred_acs: " + list
	if comment != "" {
		line += blanks + comment
	}
	x.lines[at] = line
	return old
}

// sprintSetRefile writes the entry's `file:` over the one that is there, its comment kept, or after the entry's last line.
func sprintSetRefile(s *SprintSchema, x *sprintSetText, key int, rel string) (note, refusal string) {
	b := sprintSetBodyOf(s, x.lines, key)
	if len(b.Files) == 0 {
		x.insert(b.Last+1, b.Field+"file: "+sprintYAMLScalar(rel))
		return "file: (absent) -> " + rel, ""
	}
	at := b.Files[0]
	if len(b.Files) > 1 {
		return "", fmt.Sprintf("the entry has `file:` on lines %d and %d. Take one away", at+1, b.Files[1]+1)
	}
	for i := at + 1; i <= b.Last; i++ {
		if !sprintSetBlank(x.lines[i]) {
			if sprintIndent(x.lines[i]) > sprintIndent(x.lines[at]) {
				return "", fmt.Sprintf("the `file:` on line %d goes on over line %d. Give it one line", at+1, i+1)
			}
			break
		}
	}
	m := sprintFieldLineRE.FindStringSubmatch(x.lines[at])
	sep := m[2]
	if sep == "" {
		sep = " "
	}
	line := m[1] + sep + sprintYAMLScalar(rel)
	if blanks, comment := sprintSetComment(m[3]); comment != "" {
		if !strings.HasSuffix(blanks, " ") {
			blanks = " "
		}
		line += blanks + comment
	}
	x.lines[at] = line
	return "file: was `" + base.TrimBlank(m[3]) + "`, now " + rel, ""
}

// sprintSetNoStories is a `stories:` line that holds an empty value of one line, and the comment beside it.
var sprintSetNoStories = regexp.MustCompile(`^stories:(?:[ \t]*(?:\{[ \t]*\}|\[[ \t]*\])|[ \t]+(?:~|null|Null|NULL))[ \t]*?([ \t]+#.*)?$`)

// sprintSetEntry adds an entry after the last indented line of the stories block. A file with no `stories:` gets that line
// at its end, and an empty value on the line is taken off it; opened then says so.
func sprintSetEntry(s *SprintSchema, x *sprintSetText, f SprintFile, key string, fields []string) (opened, refusal string) {
	start := -1
	for i, ln := range x.lines {
		if !strings.HasPrefix(ln, "stories:") {
			continue
		}
		if start >= 0 {
			return "", fmt.Sprintf("`stories:` stands at column 0 on lines %d and %d. Take one away", start+1, i+1)
		}
		start = i
	}
	if start < 0 {
		start = len(x.lines)
		if x.lines[start-1] == "" {
			start--
		}
		x.insert(start, "stories:")
		opened = "stories: (absent) -> added at the end of the file"
	} else if m := sprintSetNoStories.FindStringSubmatch(x.lines[start]); m != nil && !sprintSetUnder(x.lines[start+1:]) {
		opened = "stories: was `" + base.TrimBlank(x.lines[start][len("stories:"):]) + "`, now a block"
		x.lines[start] = "stories:" + m[1]
	} else if !s.StoriesRE.MatchString(x.lines[start]) {
		return "", fmt.Sprintf("line %d, `%s`, opens no block that an entry can stand in. Make that line `stories:` alone", start+1, x.lines[start])
	}
	if f.StoriesState == SprintNoEntries {
		return "", fmt.Sprintf("the block under `stories:` on line %d holds lines and no entry that a reader takes: it is a list, or its indents are wrong. Make it a mapping by story key", start+1)
	}
	keyWS, fieldWS := "  ", "    "
	if n := len(f.Entries); n > 0 {
		b := sprintSetBodyOf(s, x.lines, f.Entries[n-1].Line-1)
		keyWS, fieldWS = b.Key, b.Field
	}
	at := start + 1
	for i := at; i < len(x.lines); i++ {
		indented := sprintIndent(x.lines[i]) > 0 && sprintStrip(x.lines[i]) != ""
		if !indented && !sprintSetBlank(x.lines[i]) {
			break
		}
		if indented {
			at = i + 1
		}
	}
	add := []string{keyWS + key + ":"}
	for _, l := range fields {
		add = append(add, fieldWS+l)
	}
	x.insert(at, add...)
	return opened, ""
}

// sprintSetUnder says whether the first line that holds more than a comment is an indented one.
func sprintSetUnder(lines []string) bool {
	for _, ln := range lines {
		if !sprintSetBlank(ln) {
			return sprintIndent(ln) > 0
		}
	}
	return false
}

// sprintSetWant is what the guard holds the new text of a view against.
type sprintSetWant struct {
	Planned string            // "" for as before
	Variant string            // "" for as before
	Key     string            // the entry written, "" for none
	Fields  map[string]string // its fields
	Acs     []string          // its list, when the list was written
	HasAcs  bool
	Stories bool // the `stories:` line was added, or an empty value taken off it
}

// sprintSetGuard reads the new text as every reader does. What was asked for must be there, and every other entry,
// top-level line and close block as before. "" when that holds.
func sprintSetGuard(s *SprintSchema, was, now SprintFile, want sprintSetWant) string {
	if now.Unanswered != nil || now.Sprint != was.Sprint || now.Status != was.Status {
		return "the sprint number or the status would read otherwise"
	}
	top := func(f SprintFile) (lines []string) {
		for _, ln := range strings.Split(f.Text, "\n") {
			if ln != "" && !base.IsBlank(ln[0]) && (want.Planned == "" || !strings.HasPrefix(ln, "planned_close:")) && (want.Variant == "" || !strings.HasPrefix(ln, "variant:")) && !(want.Stories && strings.HasPrefix(ln, "stories:")) {
				lines = append(lines, ln)
			}
		}
		return lines
	}
	planned := was.PlannedClose
	if want.Planned != "" {
		planned = want.Planned
	}
	variant := was.Variant
	if want.Variant != "" {
		variant = want.Variant
	}
	if !slices.Equal(top(was), top(now)) || now.PlannedClose != planned || now.Variant != variant {
		return "a top-level line would read otherwise"
	}
	if !slices.EqualFunc(was.Housekeeping, now.Housekeeping, func(a, b SprintHousekeeping) bool {
		return a.Sprint == b.Sprint && maps.Equal(a.Fields, b.Fields)
	}) {
		return "a close block would read otherwise"
	}
	var target []SprintEntry
	rest := func(f SprintFile, keep bool) (out []SprintEntry) {
		for _, e := range f.Entries {
			if want.Key != "" && e.Key == want.Key {
				if keep {
					target = append(target, e)
				}
				continue
			}
			out = append(out, e)
		}
		return out
	}
	if !slices.EqualFunc(rest(was, false), rest(now, true), func(a, b SprintEntry) bool {
		return a.Key == b.Key && maps.Equal(a.Fields, b.Fields) && (a.DeferredMisindent == "") == (b.DeferredMisindent == "")
	}) {
		return "another entry would read otherwise"
	}
	if want.Key == "" {
		return ""
	}
	if len(target) != 1 || !maps.Equal(target[0].Fields, want.Fields) {
		return "the entry `" + want.Key + "` would not read as it was asked for"
	}
	if want.HasAcs {
		if state, ids, _ := sprintDeferred(s, target[0]); state != sprintDeferOK || !slices.Equal(ids, want.Acs) {
			return "the `deferred_acs` of `" + want.Key + "` would not read as it was asked for"
		}
	}
	return ""
}

// sprintSetLeads says where an entry leads, for a refusal.
func sprintSetLeads(one string, many []string) string {
	switch {
	case one != "":
		return "it leads to " + one
	case len(many) > 0:
		return fmt.Sprintf("it leads to %d files (%s)", len(many), strings.Join(many, ", "))
	}
	return "it leads to no story file"
}

// sprintSetTarget decides the one key the story has or gets, the same in every view.
func sprintSetTarget(views []sprintStoryView, ask sprintSetAsk, resolve sprintSetResolve) (key string, refusal []string) {
	var keys, where, other []string
	for _, v := range views {
		n := 0
		for _, e := range v.File.Entries {
			one, many, is := resolve(v.View, e)
			if ask.Name == "" && sprintIn(ask.Selected, e.Key) || ask.Name != "" && is {
				n++
				where = append(where, fmt.Sprintf("`%s` (%s, line %d)", e.Key, v.View, e.Line))
				if !sprintIn(keys, e.Key) {
					keys = append(keys, e.Key)
				}
			} else if sprintIn(ask.Selected, e.Key) {
				other = append(other, fmt.Sprintf("The entry `%s` (%s, line %d) goes by that name, but %s.", e.Key, v.View, e.Line, sprintSetLeads(one, many)))
			}
		}
		if n > 1 {
			return "", []string{fmt.Sprintf("--story %s selects more than one entry: %s. One story has one entry in a view: take the others away.", ask.Story, strings.Join(where, ", "))}
		}
	}
	if len(keys) > 1 {
		return "", []string{fmt.Sprintf("--story %s selects more than one key: %s. Give the story one key in both views.", ask.Story, strings.Join(where, ", "))}
	}
	if len(keys) == 1 {
		if ask.Key != "" && ask.Key != keys[0] {
			return "", []string{fmt.Sprintf("the story already has an entry, %s: --key %s would give it a second one.", strings.Join(where, ", "), ask.Key)}
		}
		return keys[0], nil
	}
	if !ask.Add {
		if ask.Name == "" {
			return "", []string{fmt.Sprintf("--story %s selects no entry, and it names no story file in %s.", ask.Story, ask.Stories)}
		}
		out := append([]string{fmt.Sprintf("no entry leads to the story file %s.", ask.Name)}, other...)
		return "", append(out, "To add the entry:", ask.adding())
	}
	if ask.Key != "" {
		return ask.Key, nil
	}
	if key = sprintSetKey(ask.Sprint, ask.Name); key == "" {
		return "", []string{fmt.Sprintf("the name %s gives no index: it is not `story-<digits>[-<slug>].md`. Name the entry's key:", ask.Name),
			ask.command(func(a *sprintSetAsk) { a.Key = "<id>" })}
	}
	return key, nil
}

// adding is the command that adds the entry. --clear-ac does not go with it: a new entry holds no id.
func (a sprintSetAsk) adding() string {
	return a.command(func(a *sprintSetAsk) { a.Add, a.Clear, a.Listed = true, "", false })
}

// deriving is the command that takes the entry's status from the story file.
func (a sprintSetAsk) deriving() string {
	line := "  " + base.Command(SprintDeriveVerb, "--story", sprintSetWord(a.Name))
	if a.HasSprint {
		line += fmt.Sprintf(" --sprint %d", a.Sprint)
	}
	if a.Root != "" {
		line += " --root " + sprintSetWord(a.Root)
	}
	return line
}

// sprintSetList is the list an entry holds now. bad says why it is no list, two lines of it included: the reader
// takes the last of two, and an id on the first would go unseen.
func sprintSetList(s *SprintSchema, lines []string, e SprintEntry) (ids []string, bad string) {
	if heads := sprintSetBodyOf(s, lines, e.Line-1).Heads; len(heads) > 1 {
		return nil, fmt.Sprintf("it stands on %d lines, %d and %d among them", len(heads), heads[0]+1, heads[1]+1)
	}
	state, ids, why := sprintDeferred(s, e)
	if state == sprintDeferMalformed {
		return nil, why
	}
	return ids, ""
}

func sprintSetInline(ids []string) string { return "[" + strings.Join(ids, ", ") + "]" }

// sprintSetFind is the one entry of a view under a key; n is how many there are.
func sprintSetFind(f SprintFile, key string) (e SprintEntry, n int) {
	for _, x := range f.Entries {
		if x.Key == key {
			if n == 0 {
				e = x
			}
			n++
		}
	}
	return e, n
}

// sprintSetTaken is the way out where the key that --add would write leads elsewhere: --refile when every view would take
// it, and another key when no view has the story under this one.
func sprintSetTaken(s *SprintSchema, all, views []sprintStoryView, ask sprintSetAsk, key, one string, resolve sprintSetResolve) (out []string) {
	if one == "" {
		whole, alone := ask, ask
		whole.Refile, alone.Refile = true, true
		alone.Planned, alone.Variant, alone.HasAcs, alone.Acs = "", "", false, nil
		if p := sprintSetDecide(s, all, alone, resolve); p.Refusal == nil && sprintSetDecide(s, all, whole, resolve).Refusal == nil {
			out = append(out, "If that entry is this story's, give it this story's file:", whole.command(func(*sprintSetAsk) {}))
		} else if p.Refusal == nil {
			out = append(out, "If that entry is this story's, give it this story's file, and then make the first call again:", alone.command(func(*sprintSetAsk) {}), ask.command(func(*sprintSetAsk) {}))
		} else {
			out = append(out, "--refile cannot give it this story's file: "+p.Refusal[0])
		}
	}
	ask.Refile = false
	for _, v := range views {
		if e, n := sprintSetFind(v.File, key); n > 0 {
			if _, _, is := resolve(v.View, e); is {
				return append(out, fmt.Sprintf("No other key can be given: this story has the key `%s` in %s.", key, v.Path))
			}
		}
	}
	return append(out, "If it is another story's, name another key:", ask.command(func(a *sprintSetAsk) { a.Key = "<id>" }))
}

// sprintSetDecide decides every view's new bytes. Every refusal is decided over both views before either is written.
func sprintSetDecide(s *SprintSchema, all []sprintStoryView, ask sprintSetAsk, resolve sprintSetResolve) sprintSetPlan {
	const verb = "sprint set"
	var unread sprintVerdict
	if sprintUnreadDecide(verb, all, &unread) {
		return sprintSetPlan{Exit: unread.Exit, Refusal: unread.Lines}
	}
	var views []sprintStoryView
	for _, v := range all {
		if !v.There {
			continue
		}
		if !v.File.HasSprint {
			known := ask.HasSprint || slices.ContainsFunc(all, func(o sprintStoryView) bool { return o.There && o.File.HasSprint })
			return sprintSetRefuse(sprintNoSprintLine(v.Path, ask.Sprint, known)...)
		}
		if v.File.Sprint != ask.Sprint {
			return sprintSetRefuse(fmt.Sprintf("%s holds sprint %d, not %d.", v.Path, v.File.Sprint, ask.Sprint))
		}
		views = append(views, v)
	}
	if len(views) == 0 {
		return sprintSetRefuse("there is no status file in " + ask.Tree + ". A sprint is rolled first (`" + sprintRollFirst(ask.Sprint, ask.Sprint > 0, ask.Root) + "`).")
	}

	key := ""
	rel := ask.Stories + "/" + ask.Name
	if ask.Story != "" {
		if ask.Add {
			switch {
			case ask.Name == "":
				return sprintSetRefuse(fmt.Sprintf("--story %s names no story file in %s. Give the story file's name.", ask.Story, ask.Stories))
			case ask.Status == "":
				return sprintSetRefuse(fmt.Sprintf("%s states no status: %s.", rel, ask.NoStatus))
			case base.ShownName(ask.Name) != ask.Name || base.ShownName(ask.Status) != ask.Status:
				return sprintSetRefuse(fmt.Sprintf("the name or the status of %q holds a control character or is not UTF-8: %q.", rel, ask.Status))
			}
		}
		var refusal []string
		if key, refusal = sprintSetTarget(views, ask, resolve); refusal != nil {
			return sprintSetRefuse(refusal...)
		}
	}

	type held struct {
		e      SprintEntry
		there  bool
		refile bool
		ids    []string
		bad    string
	}
	now := make([]held, len(views))
	holds := false // a view holds the id to clear
	var dropped []string
	for i, v := range views {
		if key == "" {
			break
		}
		if e, n := sprintSetFind(v.File, "deferred_acs"); n > 0 {
			return sprintSetRefuse(fmt.Sprintf("%s, line %d: a `deferred_acs:` at the indent of the story keys reads as a story of that name. Move it into its entry.", v.Path, e.Line))
		}
		e, n := sprintSetFind(v.File, key)
		if n > 1 {
			return sprintSetRefuse(fmt.Sprintf("%s holds the key `%s` %d times. Take the others away.", v.Path, key, n))
		}
		if n == 0 {
			if !ask.Add && ask.Clear == "" {
				if ask.Name == "" {
					return sprintSetRefuse(fmt.Sprintf("%s has no entry `%s`, and that entry leads to no story file of this sprint, so none can be added.", v.Path, key))
				}
				return sprintSetRefuse(fmt.Sprintf("%s has no entry `%s`. To add it:", v.Path, key), ask.adding())
			}
			continue
		}
		h := held{e: e, there: true}
		if ask.Name != "" {
			if one, many, is := resolve(v.View, e); !is && ask.Refile && one == "" {
				h.refile = true
			} else if !is {
				out := []string{fmt.Sprintf("the key `%s` is taken in %s, line %d, and does not lead to %s: %s.", key, v.Path, e.Line, rel, sprintSetLeads(one, many))}
				if ask.Add {
					out = append(out, sprintSetTaken(s, all, views, ask, key, one, resolve)...)
				}
				return sprintSetRefuse(out...)
			}
		}
		if ask.HasAcs || ask.Clear != "" || ask.Add {
			lines, _ := sprintSplit(string(v.File.Raw))
			h.ids, h.bad = sprintSetList(s, lines, e)
		}
		if ask.Clear != "" && h.bad != "" {
			return sprintSetRefuse(fmt.Sprintf("the `deferred_acs` of `%s` in %s is not one list, so no id can be taken out of it: %s. Write the whole list; <ids> is what the merged QA verdict defers, a comma between two ids, or `none`:", key, v.Path, h.bad),
				ask.command(func(a *sprintSetAsk) { a.Clear, a.Listed, a.HasAcs, a.Acs = "", false, true, []string{"<ids>"} }))
		}
		holds = holds || ask.Clear != "" && sprintIn(h.ids, ask.Clear)
		if ask.HasAcs {
			for _, id := range h.ids {
				if !sprintIn(ask.Acs, id) && !sprintIn(dropped, id) {
					dropped = append(dropped, id)
				}
			}
		}
		now[i] = h
	}
	if dropped != nil {
		ids := strings.Join(dropped, ", ")
		out := []string{
			fmt.Sprintf("the new list lacks %s, which `%s` still defers.", ids, key),
			fmt.Sprintf("To keep %s, make the same call with the whole list:", ids),
			ask.command(func(a *sprintSetAsk) { a.Acs = append(append([]string{}, a.Acs...), dropped...) }),
			"An id that was listed in error is cleared by itself, and then the first call is made again:",
		}
		if slices.ContainsFunc(now, func(h held) bool { return h.refile }) {
			// An id is cleared in the entry that leads to the story, so the entry gets its file first.
			out = append(out, ask.command(func(a *sprintSetAsk) { a.Planned, a.Variant, a.HasAcs = "", "", false }))
		}
		for _, id := range dropped {
			out = append(out, ask.command(func(a *sprintSetAsk) {
				a.Planned, a.Variant, a.Add, a.Key, a.Refile, a.HasAcs, a.Clear, a.Listed = "", "", false, "", false, false, id, true
			}))
		}
		out = append(out, ask.command(func(*sprintSetAsk) {}))
		return sprintSetRefuse(out...)
	}
	if ask.Clear != "" && !holds {
		return sprintSetRefuse(fmt.Sprintf("no view lists %s in the `deferred_acs` of `%s`.", ask.Clear, key))
	}

	p := sprintSetPlan{Key: key}
	say := func(format string, a ...any) { p.Lines = append(p.Lines, fmt.Sprintf(format, a...)) }
	say("%s: sprint %d, tree %s", verb, ask.Sprint, ask.Tree)
	for _, v := range all {
		if !v.There {
			say("  %-15s no status file on disk: not written", v.View+":")
		}
	}
	for i, v := range views {
		raw := string(v.File.Raw)
		x := &sprintSetText{}
		x.lines, x.ends = sprintSplit(raw)
		want := sprintSetWant{Planned: ask.Planned, Variant: ask.Variant, Key: key}
		h := now[i]
		var notes []string
		if key != "" && h.there {
			want.Fields = maps.Clone(h.e.Fields)
		}
		acs, write := ask.Acs, ask.HasAcs
		if ask.Clear != "" && sprintIn(h.ids, ask.Clear) {
			write = true
			for _, id := range h.ids {
				if id != ask.Clear {
					acs = append(acs, id)
				}
			}
		}
		switch {
		case ask.Add && !h.there:
			fields := []string{"status: " + sprintYAMLScalar(ask.Status)}
			want.Fields = map[string]string{"status": ask.Status, "file": rel}
			if write {
				fields = append(fields, "deferred_acs: "+sprintSetInline(acs))
				want.Fields["deferred_acs"] = sprintSetInline(acs)
				want.Acs, want.HasAcs = acs, true
			}
			fields = append(fields, "file: "+sprintYAMLScalar(rel))
			opened, refusal := sprintSetEntry(s, x, v.File, key, fields)
			if refusal != "" {
				return sprintSetRefuse(v.Path + ": " + refusal + ".")
			}
			if want.Stories = opened != ""; want.Stories {
				notes = append(notes, opened)
			}
			notes = append(notes, fmt.Sprintf("%s: added, status %s, file %s", key, ask.Status, rel))
			if write {
				notes = append(notes, key+": deferred_acs: (absent) -> "+sprintSetInline(acs))
			}
			for _, o := range now {
				if !write && len(o.ids) > 0 {
					notes = append(notes, "the other view defers ACs of this story, and this entry does not yet. To write the list here too:",
						ask.command(func(a *sprintSetAsk) {
							a.Planned, a.Variant, a.Add, a.Key, a.Refile, a.HasAcs, a.Acs = "", "", false, "", false, true, o.ids
						}))
				}
			}
			write = false
		case ask.Add:
			if _, has := h.e.Fields["status"]; !has {
				at := h.e.Line - 1
				x.insert(at+1, sprintSetBodyOf(s, x.lines, at).Field+"status: "+sprintYAMLScalar(ask.Status))
				want.Fields["status"] = ask.Status
				notes = append(notes, fmt.Sprintf("%s: status: (absent) -> %s", key, ask.Status))
			}
			if h.refile {
				note, refusal := sprintSetRefile(s, x, h.e.Line-1, rel)
				if refusal != "" {
					return sprintSetRefuse(v.Path + ": " + refusal + ".")
				}
				want.Fields["file"] = rel
				notes = append(notes, key+": "+note)
			}
		}
		if write {
			list := sprintSetInline(acs)
			before := sprintJoin(x.lines, x.ends)
			old := sprintSetDeferral(s, x, h.e.Line-1, list)
			want.Fields["deferred_acs"], want.Acs, want.HasAcs = list, acs, true
			if sprintJoin(x.lines, x.ends) != before {
				if len(old) == 0 {
					old = []string{"(absent)"}
				}
				for _, l := range old {
					notes = append(notes, key+": was "+sprintStrip(l))
				}
				notes = append(notes, key+": now deferred_acs: "+list)
			}
		}
		for _, f := range []struct{ name, value, was string }{{"planned_close", ask.Planned, v.File.PlannedClose}, {"variant", ask.Variant, v.File.Variant}} {
			if f.value == "" {
				continue
			}
			note, refusal := sprintSetTop(s, x, f.name, f.value)
			if refusal != "" {
				out := []string{v.Path + ": " + refusal + "."}
				if !v.File.HasStatus && f.was == "" {
					out = append(out, sprintNoStatusLine(v.Path)...)
				}
				return sprintSetRefuse(out...)
			}
			if note != "" {
				notes = append(notes, note)
			}
		}
		if want.Key != "" && want.Fields == nil {
			want.Key = "" // --clear-ac in a view without the entry
		}
		data := sprintJoin(x.lines, x.ends)
		if data == raw {
			say("  %-15s nothing to write: %s", v.View+":", v.Path)
			continue
		}
		file := sprintParseFile(s, []byte(data))
		if why := sprintSetGuard(s, v.File, file, want); why != "" {
			return sprintSetRefuse(fmt.Sprintf("%s cannot be written so that its readers take it as asked: %s. Correct the file.", v.Path, why))
		}
		if ask.Add {
			e, _ := sprintSetFind(file, key)
			if one, many, is := resolve(v.View, e); !is {
				return sprintSetRefuse(fmt.Sprintf("the entry `%s` in %s would not lead to %s: %s, which stands in the way. Move that file.", key, v.Path, rel, sprintSetLeads(one, many)))
			}
		}
		say("  %-15s wrote %s", v.View+":", v.Path)
		for _, n := range notes {
			say("    %s", n)
		}
		p.Writes = append(p.Writes, sprintDeriveWrite{View: v.View, Path: v.Path, Was: raw, Data: data})
	}
	if slices.ContainsFunc(now, func(h held) bool { return h.refile }) {
		say("The entry's `status:` stays as it was. To take it from the story file:")
		say("%s", ask.deriving())
	}
	if len(p.Writes) == 0 {
		say("%s: PASS: nothing to write", verb)
	} else {
		say("%s: PASS: %d view%s written", verb, len(p.Writes), sprintPlural(len(p.Writes), "", "s"))
	}
	return p
}

// sprintSetPick reads which story file of the sprint an argument with no slash leads to, by its name in the sprint's
// stories directory: a file's own name, or an index as every reader of one takes it. "" for none.
func sprintSetPick(arg string, names []string) string {
	if strings.HasSuffix(arg, ".md") {
		if sprintIn(names, arg) {
			return arg
		}
		return ""
	}
	if hits := sprintIndexFiles(names, strings.ReplaceAll(arg, ".", "-")); len(hits) == 1 {
		return hits[0]
	}
	return ""
}

// sprintSetOwn is the name of the sprint's story file that a path would be, "" when the directory holds none.
func sprintSetOwn(p string, names []string) string {
	if n := path.Base(p); sprintIn(names, n) {
		return n
	}
	return ""
}
