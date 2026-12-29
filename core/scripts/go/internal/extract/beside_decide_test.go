package extract

import "testing"

// A run whose failure would not be seen, beside each thing that can print the line of an earlier run, and beside things
// that cannot.
func TestWhatStandsBesideARunThatIsCut(t *testing.T) {
	for _, c := range []struct {
		beside string
		clean  bool
	}{
		{"grep GATE-RUN docs/gates.md | tail -1", false}, {`grep "$N" docs/gates.md`, false}, {"awk '/GATE-RUN/' docs/gates.md", false},
		{"rg GATE-RUN docs/run.jsonl", false}, {"cat docs/gates.md", false}, {"diff /tmp/old.log /tmp/new.log", false},
		{"diff /tmp/a.md /tmp/b.md", false}, {`tr -d x < /tmp/g.md`, false}, {"paste /tmp/g.md", false}, {`echo "$(</tmp/g.md)"`, false},
		{`while read -r l; do echo "$l"; done < /tmp/g.md`, false}, {"git log -5 --format=%B | grep PASS", false}, {"git log -5", false},
		{"git cat-file -p HEAD:log", false}, {"git -C /w show HEAD:log", false}, {"git diff", false}, {"python3 show.py", false}, {"python3 show.py 2>/dev/null", false},
		{"ls | python3 show.py", false}, {"ls | xargs cat", false}, {"find . -exec cat {} +", false}, {"rg x", false}, {"sqlite3 db .dump", false},
		{"make >&2", false}, {"$F", false}, {"rg -L x docs/gates.md", false}, {"rg -tlog x", false}, {"python3 show.py > /dev/stderr", false},
		{"grep -L x docs/gates.md", true},
		{"ls -la", true}, {"grep -c x docs/gates.md", true}, {"rg -l x", true}, {"git status --short", true}, {"git -C /w add x", true},
		{"git log --oneline -3", true}, {"git log --format=%h", true}, {"git diff --stat", true}, {"make > /tmp/make.out 2>&1", true},
		{"python3 show.py >/dev/null", true}, {"echo done; date", true}, {"find . -name x", true}, {"ls | head -3", true}, {"X=$(date)", true},
		{"wc -l docs/gates.md", true}, {engine + " look gate", true}, {"bash scripts/ai-dlc/validate-x.sh", true}, {"sed -i '' s/a/b/ docs/x.md", true},
	} {
		want, unclear := []string(nil), 1
		if c.clean {
			want, unclear = []string{"1:open:requirements:requirements:" + gateNonce}, 0
		}
		for _, command := range []string{arms + " 2>&1 | grep -v x; " + c.beside, c.beside + "; " + arms + " 2>&1 | grep -v x"} {
			l := (&tape{}).run(0, command, "1\n"+armed, false).lead("s")
			same(t, command, deeds(l.Facts), want)
			same(t, command+": unclear", len(l.Unclear), unclear)
		}
	}
}

