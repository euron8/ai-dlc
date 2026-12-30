package record

import (
	"bytes"
	"encoding/json"
	"fmt"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

const adjudSchemaDist = "core/schemas/gate-adjudication-verdict.json"

// AdjudSchemaField is one field of a verdict's row, as the schema declares it.
type AdjudSchemaField struct {
	Name     string
	Required bool
	NonEmpty bool
	Enum     []string // nil: any text
}

// AdjudSchema is what the verdict schema declares that the adjudication reads.
type AdjudSchema struct {
	Path      string
	Marker    string         // the schema_id of a verdict
	Nonce     *regexp.Regexp // a gate nonce, whole
	Time      *regexp.Regexp // a verdict's time, whole
	Classes   []string       // the legal adjudication classes of the enforcement map
	Escalated string         // the one an adjudicator owns
	Rows      []AdjudSchemaField
}

// AdjudSchemaPath is the schema's place in the World's tree.
func AdjudSchemaPath(w base.World) (string, error) {
	p, ok := OursPath(w, adjudSchemaDist)
	if !ok {
		return "", fmt.Errorf("%s is not installed", adjudSchemaDist)
	}
	return p, nil
}

// AdjudSchemaRead reads the schema at path, or at its place in the tree for an empty path. There is no built-in
// copy: a schema that is missing or lacks a declaration is an error.
func AdjudSchemaRead(w base.World, path string) (AdjudSchema, error) {
	if path == "" {
		p, err := AdjudSchemaPath(w)
		if err != nil {
			return AdjudSchema{}, err
		}
		path = p
	}
	data, err := adjudRead(w, path)
	if err != nil {
		return AdjudSchema{}, err
	}
	s, err := AdjudSchemaParse(data)
	if err != nil {
		return AdjudSchema{}, fmt.Errorf("%s: %w", base.ShownName(path), err)
	}
	s.Path = path
	return s, nil
}

// adjudSchemaReader reads typed values off the schema's objects and keeps the first thing wrong.
type adjudSchemaReader struct{ err error }

func (r *adjudSchemaReader) wrong(key string, err error) {
	if r.err == nil {
		r.err = fmt.Errorf("%s cannot be read: %w", key, err)
	}
}

// object is one JSON object, each of whose keys is there once.
func (r *adjudSchemaReader) object(key string, raw json.RawMessage) adjudFields {
	f, err := adjudObject(raw)
	if err != nil {
		r.wrong(key, err)
		return nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.Token() // the opening brace
	for seen := map[json.Token]bool{}; d.More(); {
		k, err := d.Token()
		var v json.RawMessage
		if err == nil {
			err = d.Decode(&v)
		}
		if err == nil && seen[k] {
			err = fmt.Errorf("it has the key %q twice", k)
		}
		if err != nil {
			r.wrong(key, err)
			return nil
		}
		seen[k] = true
	}
	return f
}

func (r *adjudSchemaReader) objects(key string, raw json.RawMessage) (out []adjudFields) {
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		r.wrong(key, err)
	}
	for _, e := range list {
		out = append(out, r.object(key, e))
	}
	return out
}

func (r *adjudSchemaReader) text(f adjudFields, key string) string {
	v := f.get(key)
	if v.Has() && v.Kind != AdjudText {
		r.wrong(key, fmt.Errorf("it is %s, not text", v.Kind))
	}
	return v.Text
}

// texts is a list of text: nil only when the key is not there.
func (r *adjudSchemaReader) texts(f adjudFields, key string) []string {
	v := f.get(key)
	if !v.Has() {
		return nil
	}
	list, ok := adjudTexts(v)
	if !ok {
		r.wrong(key, fmt.Errorf("it is no list of text"))
	}
	return append([]string{}, list...)
}

func (r *adjudSchemaReader) flag(f adjudFields, key string, absent bool) bool {
	raw, there := f[key]
	if there && string(raw) != "true" && string(raw) != "false" {
		r.wrong(key, fmt.Errorf("it is neither true nor false"))
	}
	return !there && absent || string(raw) == "true"
}

// AdjudSchemaParse reads the schema's bytes. A key counts only as it is spelled, and one that an object gives twice is
// an error.
func AdjudSchemaParse(data []byte) (AdjudSchema, error) {
	if _, err := adjudObject(data); err != nil {
		return AdjudSchema{}, err
	}
	r := &adjudSchemaReader{}
	f := r.object("the schema", data)
	derivation, patterns := r.object("derivation", f["derivation"]), r.object("patterns", f["patterns"])
	s := AdjudSchema{Marker: r.text(r.object("envelope", f["envelope"]), "marker"),
		Classes: r.texts(derivation, "adjudication_classes"), Escalated: r.text(derivation, "escalated_class")}
	nonce, time := r.text(patterns, "gate_nonce"), r.text(patterns, "iso8601_utc")
	for _, x := range r.objects("fields", f["fields"]) {
		if r.text(x, "name") != "verdicts" {
			continue
		}
		for _, row := range r.objects("item_fields", x["item_fields"]) {
			field := AdjudSchemaField{r.text(row, "name"), r.flag(row, "required", true), r.flag(row, "non_empty", false), r.texts(row, "enum")}
			if field.Name == "" {
				r.wrong("item_fields", fmt.Errorf("a field has no name"))
			}
			s.Rows = append(s.Rows, field)
		}
	}
	if r.err != nil {
		return AdjudSchema{}, r.err
	}
	for _, p := range []struct {
		name, text string
		to         **regexp.Regexp
	}{{"gate_nonce", nonce, &s.Nonce}, {"iso8601_utc", time, &s.Time}} {
		if p.text == "" {
			return AdjudSchema{}, fmt.Errorf("it declares no pattern %s", p.name)
		}
		var err error
		if *p.to, err = regexp.Compile("^(?:" + p.text + ")$"); err != nil {
			return AdjudSchema{}, fmt.Errorf("the pattern %s: %w", p.name, err)
		}
	}
	escalated := false
	for _, c := range s.Classes {
		escalated = escalated || c == s.Escalated
	}
	if s.Marker == "" || s.Escalated == "" || !escalated || len(s.Rows) == 0 {
		return AdjudSchema{}, fmt.Errorf("it lacks the marker, the adjudication classes or the fields of a row")
	}
	return s, nil
}
