package record

import "ai-dlc/internal/base"

// JoinPlanPath is the plan file of one repair directory.
func JoinPlanPath(dir string) string { return dir + "/" + JoinPlanName }

// JoinPlanWrite writes a repair directory's plan: the lines as the join prints them, from JOINED: on. A reader
// sees the old file or the whole new one.
func JoinPlanWrite(w base.World, dir string, lines []string) error {
	return w.FS.WriteFile(JoinPlanPath(dir), JoinPlanBytes(lines), 0o644)
}

// JoinPlanRead reads it. A directory without one answers an error wrapping fs.ErrNotExist.
func JoinPlanRead(w base.World, dir string) (JoinPlan, error) {
	data, err := w.FS.ReadFile(JoinPlanPath(dir))
	if err != nil {
		return JoinPlan{}, err
	}
	return JoinPlanParse(data), nil
}
