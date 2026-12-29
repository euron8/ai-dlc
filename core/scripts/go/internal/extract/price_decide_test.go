package extract

import (
	"encoding/json"
	"math"
	"testing"
)

func TestPriceOfAMessage(t *testing.T) {
	const m = 1000000
	for _, c := range []struct {
		name, model, usage string
		standIn            string
		want               cost
		unknown            []string
	}{
		{"each kind of token", "claude-opus-5-6", `{"input_tokens":1000000,"cache_read_input_tokens":1000000,"output_tokens":1000000}`, "", cost{24.2, 24.2, 24.2, 0, 24.2}, nil},
		{"cache writes at their lifetimes", "claude-opus-5-6", `{"cache_creation_input_tokens":2000000,"cache_creation":{"ephemeral_5m_input_tokens":1000000,"ephemeral_1h_input_tokens":1000000}}`, "", cost{13, 10, 16, 0, 13}, nil},
		{"no lifetime stated", "claude-opus-5-6", `{"cache_creation_input_tokens":1000000}`, "", cost{8, 5, 8, 0, 8}, nil},
		{"the turns' lifetimes add up", "claude-opus-5-6", `{"cache_creation_input_tokens":2000000,"cache_creation":{"ephemeral_5m_input_tokens":1000000},"iterations":[{"cache_creation":{"ephemeral_5m_input_tokens":1000000}},{"cache_creation":{"ephemeral_5m_input_tokens":1000000}}]}`, "", cost{10, 10, 16, 0, 10}, nil},
		{"the turns' lifetimes do not", "claude-opus-5-6", `{"cache_creation_input_tokens":2000000,"cache_creation":{"ephemeral_5m_input_tokens":1000000},"iterations":[{"cache_creation":{"ephemeral_5m_input_tokens":1000000}},{"cache_creation":{"ephemeral_5m_input_tokens":5}}]}`, "", cost{13, 10, 16, 0, 13}, nil},
		{"an advisor turn", "claude-opus-5-6", `{"output_tokens":1000000,"iterations":[{"type":"message","output_tokens":1000000},{"type":"advisor_message","model":"claude-fable-5-2","input_tokens":1000000,"output_tokens":1000000}]}`, "", cost{20, 20, 20, 48, 20}, nil},
		{"an advisor turn's cache tokens", "claude-opus-5-6", `{"output_tokens":1000000,"iterations":[{"type":"advisor_message","model":"claude-fable-5-2","cache_read_input_tokens":1000000}]}`, "", cost{20, 20, 20, 0, 20}, nil},
		{"lifetimes above the total", "claude-opus-5-6", `{"cache_creation_input_tokens":1000000,"cache_creation":{"ephemeral_5m_input_tokens":2000000}}`, "", cost{8, 5, 8, 0, 8}, nil},
		{"an advisor with no price", "claude-opus-5-6", `{"output_tokens":1000000,"iterations":[{"type":"advisor_message","model":"claude-new","input_tokens":1}]}`, "", cost{20, 20, 20, 0, 20}, []string{"claude-new (advisor)"}},
		{"fast", "claude-opus-5-6", `{"output_tokens":1000000,"speed":"fast"}`, "", cost{40, 40, 40, 0, 40}, nil},
		{"fast, where there is none", "claude-haiku-4-5", `{"output_tokens":1000000,"speed":"fast"}`, "", cost{}, []string{"claude-haiku-4-5 (fast mode)"}},
		{"in the United States", "claude-opus-5-6", `{"output_tokens":1000000,"inference_geo":"us"}`, "", cost{22, 22, 22, 0, 22}, nil},
		{"a short prompt", "claude-haiku-5-5", `{"input_tokens":60000,"cache_read_input_tokens":40000,"output_tokens":1000000}`, "", cost{0.5064, 0.5064, 0.5064, 0, 0.5064}, nil},
		{"a long prompt", "claude-haiku-5-5", `{"input_tokens":60000,"cache_read_input_tokens":40001,"output_tokens":1000000}`, "", cost{2.53200005, 2.53200005, 2.53200005, 0, 2.53200005}, nil},
		{"short prompts that are long together", "claude-haiku-5-5", `{"input_tokens":120000,"output_tokens":1000000,"iterations":[{"type":"message","input_tokens":60000,"output_tokens":500000},{"type":"message","input_tokens":60000,"output_tokens":500000}]}`, "", cost{0.512, 0.512, 0.512, 0, 0.512}, nil},
		{"turns in the United States", "claude-haiku-5-5", `{"input_tokens":120000,"inference_geo":"us","iterations":[{"input_tokens":60000},{"input_tokens":60000}]}`, "", cost{0.0132, 0.0132, 0.0132, 0, 0.0132}, nil},
		{"a short prompt and a long one", "claude-haiku-5-5", `{"input_tokens":160000,"output_tokens":2000000,"iterations":[{"type":"message","input_tokens":60000,"output_tokens":1000000},{"type":"message","input_tokens":100000,"cache_read_input_tokens":1,"output_tokens":1000000}],"cache_read_input_tokens":1}`, "", cost{3.05600005, 3.05600005, 3.05600005, 0, 3.05600005}, nil},
		{"turns' cache writes at their lifetimes", "claude-haiku-5-5", `{"cache_creation_input_tokens":120000,"cache_creation":{"ephemeral_5m_input_tokens":60000},"iterations":[{"cache_creation_input_tokens":60000,"cache_creation":{"ephemeral_5m_input_tokens":60000}},{"cache_creation_input_tokens":60000,"cache_creation":{"ephemeral_1h_input_tokens":60000}}]}`, "", cost{0.0195, 0.015, 0.024, 0, 0.0195}, nil},
		{"turns that do not add up", "claude-haiku-5-5", `{"input_tokens":120000,"iterations":[{"type":"message","input_tokens":60000},{"type":"message","input_tokens":5}]}`, "", cost{}, []string{"claude-haiku-5-5 (several turns that do not add up, one of which may have the higher price)"}},
		{"one turn that is not the total", "claude-haiku-5-5", `{"input_tokens":120000,"iterations":[{"type":"message","input_tokens":60000}]}`, "", cost{0.06, 0.06, 0.06, 0, 0.06}, nil},
		{"turns that do not add up, short together", "claude-haiku-5-5", `{"input_tokens":100000,"iterations":[{"type":"message","input_tokens":60000},{"type":"message","input_tokens":5}]}`, "", cost{0.01, 0.01, 0.01, 0, 0.01}, nil},
		{"turns that do not add up, of a model with one price", "claude-opus-5-6", `{"output_tokens":1000000,"input_tokens":1000000,"iterations":[{"type":"message","input_tokens":60000},{"type":"message","input_tokens":5}]}`, "", cost{24, 24, 24, 0, 24}, nil},
		{"a local model", "qwen38flash", `{"output_tokens":1000000}`, "", cost{}, nil},
		{"a local model with a stand-in", "qwen38flash", `{"output_tokens":1000000}`, "claude-sonnet-5-6", cost{0, 0, 0, 0, 10}, nil},
		{"no model", "<synthetic>", `{"output_tokens":0}`, "", cost{}, nil},
		{"an unknown model", "claude-opus-5-7", `{"output_tokens":1000000}`, "", cost{}, []string{"claude-opus-5-7"}},
	} {
		u, whole := usageRead(json.RawMessage(c.usage))
		if u == nil || !whole {
			t.Fatalf("%s: no usage", c.name)
		}
		got, unknown := priceOf(c.model, *u, c.standIn)
		for i, p := range [][2]float64{{got.Tiered, c.want.Tiered}, {got.All5, c.want.All5}, {got.All1, c.want.All1}, {got.Advisor, c.want.Advisor}, {got.Stand, c.want.Stand}} {
			if math.Abs(p[0]-p[1]) > 1e-6 {
				t.Errorf("%s: figure %d is %v, want %v", c.name, i, p[0], p[1])
			}
		}
		same(t, c.name+": unknown", unknown, c.unknown)
	}
	for text, want := range map[string]string{`null`: "false true", `[]`: "true false 0", `{"output_tokens":-7}`: "false false",
		`{"output_tokens":7,"iterations":[{"type":"message","model":"a"},{"type":"message","model":"b"}]}`:         "true false 7",
		`{"output_tokens":7,"iterations":[{"type":"message","model":"a"},{"type":"advisor_message","model":"b"}]}`: "true true 7",
		`{"output_tokens":7,"iterations":[{"type":"fallback_message"}]}`:                                           "true false 7", `{"input_tokens":"x","output_tokens":7}`: "true false 7"} {
		u, whole := usageRead(json.RawMessage(text))
		got := []any{u != nil, whole}
		if u != nil {
			got = append(got, u.Out)
		}
		same(t, text, got, "["+want+"]")
	}
}

