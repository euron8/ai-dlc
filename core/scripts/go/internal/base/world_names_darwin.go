package base

import (
	"encoding/binary"
	"runtime"
	"syscall"
	"unsafe"
)

// storedAs says that a directory holds an entry by exactly this name, asked of the system without reading the
// directory. It is a shortcut and never a refusal: false says only that the directory has to be read. It is
// true only where the system's answer is the entry's own name and could be no other's:
//   - the directory may be read, so what may not be listed is still not answered for;
//   - the entry is on the directory's own volume (a mounted volume is asked for by its own name), and that
//     volume is one that keeps a file's name with the file;
//   - the entry is a directory, or a file with one name.
//
// A link is asked for itself, not what it leads to.
func storedAs(dir, name string) bool {
	fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_DIRECTORY, 0)
	if err != nil {
		return false
	}
	syscall.Close(fd)
	at := dir + "/" + name
	var in, st syscall.Stat_t
	if syscall.Stat(dir, &in) != nil || syscall.Lstat(at, &st) != nil || st.Dev != in.Dev {
		return false
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFDIR && st.Nlink != 1 {
		return false
	}
	var vol syscall.Statfs_t
	if syscall.Statfs(dir, &vol) != nil || !volumeIs(vol.Fstypename[:], "apfs") {
		return false
	}
	got, ok := entryName(at)
	return ok && got == name
}

func volumeIs(got []int8, want string) bool {
	for i := 0; i < len(want); i++ {
		if got[i] != int8(want[i]) {
			return false
		}
	}
	return got[len(want)] == 0
}

// entryName is the name the system keeps for what is at a path (getattrlist with ATTR_CMN_NAME, the last
// name not followed).
func entryName(path string) (string, bool) {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return "", false
	}
	ask := struct { // struct attrlist
		count, _                        uint16
		common, volume, dir, file, fork uint32
	}{count: 5, common: 1}
	var buf [1100]byte // its length, where the name is and how long, the name and its closing NUL
	const noFollow = 1
	if _, _, e := syscall.Syscall6(syscall.SYS_GETATTRLIST, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&ask)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), noFollow, 0); e != 0 {
		return "", false
	}
	const ref = 4 // the reference to the name stands after the length, and counts from itself
	from := ref + int(int32(binary.NativeEndian.Uint32(buf[ref:])))
	size := int(binary.NativeEndian.Uint32(buf[ref+4:]))
	if from < ref+8 || size < 1 || size > len(buf) || from+size > len(buf) || buf[from+size-1] != 0 {
		return "", false
	}
	return string(buf[from : from+size-1]), true
}

// terminalGroup is the process group in front on a terminal. ok is false for a terminal this
// process does not belong to and for a file; a pipe answers too, with a group that is none (0).
func terminalGroup(fd uintptr) (pgid int, ok bool) {
	var g int32
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCGPGRP, uintptr(unsafe.Pointer(&g)))
	return int(g), e == 0
}

// setTerminalGroup puts a process group in front. A process that is not in front itself is stopped for asking
// (SIGTTOU), its whole group with it, unless the thread that asks has that signal blocked. It is blocked on this
// thread alone: os/signal can ignore it only for the whole process, every command started meanwhile would inherit
// that, and Reset does not undo it for this signal.
func setTerminalGroup(fd uintptr, pgid int) {
	const block, set = 1, 3 // SIG_BLOCK, SIG_SETMASK
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ttou, old := uint32(1)<<(syscall.SIGTTOU-1), uint32(0)
	if _, _, e := syscall.Syscall(syscall.SYS___PTHREAD_SIGMASK, block, uintptr(unsafe.Pointer(&ttou)), uintptr(unsafe.Pointer(&old))); e != 0 {
		return // asking now could stop this process
	}
	g := int32(pgid)
	syscall.Syscall(syscall.SYS_IOCTL, fd, syscall.TIOCSPGRP, uintptr(unsafe.Pointer(&g)))
	syscall.Syscall(syscall.SYS___PTHREAD_SIGMASK, set, uintptr(unsafe.Pointer(&old)), 0)
}

// isStopped says that a child of this process is stopped now. It takes nothing from the wait for its end.
func isStopped(pid int) bool {
	const byPid, noHang, stopped, noWait, codeStopped = 1, 1, 8, 0x20, 5 // P_PID, WNOHANG, WSTOPPED, WNOWAIT, CLD_STOPPED
	var info struct {                                                    // siginfo_t
		signo, errno, code, pid int32
		_                       [88]byte
	}
	_, _, e := syscall.Syscall6(syscall.SYS_WAITID, byPid, uintptr(pid), uintptr(unsafe.Pointer(&info)), noHang|stopped|noWait, 0, 0)
	return e == 0 && info.code == codeStopped
}

// isLost says that a child of this process is neither stopped, nor continued since it last stopped, nor ended. The system marks a command
// as stopped a moment before it suspends it, and a SIGCONT that comes in between is lost: the command stays suspended and reads so. One that
// never stopped or was continued by nobody reads so too, so it is asked only once a continue was sent. It takes nothing from any wait.
func isLost(pid int) bool {
	const byPid, noHang, exited, stopped, continued, noWait = 1, 1, 4, 8, 0x10, 0x20 // P_PID, WNOHANG, WEXITED, WSTOPPED, WCONTINUED, WNOWAIT
	var info struct {                                                                // siginfo_t, which the system leaves as it is when there is nothing to tell
		signo, errno, code, pid int32
		_                       [88]byte
	}
	_, _, e := syscall.Syscall6(syscall.SYS_WAITID, byPid, uintptr(pid), uintptr(unsafe.Pointer(&info)), noHang|exited|stopped|continued|noWait, 0, 0)
	return e == 0 && info.code == 0 // an error: it was waited for, and the number may be another's
}

// killedBy waits for the end of a child of this process and gives the signal it died of, else 0. The child is still to be waited for.
func killedBy(pid int) int {
	const byPid, exited, noWait, codeKilled, codeDumped = 1, 4, 0x20, 2, 3 // P_PID, WEXITED, WNOWAIT, CLD_KILLED, CLD_DUMPED
	var info struct {                                                      // siginfo_t
		signo, errno, code, pid, uid, status int32
		_                                    [80]byte
	}
	e := syscall.EINTR
	for e == syscall.EINTR {
		_, _, e = syscall.Syscall6(syscall.SYS_WAITID, byPid, uintptr(pid), uintptr(unsafe.Pointer(&info)), exited|noWait, 0, 0)
	}
	if e != 0 || info.code != codeKilled && info.code != codeDumped {
		return 0
	}
	return int(info.status)
}

// isChild says that a process is a child of this one, ended or not, and takes nothing from the wait for its end.
func isChild(pid int) bool {
	const byPid, noHang, exited, noWait = 1, 1, 4, 0x20 // P_PID, WNOHANG, WEXITED, WNOWAIT
	var info [104]byte                                  // siginfo_t
	_, _, e := syscall.Syscall6(syscall.SYS_WAITID, byPid, uintptr(pid), uintptr(unsafe.Pointer(&info[0])), noHang|exited|noWait, 0, 0)
	return e == 0
}

// renameNewCall is renameatx_np with RENAME_EXCL: its number, which package syscall does not have, the working
// directory for a descriptor, and the flag.
func renameNewCall() (call, cwd, flag uintptr) { return 488, ^uintptr(1), 4 }
