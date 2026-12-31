package checks

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// closeTrunkContractKey is the layer contract's line that says where the project's class file is.
const closeTrunkContractKey = "consumer_pr_class_file:"

// closeTrunkEntry is the installed entry file of this program: a validator line whose first word it is runs
// in this process.
const closeTrunkEntry = "scripts" + "/ai-dlc/go/" + "ai-dlc"

type closeTrunkCapture struct {
	Name string
	Pat  closeTrunkPattern
}

type closeTrunkClass struct {
	Name         string
	Paths, Added []closeTrunkPattern
	Captures     []closeTrunkCapture
	Validators   []string // as written, `none` included
	matchable    bool     // a paths: or added: line was there, whether or not its pattern could be taken
}

// closeTrunkTaxonomy is a class file read once. Errs are what is wrong with its declarations; Unusable are
// the patterns this program cannot answer about.
type closeTrunkTaxonomy struct {
	Block, None    bool // there is a block; it is the one word none
	Classes        []closeTrunkClass
	Errs, Unusable []string
}

// closeTrunkClassFile is the class file's path as the layer contract gives it, "" for none: the first line
// that opens with the key counts, an empty one too. Separators around the path are dropped, in any locale's set.
func closeTrunkClassFile(contract string) string {
	for _, l := range record.CloseTextLines(contract) {
		if strings.HasPrefix(l, closeTrunkContractKey) {
			return record.CloseTextStrip(l[len(closeTrunkContractKey):])
		}
	}
	return ""
}

// closeTrunkBlock is every line inside a fence, trimmed, less the blank ones and the comments.
func closeTrunkBlock(text string) []string {
	var out []string
	in := false
	for _, l := range record.CloseTextLines(text) {
		if strings.HasPrefix(l, "```") {
			in = !in
			continue
		}
		if l = base.TrimSpaceC(l); in && l != "" && l[0] != '#' {
			out = append(out, l)
		}
	}
	return out
}

func closeTrunkNameOK(s string) bool {
	for i := 0; i < len(s); i++ {
		letter := s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z'
		if !letter && (i == 0 || !base.IsAlnumC(s[i]) && s[i] != '_') {
			return false
		}
	}
	return s != ""
}

