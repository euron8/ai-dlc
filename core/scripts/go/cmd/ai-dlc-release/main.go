// Command ai-dlc-release: see the package list in internal/base/doc.go.
package main

import (
	"ai-dlc/internal/base"
	_ "ai-dlc/internal/checks"
	_ "ai-dlc/internal/derive"
	_ "ai-dlc/internal/extract"
	_ "ai-dlc/internal/gate"
	_ "ai-dlc/internal/prov"
	_ "ai-dlc/internal/record"
	_ "ai-dlc/internal/release"
	_ "ai-dlc/internal/round"
	_ "ai-dlc/internal/seal"
	_ "ai-dlc/internal/shard"
	_ "ai-dlc/internal/state"
	_ "ai-dlc/internal/steer"
)

func main() { base.Main() }
