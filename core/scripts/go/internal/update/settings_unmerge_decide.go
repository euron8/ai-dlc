package update

import (
	"fmt"

	"ai-dlc/internal/base"
)

// settingsUnmerged is what is left of a settings file once our part is out of it.
type settingsUnmerged struct {
	Data    []byte // the bytes given when nothing changes
	Changed bool
	Remove  bool     // nothing is left and the install made the file: the file goes
	Kept    []string // the model and role entries that stay, as "<section>.<entry>"; a section that is no object, by its name
}

// settingsUnmerge takes out of a project's settings what a merge put in. Every hook command of ours goes. Any
// other value goes only when it equals the template's and the archived copy, the oldest one from before an
// install, lacked it. The archive says what was there before; nothing is ever put back from it.
func settingsUnmerge(settings, template []byte, archive settingsFile) (settingsUnmerged, error) {
	fail := func(what string, err error) (settingsUnmerged, error) {
		return settingsUnmerged{}, fmt.Errorf("%s: %w", what, err)
	}
	t, err := settingsParse(template)
	if err != nil {
		return fail("the template", err)
	}
	was := settingsValue{kind: '{'}
	if archive.Present {
		if was, err = settingsParse(archive.Data); err != nil {
			return fail("the archived settings", err)
		}
	}
	u, err := settingsParse(settings)
	if err != nil {
		return fail("the settings file", err)
	}
	sections, err := settingsSections(u, settingsHooks, settingsPlugins)
	if err != nil {
		return fail("the settings file", err)
	}
	wasSections, err := settingsSections(was, settingsHooks)
	if err != nil {
		return fail("the archived settings", err)
	}
	none := settingsValue{kind: '{'}
	// An archive made by a later install holds blocks of ours. What stands there on their account alone was not the
	// project's.
	if len(wasSections[settingsHooks].keys) > 0 {
		left, err := settingsHooksLeft(wasSections[settingsHooks], none)
		if err != nil {
			return fail("the archived settings", err)
		}
		was = settingsPut(was, none, settingsHooks, left)
	}
	done := u
	if len(sections[settingsHooks].keys) > 0 {
		before, _ := was.get(settingsHooks)
		left, err := settingsHooksLeft(sections[settingsHooks], before)
		if err != nil {
			return fail("the settings file", err)
		}
		done = settingsPut(done, was, settingsHooks, left)
	}
	for i, k := range t.keys {
		switch have, _ := done.get(k.text); {
		case k.text == settingsHooks:
		case (k.text == settingsModels || k.text == settingsRoles) && have.kind == '{' && t.items[i].kind == '{':
			// An entry is one decision and is judged whole, but for the keys a merge fills into a role that was there.
			before, _ := was.get(k.text)
			rest := have
			for j, e := range t.items[i].keys {
				rest = settingsTake(rest, before, e.text, t.items[i].items[j], true)
				if k.text == settingsRoles {
					rest = settingsUnfill(rest, before, e.text, t.items[i].items[j])
				}
			}
			done = settingsPut(done, was, k.text, rest)
		default:
			done = settingsTake(done, was, k.text, t.items[i], false)
		}
	}

	out := settingsUnmerged{Data: settings, Remove: !archive.Present && len(done.keys) == 0}
	if now := done.bytes(); string(now) != string(u.bytes()) {
		out.Data, out.Changed = now, true
	}
	for _, name := range []string{settingsModels, settingsRoles} {
		section, ok := done.get(name)
		if ok && section.kind != '{' && section.kind != 'n' {
			out.Kept = append(out.Kept, name)
		}
		for _, entry := range settingsNames(section) {
			out.Kept = append(out.Kept, name+"."+base.ShownName(entry))
		}
	}
	return out, nil
}

// settingsUnfill takes out of a role the archive held the keys that a merge fills in: those the archived role lacked
// and that hold the template's value. A null in the archived role is no lack here: a merge fills only an absent key.
func settingsUnfill(roles, was settingsValue, name string, template settingsValue) settingsValue {
	role, _ := roles.get(name)
	before, _ := was.get(name)
	if role.kind != '{' || before.kind != '{' {
		return roles
	}
	for _, k := range settingsRoleKeys {
		have, has := role.get(k)
		value, _ := template.get(k)
		if has && have.equal(value) && before.index(k) < 0 {
			role = role.without(k)
		}
	}
	return roles.with(roles.keys[roles.index(name)], role)
}

// settingsHooksLeft is the hooks without the commands that are ours, and without each event that emptied which the
// archive lacked.
func settingsHooksLeft(hooks, was settingsValue) (settingsValue, error) {
	left, err := settingsHooksMerged(hooks, settingsValue{kind: '{'})
	if err != nil {
		return left, err
	}
	for i, k := range hooks.keys {
		if now, _ := left.get(k.text); settingsEmptied(hooks.items[i], now, was, k.text) {
			left = left.without(k.text)
		}
	}
	return left, nil
}

// settingsLacked says whether the archived object lacks a key. A null there counts as lacking it.
func settingsLacked(was settingsValue, key string) bool {
	v, ok := was.get(key)
	return !ok || v.kind == 'n'
}

// settingsEmptied says whether a value held something, holds nothing now, and was not in the archive.
func settingsEmptied(had, now, was settingsValue, key string) bool {
	return len(had.items) > 0 && len(now.items) == 0 && settingsLacked(was, key)
}

// settingsPut puts what is left of an object back at its key, or drops the key when that emptied it.
func settingsPut(doc, was settingsValue, key string, left settingsValue) settingsValue {
	i := doc.index(key)
	if settingsEmptied(doc.items[i], left, was, key) {
		return doc.without(key)
	}
	return doc.with(doc.keys[i], left)
}

// settingsTake takes the template's value for one key out of doc. An object is gone through key by key, unless
// it is to be judged whole; a list is always whole.
func settingsTake(doc, was settingsValue, key string, template settingsValue, whole bool) settingsValue {
	have, ok := doc.get(key)
	if !ok {
		return doc
	}
	if template.kind == '{' && !whole {
		if have.kind != '{' {
			return doc
		}
		before, _ := was.get(key)
		left := have
		for i, k := range template.keys {
			left = settingsTake(left, before, k.text, template.items[i], false)
		}
		return settingsPut(doc, was, key, left)
	}
	if have.equal(template) && settingsLacked(was, key) {
		return doc.without(key)
	}
	return doc
}