// closeTrunkRefs is every {name} in a validator line, in order, each once.
func closeTrunkRefs(line string) []string {
	var out []string
	seen := map[string]bool{}
	for i := 0; i < len(line); i++ {
		if line[i] != '{' {
			continue
		}
		n := strings.IndexByte(line[i:], '}')
		if n < 0 {
			break
		}
		if name := line[i+1 : i+n]; closeTrunkNameOK(name) && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// closeTrunkOurs says whether a validator line is one of this program's own.
func closeTrunkOurs(line string) bool {
	f := base.FieldsAwk(line)
	return len(f) > 0 && f[0] == closeTrunkEntry
}

// closeTrunkPlain says whether a line of this program's own is plain words, which mean the same with and
// without a shell to read them.
func closeTrunkPlain(line string) bool {
	for _, r := range closeTrunkRefs(line) {
		line = strings.ReplaceAll(line, "{"+r+"}", "")
	}
	for i := 0; i < len(line); i++ {
		if !base.IsAlnumC(line[i]) && strings.IndexByte(" \t._/-:=,@%+", line[i]) < 0 {
			return false
		}
	}
	return true
}

// CloseTrunkClassKeys is every key a line of the class file may open with. The parser knows no other.
func CloseTrunkClassKeys() []string {
	return []string{"class", "paths", "added", "capture", "validator"}
}

// closeTrunkKeysShown is the keys as a message lists them.
func closeTrunkKeysShown() string {
	k := CloseTrunkClassKeys()
	return strings.Join(k[:len(k)-1], ":, ") + ": and " + k[len(k)-1] + ":"
}

// closeTrunkTaxonomyOf reads the class file's text.
func closeTrunkTaxonomyOf(text string) closeTrunkTaxonomy {
	var t closeTrunkTaxonomy
	block := closeTrunkBlock(text)
	t.Block = len(block) > 0
	if t.None = len(block) == 1 && block[0] == "none"; t.None {
		return t
	}
	bad := func(f string, a ...any) { t.Errs = append(t.Errs, fmt.Sprintf(f, a...)) }
	for _, line := range block {
		key, val, colon := strings.Cut(line, ":")
		val = base.TrimSpaceC(val)
		if record.CloseTextStrip(val) == "" {
			val = "" // blanks of any kind alone state nothing
		}
		if !colon {
			bad("the line '%s' has no key. Every line is one of %s.", line, closeTrunkKeysShown())
			continue
		}
		if !slices.Contains(CloseTrunkClassKeys(), key) {
			bad("unknown key '%s'. The grammar is %s; a line outside it would be ignored, and a class would owe nothing by accident.", key, closeTrunkKeysShown())
			continue
		}
		switch key {
		case "class":
			if val == "" {
				bad("a 'class:' line declares no name.")
				continue
			}
			for _, c := range t.Classes {
				if c.Name == val {
					bad("class '%s' is declared twice. Two stanzas under one name cannot both be the first match, so one of them is unreachable.", val)
					break
				}
			}
			t.Classes = append(t.Classes, closeTrunkClass{Name: val})
		default:
			if len(t.Classes) == 0 {
				bad("'%s:' appears before any 'class:' line, so it belongs to no class and nothing reads it.", key)
				continue
			}
			c := &t.Classes[len(t.Classes)-1]
			if val == "" {
				bad("class '%s' has an empty '%s:' value.", c.Name, key)
				continue
			}
			switch key {
			case "validator":
				if closeTrunkOurs(val) && !closeTrunkPlain(val) {
					bad("class '%s' has 'validator: %s', which starts this program and holds more than plain words. Such a line runs without a shell: write it without quotes, variables, redirections or a second command.", c.Name, val)
				}
				c.Validators = append(c.Validators, val)
			case "capture":
				e, u := c.capture(val)
				if e != "" {
					bad("%s", e)
				}
				if u != "" {
					t.Unusable = append(t.Unusable, u)
				}
			default:
				c.matchable = true
				p, why := closeTrunkCompile(val)
				if why != "" {
					t.Unusable = append(t.Unusable, closeTrunkUnusable(c.Name, key+":", val, why))
				} else if key == "paths" {
					c.Paths = append(c.Paths, p)
				} else {
					c.Added = append(c.Added, p)
				}
			}
		}
	}
	for _, c := range t.Classes {
		t.Errs = append(t.Errs, c.owes()...)
	}
	return t
}

func closeTrunkUnusable(class, what, pattern, why string) string {
	return fmt.Sprintf("class '%s' %s has the pattern '%s', which this program does not take: %s. Rewrite it with constructs that have one meaning.", class, what, pattern, why)
}

// capture reads one capture: value into the class. bad is a declaration error, unusable a pattern this
// program does not take.
func (c *closeTrunkClass) capture(val string) (bad, unusable string) {
	name, text, two := strings.Cut(val, " ")
	if !two || text == "" {
		return fmt.Sprintf("class '%s' has 'capture: %s', which is a name with no pattern after it. The form is 'capture: <name> <anchored pattern with a group>'.", c.Name, val), ""
	}
	if !closeTrunkNameOK(name) {
		return fmt.Sprintf("class '%s' declares capture name '%s'. A capture name is a letter, then letters, digits and '_', so that {name} is unambiguous inside a validator: line.", c.Name, name), ""
	}
	unanchored := fmt.Sprintf("class '%s' capture '%s' has the pattern '%s', which is not anchored ^...$. A capture takes a value out of a path, and an unanchored one describes only part of it.", c.Name, name, text)
	for _, o := range c.Captures {
		if o.Name == name {
			return fmt.Sprintf("class '%s' declares capture '%s' twice. Two patterns under one name cannot both supply its value.", c.Name, name), ""
		}
	}
	if closeTrunkNoMark(text) {
		return fmt.Sprintf("class '%s' capture '%s' has a pattern that holds every one of the characters / # %% , @ = + ~ : ; ! |. Rewrite it with a bracket expression for one of them.", c.Name, name), ""
	}
	p, why := closeTrunkCompile(text)
	switch {
	case why != "":
		c.Captures = append(c.Captures, closeTrunkCapture{Name: name}) // so the join does not report it as missing
		return "", closeTrunkUnusable(c.Name, "capture '"+name+"'", text, why)
	case !p.Anchored:
		return unanchored, ""
	case p.Groups == 0:
		return fmt.Sprintf("class '%s' capture '%s' has the pattern '%s', which has no group. A capture with nothing to capture yields no value.", c.Name, name, text), ""
	case !p.Settled:
		c.Captures = append(c.Captures, closeTrunkCapture{Name: name})
		return "", closeTrunkUnusable(c.Name, "capture '"+name+"'", text, "in some line its first group can be read to take more than one text; put a character the repeated piece does not take right after it")
	}
	c.Captures = append(c.Captures, closeTrunkCapture{Name: name, Pat: p})
	return "", ""
}

func closeTrunkNoMark(text string) bool {
	for _, m := range []byte("/#%,@=+~:;!|") {
		if strings.IndexByte(text, m) < 0 {
			return false
		}
	}
	return true
}

// owes is what a class fails to state: how a commit can match it, what it owes, and a capture for every
// {name} and a {name} for every capture.
func (c closeTrunkClass) owes() []string {
	var out []string
	if !c.matchable {
		out = append(out, fmt.Sprintf("class '%s' declares neither 'paths:' nor 'added:', so no commit can ever resolve to it. A class that cannot match is a check that cannot fire.", c.Name))
	}
	if len(c.Validators) == 0 {
		out = append(out, fmt.Sprintf("class '%s' declares no 'validator:'. If it owes nothing, say so with 'validator: none': silence and 'nothing owed' must not look alike.", c.Name))
	}
	has := map[string]bool{}
	for _, k := range c.Captures {
		has[k.Name] = true
	}
	read := map[string]bool{}
	for _, v := range c.Validators {
		for _, r := range closeTrunkRefs(v) {
			if !read[r] && !has[r] {
				out = append(out, fmt.Sprintf("class '%s' has a validator: naming {%s} and declares no 'capture: %s', so nothing would supply that value.", c.Name, r, r))
			}
			read[r] = true
		}
	}
	for _, k := range c.Captures {
		if !read[k.Name] {
			out = append(out, fmt.Sprintf("class '%s' declares 'capture: %s' and no validator: names {%s}, so its value would be thrown away and could only cost findings.", c.Name, k.Name, k.Name))
		}
	}
	return out
}

// closeTrunkCannot is what is said where a pattern cannot be asked about a text.
func closeTrunkCannot(class string, p closeTrunkPattern, line, why string) string {
	if len(line) > 200 {
		line = line[:200]
	}
	return fmt.Sprintf("class '%s' has the pattern '%s', and whether it matches %+q is not answered: %s. Rewrite the pattern without it.", class, p.Text, line, why)
}

// closeTrunkResolve is the first class, in declaration order, that one of the commit's changed paths or
// added lines (each with its +) matches; -1 for none. cannot is set when that cannot be told: no text
// matches a class for certain, and one of its patterns cannot be asked about one of them.
func closeTrunkResolve(classes []closeTrunkClass, paths, added []string) (class int, cannot string) {
	for i, c := range classes {
		cannot = ""
		for _, of := range []struct {
			ps    []closeTrunkPattern
			lines []string
		}{{c.Paths, paths}, {c.Added, added}} {
			for _, p := range of.ps {
				for _, l := range of.lines {
					if why := p.Unread(l); why != "" {
						if cannot == "" {
							cannot = closeTrunkCannot(c.Name, p, l, why)
						}
					} else if p.Match(l) {
						return i, ""
					}
				}
			}
		}
		if cannot != "" {
			return -1, cannot
		}
	}
	return -1, ""
}

// closeTrunkAdded is the added lines of a diff, each with its +, the file headers left out.
func closeTrunkAdded(diff string) []string {
	var out []string
	for _, l := range record.CloseTextLines(diff) {
		if strings.HasPrefix(l, "+") && !strings.HasPrefix(l, "+++") {
			out = append(out, l)
		}
	}
	return out
}

func closeTrunkValueOK(s string) bool {
	for i := 0; i < len(s); i++ {
		if !base.IsAlnumC(s[i]) && s[i] != '.' && s[i] != '_' && s[i] != '-' {
			return false
		}
	}
	return s != ""
}

// closeTrunkFill gives lines, some of the class's validator lines, with every {name} replaced by the one
// value the commit's changed paths give it. A capture none of them names is not looked at. A capture with no
// value, several, or one outside the safe set is a reason in whys, and then there are no lines; cannot is
// set when a capture cannot be asked about one of the paths.
func closeTrunkFill(c closeTrunkClass, lines, paths []string) (filled, whys []string, cannot string) {
	named := map[string]bool{}
	for _, l := range lines {
		for _, r := range closeTrunkRefs(l) {
			named[r] = true
		}
	}
	filled = append(filled, lines...)
	for _, k := range c.Captures {
		if !named[k.Name] {
			continue
		}
		var vals []string
		seen := map[string]bool{}
		for _, p := range paths {
			if why := k.Pat.Unread(p); why != "" {
				return nil, nil, closeTrunkCannot(c.Name, k.Pat, p, why)
			}
			if v, hit := k.Pat.First(p); hit && !seen[v] {
				seen[v] = true
				vals = append(vals, v)
			}
		}
		switch {
		case len(vals) == 0 || len(vals) == 1 && vals[0] == "":
			whys = append(whys, fmt.Sprintf("capture '%s' took a value from none of this commit's %d changed path(s), so {%s} has no value and the class's obligation could not be built. Either this commit belongs to a class you have not declared, or the pattern does not describe the paths this class changes", k.Name, len(paths), k.Name))
		case len(vals) > 1:
			whys = append(whys, fmt.Sprintf("capture '%s' took %d different values from one commit ('%s'), so {%s} is ambiguous here and none is picked", k.Name, len(vals), base.ShownName(strings.Join(vals, "' '")), k.Name))
		case !closeTrunkValueOK(vals[0]):
			whys = append(whys, fmt.Sprintf("capture '%s' took '%s', which is outside [A-Za-z0-9._-]. The value goes into a command, so narrow the group to the part you need", k.Name, base.ShownName(vals[0])))
		default:
			for i := range filled {
				filled[i] = strings.ReplaceAll(filled[i], "{"+k.Name+"}", vals[0])
			}
		}
	}
	if len(whys) > 0 {
		return nil, whys, ""
	}
	return filled, nil, ""
}
