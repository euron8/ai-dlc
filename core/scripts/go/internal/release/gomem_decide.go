package release

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// goMemBlocks is the size of the volume in blocks of 512 bytes: 4 GiB.
const goMemBlocks = 8388608

// goMemAt is where the volume of a run lies, and the directory above it, which is this user's alone. Package base reads the directory above
// a mount point for each path that it resolves on the volume, so that directory must not be /private/tmp, which holds what every program has left there.
// MemoryPlace of package basetest knows the same form.
func goMemAt(uid, pid int) (above, at string) {
	above = fmt.Sprintf("/private/tmp/ai-dlc-go-mem-%d", uid)
	return above, fmt.Sprintf("%s/%d", above, pid)
}

// goMemNumber reads a number that is written in the one usual way: no sign and no zero before it.
func goMemNumber(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 0 && strconv.Itoa(n) == s
}

// goMemDisk says whether a name is that of a whole disk: disk7.
func goMemDisk(name string) bool {
	number, is := strings.CutPrefix(name, "disk")
	_, whole := goMemNumber(number)
	return is && whole
}

// goMemSlice is the disk of which a name is a part: disk7 for disk7s1. "": it is none.
func goMemSlice(name string) string {
	if at := strings.LastIndex(name, "s"); at > 0 && goMemDisk(name[:at]) {
		if _, is := goMemNumber(name[at+1:]); is {
			return name[:at]
		}
	}
	return ""
}

// goMemDevice reads the one device that hdiutil attach names.
func goMemDevice(said []byte) (string, error) {
	words := base.FieldsAwk(string(said))
	if len(words) == 1 {
		if disk, is := strings.CutPrefix(words[0], "/dev/"); is && goMemDisk(disk) {
			return disk, nil
		}
	}
	return "", fmt.Errorf("hdiutil attach names no device: %q", said)
}

// goMemRAM says whether hdiutil info lists a disk as a device in memory: below an image-path that begins with ram:.
func goMemRAM(info []byte, disk string) bool {
	ram := false
	for line := range strings.Lines(string(info)) {
		words := base.FieldsAwk(line)
		switch {
		case strings.HasPrefix(line, "===="): // the next image
			ram = false
		case len(words) > 0 && words[0] == "image-path":
			ram = len(words) > 2 && strings.HasPrefix(words[2], "ram:")
		case len(words) > 0 && words[0] == "/dev/"+disk:
			return ram
		}
	}
	return false
}

type goMemID struct{ DeviceIdentifier string }

// goMemContainer is what diskutil apfs list says of one container.
type goMemContainer struct {
	ContainerReference      string
	PhysicalStores, Volumes []goMemID
}

func goMemContainers(text []byte) ([]goMemContainer, error) {
	var all struct{ Containers []goMemContainer }
	if err := json.Unmarshal(text, &all); err != nil {
		return nil, fmt.Errorf("the list of diskutil is not understood: %v", err)
	}
	return all.Containers, nil
}

// goMemContainerOn is the one container that lies on this disk and on no other.
func goMemContainerOn(all []goMemContainer, disk string) (string, error) {
	var on []string
	for _, c := range all {
		if slices.Equal(c.PhysicalStores, []goMemID{{disk}}) {
			on = append(on, c.ContainerReference)
		}
	}
	if len(on) != 1 || !goMemDisk(on[0]) {
		return "", fmt.Errorf("diskutil lists no one container on %s: %q", disk, on)
	}
	return on[0], nil
}

// goMemStore is the disk that a container lies on, or "" when there is no such container or not one disk.
func goMemStore(all []goMemContainer, container string) string {
	for _, c := range all {
		if c.ContainerReference == container && len(c.PhysicalStores) == 1 {
			return c.PhysicalStores[0].DeviceIdentifier
		}
	}
	return ""
}

// goMemVolume is the only volume of a container.
func goMemVolume(all []goMemContainer, container string) (string, error) {
	var in []goMemID
	for _, c := range all {
		if c.ContainerReference == container {
			in = append(in, c.Volumes...)
		}
	}
	if len(in) != 1 || goMemSlice(in[0].DeviceIdentifier) != container {
		return "", fmt.Errorf("diskutil lists no one volume in %s: %q", container, in)
	}
	return in[0].DeviceIdentifier, nil
}

// goMemMount is a volume that is mounted where a run puts its own.
type goMemMount struct {
	pid           int // the run's
	at, container string
}

// goMemMounts is those that mount lists, of this user's runs.
func goMemMounts(text []byte, uid int) (all []goMemMount) {
	for line := range strings.Lines(string(text)) {
		device, rest, _ := strings.Cut(line, " on ")
		at := rest[:max(strings.LastIndex(rest, " ("), 0)]
		pid, is := goMemNumber(at[strings.LastIndex(at, "/")+1:])
		if _, ours := goMemAt(uid, pid); is && pid > 0 && at == ours {
			all = append(all, goMemMount{pid, at, goMemSlice(strings.TrimPrefix(device, "/dev/"))})
		}
	}
	return all
}

// goMemIndexed says whether mdutil says that Spotlight indexes the volume.
func goMemIndexed(said []byte) bool { return strings.Contains(string(said), "Indexing enabled") }
