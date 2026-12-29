package extract

import (
	"encoding/json"
	"slices"
)

// Prices, dollars per million tokens, by exact model id.
//
// Source: https://platform.claude.com/docs/en/about-claude/pricing, "Model pricing", read 2026-12-29. The session
// that runs an analysis compares this table with that page first and changes it in a commit of its own. A model id
// that is not here is never priced at nothing: the run names it and ends with exit 1.
type price struct {
	In, Write5, Write1, Read, Out float64
}

// modelRow is one model: Over is its price for a prompt above overPrompt tokens, nil when there is one price. Fast
// says the model has a fast mode, which costs twice as much in every column. Local is a model that ran on the
// project's own machine: it costs nothing, and the tables show its calls and tokens. Harness is the id the client
// writes on messages no model wrote.
type modelRow struct {
	price
	Over                 *price
	Fast, Local, Harness bool
}

const overPrompt = 100000

// usOnly is what inference kept in the United States costs on top.
const usOnly = 1.1

var (
	priceFable52  = price{8, 10, 16, 0.20, 40}
	priceFable51  = price{10, 12.5, 20, 0.25, 50}
	priceFable5   = price{10, 12.5, 20, 1, 50}
	priceOpus55   = price{4, 5, 8, 0.20, 20}
	priceOpus5    = price{5, 6.25, 10, 0.50, 25}
	priceSonnet55 = price{2, 2.5, 4, 0.10, 10}
	priceSonnet5  = price{2, 2.5, 4, 0.20, 10}
	priceSonnet46 = price{3, 3.75, 6, 0.30, 15}
	priceHaiku55  = price{0.10, 0.125, 0.20, 0.01, 0.50}
	priceHaiku45  = price{1, 1.25, 2, 0.10, 5}
)

var models = map[string]modelRow{
	"claude-fable-5-2":          {price: priceFable52, Fast: true},
	"claude-fable-5-1":          {price: priceFable51},
	"claude-fable-5":            {price: priceFable5},
	"claude-opus-5-6":           {price: priceOpus55, Fast: true},
	"claude-opus-5-5":           {price: priceOpus55, Fast: true},
	"claude-opus-5":             {price: priceOpus5, Fast: true},
	"claude-opus-4-8":           {price: priceOpus5},
	"claude-opus-4-7":           {price: priceOpus5},
	"claude-opus-4-6":           {price: priceOpus5},
	"claude-sonnet-5-6":         {price: priceSonnet55},
	"claude-sonnet-5-5":         {price: priceSonnet55},
	"claude-sonnet-5":           {price: priceSonnet5},
	"claude-sonnet-4-6":         {price: priceSonnet46},
	"claude-haiku-5-5":          {price: priceHaiku55, Over: &price{0.50, 0.625, 1, 0.05, 2.50}},
	"claude-haiku-4-5":          {price: priceHaiku45},
	"claude-haiku-4-5-20251001": {price: priceHaiku45},

	"qwen38flash-mlx":   {Local: true},
	"qwen38flash":       {Local: true},
	"qwen38flash-m5max": {Local: true},
	"qwen4a3b":          {Local: true},
	"qwen4a3b-8bit":     {Local: true},
	"deepseek41":        {Local: true},

	"<synthetic>": {Harness: true},
}

// usage is the token count of one message.
type usage struct {
	In, Write, Write5, Write1, Read, Out int64
	Fast, US                             bool
	Advisor                              []advisorUse
	Turns                                []usage // the message's own turns, when it has several and they add up to the total
	Mixed                                bool    // it has several and they do not
	Unpriced, Searches                   int64   // cache tokens of advisor turns, and web searches: both in no figure
}

// advisorUse is one advisor turn inside a message. The message's own counts leave its input and output out. Its cache
// tokens are in no figure: the message's counts may already hold them.
type advisorUse struct {
	Model   string
	In, Out int64
}

