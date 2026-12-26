package round

import "ai-dlc/internal/base"

// convK is what arms K, K2 and K3 keep between its steps and for the parts after it.
type convK struct {
	root      *string                 // the project above the series' first pass; nil until the first arm asks
	unread    error                   // why that project could not be looked for; nil when it was
	fault     *base.Result            // an arm asked for a release's stamp and the history could not be read
	histories map[string]convKHistory // the install histories read, by project root
}
