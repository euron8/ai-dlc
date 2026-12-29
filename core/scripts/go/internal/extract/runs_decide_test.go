package extract

import (
	"strings"
	"testing"
)

const (
	wrote1   = "snapshot update: 1 op(s) written to y"
	refused1 = "snapshot update: REFUSED: x"
	setA     = engine + " snapshot update --set current_step_file architecture.md"
	setB     = engine + " snapshot update --set current_step_file retro.md"
	setC     = engine + " snapshot update --set current_step_file implementation.md"
	arms     = engine + " gate arms --gate requirements --step requirements.md"
	shut     = engine + " gate close --gate requirements --nonce " + gateNonce
	armed    = "GATE-RUN requirements arms PASS nonce=" + gateNonce
	passed   = "GATE-RUN requirements close PASS nonce=" + gateNonce + " pass=1"
	failed1  = "GATE-RUN requirements close FAIL nonce=" + gateNonce
	other1   = engine + " snapshot update --set next_action x"
	twice    = refused1 + "\nsnapshot update: nothing written."
	nonce2   = "design-20300102T000200Z"
	passed2  = "GATE-RUN x close PASS nonce=" + nonce2 + " pass=1"
	failed2  = "GATE-RUN x close FAIL nonce=" + nonce2
)

func TestWhichRunPrintedWhichLine(t *testing.T) {
	for _, c := range []struct {
		name, command, output string
		want                  []string
		unclear               int
	}{
		{"written, refused, written", setA + " 2>&1; " + setB + " 2>&1; " + setC + " 2>&1", wrote1 + "\n" + refused1 + "\n" + wrote1, []string{"1:step:architecture", "1:step:implementation"}, 0},
		{"a refusal of two lines", setA + " 2>&1; " + setB + " 2>&1", refused1 + "\n" + refused1 + "\n" + wrote1, []string{"1:step:retro"}, 0},
		{"two refusals", setA + "; " + setB + "; " + setC, refused1 + "\n" + refused1 + "\n" + wrote1, nil, 3},
		{"a chain that stops", setA + " && " + setB + " && " + setC, wrote1 + "\n" + refused1, []string{"1:step:architecture"}, 0},
		{"no chain, a line too few", setA + "; " + setB + "; " + setC, wrote1 + "\n" + refused1, nil, 3},
		{"a chain with a line too few and no refusal", setA + " && " + setB + " && " + setC, wrote1, []string{"1:step:architecture"}, 2},
		{"a chain with another program in it", setA + " && make && " + setB + "; " + setC, wrote1 + "\n" + refused1, nil, 3},
		{"a chain that stops, with another program in it", setA + " && make && " + setB + " && " + setC, wrote1 + "\n" + refused1, []string{"1:step:architecture"}, 0},
		{"one line too many", setA + "; " + setB, wrote1 + "\n" + wrote1 + "\n" + wrote1, nil, 2},
		{"a loop, then a step", "for k in a b; do " + engine + " snapshot update --set $k none; done; " + setA, wrote1 + "\n" + wrote1 + "\n" + wrote1, []string{"1:step:architecture"}, 0},
		{"a step, then a loop", setA + "; for k in a b; do " + engine + " snapshot update --set $k none; done", wrote1 + "\n" + wrote1 + "\n" + wrote1, []string{"1:step:architecture"}, 0},
		{"a loop with a refusal, then a step", "for k in a b; do " + engine + " snapshot update --set $k none 2>&1; done; " + setA + " 2>&1", wrote1 + "\n" + refused1 + "\n" + wrote1, []string{"1:step:architecture"}, 0},
		{"a loop, then a step that printed nothing", "for k in a b; do " + engine + " snapshot update --set $k none; done; " + setA, wrote1 + "\n" + wrote1, nil, 1},
		{"a loop of which the turns are not known, then a step", "for k in $(ls); do " + engine + " snapshot update --set x none; done; " + setA, wrote1 + "\n" + wrote1, nil, 1},
		{"two loops, then a step that printed nothing", "for a in 1 2; do make; done; for k in a b c; do " + engine + " snapshot update --set $k none; done; " + setA, wrote1 + "\n" + wrote1 + "\n" + wrote1, nil, 1},
		{"a while loop, then a step", "for k in a; do make; done; while x; do " + engine + " snapshot update --set x none; done; " + setA, wrote1 + "\n" + wrote1, nil, 1},
		{"a step in a loop, then another", "for k in a b; do " + setB + " 2>&1; done; " + setA + " 2>&1", wrote1 + "\n" + refused1 + "\n" + wrote1, []string{"1:step:architecture"}, 1},
		{"a loop over fields that are no step", "for k in a b; do " + engine + " snapshot update --set $k none; done", wrote1 + "\n" + wrote1, nil, 0},
		{"a loop over fields, one the step", "for k in a current_step_file; do " + engine + " snapshot update --set $k retro.md; done", wrote1 + "\n" + wrote1, nil, 1},
		{"a loop over fields that are not known", "for k in $(ls); do " + engine + " snapshot update --set $k none; done", wrote1 + "\n" + wrote1, nil, 1},
		{"one hidden, one shown", setA + " > /dev/null; " + setB, wrote1, []string{"1:step:retro"}, 1},
		{"two hidden, one shown", setA + " > /dev/null; " + setB + " > /dev/null; " + setC, wrote1, []string{"1:step:implementation"}, 2},
		{"one shown from its file, one that printed nothing", setA + " > /tmp/one.txt; " + setB + "; cat /tmp/one.txt", wrote1, nil, 2},
		{"one written to a file that is shown last", setA + " > /tmp/one.txt; " + setB + "; cat /tmp/one.txt", refused1 + "\n" + wrote1, nil, 2},
		{"errors apart from the lines", setA + "; " + setB, wrote1 + "\n\nstderr:\n" + refused1, nil, 2},
		{"captured, then refused", "out=$(" + setA + " 2>&1); " + setB, twice, nil, 2},
		{"captured, then written, then refused", "out=$(" + setA + "); " + setB + "; " + setC, wrote1 + "\n" + twice, nil, 3},
		{"cut by grep, then refused", setA + " 2>&1 | grep -i refused; " + setB, twice, nil, 2},
		{"a group hidden, then refused", "{ " + setA + "; " + setB + "; } >/dev/null; " + setC, twice, nil, 3},
		{"errors hidden", setA + " 2>/dev/null; " + setB + "; " + setC, wrote1 + "\n" + twice, nil, 3},
		{"one that runs when another fails", setA + " || " + other1 + "; " + setB + "; " + setC, wrote1 + "\n" + wrote1 + "\n" + twice, nil, 3},
		{"others that run when another fails", other1 + " || " + other1 + "; " + setB + "; " + other1, wrote1 + "\n" + wrote1 + "\n" + twice, nil, 1},
		{"a loop over a range", "for i in {1..3}; do " + other1 + "; done; " + setA + "; " + setB, twice + "\n" + twice + "\n" + wrote1 + "\n" + twice, nil, 2},
		{"a loop that is left early", "for i in 1 2; do " + other1 + " && break; done; " + setA + "; " + setB, wrote1 + "\n" + wrote1 + "\n" + twice, nil, 2},
		{"a loop that leaves turns out", "for i in 1 2; do [ -f $i ] || continue; " + other1 + "; done; " + setA + "; " + setB, wrote1 + "\n" + wrote1 + "\n" + twice, nil, 2},
		{"closes in a loop", "for n in " + gateNonce + " " + nonce2 + "; do " + engine + " gate close --gate requirements --nonce $n; done", passed + "\n" + passed2, nil, 1},
		{"closes in a function", "c() { " + engine + " gate close --gate requirements --nonce $1; }; c " + gateNonce + "; c " + nonce2, passed + "\n" + passed2, nil, 1},
		{"a file shown by its variable", "O=/tmp/a.txt; " + setA + " > \"$O\" 2>&1; " + setB + " 2>/dev/null; cat $O", wrote1, nil, 2},
		{"one run beside the line of an older one", setA + "; tail -3 log", twice + "\n" + wrote1, nil, 1},
		{"refused with words that are not known", setA + "; " + setB + "; " + setC, "snapshot update: the snapshot would grow past its budget\n" + wrote1 + "\n" + twice, nil, 3},
		{"a function that runs twice, then a step that printed nothing", "c() { " + other1 + "; }; c; c; " + setA, wrote1 + "\n" + wrote1, nil, 1},
		{"a chain that goes on when one fails", setA + " && ! " + setB + " && " + setC, wrote1 + "\n" + refused1 + "\n" + wrote1, nil, 3},
		{"a file shown twice, and one that printed nothing", setA + " > /tmp/one.txt; " + setB + "; cat /tmp/one.txt; cat /tmp/one.txt", wrote1 + "\n" + wrote1, nil, 2},
		{"a chain of which the first is hidden", setA + " > /dev/null && " + setB + " && " + setC, wrote1 + "\n" + refused1, nil, 3},
		{"a range, all in order", "for i in {1..3}; do " + other1 + " 2>&1; done; " + setA + " 2>&1; " + setB + " 2>&1", twice + "\n" + wrote1 + "\n" + twice, nil, 2},
		{"two side by side", setA + " 2>&1 & " + setB + " 2>&1 & wait", wrote1 + "\n" + twice, nil, 2},
		{"captured, and printed last", "o=$(" + setA + " 2>&1); " + setB + " 2>&1; echo \"$o\"", wrote1 + "\n" + twice, nil, 2},
		{"both to a file, before another", setA + " >& /tmp/a.txt && " + setB, twice, nil, 2},
		{"hidden, beside the log of an older one that says it", setA + " >/dev/null 2>&1; tail -1 step.log", wrote1, nil, 1},
		{"hidden, beside the log of an older one that was refused", setA + " >/dev/null 2>&1; tail -1 step.log", twice, nil, 1},
		{"hidden, its exit beside the log of an older one", setA + " >/dev/null 2>&1; echo rc=$?; tail -1 step.log", "rc=1\n" + wrote1, nil, 0},
		{"run only when another failed", "[ -f x ] || " + setA, "", nil, 1},
		{"run only when another failed, to a file", "[ -f x ] || " + setA + " > /tmp/o.txt 2>&1", "", nil, 1},
		{"run in a branch", "if [ -f x ]; then " + setA + "; fi", "", nil, 1},
		{"run in a branch, to a file", "if [ -f x ]; then " + setA + " > /tmp/o.txt; fi", "", nil, 1},
		{"to a file, and all worked", "cd /w/core && " + setA + " > /tmp/o.txt", "", []string{"1:step:architecture"}, 0},
		{"one refused out of sight, one shown twice", setA + " 2>/dev/null; " + setB + " 2>&1 | tee /tmp/b.txt; tail -1 /tmp/b.txt", wrote1 + "\n" + wrote1, nil, 2},
		{"the arguments in a list", "ops=(--set current_step_file retro.md); " + engine + " snapshot update \"${ops[@]}\"", wrote1, nil, 1},
		{"the arguments in a variable", engine + " snapshot update $OPS", wrote1, nil, 1},
		{"a value and an option that are not known", engine + " snapshot update --file $F --set next_action \"$V\"", wrote1, nil, 0},
		{"the snapshot is read after it", setA + "; head -3 pipeline-snapshot.md", wrote1, []string{"1:step:architecture"}, 0},
		{"a pause that another failure leads to", "[ -f x ] || touch pipeline-paused.flag; ls", "x", nil, 1},
		{"a pause and then another program", "touch pipeline-paused.flag; ls", "x", []string{"1:pause"}, 0},
		{"hidden, beside a script that says it", setA + " >/dev/null; bash /tmp/x.sh", wrote1, nil, 2},
		{"hidden, beside a script that was refused", setA + " >/dev/null 2>&1; bash /tmp/x.sh", twice, nil, 1},
		{"to a file, beside a script that says it", setA + " > /tmp/o.txt; bash /tmp/x.sh", wrote1, nil, 2},
		{"to a file with its errors, beside a script that was refused", setA + " > /tmp/o.txt 2>&1; bash /tmp/x.sh", twice, nil, 1},
		{"to a file without its errors, refused, beside a program", setA + " > /tmp/o.txt; make", twice, nil, 1},
		{"to a file without its errors, refused", setA + " > /tmp/o.txt; ls", twice, nil, 0},
		{"the arguments of the old program in a variable", "scripts/ai-dlc/snapshot-update.sh $OPS", wrote1, nil, 1},
		{"a file is listed after it", setA + "; ls /tmp/x.txt /tmp/y.txt", wrote1, []string{"1:step:architecture"}, 0},
		{"the call ended before it", "grep -q x f && exit 0; " + setA, "", nil, 1},
		{"the call ended before it, badly or not at all", "cd /w/x || exit 1; " + setA, "", []string{"1:step:architecture"}, 0},
		{"in the background, and nothing shown", setA + " > /tmp/o.txt 2>&1 &", "", nil, 1},
		{"after a script that says it too", "bash /tmp/more.sh && " + setA, wrote1 + "\n" + wrote1, []string{"1:step:architecture"}, 1},
		{"after a script, in a loop of two", "bash /tmp/more.sh; for k in a b; do " + engine + " snapshot update --set $k none; done", wrote1 + "\n" + wrote1, nil, 0},
		{"beside a log that rg prints", setA + " 2>/dev/null; rg written /tmp/step.log", wrote1, nil, 1},
		{"a quoted value in another field", setA + ` --row-status dev "done $(date -u +%H:%M)"`, wrote1, []string{"1:step:architecture"}, 0},
		{"quoted texts", engine + ` snapshot update --line-replace "Open Items" "$OLD" "$NEW"`, wrote1, nil, 0},
		{"the arguments in a text", "OPS='--set current_step_file retro.md'; " + engine + " snapshot update $OPS", wrote1, nil, 1},
		{"every argument handed on", engine + ` snapshot update "$@"`, wrote1, nil, 1},
		{"captured, then shown", "out=$(" + shut + " 2>&1); echo \"$out\" | tail -3", passed, []string{"1:close:requirements:" + gateNonce}, 0},
		{"to a file of mktemp, then shown", "L=$(mktemp); " + shut + " > \"$L\" 2>&1; tail -3 \"$L\"", passed, []string{"1:close:requirements:" + gateNonce}, 0},
		{"to a file of mktemp, beside another", "L=$(mktemp); " + shut + " > \"$L\" 2>&1; tail -3 \"$M\"", passed, nil, 1},
		{"all but its first line", shut + " 2>&1 | tail -n +2", passed, []string{"1:close:requirements:" + gateNonce}, 0},
		{"a value that is not quoted", engine + " snapshot update --set next_action $V", wrote1, nil, 0},
		{"after a script, in a loop of unknown turns", "bash /tmp/more.sh; for k in $(ls); do " + other1 + "; done", wrote1 + "\n" + wrote1, nil, 0},
		{"added to a log that is searched", setA + " >> /tmp/step.log 2>&1; grep 'written to' /tmp/step.log | tail -1", wrote1, nil, 1},
		{"added to a log by tee", setA + " 2>&1 | tee -a /tmp/step.json >/dev/null; tail -1 /tmp/step.json", wrote1, nil, 1},
		{"to a log begun anew that is searched", setA + " > /tmp/step.log 2>&1; grep 'written to' /tmp/step.log | tail -1", wrote1, []string{"1:step:architecture"}, 0},
		{"one line beside a search of the tree", arms + " 2>&1 | grep -c FAIL; rg 'arms PASS' | tail -1", armed, nil, 1},
		{"beside a search of the tree by grep", arms + " 2>&1 | grep -v x; grep -rh 'arms PASS' | tail -1", armed, nil, 1},
		{"beside files that xargs hands on", arms + " 2>&1 | grep -v x; ls -t /tmp/logs | head -1 | xargs tail -1", armed, nil, 1},
		{"beside files that find hands on", arms + " 2>&1 | grep -v x; find /tmp/logs -name x -exec tail -1 {} +", armed, nil, 1},
		{"beside files that find lists", arms + " 2>&1 | grep -v x; find /tmp/logs -name x", armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"beside a file of a commit", arms + " 2>&1 | grep -v x; git show HEAD:log | tail -1", armed, nil, 1},
		{"beside the names in a commit", arms + " 2>&1 | grep -v x; git diff --stat", armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"beside a commit's patch", arms + " 2>&1 | grep -v x; git log -p | tail -1", armed, nil, 1},
		{"beside the list of commits", arms + " 2>&1 | grep -v x; git log --oneline | tail -1", armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"beside a text searched for its line", arms + " 2>&1 | grep -v x; grep 'arms PASS' docs/gates.md | tail -1", armed, nil, 1},
		{"beside a text searched for its line by an option", arms + " 2>&1 | grep -v x; grep -h -e 'arms PASS' docs/gates.md", armed, nil, 1},
		{"beside a log searched by an option", arms + "; grep -e x docs/gates.log", armed, nil, 1},
		{"beside a text searched for something else", arms + " 2>&1 | grep -v x; grep Title docs/gates.md | tail -1", armed, nil, 1},
		{"cut by grep, beside a program that can print it", arms + " 2>&1 | grep -c FAIL; python3 show.py", armed, nil, 1},
		{"its end shown, beside a program", arms + " 2>&1 | tail -3; make", armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"cut by grep, beside one that prints nothing", arms + " 2>&1 | grep PASS; mkdir x", armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"cut by grep, beside a program of the engine", arms + " 2>&1 | grep PASS; bash scripts/ai-dlc/validate-x.sh", armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"one line beside a script, and the call worked", "bash /tmp/more.sh; " + setA, wrote1, []string{"1:step:architecture"}, 0},
		{"one line beside a script, and more after it", "bash /tmp/more.sh; " + setA + "; echo x", wrote1, nil, 1},
		{"one line beside a script, and its exit", "bash /tmp/more.sh; " + setA + "; echo rc=$?", wrote1 + "\nrc=0", []string{"1:step:architecture"}, 0},
		{"one line beside a script, and its exit that failed", "bash /tmp/more.sh; " + setA + "; echo rc=$?", wrote1 + "\nrc=127", nil, 0},
		{"a refusal beside a script", "bash /tmp/more.sh; " + setA + " >/dev/null; echo x", refused1, nil, 1},
		{"one line beside a script in a variable", setA + "; bash $F", wrote1, nil, 1},
		{"beside a shell that is given its commands", "printf x | bash; " + setA + "; echo x", wrote1, nil, 1},
		{"beside a search of the tree by grep -R", arms + " 2>&1 | grep -v x; grep -Rh 'arms PASS' | tail -1", armed, nil, 1},
		{"beside a search of what is sent to it", arms + " 2>&1 | grep -v x; ls | rg x", armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"cut by grep, then shaped by a program", arms + " 2>&1 | grep PASS | ./shape", armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"a step with no name", engine + ` snapshot update --set current_step_file ""`, wrote1, nil, 1},
		{"a gate passed by hand", engine + " snapshot update --gate-passed requirements " + gateNonce + " 2030-01-02T00:01:00Z architecture.md", wrote1, []string{"1:step:architecture"}, 0},
		{"a gate passed by hand, refused", engine + " snapshot update --gate-passed requirements " + gateNonce + " 2030-01-02T00:01:00Z architecture.md", refused1, nil, 0},
		{"the arguments in a text that ends in a path", `OPS="--set current_step_file $STEPS/retro.md"; ` + engine + " snapshot update $OPS", wrote1, nil, 1},
		{"the step's path below a variable", engine + ` snapshot update --set current_step_file "$STEPS/retro.md"`, wrote1, []string{"1:step:retro"}, 0},
		{"the program and its verb in a variable", "CMD='" + engine + " snapshot update'; $CMD --set current_step_file retro.md > /dev/null", "", []string{"1:step:retro"}, 0},
		{"a script and its shell in a variable", "SU='bash scripts/ai-dlc/snapshot-update.sh'; $SU --set current_step_file retro.md > /dev/null", "", []string{"1:step:retro"}, 0},
		{"a script below a directory, in a variable", `SU="bash $ROOT/scripts/ai-dlc/snapshot-update.sh"; $SU --set current_step_file retro.md > /dev/null`, "", []string{"1:step:retro"}, 0},
		{"a script below what a command prints, in a variable", `SU="bash $(git rev-parse --show-toplevel)/scripts/ai-dlc/snapshot-update.sh"; ${SU} --set current_step_file "$STEPS/retro.md" > /dev/null`, "", []string{"1:step:retro"}, 0},
		{"a variable that names itself", "SU='$SU x'; $SU --set current_step_file retro.md > /dev/null", "", nil, 0},
		{"the step's field and value in a variable", "KV='current_step_file retro.md'; " + engine + " snapshot update --set $KV", wrote1, nil, 1},
		{"another field and its value in a variable", "KV='next_action x'; " + engine + " snapshot update --set $KV", wrote1, nil, 0},
		{"a field and its value that are not known", engine + " snapshot update --set $KV", wrote1, nil, 1},
		{"a gate passed, its words not known", engine + " snapshot update --gate-passed $ARGS", wrote1, nil, 1},
		{"a gate passed, its words not known, and another field", engine + " snapshot update --gate-passed $ARGS --set next_action y", wrote1, nil, 1},
		{"a gate passed, its words in a list, and an activity", engine + ` snapshot update --gate-passed "${A[@]}" --activity z`, wrote1, nil, 1},
		{"a gate passed, two of its words in one variable", "GN='requirements " + gateNonce + "'; " + engine + " snapshot update --gate-passed $GN 2030-01-02T00:01:00Z architecture.md --set a b", wrote1, nil, 1},
		{"a gate passed, two of its words in one that is not known", engine + " snapshot update --gate-passed $GN 2030-01-02T00:01:00Z architecture.md --set a b", wrote1, nil, 1},
		{"a gate passed, two of its words in one variable, and a word more", "GN='requirements " + gateNonce + "'; " + engine + " snapshot update --gate-passed $GN 2030-01-02T00:01:00Z architecture.md x", wrote1, nil, 1},
		{"a gate passed, its nonce in a variable, and another field", engine + " snapshot update --gate-passed requirements $N 2030-01-02T00:01:00Z architecture.md --set a b", wrote1, []string{"1:step:architecture"}, 0},
		{"a script with its surroundings in a variable", "SU='env X=1 bash scripts/ai-dlc/snapshot-update.sh'; $SU --set current_step_file retro.md > /dev/null", "", []string{"1:step:retro"}, 0},
		{"a program with its time limit in a variable", "SU='timeout 60 " + engine + " snapshot update'; $SU --set current_step_file retro.md > /dev/null", "", []string{"1:step:retro"}, 0},
		{"a shell with an option in a variable", "SU='bash -e scripts/ai-dlc/snapshot-update.sh'; $SU --set current_step_file retro.md > /dev/null", "", []string{"1:step:retro"}, 0},
		{"a sprint's start, its words not known", engine + " snapshot update --init $ARGS", wrote1, nil, 1},
		{"a sprint's start, its words not known, and another field", engine + " snapshot update --init $ARGS --set a b", wrote1, nil, 1},
		{"a sprint's start without its words", engine + " snapshot update --init", "snapshot update: REFUSED\nnothing written.", nil, 0},
		{"a program for another tree in a variable", "SU='env AI_DLC_PROJECT_ROOT=/other/tree " + engine + " snapshot update'; $SU --set current_step_file retro.md > /dev/null", "", nil, 1},
		{"two commands in a variable", "SU='" + engine + " snapshot update ; ls'; $SU --set current_step_file retro.md > /dev/null", "", nil, 0},
		{"a shell alone in a variable", "C='bash '; $C /tmp/x.sh", wrote1, nil, 1},
		{"a gate passed, its time from a command", engine + " snapshot update --gate-passed requirements " + gateNonce + " $(date -u +%Y) architecture.md", wrote1, []string{"1:step:architecture"}, 0},
		{"a gate passed, its step not known", engine + " snapshot update --gate-passed requirements " + gateNonce + " x $S", wrote1, nil, 1},
		{"the program and another verb in a variable", "CMD='" + engine + " look step'; $CMD --set current_step_file retro.md > /dev/null", "", nil, 0},
		{"a program that is not known, with the engine's verb", "$AI snapshot update --set current_step_file retro.md > /dev/null", "", []string{"1:step:retro"}, 0},
		{"a program whose path holds a space", `P="/w/My Dir/ai-dlc"; "$P" snapshot update --set current_step_file retro.md > /dev/null`, "", []string{"1:step:retro"}, 0},
		{"a copy of the snapshot", engine + " snapshot update --snapshot /tmp/copy.md --set current_step_file retro.md", "snapshot update: 1 op(s) written to /tmp/copy.md (stamp check passed on 1 added line(s))", nil, 0},
		{"the project's own snapshot, named", engine + " snapshot update --snapshot _bmad-output/pipeline-snapshot.md --set current_step_file retro.md", "snapshot update: 1 op(s) written to /w/_bmad-output/pipeline-snapshot.md (stamp check passed on 1 added line(s))", []string{"1:step:retro"}, 0},
		{"another project's snapshot", engine + " snapshot update --snapshot $P --set current_step_file retro.md", "snapshot update: 1 op(s) written to /tmp/x/_bmad-output/pipeline-snapshot.md (stamp check passed on 1 added line(s))", nil, 1},
		{"in another place", "cd /tmp/x && " + arms, armed, nil, 1},
		{"in a place beside it with a longer name", "cd /w2 && " + arms, armed, nil, 1},
		{"in a place of the project", "cd /w/core && " + arms, armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"back from another place", "cd /tmp/x && ls; cd /w && " + arms, armed, []string{"1:open:requirements:requirements:" + gateNonce}, 0},
	} {
		l := (&tape{}).run(0, c.command, c.output, false).lead("s")
		same(t, c.name, deeds(l.Facts), c.want)
		same(t, c.name+": unclear", len(l.Unclear), c.unclear)
	}
	l := (&tape{}).run(0, "bash /tmp/more.sh; "+setA, wrote1+"\nbash: No such file or directory", true).lead("s")
	same(t, "one line beside a script, and the call failed", []int{len(l.Facts), len(l.Unclear)}, []int{0, 0})
}