func TestHowMuchTooHigh(t *testing.T) {
	// The turns of a model whose price depends on the prompt: the message states every lifetime, its turns none; a long turn states none.
	for text, want := range map[string]float64{
		`{"cache_creation_input_tokens":80000,"cache_creation":{"ephemeral_5m_input_tokens":80000},"iterations":[{"cache_creation_input_tokens":40000},{"cache_creation_input_tokens":40000}]}`:                                                        0.006,
		`{"cache_creation_input_tokens":240000,"cache_creation":{"ephemeral_5m_input_tokens":40000},"iterations":[{"cache_creation_input_tokens":40000,"cache_creation":{"ephemeral_5m_input_tokens":40000}},{"cache_creation_input_tokens":200000}]}`: 0.075,
	} {
		u, _ := usageRead(json.RawMessage(text))
		if got := models["claude-haiku-5-5"].tooHigh(*u); math.Abs(got-want) > 1e-9 {
			t.Errorf("%s: %v, want %v", text, got, want)
		}
	}
	one, _ := usageRead(json.RawMessage(`{"cache_creation_input_tokens":80000,"cache_creation":{"ephemeral_5m_input_tokens":80000},"iterations":[{"cache_creation_input_tokens":80000}]}`))
	same(t, "one turn is the message", models["claude-haiku-5-5"].tooHigh(*one), 0.0)
	same(t, "a model with no price of its own", models["qwen38flash"].tooHigh(usage{Write: 5}), 0.0)
	for text, want := range map[string]float64{`{"cache_creation_input_tokens":1000000}`: 3, `{"output_tokens":7}`: 0,
		`{"cache_creation_input_tokens":2000000,"cache_creation":{"ephemeral_5m_input_tokens":1000000}}`:                                     3,
		`{"cache_creation_input_tokens":2000000,"cache_creation":{"ephemeral_5m_input_tokens":1000000,"ephemeral_1h_input_tokens":1000000}}`: 0} {
		u, _ := usageRead(json.RawMessage(text))
		if got := models["claude-opus-5-6"].tooHigh(*u); math.Abs(got-want) > 1e-6 {
			t.Errorf("%s: %v, want %v", text, got, want)
		}
	}
}
