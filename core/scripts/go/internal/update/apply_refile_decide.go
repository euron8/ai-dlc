package update

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// applyRefileIn is what the known-skills decision is made from: the provenance schema at base, at theirs and as
// the project holds it, and the project's known-skills.json.
type applyRefileIn struct {
	Base, Theirs, Project []byte
	Extension             []byte
	HasExtension          bool // false: there is no such file
}

// applyRefileOut: either Reason says why the schema goes back to the operator, and nothing is to be written, or
// Names is the skills the project added and Extension the whole new known-skills.json that holds them.
type applyRefileOut struct {
	Names     []string
	Extension []byte
	Reason    string
}

const applyRefileKey = "known_skills"

// applyRefile decides whether the project's edit of the schema is nothing but skill names added to its list. The
// schema must equal base, or theirs, in every byte outside that list, and the list must hold that side's names in
// that side's order. A name base or theirs already has is not the project's.
func applyRefile(in applyRefileIn) applyRefileOut {
	back := func(format string, a ...any) applyRefileOut { return applyRefileOut{Reason: fmt.Sprintf(format, a...)} }
	var side [3]applyRefileList
	for i, f := range []struct {
		name string
		data []byte
	}{{"the schema at base", in.Base}, {"the schema at theirs", in.Theirs}, {"the project's schema", in.Project}} {
		var err error
		if side[i], err = applyRefileObject(f.data); err != nil {
			return back("%s: %v", f.name, err)
		}
	}
	from, theirs, project := side[0], side[1], side[2]
	added, err := project.over(from)
	if err != nil {
		var again error
		if added, again = project.over(theirs); again != nil {
			return back("%v", err)
		}
	}
	known := map[string]bool{}
	for _, it := range append(append([]applyRefileItem{}, from.items...), theirs.items...) {
		known[it.name] = true
	}
	var file []applyRefileItem
	var out applyRefileOut
	for _, it := range added {
		if !known[it.name] {
			known[it.name] = true
			file = append(file, it)
			out.Names = append(out.Names, it.name)
		}
	}
	if len(file) == 0 {
		return back("the project added no skill name that base and theirs lack")
	}
	if out.Extension, err = applyRefileExtend(in, file); err != nil {
		return back("the project's known-skills.json: %v", err)
	}
	return out
}

type applyRefileItem struct {
	name string
	text string // as the file spells it, quotes included
}

// applyRefileList is a file cut around its list of skills: before + list + after is the whole file.
type applyRefileList struct {
	before, list, after string
	items               []applyRefileItem
}

// over is the items this list adds to from's, or why the two differ in more than that.
func (l applyRefileList) over(from applyRefileList) ([]applyRefileItem, error) {
	if l.before != from.before || l.after != from.after {
		return nil, errors.New("the project changed the schema outside its " + applyRefileKey + " list")
	}
	var added []applyRefileItem
	at := 0
	for _, it := range l.items {
		if at < len(from.items) && it.name == from.items[at].name {
			at++
		} else {
			added = append(added, it)
		}
	}
	if at < len(from.items) {
		return nil, fmt.Errorf("the project took %q out of the %s list, or moved it", from.items[at].name, applyRefileKey)
	}
	return added, nil
}

// applyRefileText checks what every reader here needs: UTF-8 and one JSON value.
func applyRefileText(data []byte) error {
	if !utf8.Valid(data) {
		return errors.New("it is not UTF-8 text")
	}
	if !json.Valid(data) {
		return errors.New("it is not one JSON value")
	}
	return nil
}

// applyRefileObject reads a JSON object and finds its list of skills, which must be there once.
func applyRefileObject(data []byte) (applyRefileList, error) {
	if err := applyRefileText(data); err != nil {
		return applyRefileList{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return applyRefileList{}, errors.New("it is not a JSON object")
	}
	var out applyRefileList
	seen := map[string]bool{}
	for dec.More() {
		t, err := dec.Token()
		key, ok := t.(string)
		if err != nil || !ok {
			return applyRefileList{}, errors.New("a key cannot be read")
		}
		if seen[key] {
			return applyRefileList{}, fmt.Errorf("the key %q stands in it twice", key)
		}
		seen[key] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return applyRefileList{}, err
		}
		if key != applyRefileKey {
			continue
		}
		end := int(dec.InputOffset())
		begin := end - len(raw)
		if begin < 0 || string(data[begin:end]) != string(raw) {
			return applyRefileList{}, errors.New("the place of its " + applyRefileKey + " list cannot be told")
		}
		if out, err = applyRefileItems(raw); err != nil {
			return applyRefileList{}, err
		}
		out.before, out.after = string(data[:begin]), string(data[end:])
	}
	if !seen[applyRefileKey] {
		return applyRefileList{}, errors.New("it has no " + applyRefileKey + " list")
	}
	return out, nil
}

