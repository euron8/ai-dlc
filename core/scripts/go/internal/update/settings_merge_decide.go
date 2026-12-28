package update

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// The sections of a settings file that the engine merges.
const (
	settingsHooks   = "hooks"
	settingsPlugins = "enabledPlugins"
	settingsModels  = "aiDlcModels"
	settingsRoles   = "aiDlcRoles"
	settingsBashCap = "bashOutputMaxChars"
	settingsEnv     = "env"
)

// settingsContextMode is the plugin that is installed once for a user, so a project's own enable is retired.
const settingsContextMode = "context-mode@context-mode"

// settingsMandate is the text by which a block written before the hooks had files of their own is known.
const settingsMandate = "RULE 3 CONTINUATION MANDATE"

// settingsSensor is the hook file that measured the context before one entry file served every event.
const settingsSensor = "ai-dlc-context-sensor." + "sh"

// settingsProbe is the optional variable that names a project's admission command.
const settingsProbe = "AI_DLC_SUITE_ADMISSION_PROBE"

// settingsRoleKeys are the keys of a role that belong to the template: filled in when a role lacks one, and
// replaced when the project still holds the value of the template before.
var settingsRoleKeys = []string{"omitClaudeMd", "disallowedTools"}

// settingsMergedSections are the sections that must be objects for a merge.
var settingsMergedSections = []string{settingsHooks, settingsPlugins, settingsModels, settingsRoles}

// settingsFamilies are the model families a window can be declared for, in the order they are printed.
var settingsFamilies = []string{"FABLE", "HAIKU", "OPUS", "OTHER", "SONNET"}

// settingsFile is a file as it was read. Not present: nothing is there. An empty file is present.
type settingsFile struct {
	Data    []byte
	Present bool
}

// settingsRole is a role of the project's and the template's keys written into it.
type settingsRole struct {
	Role string
	Keys []string
}

// settingsMerged is what a merge gives, and what a check reports.
type settingsMerged struct {
	Data     []byte // the file as it should stand; the bytes given when nothing changes
	Changed  bool
	Created  bool           // no settings file was there
	Retired  bool           // the project's own context-mode enable goes
	Filled   []settingsRole // keys the project's role lacked
	Replaced []settingsRole // keys that still held the template before's value
	Sensor   bool           // the template wires the context sensor
	Declared []string       // the window variables the project declares
	Probe    bool           // the project declares an admission command
}

// settingsMerge puts the template's part into a project's settings and keeps the rest: every hook command
// of ours is replaced by the template's, and in the other sections the project's value wins. With no settings file
// the template is where the merge starts. Prior is the template of the release the project comes from; without
// it no role value is replaced.
func settingsMerge(settings settingsFile, template []byte, prior settingsFile) (settingsMerged, error) {
	var out settingsMerged
	fail := func(what string, err error) (settingsMerged, error) {
		return settingsMerged{}, fmt.Errorf("%s: %w", what, err)
	}
	t, err := settingsParse(template)
	if err != nil {
		return fail("the template", err)
	}
	was := settingsValue{kind: '{'}
	if prior.Present {
		if was, err = settingsParse(prior.Data); err != nil {
			return fail("the prior template", err)
		}
	}
	if !settings.Present {
		settings.Data, out.Created = template, true
	}
	u, err := settingsParse(settings.Data)
	if err != nil {
		return fail("the settings file", err)
	}

	theirs, err := settingsSections(t, settingsMergedSections...)
	if err != nil {
		return fail("the template", err)
	}
	ours, err := settingsSections(u, settingsMergedSections...)
	if err != nil {
		return fail("the settings file", err)
	}
	before, err := settingsSections(was, settingsMergedSections...)
	if err != nil {
		return fail("the prior template", err)
	}
	for _, event := range theirs[settingsHooks].items {
		for _, block := range event.items {
			commands, err := settingsCommands(block)
			if err != nil {
				return fail("the template", err)
			}
			for _, c := range commands {
				out.Sensor = out.Sensor || strings.Contains(c, settingsSensor) || strings.Contains(c, base.FrameHookFile)
			}
		}
	}

	done := u
	plugins := settingsUnion(ours[settingsPlugins], theirs[settingsPlugins])
	if on, _ := plugins.get(settingsContextMode); on.kind == 't' && len(theirs[settingsHooks].keys) > 0 {
		own, _ := ours[settingsPlugins].get(settingsContextMode)
		out.Retired = own.kind == 't'
		plugins = plugins.without(settingsContextMode)
		if len(plugins.keys) == 0 {
			done = done.without(settingsPlugins)
		}
	}
	roles := settingsUnion(ours[settingsRoles], theirs[settingsRoles])
	for _, name := range settingsNames(ours[settingsRoles]) {
		role, _ := ours[settingsRoles].get(name)
		from, _ := theirs[settingsRoles].get(name)
		old, _ := before[settingsRoles].get(name)
		var filled, replaced []string
		for _, k := range settingsRoleKeys {
			value, ok := from.get(k)
			if role.kind != '{' || !ok {
				continue
			}
			have, has := role.get(k)
			held, had := old.get(k)
			switch {
			case !has:
				filled = append(filled, k)
			case had && have.equal(held) && !value.equal(held):
				replaced = append(replaced, k)
			default:
				continue
			}
			role = role.with(settingsWord(k), value)
		}
		roles = roles.with(settingsWord(name), role)
		if filled != nil {
			out.Filled = append(out.Filled, settingsRole{name, filled})
		}
		if replaced != nil {
			out.Replaced = append(out.Replaced, settingsRole{name, replaced})
		}
	}
	for _, s := range []struct {
		name  string
		value settingsValue
	}{
		{settingsPlugins, plugins},
		{settingsModels, settingsUnion(ours[settingsModels], theirs[settingsModels])},
		{settingsRoles, roles},
	} {
		if len(s.value.keys) > 0 {
			done = done.with(settingsWord(s.name), s.value)
		}
	}
	if most, ok := t.get(settingsBashCap); ok {
		if have, _ := u.get(settingsBashCap); have.kind == 0 || have.kind == 'n' {
			done = done.with(settingsWord(settingsBashCap), most)
		}
	}
	hooks, err := settingsHooksMerged(ours[settingsHooks], theirs[settingsHooks])
	if err != nil {
		return fail("the settings file", err)
	}
	if len(hooks.keys) > 0 {
		done = done.with(settingsWord(settingsHooks), hooks)
	}

	env, _ := u.get(settingsEnv)
	for _, f := range settingsFamilies {
		if name := "AI_DLC_MODEL_" + f + "_WINDOW"; env.index(name) >= 0 {
			out.Declared = append(out.Declared, name)
		}
	}
	out.Probe = env.index(settingsProbe) >= 0

	// A file that needs nothing keeps its own layout too.
	out.Data = settings.Data
	if now := done.bytes(); !bytes.Equal(now, u.bytes()) {
		out.Data, out.Changed = now, true
	}
	out.Changed = out.Changed || out.Created
	return out, nil
}