func TestTheExitThatACommandLinePrints(t *testing.T) {
	for _, c := range []struct {
		name, command, output string
		want                  []string
		unclear               int
	}{
		{"it worked", setA + ` >/dev/null 2>&1; echo "rc=$?"`, "rc=0", []string{"1:step:architecture"}, 0},
		{"it failed", setA + ` >/dev/null 2>&1; echo "rc=$?"`, "rc=2", nil, 0},
		{"another program's exit", setA + " >/dev/null 2>&1; make; echo rc=$?", "rc=0", nil, 1},
		{"the exit of a pipe's end", setA + " 2>&1 | grep x; echo rc=$?", "rc=0", nil, 1},
		{"the exit of a pipe's start", setA + ` 2>&1 | grep x; echo "rc=${PIPESTATUS[0]}"`, "rc=0", []string{"1:step:architecture"}, 0},
		{"the last of a pipe", "make | " + setA + " >/dev/null; echo rc=$?", "rc=0", []string{"1:step:architecture"}, 0},
		{"the middle of a pipe", "make | " + setA + " | grep x; echo rc=${PIPESTATUS[0]}", "rc=0", nil, 1},
		{"printed only when it worked", setA + " >/dev/null && echo rc=$?", "rc=0", nil, 1},
		{"run only when another failed", "make || " + setA + " >/dev/null; echo rc=$?", "rc=0", nil, 1},
		{"turned round", "! " + setA + " >/dev/null; echo rc=$?", "rc=0", nil, 1},
		{"run only on a condition", "if make; then " + setA + " >/dev/null; fi; echo rc=$?", "rc=0", nil, 1},
		{"each time in a loop", "for k in a; do " + setA + " >/dev/null; done; echo rc=$?", "rc=0", nil, 1},
		{"in a shell of its own", "(" + setA + " >/dev/null; make); echo rc=$?", "rc=0", nil, 1},
		{"after another that worked", "make && " + setA + " >/dev/null; echo rc=$?", "rc=0", []string{"1:step:architecture"}, 0},
		{"printed twice", setA + " >/dev/null; echo rc=$?; cat log", "rc=0\nrc=1", nil, 1},
		{"text that is not known before it", setA + " >/dev/null; echo $x $?", "0", nil, 1},
		{"in each branch", "if [ -f x ]; then " + setA + " >/dev/null; echo rc=$?; else " + setB + " >/dev/null; echo rc=$?; fi", "rc=0", nil, 2},
		{"in a branch that did not run", "if [ -f x ]; then " + setA + " >/dev/null; echo rc=$?; else make >/dev/null; echo rc=$?; fi", "rc=0", nil, 1},
		{"in each group", "[ -f x ] && { " + setA + " >/dev/null; echo rc=$?; } || { " + setB + " >/dev/null; echo rc=$?; }", "rc=0", nil, 2},
		{"in each case", "case $x in a) " + setA + " >/dev/null; echo rc=$?;; b) " + setB + " >/dev/null; echo rc=$?;; esac", "rc=0", nil, 2},
		{"a bare number, and a count", "if [ -f x ]; then " + setA + " >/dev/null; echo $?; fi; grep -c foo log", "0", nil, 1},
		{"in a group that did not run", "[ -f x ] && { " + setA + " >/dev/null; echo rc=$?; }; make >/dev/null; echo rc=$?", "rc=0", nil, 1},
		{"in a shell of its own that did not run", "[ -f x ] && ( " + setA + " >/dev/null; echo rc=$? ); make >/dev/null; echo rc=$?", "rc=0", nil, 1},
		{"the exit of an earlier program in the same words", "make >/dev/null; echo rc=$?; " + setA + " >/dev/null; echo rc=$?", "rc=0", nil, 1},
		{"after another that ends the call when it fails", "cd /w/x || exit 1; " + setA + " >/dev/null; echo rc=$?", "rc=0", []string{"1:step:architecture"}, 0},
		{"a handoff that failed, maybe after its pause", engine + " session handoff-finish >/dev/null; echo rc=$?", "rc=1", nil, 1},
		{"a count, then a bare number that was cut away", "grep -c foo log; " + setA + " >/dev/null; echo $?", "0", nil, 1},
	} {
		l := (&tape{}).run(0, c.command, c.output, false).lead("s")
		same(t, c.name, deeds(l.Facts), c.want)
		same(t, c.name+": unclear", len(l.Unclear), c.unclear)
	}
}

