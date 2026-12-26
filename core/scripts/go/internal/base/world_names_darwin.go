package base

import (
	"encoding/binary"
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
