package checks

import (
	"os"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestMain(m *testing.M) { os.Exit(basetest.RunShared(m)) }