func TestAnOutputReadLaterFromItsFile(t *testing.T) {
	const out = "/tmp/x/close.txt"
	start := func(command string) *tape { return (&tape{}).run(0, command, "rc=1", false) }
	for _, c := range []struct {
		name    string
		tape    *tape
		want    []string
		unclear int
	}{
		{"read by a program", start(shut+" > "+out+" 2>&1").run(5, "tail -5 "+out, passed, false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"refused", start(shut+" > "+out+" 2>&1").run(5, "tail -5 "+out, failed1, false), nil, 0},
		{"by its name in another directory's words", start(shut+" > "+out+" 2>&1").run(5, "cd /tmp/x; grep GATE close.txt", passed, false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"kept by tee", start(shut+" 2>&1 | tee "+out+" >/dev/null").run(5, "cat "+out, passed, false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"read by the Read tool", start(shut+" > "+out+" 2>&1").use(5, "r", "Read", obj{"file_path": out}).result(6, "r", passed, false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"with the exit added to it", start(shut+" > "+out+" 2>&1; echo \"code=$?\" >> "+out).run(5, "cat "+out, passed+"\ncode=0", false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"only the exit that was added to it", start(shut+" > "+out+" 2>&1; echo \"code=$?\" >> "+out).run(5, "tail -1 "+out, "code=0", false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"a part that says nothing", start(shut+" > "+out+" 2>&1").run(5, "head -1 "+out, "x", false), nil, 1},
		{"a file that another command wrote since", start(shut+" > "+out+" 2>&1").run(3, "make > "+out, "", false).run(5, "cat "+out, passed, false), nil, 1},
		{"a file that the Write tool wrote since", start(shut+" > "+out+" 2>&1").use(3, "w", "Write", obj{"file_path": out}).result(4, "w", "ok", false).run(5, "cat "+out, passed, false), nil, 1},
		{"a file with the lines of earlier runs", start(shut+" >> "+out+" 2>&1").run(5, "cat "+out, passed, false), nil, 1},
		{"a file that tee adds to", start(shut+" 2>&1 | tee -a "+out+" >/dev/null").run(5, "cat "+out, passed, false), nil, 1},
		{"another file", start(shut+" > "+out+" 2>&1").run(5, "cat /tmp/x/other.txt", passed, false), nil, 1},
		{"read by a call that closes too", start(shut+" > "+out+" 2>&1").run(5, "cat "+out+"; "+shut, passed, false), nil, 2},
		{"a route in the background of which a part is read", (&tape{}).background(0, "b", engine+" deploy route", "bg1", "Output is being written to: "+out).notice(3, "bg1", "completed", "(exit code 0)", out).run(5, "head -1 "+out, "x", false), nil, 1},
		{"a route of which a part is read", start(engine+" deploy route > "+out).run(5, "head -1 "+out, "x", false), nil, 1},
		{"two files of two calls in one", start(shut+" > "+out+" 2>&1").run(3, engine+" gate close --gate requirements --nonce "+nonce2+" > /tmp/x/b.txt 2>&1; echo", "x", false).run(5, "tail -3 "+out, passed, false).run(7, "tail -3 "+out+" /tmp/x/b.txt", passed+"\n"+failed2, false), []string{"1:close:requirements:" + gateNonce}, 1},
		{"one of two files of a call", start(setA+" > "+out+" 2>&1; "+setB+" > /tmp/x/b.txt 2>&1").run(5, "cat "+out, twice, false), nil, 2},
		{"each of two files of a call", start(setA+" > "+out+" 2>&1; "+setB+" > /tmp/x/b.txt 2>&1").run(5, "tail -1 /tmp/x/b.txt", wrote1, false).run(7, "tail -1 "+out, refused1, false), nil, 2},
		{"a file of the same name elsewhere", start(shut+" > "+out+" 2>&1").run(5, "cat /tmp/old/close.txt", passed, false), nil, 1},
		{"a file that another was copied over", start(shut+" > "+out+" 2>&1").run(3, "cp /tmp/old.txt "+out, "", false).run(5, "cat "+out, passed, false), nil, 1},
		{"with an older log", start(shut+" > "+out+" 2>&1").run(5, "cat "+out+"; tail -1 older.log", failed1+"\n"+passed, false), nil, 1},
		{"with an older log of no known kind", start(shut+" > "+out+" 2>&1").run(5, "cat "+out+"; tail -1 logs/older", failed1+"\n"+passed, false), nil, 1},
		{"beside an older log that says it", start(setA+" > "+out+" 2>&1").run(5, "cat "+out+"; tail -1 older.log", wrote1, false), nil, 1},
		{"beside an older log of no known kind that says it", start(setA+" > "+out+" 2>&1").run(5, "cat "+out+"; tail -1 logs/older", wrote1, false), nil, 1},
		{"the same name below another directory", start("cd /tmp/new; "+shut+" > out.txt 2>&1; echo").run(5, "cat /tmp/old/out.txt", passed, false), nil, 1},
		{"the same name after another cd", start("cd /tmp/new; "+shut+" > out.txt 2>&1; echo").run(5, "cd /tmp/old; cat out.txt", passed, false), nil, 1},
		{"the same name where the shell stands", start(shut+" > out.txt 2>&1; echo").run(5, "cat /w/out.txt", passed, false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"a directory that is not known", start(shut+" > $D/out.txt 2>&1; echo").run(5, "cat $D/out.txt", passed, false), nil, 1},
		{"beside files whose names are not known", start(shut+" > "+out+" 2>&1").run(5, "tail -n 3 "+out+" /tmp/logs/*.log", passed, false), nil, 1},
		{"beside a file in a variable", start(shut+" > "+out+" 2>&1").run(5, "cat "+out+" $OLD", passed, false), nil, 1},
		{"after a write to a file that is not known", start(shut+" > "+out+" 2>&1").run(3, "make > $O", "", false).run(5, "cat "+out, passed, false), nil, 1},
		{"after a cd in a shell of its own", start("(cd /tmp/new; ls); "+shut+" > out.txt 2>&1; echo").run(5, "cat /tmp/new/out.txt", passed, false), nil, 1},
		{"another tool's shell stands elsewhere", (&tape{}).use(0, "c", "mcp__plugin_context-mode_context-mode__ctx_execute", obj{"language": "shell", "code": shut + " > out.txt 2>&1; echo"}).result(1, "c", "x", false).run(5, "cat /w/out.txt", passed, false), nil, 1},
		{"both files of a call, the last first", start(setA+" > "+out+" 2>&1; "+setB+" > /tmp/x/b.txt 2>&1").run(5, "cat /tmp/x/b.txt "+out, wrote1+"\n"+twice, false), nil, 2},
		{"refused, and the call showed an older log", (&tape{}).run(0, setA+" > "+out+" 2>&1; tail -1 step.log", wrote1, false).run(5, "cat "+out, twice, false), nil, 0},
		{"refused, and the call ran a script that says it", (&tape{}).run(0, "bash /tmp/s.sh; "+setA+" > "+out+" 2>&1", wrote1, false).run(5, "cat "+out, twice, false), nil, 2},
		{"beside another run that was seen", (&tape{}).run(0, setA+" > "+out+" 2>&1; "+shut, passed, false).run(5, "cat "+out, wrote1, false), []string{"1:close:requirements:" + gateNonce}, 1},
		{"refused, and a script after it said it", (&tape{}).run(0, setA+" > "+out+" 2>&1; bash /tmp/s.sh", wrote1, false).run(5, "cat "+out, twice, false), nil, 2},
		{"in the background", (&tape{}).run(0, shut+" > "+out+" 2>&1 &", "", false).run(5, "cat "+out, passed, false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"kept as json", start(shut+" > /tmp/c.json 2>&1").run(5, "cat /tmp/c.json", passed, false), []string{"1:close:requirements:" + gateNonce}, 0},
		{"both files of two calls, kept as json", start(setA+" > /tmp/a.json; ls").run(3, setB+" > /tmp/b.json; ls", "x", false).run(5, "cat /tmp/a.json /tmp/b.json", wrote1, false), nil, 2},
		{"beside a text searched for the line", start(arms+" > "+out+" 2>&1; ls").run(5, "grep -h 'arms PASS' "+out+" docs/log.md", armed, false), nil, 1},
		{"beside a search of the tree", start(arms+" > "+out+" 2>&1; ls").run(5, "grep -c FAIL "+out+"; rg 'arms PASS' | tail -1", armed, false), nil, 1},
		{"beside a program that can print it", start(arms+" > "+out+" 2>&1; ls").run(5, "grep -c FAIL "+out+"; python3 show.py", armed, false), nil, 1},
		{"its errors kept apart, beside a program", start(arms+" > "+out+" 2>/tmp/err; ls").run(5, "cat "+out+"; python3 show.py", armed, false), nil, 1},
		{"its errors shown at once, beside a program", start(arms+" > "+out+"; ls").run(5, "cat "+out+"; python3 show.py", armed, false), []string{"1:open:requirements:requirements:" + gateNonce}, 0},
		{"shown and then cut, beside a program", start(arms+" > "+out+" 2>&1; ls").run(5, "cat "+out+" | grep -v x; python3 show.py", armed, false), nil, 1},
		{"beside another call's json", start(setA+" > /tmp/a.json").run(3, setB+" 2>/dev/null; cat /tmp/a.json", wrote1, false), nil, 2},
		{"a json that another call added to", start(setA+" >> /tmp/a.json; ls").run(3, setB+" 2>/dev/null; cat /tmp/a.json", wrote1, false), nil, 2},
		{"a json that another program added to", start(setA+" > /tmp/a.json; ls").run(3, "echo x >> /tmp/a.json", "", false).run(5, setB+"; cat /tmp/a.json", wrote1, false), nil, 2},
		{"beside a script, in another tool's shell", (&tape{}).use(0, "c", "mcp__plugin_context-mode_context-mode__ctx_execute", obj{"language": "shell", "code": "bash /tmp/more.sh; " + setA}).result(1, "c", wrote1, false), nil, 1},
		{"a json that another program began anew", start(setA+" > /tmp/a.json; ls").run(3, "make > /tmp/a.json", "", false).run(5, setB+"; cat /tmp/a.json", wrote1, false), []string{"6:step:retro"}, 1},
		{"beside a text that holds no lines", start(shut+" > "+out+" 2>&1").run(5, "cat "+out+" /tmp/notes.md", passed, false), []string{"1:close:requirements:" + gateNonce}, 0},
	} {
		if c.name == "read by the Read tool" || c.name == "refused" { // the call itself shows nothing
			c.tape.lines[1] = (&tape{}).run(0, "x", "", false).lines[1]
		}
		l := c.tape.lead("s")
		same(t, c.name, deeds(l.Facts), c.want)
		same(t, c.name+": unclear", len(l.Unclear), c.unclear)
	}
}

func TestAScriptThatCannotHaveSetAStep(t *testing.T) {
	put := func(p *tape, sec int, file, text string) *tape {
		id := "w" + itoa(sec)
		return p.use(sec, id, "Write", obj{"file_path": "/tmp/" + file, "content": text}).result(sec, id, "ok", false)
	}
	const other = engine + " snapshot update --set next_action x"
	for _, c := range []struct {
		name    string
		tape    *tape
		command string
		unclear int
	}{
		{"another field", put(&tape{}, 0, "a.sh", other), "bash /tmp/a.sh", 0},
		{"the step", put(&tape{}, 0, "a.sh", setA), "bash /tmp/a.sh", 1},
		{"a program that sets a step by itself", put(&tape{}, 0, "a.sh", engine+" deploy route"), "bash /tmp/a.sh", 1},
		{"a sprint's start", put(&tape{}, 0, "a.sh", engine+" snapshot update --init x 12"), "bash /tmp/a.sh", 1},
		{"a script that was not written here", &tape{}, "bash /tmp/a.sh", 1},
		{"a script that starts one that sets the step", put(put(&tape{}, 0, "a.sh", setA), 1, "b.sh", "bash /tmp/a.sh"), "bash /tmp/b.sh", 1},
		{"a script that starts one that was not written here", put(&tape{}, 1, "b.sh", "bash /tmp/a.sh"), "bash /tmp/b.sh", 1},
		{"a script that was changed in place", put(&tape{}, 0, "a.sh", other).run(3, "sed -i '' 's/next_action/current_step_file/' /tmp/a.sh", "", false), "bash /tmp/a.sh", 1},
		{"a script that names the snapshot's file", put(&tape{}, 0, "a.sh", other+" # pipeline-snapshot.md"), "bash /tmp/a.sh", 0},
		{"a log is read before the script", put(&tape{}, 0, "a.sh", other), "tail -3 x.out | cut -c1-9; wc -l < x.out; bash /tmp/a.sh", 0},
		{"a file of a known kind that no call wrote is sent", put(&tape{}, 0, "a.sh", other), "cat f.txt | xargs -n9 scripts/ai-dlc/snapshot-update.sh", 1},
		{"what a file holds that a call wrote", put(&tape{}, 0, "f.txt", "next_action x"), "cat /tmp/f.txt | xargs -n9 scripts/ai-dlc/snapshot-update.sh", 0},
		{"a file with the step", put(&tape{}, 0, "f.txt", "--set current_step_file x"), "cat /tmp/f.txt | xargs -n9 scripts/ai-dlc/snapshot-update.sh", 1},
		{"what a program finds is sent", put(&tape{}, 0, "f.txt", ""), "cat /tmp/f.txt; grep x log | xargs -n9 scripts/ai-dlc/snapshot-update.sh", 1},
		{"a script that reads a file no call wrote", put(&tape{}, 0, "a.sh", "xargs -n9 scripts/ai-dlc/snapshot-update.sh < ops.list"), "bash /tmp/a.sh", 1},
		{"a script that reads a file with no known kind", put(&tape{}, 0, "a.sh", "xargs -n9 scripts/ai-dlc/snapshot-update.sh < ops"), "bash /tmp/a.sh", 1},
		{"a script that reads a file with the step", put(put(&tape{}, 0, "ops.json", "--set current_step_file x"), 1, "a.sh", "xargs -n9 scripts/ai-dlc/snapshot-update.sh < ops.json"), "bash /tmp/a.sh", 1},
		{"a script that reads a file with another field", put(put(&tape{}, 0, "ops.json", "--set x y"), 1, "a.sh", "xargs -n9 scripts/ai-dlc/snapshot-update.sh < ops.json"), "bash /tmp/a.sh", 0},
		{"a field that is not known given to the script", put(&tape{}, 0, "a.sh", other), "bash /tmp/a.sh $(cat k)", 1},
		{"a field that the script takes", put(&tape{}, 0, "a.sh", "scripts/ai-dlc/snapshot-update.sh --set \"$1\" x"), "bash /tmp/a.sh a", 1},
		{"a value that the script takes", put(&tape{}, 0, "a.sh", "scripts/ai-dlc/snapshot-update.sh --set next_action \"$1\""), "bash /tmp/a.sh a", 0},
		{"rows picked into a file, changed on their way", &tape{}, "grep x log > /tmp/f.txt; cat -u /tmp/f.txt | tr a b | xargs -n9 scripts/ai-dlc/snapshot-update.sh", 0},
		{"a file is sent by xargs", put(&tape{}, 0, "a.sh", other), "xargs -n9 scripts/ai-dlc/snapshot-update.sh < fields", 1},
		{"a script that starts itself", put(&tape{}, 1, "b.sh", other+"; bash /tmp/b.sh"), "bash /tmp/b.sh", 0},
		{"the step given to the script", put(&tape{}, 0, "a.sh", engine+` snapshot update --set "$1" x`), "bash /tmp/a.sh current_step_file", 1},
		{"a script that the same line writes", &tape{}, "cat > /tmp/a.sh <<'X'\n" + other + "\nX\nbash /tmp/a.sh", 0},
		{"a script in a variable", put(&tape{}, 0, "a.sh", other), "ls /tmp/a.sh; bash $F", 1},
		{"what the script reads is not known", put(&tape{}, 0, "a.sh", other), "bash /tmp/a.sh < fields", 1},
		{"what is sent to the script is not known", put(&tape{}, 0, "a.sh", other), "cat fields | bash /tmp/a.sh", 1},
		{"a script with no kind, its output kept", &tape{}, "bash /tmp/advance > /tmp/o.txt 2>&1; cat /tmp/o.txt", 1},
		{"a script of another kind", &tape{}, "bash /tmp/advance.bash | tee /tmp/o.txt", 1},
		{"a loop in the script reads a file", put(&tape{}, 0, "a.sh", "while read k v; do "+engine+" snapshot update --set $k $v; done < fields.csv"), "bash /tmp/a.sh", 1},
		{"a script that git brought back", put(&tape{}, 0, "a.sh", other).run(3, "git checkout HEAD /tmp/a.sh", "", false), "bash /tmp/a.sh", 1},
		{"a script that another was copied over", put(&tape{}, 0, "a.sh", other).run(3, "cp /tmp/other /tmp/a.sh", "", false), "bash /tmp/a.sh", 1},
		{"a script that git restored", put(&tape{}, 0, "a.sh", other).run(3, "git restore /tmp/a.sh", "", false), "bash /tmp/a.sh", 1},
		{"a script that builds its arguments", put(&tape{}, 0, "a.sh", "ops+=(--set \"$k\" \"$v\")\n"+engine+" snapshot update \"${ops[@]}\""), "bash /tmp/a.sh", 1},
	} {
		l := c.tape.run(9, c.command, wrote1, false).lead("s")
		same(t, c.name, len(l.Unclear), c.unclear)
	}
}

func TestACallThatTheHarnessRefused(t *testing.T) {
	l := (&tape{}).run(0, setA+"; make", "<tool_use_error>InputValidationError: x</tool_use_error>", true).lead("s")
	same(t, "refused", []int{len(l.Facts), len(l.Unclear)}, []int{0, 0})
	l = (&tape{}).run(0, setA+"; cat log", "<tool_use_error>x", false).lead("s")
	same(t, "the same words, printed", len(l.Unclear), 1)
}

func TestAScriptThatSetsNoStepBesideAnotherField(t *testing.T) {
	l := (&tape{}).use(0, "w", "Write", obj{"file_path": "/tmp/a.sh", "content": other1}).result(1, "w", "ok", false).
		run(3, "bash /tmp/a.sh; "+other1, wrote1+"\n"+wrote1, false).lead("s")
	same(t, "unclear", len(l.Unclear), 0)
}

func TestWhichPlaceIsTheProject(t *testing.T) {
	for _, c := range []struct {
		dir, home string
		want      bool
	}{{"/work", "/work", true}, {"/work/a", "/work", true}, {"/work", "/work/a", true}, {"/", "/work", true}, {"", "/work", true}, {"/x", "", true},
		{"/wo", "/work", false}, {"/work2", "/work", false}, {"/x", "/work", false}} {
		same(t, c.dir+" and "+c.home, near(c.dir, c.home), c.want)
	}
}

// A call that starts gate 3 only sometimes: only all its lines show that it started none.
func TestACallThatMayOpenAGate(t *testing.T) {
	const may = engine + " round merge review --transcript-dir /t"
	for cmd, want := range map[string]int{may: 0, may + " 2>&1": 0, may + " 2>/dev/null": 0, may + " | cat": 0, may + " 2>&1 | tee /tmp/m.log": 0,
		may + " | tail -1": 1, may + " 2>&1 | tail -20": 1, may + " | cat | tail -40": 1, may + " | grep x": 1, may + " > /tmp/m.log": 1, may + " | tee /tmp/m.log > /dev/null": 1,
		may + " || tail -1 docs/a.md": 0} {
		l := (&tape{}).run(0, cmd, "merged 3 shards", false).lead("s")
		same(t, cmd, []int{len(l.Facts), len(l.Unclear)}, []int{0, want})
	}
	l := (&tape{}).use(0, "b1", "Bash", obj{"command": may}).lead("s")
	same(t, "no end in the file", []int{len(l.Facts), len(l.Unclear)}, []int{0, 1})
	l = (&tape{}).run(0, engine+" session handoff-finish 12 > /tmp/h.log", "Exit code 1", true).lead("s")
	same(t, "a hidden finish that failed", len(l.Unclear) > 0, true)
	l = (&tape{}).run(0, engine+" session handoff-finish 12", "Exit code 1\nsession handoff-finish: the entry is not written", true).lead("s")
	same(t, "a finish that failed in the open", []int{len(l.Facts), len(l.Unclear)}, []int{0, 0})
	l = (&tape{}).use(0, "c", "Monitor", obj{"command": may}).result(1, "c", "Monitor started (task m1, timeout 300000ms)", false).lead("s")
	same(t, "a monitor that never ended and said nothing", []int{len(l.Facts), len(l.Unclear)}, []int{0, 1})
	l = (&tape{}).use(0, "c", "Monitor", obj{"command": may}).result(1, "c", "Monitor started (task m1, timeout 300000ms)", false).
		notice(2, "m1", "running", "merged 3 shards", "").lead("s")
	same(t, "a monitor that never ended", []int{len(l.Facts), len(l.Unclear)}, []int{0, 1})
	l = (&tape{}).use(0, "c", "mcp__plugin_context-mode_context-mode__ctx_batch", obj{"commands": []any{"ls", obj{"command": "ls"}}}).lead("s")
	same(t, "a batch", l.Partial, 0)
	l = (&tape{}).use(0, "c", "mcp__plugin_context-mode_context-mode__ctx_batch", obj{"commands": []any{obj{"cmd": "ls"}, "ls"}}).lead("s")
	same(t, "a batch with a command that cannot be read", l.Partial, 1)
	l = (&tape{}).use(0, "c", "mcp__plugin_context-mode_context-mode__ctx_batch", obj{"commands": "ls"}).lead("s")
	same(t, "a batch that is no list", l.Partial, 1)
}

// The project's own directory in a variable is counted beside each other one.
func TestAPlaceInAVariable(t *testing.T) {
	for _, form := range []string{
		"T=%; AI_DLC_PROJECT_ROOT=$T " + arms, `T=%; AI_DLC_PROJECT_ROOT="${T}" ` + arms, "T=%; export AI_DLC_PROJECT_ROOT=$T/repo; " + arms,
		"T=%; cd $T/repo && " + arms, "T=%; (cd $T/repo && " + arms + ")", "T=%; U=$T/repo; cd $U && " + arms, "T=%; U=$T/repo; cd $U/a && " + arms,
		"T=%; bash $T/scripts/ai-dlc/gate-run.sh arms --gate requirements --step requirements.md",
		`T=%; SU="env AI_DLC_PROJECT_ROOT=$T ` + engine + ` gate arms"; $SU --gate requirements --step requirements.md`,
		`T=%; SU="bash $T/scripts/ai-dlc/gate-run.sh"; $SU arms --gate requirements --step requirements.md`,
	} {
		for place, want := range map[string][]int{"/w": {1, 0}, "/tmp/x": {0, 1}} {
			l := (&tape{}).run(0, strings.Replace(form, "%", place, 1), armed, false).lead("s")
			same(t, place+" in "+form, []int{len(l.Facts), len(l.Unclear)}, want)
		}
	}
	same(t, "a value that names itself", filled("$T/a", map[string][]string{"T": {"$T"}}), "$T/a")
	same(t, "two values", filled("$T/a", map[string][]string{"T": {"/x", "/y"}}), "$T/a")
}

func TestACallAfterTheShellMovedAway(t *testing.T) {
	p := (&tape{}).run(0, "ls", "x", false).run(5, arms, armed, false)
	for i := range p.lines[2:] {
		p.lines[2+i] = strings.Replace(p.lines[2+i], `"cwd":"/w"`, `"cwd":"/tmp/x"`, 1)
	}
	l := p.lead("s")
	same(t, "in another place", []int{len(l.Facts), len(l.Unclear)}, []int{0, 1})
}
