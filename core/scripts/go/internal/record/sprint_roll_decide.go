package record

import (
	"bytes"
	"fmt"
	"maps"
	"sort"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// sprintRollView is one view that is there, with what roll saw around it. The slot fields are filled for a
// view that carries a sprint number; they describe that sprint's freeze slot.
type sprintRollView struct {
	View, Path string
	Raw        []byte // the bytes roll freezes
	Text       string // the same, line endings folded, for comparing with an existing freeze
	HasSprint  bool
	Sprint     int
	HasStatus  bool
	Status     string
	Closes     []SprintHousekeeping

	SlotDir    string     // the slot's directory
	DirKind    string     // absent, other (not a directory) or file-kind "dir": see sprintDirIsDir
	Slot       sprintSeen // the slot itself
	Legacy     sprintSeen // the old spelling of the freeze
	Bmad       sprintSeen // where a planner's file in the slot is moved to
	SlotIsBmad bool       // the slot holds a planner's own status file, not a freeze
}

const sprintDirIsDir = "dir"

// sprintRollStep is what roll does for one view, in this order: move or remove a planner's file, write the
// freeze, write the new sprint's file.
type sprintRollStep struct {
	View, Path string
	MoveFrom   string // a planner's file in the slot: renamed to MoveTo
	MoveTo     string
	Remove     string // a planner's file in the slot equal to the one already moved: removed
	RemoveLike string
	FreezeTo   string // "" when the freeze that is there stays
	Freeze     []byte
	Replaces   bool // FreezeTo holds a freeze that differs
}

// The two answers to a freeze that differs from its view.
const (
	sprintKeepFreeze = "--keep-freeze"
	sprintKeepView   = "--keep-view"
)

// sprintRollAsk is what the caller of `sprint roll` asked for.
type sprintRollAsk struct {
	Sprint                   int
	Name, Variant, Intensity string
	Root                     string            // the --root of a printed command, "" for none
	Keep                     map[string]string // a view's answer: sprintKeepFreeze or sprintKeepView
}

// sprintRollKeep reads the two flags. ok is false for a name that is no view and for one given twice.
func sprintRollKeep(vals map[string]string) (keep map[string]string, ok bool) {
	keep = map[string]string{}
	for _, flag := range []string{sprintKeepFreeze, sprintKeepView} {
		value, given := vals[flag]
		if !given {
			continue
		}
		for _, name := range strings.Split(value, ",") {
			if !sprintIn(SprintViews, name) || keep[name] != "" {
				return nil, false
			}
			keep[name] = flag
		}
	}
	return keep, true
}

// command is the whole line that makes this call with other answers.
func (a sprintRollAsk) command(keep map[string]string) string {
	line := fmt.Sprintf("%s --sprint %d", base.Command(SprintRollVerb), a.Sprint)
	add := func(flag, value string) {
		if value != "" {
			line += " " + flag + " " + sprintSetWord(value)
		}
	}
	add("--name", a.Name)
	add("--variant", a.Variant)
	add("--intensity", a.Intensity)
	for _, flag := range []string{sprintKeepFreeze, sprintKeepView} {
		var names []string
		for _, name := range SprintViews {
			if keep[name] == flag {
				names = append(names, name)
			}
		}
		add(flag, strings.Join(names, ","))
	}
	add("--root", a.Root)
	return line
}

// sprintRollClosing is the remedy for a view that is not closed: the close, whole, with what a close block of that
// sprint already records and what the close would lose of it; or, where `sprint close` would refuse every call, what has to be mended first.
func sprintRollClosing(views []sprintRollView, n int, ask sprintRollAsk) []string {
	again := ask.command(ask.Keep)
	var block *sprintClosed
	var others []string // the places of the close blocks that read otherwise
	for _, v := range views {
		why := ""
		switch {
		case !v.HasSprint:
			why = "no `sprint:` line with a number was found at the left margin of " + v.Path
		case v.Sprint != n:
			why = fmt.Sprintf("the views stand on different sprints, and %s holds sprint %d", v.Path, v.Sprint)
		case !v.HasStatus:
			return append([]string{"Remedy: `" + base.Command(SprintCloseVerb) + "` closes it once each view has a status."}, sprintNoStatusLine(v.Path)...)
		}
		if why != "" {
			return []string{"Remedy: `" + base.Command(SprintCloseVerb) + "` cannot close it: " + why + ". One of the files has to be mended first; then re-run `" + again + "`."}
		}
		for i := range v.Closes {
			if v.Closes[i].Sprint != n {
				continue
			}
			if c := sprintClosedAt(v.Path, v.Text, v.Closes[i].Line); block == nil {
				block = &c
			} else if c.Text != block.Text {
				others = append(others, fmt.Sprintf("%s, line %d", c.Path, c.Line))
			}
		}
	}
	line := fmt.Sprintf("  %s --sprint %d", base.Command(SprintCloseVerb), n)
	out := []string{"Remedy: close it after its retro, then re-run `" + again + "`."}
	if block == nil {
		line += ` --evidence "<what proves the sprint closed>"`
	} else {
		if len(block.Torn) == 0 && block.Lost == nil && block.Status == nil {
			out[0] += fmt.Sprintf(" The command repeats the close block that %s has and writes it into every view.", block.Path)
		} else {
			out[0] += fmt.Sprintf(" The close replaces the close block at %s, line %d, and the command repeats only a value that is read back whole.", block.Path, block.Line)
		}
		for _, f := range [][2]string{{"--evidence", "closure_evidence"}, {"--closed-at", "closed_at"}, {"--retro-doc", "retro_doc"}} {
			if at, torn := block.Torn[f[1]]; torn {
				out = append(out, fmt.Sprintf("`%s:` at %s, line %d, cannot be repeated as it stands, and the close replaces it: copy it from there into the command, on one line.", f[1], block.Path, at))
				line += fmt.Sprintf(` %s "<%s>"`, f[0], f[1])
			} else if v := block.Whole[f[1]]; v != "" {
				line += " " + f[0] + " " + sprintSetWord(v)
			} else if f[0] == "--evidence" {
				line += ` --evidence "<what proves the sprint closed>"`
			}
		}
		for _, l := range block.Status {
			out = append(out, fmt.Sprintf("%s of %s is replaced by `envelope_status: done`.", l, block.Path))
		}
		for _, l := range block.Lost {
			out = append(out, fmt.Sprintf("The close drops %s of %s: `sprint close` has no place for it.", l, block.Path))
		}
		for _, o := range others {
			out = append(out, fmt.Sprintf("The close block at %s reads otherwise and is replaced too: what it alone records has to go into the command.", o))
		}
	}
	if ask.Root != "" {
		line += " --root " + sprintSetWord(ask.Root)
	}
	return append(out, line)
}

// sprintClosed is a close block as its lines stand, for a command that repeats it.
type sprintClosed struct {
	Path  string
	Line  int               // the key's line, from 1
	Text  string            // the block's lines
	Whole map[string]string // the fields of `sprint close` whose value is read back whole and can be written again
	Torn  map[string]int    // the others that are there, each with its line
	Lost  []string          // what close has no field for
	// Status is every envelope_status line that says anything but done, which is what close writes.
	Status []string
}

// sprintClosedKey is a key that sprintHouseField does not take, and sprintClosedWords a line that may be one or text.
var (
	sprintClosedKey   = regexp.MustCompile(`^[ \t]+(?:"[^"]*"|'[^']*'|[^ \t"'#:-][^ \t:]*)[ \t]*:(?:[ \t]|$)`)
	sprintClosedWords = regexp.MustCompile(`^[ \t]+[^ \t-].*:(?:[ \t]|$)`)
)

func sprintClosedAt(path, text string, line int) sprintClosed {
	c := sprintClosed{Path: path, Line: line, Whole: map[string]string{}, Torn: map[string]int{}}
	lines := strings.Split(text, "\n")
	end := line
	for end < len(lines) && (lines[end] == "" || base.IsBlank(lines[end][0])) {
		end++
	}
	c.Text = strings.TrimRight(strings.Join(lines[line-1:end], "\n"), "\n")
	if strings.Contains(lines[line-1], "#") {
		c.Lost = append(c.Lost, fmt.Sprintf("the comment on line %d", line))
	}
	field, last, lastAt := -1, "", 0
	for i := line; i < end; i++ {
		ln := lines[i]
		if sprintStrip(ln) == "" {
			continue
		}
		if sprintLStrip(ln)[0] == '#' {
			c.Lost = append(c.Lost, fmt.Sprintf("line %d, a comment,", i+1))
			continue
		}
		m, indent := sprintHouseField.FindStringSubmatch(ln), sprintIndent(ln)
		level := field < 0 || indent == field
		if m == nil && level && sprintClosedKey.MatchString(ln) {
			field, last = indent, ""
			c.Lost = append(c.Lost, fmt.Sprintf("line %d, a field,", i+1))
			continue
		}
		if m == nil && level && sprintClosedWords.MatchString(ln) && sprintCloseField(last) {
			c.Lost = append(c.Lost, fmt.Sprintf("line %d", i+1))
		}
		if m == nil || !level {
			// It goes on with the value above it, or belongs to no field.
			if sprintCloseField(last) {
				c.Torn[last] = lastAt
			} else {
				c.Lost = append(c.Lost, fmt.Sprintf("line %d", i+1))
			}
			continue
		}
		field = indent
		again := c.Whole[m[1]] != "" || c.Torn[m[1]] != 0
		last, lastAt = m[1], i+1
		switch value, whole := sprintCloseValue(m[2]); {
		case !sprintCloseField(last) && last != "envelope_status":
			c.Lost = append(c.Lost, fmt.Sprintf("`%s:` on line %d", last, i+1))
		case last == "envelope_status":
			if !whole || value != "done" {
				c.Status = append(c.Status, fmt.Sprintf("`%s` on line %d", sprintStrip(ln), i+1))
			}
		case again:
			c.Torn[last] = i + 1
		case whole && last != "closure_evidence":
			// Close writes this one bare.
			if bare, ok := sprintCloseValue(value); !ok || bare != value {
				c.Torn[last] = i + 1
			} else {
				c.Whole[last] = value
			}
		case whole:
			c.Whole[last] = value
		default:
			c.Torn[last] = i + 1
		}
	}
	for name := range c.Torn {
		delete(c.Whole, name)
	}
	return c
}

// sprintCloseField says whether `sprint close` takes the field's value as an argument.
func sprintCloseField(name string) bool {
	return name == "closure_evidence" || name == "closed_at" || name == "retro_doc"
}

// sprintCloseValue reads the value of a close block's field where one line holds the whole of it and no comment stands
// beside it; ok is false for every other.
func sprintCloseValue(v string) (value string, ok bool) {
	if v == "" {
		return "", true
	}
	if base.ShownName(v) != v {
		return "", false
	}
	switch v[0] {
	case '"':
		for i := 1; i < len(v); i++ {
			switch v[i] {
			case '"':
				return sprintUnquote(v), i == len(v)-1
			case '\\':
				if i++; i == len(v) || v[i] != '"' && v[i] != '\\' {
					return "", false // another escape stands for another character than the one it names
				}
			}
		}
		return "", false
	case '\'':
		return sprintUnquote(v), len(v) > 1 && strings.IndexByte(v[1:], '\'') == len(v)-2
	case '|', '>', '#', '&', '*', '!':
		return "", false
	}
	_, comment := sprintSetComment(v)
	return v, comment == ""
}

// sprintRollAnswers are the whole commands that settle every view in differ, each with whether its freeze may stay. The
// other answers of keep stay.
func sprintRollAnswers(ask sprintRollAsk, keep map[string]string, differ map[string]bool) []string {
	if len(differ) == 0 {
		return []string{"The call without it:", "  " + ask.command(keep)}
	}
	freeze, view, may := maps.Clone(keep), maps.Clone(keep), 0
	for name, stands := range differ {
		freeze[name], view[name] = sprintKeepView, sprintKeepView
		if stands {
			freeze[name] = sprintKeepFreeze
			may++
		}
	}
	var out []string
	if may > 0 {
		out = append(out, "To keep the freeze:", "  "+ask.command(freeze))
	}
	out = append(out, "To keep the view:", "  "+ask.command(view))
	if may > 1 {
		out = append(out, "Each view may stand under the other flag: the two need not get the same answer.")
	}
	return out
}

var sprintBmadKeyRE = regexp.MustCompile(`(?m)^development_status:(?:[ \t]*$|[ \t]*\{|[ \t]*#|[ \t]+[^` + sprintPySpace + `])`)

// sprintIsBmadCopy reports whether a file in a freeze slot is a planner's own status file: no top-level
// sprint key and a column-0 development_status key. A file with a sprint key is a freeze whatever else it
// carries.
func sprintIsBmadCopy(s *SprintSchema, data []byte) bool {
	text := sprintFold(string(data))
	_, has, _, _, _ := sprintTop(s, text) // a key whose number cannot be read is a key all the same
	return !has && sprintBmadKeyRE.MatchString(text)
}

// sprintRollPlan decides a roll with no write: every view's step, and every refusal, line by line. A refusal
// names its view and path and carries a remedy. Any refusal means nothing is written.
func sprintRollPlan(s *SprintSchema, ask sprintRollAsk, views []sprintRollView) (steps []sprintRollStep, refusals [][]string) {
	target, again := ask.Sprint, ask.command(ask.Keep)
	refuse := func(lines ...string) { refusals = append(refusals, lines) }
	// A view ahead of the target would be rolled backward.
	for _, v := range views {
		if v.HasSprint && v.Sprint > target {
			refuse(fmt.Sprintf(
				"%s view %s holds sprint %d, AHEAD of the target %d: rolling would move it backward. Remedy: set `sprint:` in %s back to the sprint it should hold, or roll to sprint %d instead.",
				v.View, v.Path, v.Sprint, target, v.Path, v.Sprint))
		}
	}
	// The views must agree on the sprint. A view already at the target is exempt only when every view
	// behind it is at exactly target-1: the half of a half-rolled tree, which a re-run completes.
	behind := map[string]int{}
	compared := map[string]int{}
	halfRolled := true
	for _, v := range views {
		if v.HasSprint && v.Sprint < target {
			behind[v.View], compared[v.View] = v.Sprint, v.Sprint
			halfRolled = halfRolled && v.Sprint == target-1
		}
	}
	if !halfRolled {
		for _, v := range views {
			if v.HasSprint && v.Sprint == target {
				compared[v.View] = v.Sprint
			}
		}
	}
	distinct := map[int]bool{}
	var names []string
	for view, n := range compared {
		distinct[n] = true
		names = append(names, view)
	}
	if len(distinct) > 1 {
		sort.Strings(names)
		var paths []string
		for _, name := range names {
			for _, v := range views {
				if v.View == name {
					paths = append(paths, v.Path)
				}
			}
		}
		refuse(sprintDisagreeText(compared) + " Remedy: make " + strings.Join(paths, " and ") +
			" carry the same `sprint:` and `status:`, then re-run `" + again + "`.")
	}

	keep, differ := map[string]string{}, map[string]bool{}
	maps.Copy(keep, ask.Keep)
	commands := -1 // the refusal that prints them
	for _, v := range views {
		if !v.HasSprint || v.Sprint >= target {
			continue // no sprint key, already rolled, or refused above
		}
		if v.Status != "done" {
			refuse(append([]string{fmt.Sprintf("%s view holds sprint %d with status '%s': refusing to roll forward to %d over a sprint that is not closed.",
				v.View, v.Sprint, v.Status, target)}, sprintRollClosing(views, v.Sprint, ask)...)...)
			continue
		}
		if v.DirKind == sprintOther {
			refuse(fmt.Sprintf(
				"%s: %s exists and is not a directory, so roll cannot freeze sprint %d into it. Remedy: move %s aside, then re-run `%s`.",
				v.View, v.SlotDir, v.Sprint, v.SlotDir, again))
			continue
		}
		if v.Slot.Kind == sprintOther {
			refuse(fmt.Sprintf(
				"%s: the freeze slot %s exists and is not a file (a directory or a link that leads nowhere), so roll cannot freeze sprint %d into it. Remedy: move %s aside, then re-run `%s`.",
				v.View, v.Slot.Path, v.Sprint, v.Slot.Path, again))
			continue
		}
		step := sprintRollStep{View: v.View, Path: v.Path}
		slotIsFreeze := v.Slot.Kind == sprintIsAFile
		if slotIsFreeze && v.SlotIsBmad {
			slotIsFreeze = false
			switch v.Bmad.Kind {
			case sprintOther:
				refuse(fmt.Sprintf(
					"%s: %s is a planner's own status file and the place it would be moved to, %s, exists and is not a file (a directory or a link that leads nowhere). Remedy: move %s aside, then re-run `%s`.",
					v.View, v.Slot.Path, v.Bmad.Path, v.Bmad.Path, again))
				continue
			case sprintIsAFile:
				if !bytes.Equal(v.Bmad.Data, v.Slot.Data) {
					refuse(fmt.Sprintf(
						"%s: %s is a planner's own status file and the place it would be moved to, %s, already exists with DIFFERENT bytes. Remedy: compare %s with %s; delete or rename the one that is not the planner run you want to keep, then re-run `%s`.",
						v.View, v.Slot.Path, v.Bmad.Path, v.Slot.Path, v.Bmad.Path, again))
					continue
				}
				step.Remove, step.RemoveLike = v.Slot.Path, v.Bmad.Path
			default:
				step.MoveFrom, step.MoveTo = v.Slot.Path, v.Bmad.Path
			}
		}
		// A freeze in either spelling is a freeze. Writing the slot beside an old-spelling copy of the same
		// sprint would make the second archive a re-run must never make.
		var existing *sprintSeen
		switch {
		case slotIsFreeze:
			existing = &v.Slot
		case v.Legacy.Kind == sprintIsAFile:
			existing = &v.Legacy
		}
		switch answer := ask.Keep[v.View]; {
		case existing == nil:
			if answer != "" {
				refuse(fmt.Sprintf("%s: %s has nothing to settle: sprint %d has no freeze at %s. Remedy: leave the view out of that flag.", v.View, answer, v.Sprint, v.Slot.Path))
				delete(keep, v.View)
				commands = len(refusals) - 1
				continue
			}
			step.FreezeTo, step.Freeze = v.Slot.Path, v.Raw
		case sprintFold(string(existing.Data)) == v.Text:
		case answer == sprintKeepView:
			step.FreezeTo, step.Freeze, step.Replaces = existing.Path, v.Raw, true
		default:
			f := sprintParseFile(s, existing.Data)
			stands := f.Unanswered == nil && f.HasSprint && f.Sprint == v.Sprint && f.Status == "done"
			if answer == sprintKeepFreeze && stands {
				break
			}
			how := fmt.Sprintf("--keep-freeze leaves the freeze as it is, and what only the view holds is lost when roll writes sprint %d into it; --keep-view", target)
			if !stands {
				how = fmt.Sprintf("the freeze does not read as sprint %d with `status: done`, so only --keep-view settles it: that", v.Sprint)
			}
			refuse(fmt.Sprintf("%s: %s already exists and DIFFERS from the view it would freeze, %s. A close was finished by hand, or the archive was edited. Refusing to overwrite. Remedy: compare the two; %s writes the view over the freeze, and what only the freeze holds is lost.",
				v.View, existing.Path, v.Path, how))
			differ[v.View] = stands
			commands = len(refusals) - 1
			continue
		}
		steps = append(steps, step)
	}

	// With nothing left to roll the call is a no-op whatever the flags say.
	if len(behind) > 0 || len(views) == 0 {
		there := map[string]bool{}
		for _, v := range views {
			there[v.View] = true
		}
		for _, name := range SprintViews {
			if answer := ask.Keep[name]; answer != "" && !there[name] {
				refuse(fmt.Sprintf("%s: %s has nothing to settle: the tree has no such view. Remedy: leave the view out of that flag.", name, answer))
				delete(keep, name)
				commands = len(refusals) - 1
			}
		}
	}
	if commands >= 0 {
		refusals[commands] = append(refusals[commands], sprintRollAnswers(ask, keep, differ)...)
	}

	// A view with no sprint key beside a view that would be written leaves a tree the id refuses.
	var gone []string
	for _, v := range views {
		if !v.HasSprint {
			gone = append(gone, v.Path)
		}
	}
	if gone != nil && len(behind) > 0 {
		sort.Strings(gone)
		n := 0
		for _, held := range behind {
			n = held
		}
		lines := []string{sprintNoKeyText(gone)}
		for _, p := range gone {
			lines = append(lines, sprintNoSprintLine(p, n, len(distinct) == 1)...)
		}
		refuse(lines...)
	}
	if refusals != nil {
		return nil, refusals
	}
	return steps, nil
}
