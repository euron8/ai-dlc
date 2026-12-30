package record

import (
	"encoding/json"
	"fmt"
	"strings"
)

// GatelogCover is one SUPPRESSED entry that let a failure through, as it read at that gate. In the metrics it is
// a list of three texts, not an object, so that no row holds a key inside another value.
type GatelogCover struct {
	Heading    string // the whole heading without its marker and trailing blanks
	Expires    string // the lifetime in gates, as written
	Authorized string // the time of the operator's authorization
}

// MarshalJSON writes the three texts in their order.
func (c GatelogCover) MarshalJSON() ([]byte, error) {
	return json.Marshal([]string{c.Heading, c.Expires, c.Authorized})
}

// UnmarshalJSON reads a list of exactly three texts.
func (c *GatelogCover) UnmarshalJSON(data []byte) error {
	var parts []*string
	if err := json.Unmarshal(data, &parts); err != nil {
		return err
	}
	if len(parts) != 3 || parts[0] == nil || parts[1] == nil || parts[2] == nil {
		return fmt.Errorf("a covering entry is a list of three texts")
	}
	*c = GatelogCover{Heading: *parts[0], Expires: *parts[1], Authorized: *parts[2]}
	return nil
}

// gatelogCovers is the entries as the metrics hold them.
func gatelogCovers(covers []GatelogCover) string {
	var out []string
	for _, c := range covers {
		var parts []string
		for _, s := range []string{c.Heading, c.Expires, c.Authorized} {
			parts = append(parts, statefileQuote(s, true))
		}
		out = append(out, "["+strings.Join(parts, ",")+"]")
	}
	return "[" + strings.Join(out, ",") + "]"
}

// GatelogCoversText is the entries that cover each check, by check id, as one text.
func GatelogCoversText(covers map[string][]GatelogCover) (string, error) {
	b, err := json.Marshal(covers)
	return string(b), err
}

// GatelogCoversParse reads that text; "" is no entries.
func GatelogCoversParse(text string) (covers map[string][]GatelogCover, err error) {
	if text != "" {
		err = json.Unmarshal([]byte(text), &covers)
	}
	return covers, err
}
