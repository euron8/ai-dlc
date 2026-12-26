package record

import (
	"reflect"
	"testing"
)

func TestJoinTranscriptUses(t *testing.T) {
	const (
		use    = `{"type":"assistant","message":{"content":[{"type":"text","text":"T1"},{"type":"tool_use","id":"T1","name":"Edit","input":{"file_path":"/a/x.md"}}]}}`
		other  = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"T2","name":"Edit","input":{"file_path":"/a/x.md"}}]}}`
		result = `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"T1","content":"T1"}]}}`
		quoted = `{"type":"user","message":{"content":[{"type":"tool_use","id":"T1","name":"Edit","input":{"file_path":"/a/x.md"}}]}}`
		words  = `{"type":"assistant","message":{"content":"tool_use T1"}}`
		odd    = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"T1","name":"Edit","input":"x"}]}}`
		bare   = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"T1","name":"Edit"}]}}`
	)
	one := JoinTranscriptUse{"Edit", "/a/x.md"}
	for _, c := range []struct {
		name, data string
		uses       []JoinTranscriptUse
		unread     int
	}{
		{"one use among other lines", other + "\n" + result + "\n" + use + "\n" + words + "\n", []JoinTranscriptUse{one}, 0},
		{"two uses", use + "\n" + use, []JoinTranscriptUse{one, one}, 0},
		{"a result and a user line are no use", result + "\n" + quoted + "\n", nil, 0},
		{"a cut line that names the id", use + "\n" + use[:90] + "\n", []JoinTranscriptUse{one}, 1},
		{"a cut line that does not", use + "\n" + `{"type":"assist`, []JoinTranscriptUse{one}, 0},
		{"an input that is no object", odd, nil, 1},
		{"a use with no input", bare, []JoinTranscriptUse{{"Edit", ""}}, 0},
		{"no line", "", nil, 0},
	} {
		uses, unread := JoinTranscriptUses([]byte(c.data), "T1")
		if !reflect.DeepEqual(uses, c.uses) || unread != c.unread {
			t.Errorf("%s: %+v %d", c.name, uses, unread)
		}
	}
	if uses, unread := JoinTranscriptUses([]byte(use), ""); uses != nil || unread != 0 {
		t.Errorf("no id: %+v %d", uses, unread)
	}
}
