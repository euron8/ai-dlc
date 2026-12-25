package hooks

import (
	"fmt"
	"path/filepath"

	"ai-dlc/internal/base"
)

// frameCaptureEnv names the capture switch: a directory. When it is set, every payload the program is given
// is written there as received, one file each. When it is unset nothing is written.
const frameCaptureEnv = "AI_DLC_HOOK_CAPTURE"

// frameCapture writes the payload when the switch is on. Nothing it meets changes the answer: a directory
// that cannot be made or written is passed over in silence.
func frameCapture(w base.World, event string, raw []byte) {
	dir := w.Env(frameCaptureEnv)
	if dir == "" {
		return
	}
	defer func() { _ = recover() }()
	if w.FS.Mkdir(dir, 0o755) != nil {
		return
	}
	name := fmt.Sprintf("%s-%d-%d.json", frameCaptureWord(event), w.Now().UnixNano(), w.Pid)
	_ = w.FS.WriteFile(filepath.Join(dir, name), raw, 0o600)
}

// frameCaptureWord is the event as a file-name part: letters only, "unknown" for anything else.
func frameCaptureWord(event string) string {
	if event == "" {
		return "unknown"
	}
	for _, c := range event {
		if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return "unknown"
		}
	}
	return event
}
