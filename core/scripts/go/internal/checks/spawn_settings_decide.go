package checks

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// SpawnSettings is what the spawn rules read of a project's settings: the roles it declares and the models
// they name. The zero value declares no role.
type SpawnSettings struct {
	roles, models map[string]json.RawMessage
}

// SpawnParseSettings reads a settings file's bytes. An error is a file that is not one JSON object, or whose
// role or model table is not an object: nothing may be compared against it. A table that is absent or null is
// empty.
func SpawnParseSettings(data []byte) (SpawnSettings, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return SpawnSettings{}, checksErrorf("is not a JSON object: %v", err)
	}
	if top == nil {
		return SpawnSettings{}, errors.New("is not a JSON object")
	}
	var s SpawnSettings
	for key, into := range map[string]*map[string]json.RawMessage{"aiDlcRoles": &s.roles, "aiDlcModels": &s.models} {
		raw, has := top[key]
		if !has {
			continue
		}
		if err := json.Unmarshal(raw, into); err != nil {
			return SpawnSettings{}, checksErrorf("%s is not an object", key)
		}
	}
	for role := range s.roles {
		if why := spawnNoRole(role); why != "" {
			return SpawnSettings{}, checksErrorf("aiDlcRoles names a role %q that %s", role, why)
		}
	}
	return s, nil
}

// Declared is every role the settings declare, sorted.
func (s SpawnSettings) Declared() []string {
	out := make([]string, 0, len(s.roles))
	for role := range s.roles {
		out = append(out, role)
	}
	sort.Strings(out)
	return out
}

// Model is the model string a pin key names, "" when it names none. A key or a model that holds a backslash is
// an error.
func (s SpawnSettings) Model(key string) (string, error) {
	model, err := spawnJSONText(s.models[key])
	if err == nil && strings.Contains(key+model, `\`) {
		err = errors.New("holds a backslash")
	}
	if err != nil {
		return "", checksErrorf("aiDlcModels[%q] %v", key, err)
	}
	return model, nil
}

// SpawnPinKey is the key of the model a role is pinned to, "" when the role pins none: a role that is not
// declared, one that names no model, and one whose key names no model string. An error is a role or model
// entry in a shape that says neither.
func SpawnPinKey(s SpawnSettings, role string) (string, error) {
	raw, has := s.roles[role]
	if !has {
		return "", nil
	}
	var entry map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entry); err != nil {
		return "", checksErrorf("aiDlcRoles[%q] is not an object", role)
	}
	key, err := spawnJSONText(entry["model"])
	if err != nil {
		return "", checksErrorf("aiDlcRoles[%q].model %v", role, err)
	}
	if key == "" {
		return "", nil
	}
	model, err := s.Model(key)
	if err != nil || model == "" {
		return "", err
	}
	return key, nil
}

// SpawnMatchesPin says whether a model matches a pin: it is the pin, or holds it. An empty pin matches nothing.
func SpawnMatchesPin(value, pin string) bool { return pin != "" && strings.Contains(value, pin) }

// SpawnRowInScope says whether a dispatch is bound to a role contract: it cited one, or its role is declared.
// An empty role is not a declared one.
func SpawnRowInScope(declared []string, role string, cited bool) bool {
	return cited || role != "" && spawnHas(declared, role)
}

func spawnHas(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// spawnReserved are words of the form the ledger's readers use for "no value"; no writer puts one in a row.
var spawnReserved = regexp.MustCompile(`^__[A-Z]+__$`)

// spawnOdd says why a text cannot be compared: it holds a control character, or is a reserved word.
func spawnOdd(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return "holds a control character"
		}
	}
	if spawnReserved.MatchString(s) {
		return "is a reserved word"
	}
	return ""
}

// spawnNoRole says why a declared name is no role a dispatch can carry: it holds a blank or a backslash, or
// cannot be compared at all.
func spawnNoRole(role string) string {
	if strings.ContainsAny(role, ` \`) {
		return "holds a blank or a backslash"
	}
	return spawnOdd(role)
}

// spawnJSONText is a JSON value that must be text: "" for one that is absent or null.
func spawnJSONText(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var s string
	if raw[0] != '"' || json.Unmarshal(raw, &s) != nil {
		return "", errors.New("is not text")
	}
	if why := spawnOdd(s); why != "" {
		return "", errors.New(why)
	}
	return s, nil
}
