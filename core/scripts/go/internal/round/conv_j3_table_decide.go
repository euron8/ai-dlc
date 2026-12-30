package round

import "slices"

// ConvSuccession is one row of the table of the steps that findings are deferred to: a series' stem, the step it
// belongs to, the step after that one, and the context digest that step writes.
type ConvSuccession = convJ3Succession

// ConvSuccessions is a copy of that table, for the test that holds it to the step files.
func ConvSuccessions() []ConvSuccession { return slices.Clone(convJ3Successors) }