// Each way of running one gate program, beside a program that can print an earlier run's line: only the ways that show all
// that the run says are counted.
func TestWhereARunsOutputGoes(t *testing.T) {
	const show = "; python3 show.py"
	for _, c := range []struct {
		run  string
		seen bool
	}{
		{arms, true}, {arms + " 2>&1", true}, {arms + " | cat", true}, {arms + " 2>&1 | tee /tmp/a.log", true}, {arms + " 2>&1 | tail -1", true},
		{"for i in 1; do " + arms + "; done", true}, {"{ " + arms + "; echo x; }", true}, {"(cd core && " + arms + ")", true},
		{arms + " > /tmp/a.log 2>&1; cat /tmp/a.log", true}, {arms + " > /tmp/a.log; cat /tmp/a.log", true}, {arms + " 2>&1 | tee /tmp/a.log >/dev/null; tail -5 /tmp/a.log", true},
		{arms + " 2>&1 | tail -5 > /tmp/a.log; cat /tmp/a.log", true}, {arms + " > /tmp/a.log 2>&1; echo x >> /tmp/a.log; cat /tmp/a.log", true},
		{arms + " 2>&1 | tee /tmp/a.log >/dev/null", false}, {arms + " 2>&1 | tail -5 > /tmp/a.log", false}, {arms + " 2>&1 | tail -c 90", false},
		{"O=$(" + arms + " 2>&1)", false}, {"O=$(" + arms + ` 2>&1); echo "$O" | grep -c x`, false},
		{"if O=$(" + arms + " 2>&1); then echo ok; else echo bad; fi", false}, {"{ " + arms + "; echo x; } 2>&1 | grep -c x", false},
		{"{ echo a; " + arms + "; } 2>&1 | grep x", false}, {"for i in 1; do " + arms + "; done 2>&1 | grep x", false},
		{"bash -c '" + arms + "; echo x' 2>&1 | grep x", false}, {"{ " + arms + "; echo x; } >/dev/null", false},
		{arms + " > /tmp/a.log 2>/dev/null; cat /tmp/a.log", false}, {arms + " > /tmp/a.log 2>/tmp/e.log; cat /tmp/a.log", false},
		{arms + " 2>/dev/null; make > /tmp/m.txt 2>&1; tail -2 /tmp/m.txt", false}, {arms + " > /tmp/a.log 2>&1; cat /tmp/a.log | grep x", false},
		{arms + " > /tmp/a.log 2>&1; make >> /tmp/a.log; cat /tmp/a.log", false}, {"make > /tmp/s.txt; " + arms + " 2>&1 | grep -c x; tail -1 /tmp/s.txt", false},
		{arms + " 2>&1 | grep x > /tmp/a.log; cat /tmp/a.log", false}, {arms + " > /dev/stderr", false}, {arms + " > /tmp/a.log 2>&1 | cat", false}, {arms + " >> /tmp/a.md 2>&1; cat /tmp/a.md", false},
		{arms + " > $A 2>&1; cat $B", false},
	} {
		want, unclear := []string(nil), 1
		if c.seen {
			want, unclear = []string{"1:open:requirements:requirements:" + gateNonce}, 0
		}
		l := (&tape{}).run(0, c.run+show, armed, false).lead("s")
		same(t, c.run, deeds(l.Facts), want)
		same(t, c.run+": unclear", len(l.Unclear), unclear)
	}
	const owed = "gate transition 5.1 3"
	for _, c := range []struct {
		pipe    string
		unclear int
	}{{" 2>&1 | tail -1", 1}, {" 2>&1 | tail -n 3", 1}, {" 2>&1 | tail -20", 0}, {"", 0}} {
		l := (&tape{}).run(0, engine+" "+owed+c.pipe+"; tail -1 docs/log.md", "lead rows owed at "+gateNonce+": x", false).lead("s")
		same(t, "a refusal of several lines"+c.pipe, []int{len(l.Facts), len(l.Unclear)}, []int{1 - c.unclear, c.unclear})
	}
	for _, c := range []struct {
		name, first, then string
		unclear           int
	}{
		{"its lines picked into a file", arms + " 2>&1 | grep PASS > /tmp/a.txt; ls", "cat /tmp/a.txt docs/gates.md | tail -1", 1},
		{"its start in a file", arms + " 2>&1 | head -5 > /tmp/a.txt; ls", "cat /tmp/a.txt; python3 show.py", 1},
		{"its end in a file", arms + " 2>&1 | tail -5 > /tmp/a.txt; ls", "cat /tmp/a.txt; python3 show.py", 0},
		{"its lines picked into a file, beside nothing", arms + " 2>&1 | grep PASS > /tmp/a.txt; ls", "cat /tmp/a.txt", 0},
		{"in a file, with a pipe that gets nothing", arms + " > /tmp/a.txt 2>&1 | cat", "cat /tmp/a.txt; python3 show.py", 0},
		{"another program's file", arms + " 2>&1 | grep -c x; python3 show.py > /tmp/s.txt", "tail -1 /tmp/s.txt", 1},
	} {
		l := (&tape{}).run(0, c.first, "1", false).run(5, c.then, armed, false).lead("s")
		same(t, c.name, []int{len(l.Facts), len(l.Unclear)}, []int{1 - c.unclear, c.unclear})
	}
	l := (&tape{}).run(0, "O=$("+setA+" 2>&1); echo rc=$?"+show, "rc=2\n"+wrote1, false).lead("s")
	same(t, "captured, its exit printed", []int{len(l.Facts), len(l.Unclear)}, []int{0, 1})
	l = (&tape{}).run(0, "trap 'exit 0' EXIT"+show+"; "+setA+" 2>/dev/null", wrote1, false).lead("s")
	same(t, "a trap that changes the exit", []int{len(l.Facts), len(l.Unclear)}, []int{0, 1})
}

