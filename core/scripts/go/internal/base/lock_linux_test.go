//go:build arm64 || loong64 || mips64 || mips64le || riscv64 || s390x

package base

import (
	"syscall"
	"testing"
)

// The number of the rename is package syscall's own, on the machines it has one for.
func TestRenameNewCallIsTheSystemsOwn(t *testing.T) {
	if call, _, _ := renameNewCall(); call != syscall.SYS_RENAMEAT2 {
		t.Errorf("the call is %d, want %d", call, syscall.SYS_RENAMEAT2)
	}
}