// applyRefileItems reads a list of names. A name that is empty, or holds a control character or a character that
// stands for one that could not be read, is an error.
func applyRefileItems(raw []byte) (applyRefileList, error) {
	bad := errors.New("its " + applyRefileKey + " is not a list of skill names")
	var texts []json.RawMessage
	if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &texts) != nil {
		return applyRefileList{}, bad
	}
	out := applyRefileList{list: string(raw)}
	for _, t := range texts {
		var name string
		if json.Unmarshal(t, &name) != nil || name == "" || applyControl(name) || strings.ContainsRune(name, utf8.RuneError) {
			return applyRefileList{}, bad
		}
		out.items = append(out.items, applyRefileItem{name, string(t)})
	}
	return out, nil
}

// applyRefileHave reads the project's known-skills.json. One that is not there is an empty list to be made.
func applyRefileHave(text []byte, there bool) (applyRefileList, error) {
	if !there {
		return applyRefileList{before: "{\n  \"" + applyRefileKey + "\": ", list: "[\n  ]", after: "\n}\n"}, nil
	}
	if err := applyRefileText(text); err != nil {
		return applyRefileList{}, err
	}
	body := bytes.TrimLeft(text, " \t\r\n")
	if body[0] != '[' {
		return applyRefileObject(text)
	}
	list := bytes.TrimRight(body, " \t\r\n")
	have, err := applyRefileItems(list)
	if err == nil {
		lead := len(text) - len(body)
		have.before, have.after = string(text[:lead]), string(text[lead+len(list):])
	}
	return have, err
}

// applyRefileExtend is the extension file with the names it lacks added at the end of its list. The file may be
// the bare list or an object that holds it; every byte outside the list stays.
func applyRefileExtend(in applyRefileIn, file []applyRefileItem) ([]byte, error) {
	have, err := applyRefileHave(in.Extension, in.HasExtension)
	if err != nil {
		return nil, err
	}
	holds := map[string]bool{}
	for _, it := range have.items {
		holds[it.name] = true
	}
	inner := strings.TrimSuffix(strings.TrimPrefix(have.list, "["), "]")
	kept := strings.TrimRight(inner, " \t\r\n")
	tail := inner[len(kept):]
	gap := "\n    "
	switch {
	case len(have.items) > 0:
		gap = kept[:len(kept)-len(strings.TrimLeft(kept, " \t\r\n"))]
	case !strings.Contains(tail, "\n"):
		tail = "\n  "
	}
	for i, it := range file {
		if holds[it.name] {
			continue
		}
		if i > 0 && kept != "" || len(have.items) > 0 {
			kept += ","
		}
		kept += gap + it.text
	}
	return []byte(have.before + "[" + kept + tail + "]" + have.after), nil
}

// applySkillsOwed is the skills the project added to core's own list and to no list of its own, whatever else it
// changed in that file.
func applySkillsOwed(in applyRefileIn) (owed []string, err error) {
	known := map[string]bool{}
	list, err := applyRefileHave(in.Extension, in.HasExtension)
	if err != nil {
		return nil, fmt.Errorf("the project's known-skills.json: %w", err)
	}
	for _, it := range list.items {
		known[it.name] = true
	}
	for _, side := range [][]byte{in.Base, in.Theirs} {
		l, err := applyRefileObject(side)
		if err != nil {
			return nil, err
		}
		for _, it := range l.items {
			known[it.name] = true
		}
	}
	mine, err := applyRefileObject(in.Project)
	if err != nil {
		return nil, err
	}
	for _, it := range mine.items {
		if !known[it.name] {
			known[it.name] = true
			owed = append(owed, it.name)
		}
	}
	return owed, nil
}
