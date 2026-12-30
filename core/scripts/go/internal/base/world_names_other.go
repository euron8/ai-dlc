//go:build !darwin

package base

import "runtime"

// storedAs is a shortcut this system has none of: every directory is read.
func storedAs(dir, name string) bool { return false }

// No command is given the terminal on this system: terminalGroup never finds one, so the others are not called.
func terminalGroup(fd uintptr) (pgid int, ok bool) { return 0, false }
func setTerminalGroup(fd uintptr, pgid int)        {}
func isStopped(pid int) bool                       { return false }
func isLost(pid int) bool                          { return false }
func killedBy(pid int) int                         { return 0 }
func isChild(pid int) bool                         { return false }

// renameNewCall is Linux's renameat2 with RENAME_NOREPLACE: its number, the working directory for a descriptor,
// and the flag. Package syscall has the number for some of these only; call is 0 where none is known.
func renameNewCall() (call, cwd, flag uintptr) {
	if runtime.GOOS != "linux" {
		return 0, 0, 0
	}
	switch runtime.GOARCH {
	case "arm64", "loong64", "riscv64":
		call = 276
	case "amd64":
		call = 316
	case "s390x":
		call = 347
	case "386":
		call = 353
	case "ppc64", "ppc64le":
		call = 357
	case "arm":
		call = 382
	case "mips", "mipsle":
		call = 4351
	case "mips64", "mips64le":
		call = 5311
	}
	return call, ^uintptr(99), 1
}
