package extract

// event is one transcript line, reduced to what the tables need. Times are milliseconds since 1970.
type event struct {
	T          int64
	Line       int // its line in the file, from 1
	Type, Sub  string
	UUID       string
	Compact    bool // the summary a compaction leaves
	Human      bool // the operator's own words
	Resume     bool // a typed bare `/ai-dlc resume`
	Restart    bool // a typed /restart
	Settings   bool // a typed command of the client's own, such as /model, that asks the lead for nothing, or what it printed
	Notice     bool // a message from a task, a teammate or another session
	Update     bool // a turn of the update skill
	NoticeID   string
	Started    string   // the background command this result says was started
	Stopped    []string // background commands a stop call ended
	Msg, Model string
	Usage      *usage
	Uses       []use
	Results    []result
	Hook       *hookRun
}

type use struct {
	ID, Name   string
	Step       string // the step file a Read names, without .md
	Later      bool   // that Read began below the file's first line
	Role, Desc string // an agent's
	Key        string // what the call is filed under: the tool, or a program for Bash
}

type result struct {
	ID    string
	Agent string // the agent that this call started
	Err   bool
	Bytes int
}

type hookRun struct {
	Name, Event, Kind string
	MS                float64
	Bytes             int
}

// consult is one question to an advisor and what came of it.
type consult struct {
	T       int64
	Line    int
	ID      string
	Done    int64
	Answer  string // "", "success" or "error"
	Outcome string // the agent's own word for it, "" when it gave none
}

// factKind says what an executed call did to the pipeline's position.
type factKind int

const (
	factStep     factKind = iota // the step in force is Step
	factOpen                     // a gate opened
	factClose                    // a gate closed
	factDropGate                 // a gate was abandoned
	factPause                    // the pause flag went up
	factUnpause                  // the pause flag came down
	factStart                    // sprint Sprint was started
	factEnd                      // sprint Sprint was closed
	factNone                     // nothing: a run of a program that says the same line for other work
	factLost                     // something: a program of the pipeline's ran in a way that is not read
)

// fact is one thing an executed call did. T is when the call's outcome was known.
type fact struct {
	T           int64
	Kind        factKind
	Step        string
	Gate, Nonce string
	Sprint      int
	Source      string // "call", "old call" or "record"
	Session     string
	Began       int64 // when the call was made
}

// doubt is a call that may have moved the pipeline.
type doubt struct {
	T     int64
	What  string
	Kind  factKind
	F     fact // what it did if it did it, with no session
	Ended bool // the transcript tells when the call ended
}

// key is the doubt without what a copy of the call in another file may show otherwise.
func (d doubt) key() doubt { return doubt{T: d.T, What: d.What, Kind: d.Kind} }

// transcript is one file, reduced.
type transcript struct {
	Session   string
	Agent     string // "" for a lead
	Events    []event
	Facts     []fact
	Consults  []consult
	Unclear   []doubt         // pipeline calls whose outcome cannot be told
	Settled   []doubt         // those that settleGates decided
	Nonces    map[string]bool // the gates' nonces that its calls name
	Partial   int             // command lines that could not be read to their end
	Skipped   int             // lines that are no JSON object
	BadUsage  int             // messages with a token count that cannot be read whole
	NoTime    int             // records without a time that can be read
	BadAnswer int             // answers of an advisor that cannot be read
}

func (t *transcript) first() int64 {
	if len(t.Events) == 0 {
		return 0
	}
	first := t.Events[0].T
	for _, e := range t.Events {
		first = min(first, e.T)
	}
	return first
}

func (t *transcript) last() int64 {
	var last int64
	for _, e := range t.Events {
		last = max(last, e.T)
	}
	return last
}