type usageJSON struct {
	In     int64  `json:"input_tokens"`
	Write  int64  `json:"cache_creation_input_tokens"`
	Read   int64  `json:"cache_read_input_tokens"`
	Out    int64  `json:"output_tokens"`
	Speed  string `json:"speed"`
	Geo    string `json:"inference_geo"`
	Writes *struct {
		M5 int64 `json:"ephemeral_5m_input_tokens"`
		H1 int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
	Tools struct {
		Searches int64 `json:"web_search_requests"`
	} `json:"server_tool_use"`
	Type       string      `json:"type"`
	Model      string      `json:"model"`
	Iterations []usageJSON `json:"iterations"`
}

// usageRead reads a message's usage object; nil when there is none. whole is false when a part of it is of another
// kind than expected: the other parts are read all the same.
func usageRead(raw json.RawMessage) (u *usage, whole bool) {
	var j *usageJSON
	err := json.Unmarshal(raw, &j)
	if j == nil {
		return nil, err == nil
	}
	if j.In < 0 || j.Write < 0 || j.Read < 0 || j.Out < 0 {
		return nil, false
	}
	whole = err == nil
	u = &usage{Searches: j.Tools.Searches, In: j.In, Write: j.Write, Read: j.Read, Out: j.Out, Fast: j.Speed == "fast", US: j.Geo == "us"}
	if j.Writes != nil {
		u.Write5, u.Write1 = j.Writes.M5, j.Writes.H1
	}
	// With several turns in one message the total counts every turn and the breakdown only the first: the turns' own
	// breakdowns are taken when they add up to the total.
	if u.Write5+u.Write1 != u.Write && len(j.Iterations) > 1 {
		var m5, h1 int64
		all := true
		for _, it := range j.Iterations {
			if it.Writes == nil {
				all = false
				break
			}
			m5, h1 = m5+it.Writes.M5, h1+it.Writes.H1
		}
		if all && m5+h1 == u.Write {
			u.Write5, u.Write1 = m5, h1
		}
	}
	if u.Write5+u.Write1 > u.Write {
		u.Write5, u.Write1 = 0, 0
	}
	var sum usage
	wrote := "" // the model of the turns that are the message's own
	for _, it := range j.Iterations {
		switch it.Type {
		case "advisor_message":
			u.Advisor = append(u.Advisor, advisorUse{it.Model, it.In, it.Out})
			u.Unpriced += it.Write + it.Read
			whole = whole && it.In >= 0 && it.Out >= 0
		case "message", "":
			turn := usage{In: it.In, Write: it.Write, Read: it.Read, Out: it.Out}
			if it.Writes != nil && it.Writes.M5+it.Writes.H1 <= it.Write {
				turn.Write5, turn.Write1 = it.Writes.M5, it.Writes.H1
			}
			u.Turns = append(u.Turns, turn)
			sum.In, sum.Write, sum.Read, sum.Out = sum.In+it.In, sum.Write+it.Write, sum.Read+it.Read, sum.Out+it.Out
			whole = whole && (it.Model == "" || wrote == "" || it.Model == wrote)
			wrote = max(wrote, it.Model)
		default: // a turn of another kind, whose tokens the totals may leave out
			whole = false
		}
	}
	if u.Mixed = len(u.Turns) > 1 && (sum.In != u.In || sum.Write != u.Write || sum.Read != u.Read || sum.Out != u.Out); u.Mixed {
		u.Turns = nil
	}
	return u, whole
}

// cost is dollars. Tiered prices each cache write at the lifetime its record states, and at one hour where it states
// none; All5 and All1 price every cache write at one lifetime. Advisor is the advisor turns, in none of the three.
// Stand is Tiered with a local model's tokens at the price of the hosted model that stands in for it.
type cost struct {
	Tiered, All5, All1, Advisor, Stand float64
}

func (c *cost) add(d cost) {
	c.Tiered += d.Tiered
	c.All5 += d.All5
	c.All1 += d.All1
	c.Advisor += d.Advisor
	c.Stand += d.Stand
}

// tooHigh is what Tiered is too high at most: cache writes without a lifetime stand at one hour in it.
func (m modelRow) tooHigh(u usage) (most float64) {
	for _, turn := range m.turns(u) {
		if turn.Write > 0 {
			_, all5, all1 := m.dollars(turn)
			most += (all1 - all5) * float64(turn.Write-turn.Write5-turn.Write1) / float64(turn.Write)
		}
	}
	return most
}

// turns is what has one prompt each: a message whole, or its turns where the price depends on the prompt.
func (m modelRow) turns(u usage) []usage {
	if m.Over == nil || len(u.Turns) < 2 {
		return []usage{u}
	}
	out := slices.Clone(u.Turns)
	for i := range out {
		out[i].Fast, out[i].US = u.Fast, u.US
	}
	return out
}

// priceOf prices one message. standIn is the hosted model id whose price stands in for a local one, "" for none.
// unknown names every model id that has no price; its tokens are then in no figure.
func priceOf(model string, u usage, standIn string) (c cost, unknown []string) {
	row, ok := models[model]
	switch {
	case ok && row.Over != nil && u.Mixed && u.In+u.Write+u.Read > overPrompt:
		unknown = append(unknown, model+" (several turns that do not add up, one of which may have the higher price)")
	case !ok, u.Fast && !row.Fast && !row.Local && !row.Harness:
		if ok {
			model += " (fast mode)"
		}
		unknown = append(unknown, model)
	case row.Harness:
	case row.Local:
		if in, ok := models[standIn]; ok {
			c.Stand, _, _ = in.dollars(u)
		}
	default:
		c.Tiered, c.All5, c.All1 = row.dollars(u)
		c.Stand = c.Tiered
	}
	for _, a := range u.Advisor {
		row, ok := models[a.Model]
		if !ok {
			unknown = append(unknown, a.Model+" (advisor)")
			continue
		}
		d, _, _ := row.dollars(usage{In: a.In, Out: a.Out})
		c.Advisor += d
	}
	return c, unknown
}

// dollars prices a message by its prompts: each turn has one of its own.
func (m modelRow) dollars(u usage) (tiered, all5, all1 float64) {
	if turns := m.turns(u); len(turns) > 1 {
		for _, turn := range turns {
			t, a5, a1 := m.dollars(turn)
			tiered, all5, all1 = tiered+t, all5+a5, all1+a1
		}
		return tiered, all5, all1
	}
	p, times := m.price, 1.0
	if m.Over != nil && u.In+u.Write+u.Read > overPrompt {
		p = *m.Over
	}
	if u.Fast {
		times *= 2
	}
	if u.US {
		times *= usOnly
	}
	times /= 1e6
	rest := float64(u.In)*p.In + float64(u.Read)*p.Read + float64(u.Out)*p.Out
	tiered = times * (rest + float64(u.Write5)*p.Write5 + float64(u.Write-u.Write5)*p.Write1)
	return tiered, times * (rest + float64(u.Write)*p.Write5), times * (rest + float64(u.Write)*p.Write1)
}
