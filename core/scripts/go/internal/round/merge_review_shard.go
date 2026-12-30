package round

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
)

// mergeReviewShardSay prints each line as it is found, and keeps the refusals for the answer.
type mergeReviewShardSay struct {
	w    base.World
	refs mergeReviewRefusals
}

func (s *mergeReviewShardSay) Line(text string) { mergeSay(s.w.Stdout, "%s", text) }

// Add prints and keeps a refusal; nil is none.
func (s *mergeReviewShardSay) Add(r *mergeReviewRefusal) {
	if r != nil {
		s.Line(r.Line())
		s.refs.Add(r)
	}
}

// Result is the answer of a run with refusals.
func (s *mergeReviewShardSay) Result() base.Result {
	return base.Result{Exit: s.refs.Exit(), Values: map[string]string{"owners": s.refs.Owners()}}
}

// Refused prints one last refusal and answers.
func (s *mergeReviewShardSay) Refused(r *mergeReviewRefusal) base.Result {
	s.Add(r)
	return s.Result()
}

// mergeReviewShardRun checks shards one after another. What the frozen sha says is asked once, by the first shard
// that needs it.
type mergeReviewShardRun struct {
	w       base.World
	say     *mergeReviewShardSay
	rules   mergeReviewShardRules
	tally   mergeReviewShardTally
	tracked mergeReviewTracked
	advisor *mergeReviewAdvisorEra
	severe  *mergeReviewSeverityEra
	engine  *mergeReviewEngine
	advised bool             // the advisor line's legacy line was printed
	places  seal.ReviewAsked // where the shards lie: nothing between two of them can move a repository

	// owned gives the shard of a cross key when it is there to compare with.
	owned func(key string) (data []byte, there bool)
	// marked is false when the caller's count stands in for the completion marker; sealed is false when the content
	// seal is the caller's to ask.
	marked, sealed bool
}

// Check holds one shard to every rule. count is what mergeReviewShardForm takes. A finding the owning shard carries
// as well is printed and the check goes on; any other refusal is returned, and ends the run.
func (c *mergeReviewShardRun) Check(f mergeReviewShardFile, count string) *mergeReviewRefusal {
	l := c.rules.Lifts
	p := mergeReviewParse(f.Data, l.Critical, l.Important)
	if bad := mergeReviewShardOpen(c.rules, f, p, &c.tally); bad != nil {
		return bad
	}
	if c.advisor == nil {
		era := mergeReviewAdvisorAt(c.w, c.rules.At, l.Gate.RoleName)
		c.advisor = &era
	}
	if bad := c.advisor.Refusal(f.Key); bad != nil {
		return bad
	}
	legacy, bad := mergeReviewAdvisorGate(f.Data, f.Path, f.Key, *c.advisor)
	if bad != nil {
		return bad
	}
	if legacy != "" && !c.advised {
		c.advised = true
		c.say.Line(legacy)
	}
	entries, bad := mergeReviewClassGate(f.Data, f.Path, f.Key, l.Gate.RoleName, l.Classes)
	if bad != nil {
		return bad
	}
	if bad := c.tracked.Check(c.w, c.rules.At, entries, f.Path, f.Key); bad != nil {
		return bad
	}
	if bad := mergeReviewShardForm(c.rules, f, p, count, &c.tally); bad != nil {
		return bad
	}
	for _, x := range p.Findings {
		owner, cited, bad := mergeReviewShardFinding(c.rules, f, p, x)
		if bad != nil {
			return bad
		}
		if owner == "" {
			continue
		}
		if data, there := c.owned(owner); there && mergeReviewSameSet(data, "parts", cited) {
			c.say.Add(mergeReviewShardTwice(f, x.Line, cited, owner))
		}
	}
	severity := l.Severity
	if severity && l.Gate.Name == "qa" {
		if c.severe == nil {
			era := mergeReviewSeverityAt(c.w, c.rules.At)
			c.severe = &era
		}
		if bad := c.severe.Refusal(f.Key); bad != nil {
			return bad
		}
		if c.severe.State == mergeReviewEraLegacy {
			severity = false
			c.say.Line(mergeReviewSeverityLegacy(f.Path, c.rules.At, *c.severe))
		}
	}
	if bad := mergeReviewShardBacked(c.rules, f, p, severity); bad != nil {
		return bad
	}
	return c.complete(f)
}

// complete holds a shard to its completion marker and its content seal.
func (c *mergeReviewShardRun) complete(f mergeReviewShardFile) *mergeReviewRefusal {
	legacySeal, legacy, keyed := true, "", false
	var m mergeReviewMark
	if c.marked {
		m = mergeReviewMarkRead(f.Data)
	}
	if m.There {
		var bad *mergeReviewRefusal
		if keyed, bad = mergeReviewShardMarked(c.rules, f, m); bad != nil {
			return bad
		}
		legacySeal = !keyed
	}
	if !keyed {
		if c.engine == nil {
			e := mergeReviewEngineAt(c.w, c.rules.At)
			c.engine = &e
		}
		if bad := c.engine.Refusal(f.Key); bad != nil {
			return bad
		}
		if m.There {
			var bad *mergeReviewRefusal
			if legacy, bad = mergeReviewShardKeyless(c.rules.At, f, *c.engine); bad != nil {
				return bad
			}
		} else {
			// With no marker at all, a program that writes them asks for a sealed row.
			legacySeal = c.engine.State != mergeReviewEnginePresent
		}
	}
	if c.sealed {
		ans, err := c.places.Shard(c.w, f.Path, legacySeal)
		if bad := mergeReviewShardSealed(f, ans, err, legacySeal); bad != nil {
			return bad
		}
	}
	if legacy != "" {
		c.say.Line(legacy)
	}
	return nil
}
