// Package finish runs the tests of package update that internal/basetest/share gives it, in a test binary of their own.
package finish

import (
	"testing"

	"ai-dlc/internal/basetest/share"
)

func TestShare(t *testing.T) { share.Run(t) }
