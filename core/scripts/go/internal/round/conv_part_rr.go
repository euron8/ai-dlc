package round

// convR is what arm R keeps between its steps and for the parts after it.
type convR struct {
	derived map[string][]string // by pass file: the keys the derivation gives, whatever the pass declares
}