func TestWhetherAFailureWouldBeSeen(t *testing.T) {
	step, open := []string{"1:step:architecture"}, []string{"1:open:requirements:requirements:" + gateNonce}
	for _, c := range []struct {
		name, command, output string
		want                  []string
		unclear               int
	}{
		{"its errors dropped", setA + " 2>/dev/null; python3 show.py", wrote1, nil, 1},
		{"its errors in a file", setA + " 2>/tmp/err; python3 show.py", wrote1, nil, 1},
		{"its errors shown", setA + "; python3 show.py", wrote1, step, 0},
		{"its errors dropped, beside nothing", setA + " 2>/dev/null; ls", wrote1, step, 0},
		{"handed on to files", arms + " 2>&1 | xargs cat", armed, nil, 1},
		{"shaped by a program", arms + " 2>&1 | ./shape", armed, open, 0},
		{"its start alone", arms + " 2>&1 | head -3; python3 show.py", armed, nil, 1},
		{"its end", arms + " 2>&1 | tail -3; python3 show.py", armed, open, 0},
		{"its file shown whole", arms + " > /tmp/a.txt 2>&1; tail -3 /tmp/a.txt; python3 show.py", armed, open, 0},
		{"its file searched", arms + " > /tmp/a.txt 2>&1; grep -v x /tmp/a.txt; python3 show.py", armed, nil, 1},
		{"its file shown and then cut", arms + " > /tmp/a.txt 2>&1; tail -3 /tmp/a.txt | grep -v x; python3 show.py", armed, nil, 1},
		{"its lines in a file that is searched", arms + " > /tmp/a.txt; grep -v x /tmp/a.txt; python3 show.py", armed, nil, 1},
		{"it was not started", setA + "; python3 show.py", "bash: scripts/ai-dlc/ai-dlc: No such file or directory\n" + wrote1, nil, 1},
		{"something else was not found", "ls /x; " + setA, "ls: /x: No such file or directory\n" + wrote1, step, 0},
		{"a script beside a program that may do nothing", "bash /tmp/x.sh; " + engine + " deploy route", "RECORD: current_step_file: retro.md", nil, 1},
		{"a program that may do nothing", engine + " deploy route", "RECORD: current_step_file: retro.md", []string{"1:step:retro"}, 0},
		{"beside a script, the exit of another", "bash /tmp/x.sh; export O=$(" + setA + " 2>/dev/null)", wrote1, nil, 1},
		{"the exit of another alone", "export O=$(" + setA + " 2>/dev/null)", "", nil, 1},
		{"beside a script, inside an echo", `bash /tmp/x.sh; echo "$(` + arms + ` 2>/dev/null)"`, armed, nil, 1},
		{"in a shell of its own elsewhere", "(cd /tmp/x && " + arms + ")", armed, nil, 1},
		{"in a shell of its own in the project", "(cd /w/core && " + arms + ")", armed, open, 0},
		{"after a shell of its own elsewhere", "(cd /tmp/x && ls); " + arms, armed, open, 0},
		{"after pushd", "pushd /tmp/x && " + arms, armed, nil, 1},
		{"for another project", "AI_DLC_PROJECT_ROOT=/tmp/x " + arms, armed, nil, 1},
		{"for another project, exported", "export AI_DLC_PROJECT_ROOT=/tmp/x; " + arms, armed, nil, 1},
		{"for this project", "AI_DLC_PROJECT_ROOT=/w " + arms, armed, open, 0},
		{"another project's program", "/tmp/x/scripts/ai-dlc/ai-dlc gate arms --gate requirements --step requirements.md", armed, nil, 1},
		{"this project's program", "/w/scripts/ai-dlc/ai-dlc gate arms --gate requirements --step requirements.md", armed, open, 0},
		{"another project's old program", "bash /tmp/x/scripts/ai-dlc/snapshot-update.sh --set current_step_file architecture.md", wrote1, nil, 1},
		{"a snapshot elsewhere, and nothing shown", engine + " snapshot update --snapshot /tmp/x/_bmad-output/pipeline-snapshot.md --set current_step_file architecture.md > /dev/null", "", nil, 1},
		{"the project's snapshot, and nothing shown", engine + " snapshot update --snapshot /w/_bmad-output/pipeline-snapshot.md --set current_step_file architecture.md > /dev/null", "", step, 0},
	} {
		l := (&tape{}).run(0, c.command, c.output, false).lead("s")
		same(t, c.name, deeds(l.Facts), c.want)
		same(t, c.name+": unclear", len(l.Unclear), c.unclear)
	}
}
