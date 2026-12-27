//go:build !darwin

package base

// storedAs is a shortcut this system has none of: every directory is read.
func storedAs(dir, name string) bool { return false }

// No command is given the terminal on this system: terminalGroup never finds one, so the others are not called.
func terminalGroup(fd uintptr) (pgid int, ok bool) { return 0, false }
func setTerminalGroup(fd uintptr, pgid int)        {}
func isStopped(pid int) bool                       { return false }
func killedBy(pid int) int                         { return 0 }
func isChild(pid int) bool                         { return false }
