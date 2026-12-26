package round

import "encoding/json"

// joinJSONText reads one JSON value as written in a ledger row: its text when the value is a JSON string,
// and false for any other value or for an absent key.
func joinJSONText(raw string) (string, bool) {
	if len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return "", false
	}
	return s, true
}