// settingsSections is the named sections of a file, the hooks among them. One that is absent or null is empty; one that is anything
// else than an object is an error, and so is an event of the hooks that is not a list.
func settingsSections(doc settingsValue, names ...string) (map[string]settingsValue, error) {
	out := map[string]settingsValue{}
	for _, name := range names {
		v, ok := doc.get(name)
		if !ok || v.kind == 'n' {
			v = settingsValue{kind: '{'}
		}
		if v.kind != '{' {
			return nil, fmt.Errorf("its %q is %s, not an object", name, v.name())
		}
		out[name] = v
	}
	for i, event := range out[settingsHooks].items {
		if event.kind != '[' && event.kind != 'n' {
			return nil, fmt.Errorf("its hooks for %q are %s, not a list", out[settingsHooks].keys[i].text, event.name())
		}
	}
	return out, nil
}

// settingsUnion is the project's keys in their order with its values, then the template's keys it lacks.
func settingsUnion(ours, theirs settingsValue) settingsValue {
	for i, k := range theirs.keys {
		if ours.index(k.text) < 0 {
			ours = ours.with(k, theirs.items[i])
		}
	}
	return ours
}

// settingsNames is an object's keys, sorted.
func settingsNames(v settingsValue) []string {
	var names []string
	for _, k := range v.keys {
		names = append(names, k.text)
	}
	slices.Sort(names)
	return names
}

// settingsCommands is the commands of one hook block. A null has none; anything else of another shape is an error,
// since whose block it is cannot be told then.
func settingsCommands(block settingsValue) ([]string, error) {
	if block.kind != '{' && block.kind != 'n' {
		return nil, fmt.Errorf("a hook block is %s, not an object", block.name())
	}
	entries, ok := block.get(settingsHooks)
	if !ok || entries.kind == 'n' {
		return nil, nil
	}
	if entries.kind != '[' {
		return nil, fmt.Errorf("a hook block's %q is %s, not a list", settingsHooks, entries.name())
	}
	var out []string
	for _, e := range entries.items {
		if e.kind != '{' && e.kind != 'n' {
			return nil, fmt.Errorf("a hook is %s, not an object", e.name())
		}
		switch c, ok := e.get("command"); {
		case !ok || c.kind == 'n':
		case c.kind != '"':
			return nil, fmt.Errorf("a hook's command is %s, not a string", c.name())
		default:
			out = append(out, c.text)
		}
	}
	return out, nil
}

// settingsOwned says whether a command is ours: it names one of our hook files, or carries the old mandate text. A
// command that is ours is ours whole, whatever else its text runs.
func settingsOwned(command string) bool {
	return base.FrameOwnsCommand(command) || strings.Contains(command, settingsMandate)
}

// settingsWithoutOurs is a hook block without our commands. The rest of the block stays as the project wrote it. ours
// says that it held nothing but commands of ours, so the block goes.
func settingsWithoutOurs(block settingsValue) (left settingsValue, ours bool, err error) {
	commands, err := settingsCommands(block)
	if err != nil || !slices.ContainsFunc(commands, settingsOwned) {
		return block, false, err
	}
	i := block.index(settingsHooks)
	kept := settingsValue{kind: '['}
	for _, e := range block.items[i].items {
		if c, _ := e.get("command"); c.kind != '"' || !settingsOwned(c.text) {
			kept.items = append(kept.items, e)
		}
	}
	return block.with(block.keys[i], kept), len(kept.items) == 0, nil
}

// settingsHooksMerged is the project's hooks without the commands that are ours, and the template's blocks after them. A
// template's block that is not known as ours is added once, not again at each merge.
func settingsHooksMerged(ours, theirs settingsValue) (settingsValue, error) {
	out := ours
	for i, k := range ours.keys {
		if ours.items[i].kind == 'n' {
			continue
		}
		kept := settingsValue{kind: '['}
		for _, block := range ours.items[i].items {
			left, ours, err := settingsWithoutOurs(block)
			if err != nil {
				return out, err
			}
			if !ours {
				kept.items = append(kept.items, left)
			}
		}
		out = out.with(k, kept)
	}
	for i, k := range theirs.keys {
		event, _ := out.get(k.text)
		blocks := settingsValue{kind: '[', items: slices.Clone(event.items)}
		for _, block := range theirs.items[i].items {
			if !slices.ContainsFunc(event.items, block.equal) {
				blocks.items = append(blocks.items, block)
			}
		}
		out = out.with(k, blocks)
	}
	return out, nil
}
