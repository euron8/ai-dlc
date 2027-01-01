package round

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

var errMergeRecordRunPlace = errors.New("it was found through an entry of PATH that is not from the root, so it was not started: name it by a path")

// mergeRecordRunStart runs the command in dir and answers its exit and what it had written, standard output and
// standard error as one stream, when it ended. The command writes into the capture file itself, and what a child it
// left behind writes later is in neither the answer nor the file that is kept. started is false for a command that
// could not be started, whose exit is then 127. The error: the capture could not be made.
//
// The command sees dir as PWD (its links as they are spelled), the C locale, and none of the variables a git hook exports.
//
// locked says that this call holds the box's suite lock: the command is then marked as admitted, and the lock is held until
// it has ended. What runs marked, by this call or by the one that started this program, has no probe to queue behind.
func mergeRecordRunStart(w base.World, dir, capture string, argv []string, locked bool) (output []byte, exit int, started bool, err error) {
	pwd, plain := mergeRecordRunPWD(dir)
	if !plain {
		if pwd, err = mergePhysical(w, dir); err != nil {
			return nil, 0, false, err
		}
	}
	why := mergeRecordRunCannot(w, pwd, argv[0])
	if why == nil {
		cmd := base.Cmd{Dir: dir, Argv: argv, OutputFile: capture, Unset: mergeGitUnset, Env: []string{"LC_ALL=C", "PWD=" + pwd},
			Group: base.GroupShared}
		if locked {
			cmd.Env = append(cmd.Env, record.SuiteAdmittedEnv+"=1")
			cmd.Group, cmd.Outlast = base.GroupSharedINT, true
		}
		if locked || w.Env(record.SuiteAdmittedEnv) != "" {
			cmd.Unset = append(slices.Clone(mergeGitUnset), record.SuiteProbeEnv)
		}
		out := w.Run(cmd)
		if why = out.Err; why == nil {
			if output, err = w.FS.ReadFile(capture); err != nil {
				return nil, out.Exit, true, err
			}
			// The same bytes under the same name in a new file: a child still writing has the old one.
			return output, out.Exit, true, w.FS.WriteFile(capture, output, 0o644)
		}
	}
	output = []byte(fmt.Sprintf("%s: %v\n", argv[0], why))
	return output, 127, false, w.FS.WriteFile(capture, output, 0o644)
}

// mergeRecordRunCannot says why a command is not to be started: its name is no path, and PATH finds it below dir,
// where the start, which looks from this program's own directory, would find another file or none.
func mergeRecordRunCannot(w base.World, dir, name string) error {
	if strings.Contains(name, "/") {
		return nil
	}
	for _, d := range strings.Split(w.Env("PATH"), ":") {
		at := d
		if !strings.HasPrefix(d, "/") {
			at = dir + "/" + mergePathOr(d, ".")
		}
		if st, err := w.FS.Stat(at + "/" + name); err != nil || !st.IsRegular || st.Mode&0o111 == 0 {
			continue
		}
		if at != d {
			return errMergeRecordRunPlace
		}
		return nil
	}
	return nil
}
