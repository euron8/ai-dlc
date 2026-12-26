package hooks

import (
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

const shcmdTestSnap = "out/" + shcmdSnapName

func TestShcmdSnapshotWrites(t *testing.T) {
	s := shcmdTestSnap
	shcmdTable(t, shcmdSnapshot, []string{
		"sed -i '' 's/a/b/' " + s, "sed -i.bak 's/a/b/' " + s, "sed --in-place 's/a/b/' " + s, "perl -pi -e 's/a/b/' " + s,
		"/usr/bin/sed -i '' x " + s, "gsed -i x " + s, "sed -i x a " + s + " b", "sed -i 's|a b|c|' \"$D/" + shcmdSnapName + `"`,
		"echo x > " + s, "echo x >> " + s, `printf x >"` + s + `"`, "echo x >| " + s, "echo x &> " + s, "echo x >& " + s, "x <> " + s, "x 2>" + s,
		"echo x | tee " + s, "echo x | tee -a " + s, "tee " + s + " < f", "tee f " + s + " < " + s, `tee \< ` + s, "tee x <<" + s,
		"cp f " + s, "mv f " + s, "cp f " + s + " # c", "cp f " + s + " #'", "cp f " + s + " 2>/dev/null", "cp f " + s + " >f 2>&1; echo",
		"cp f " + s + " </dev/null", "cp f " + s + " 1>&2", "cp f " + s + " &>f", "install -m 644 f " + s, "ln -sf f " + s, "/bin/cp f " + s, "cp f " + s + " -f",
		"git checkout HEAD -- " + s, "git restore " + s, "git -C . restore " + s, "git checkout HEAD " + s + " x",
		"git restore --staged --worktree " + s, "git restore -SW " + s, "git restore --staged --work " + s, "git restore -- --staged " + s,
		"git restore --staged $X " + s, "git restore --staged x; git restore " + s, "git checkout --staged " + s,
		`python3 -c "open('` + s + `','w').write('x')"`, `python3 -c "open('` + s + `', mode='a')"`,
		"python3 - <<'EOF'\np='" + s + "'\nL=open(p).read()\nopen(p,'w').write(L)\nEOF",
		"python3 - <<'EOF'\np = Path('" + s + "')\np.write_text('x')\nEOF", "python3 -c \"p=Path('" + s + "'); p.open('r+')\"",
		`python3 -c "Path('` + s + `').write_bytes(b)"`, `python3 -c "open(Path('` + s + `'), 'w')"`,
		`node -e "fs.writeFileSync('` + s + `','x')"`, `node -e "p='` + s + `';fs.appendFile(p,'x')"`,
		"bash -c 'echo x > " + s + "'", "bash <<EOF\nsed -i x " + s + "\nEOF", `eval "sed -i x ` + s + `"`, `find . -exec sed -i x ` + s + ` \;`,
		"flock f -c 'echo x > " + s + "'",
	}, nil)
}

func TestShcmdSnapshotReads(t *testing.T) {
	s := shcmdTestSnap
	shcmdTable(t, shcmdSnapshot, nil, []string{
		"cat " + s, "grep -n x " + s, "sed -n '1,5p' " + s, "wc -l < " + s, "git add " + s + " && git commit -m x", "git show HEAD:" + s,
		"git diff -- " + s, "cp " + s + " /tmp/s", "cp " + s + " /tmp/s #c", "cp " + s + " " + s + ".bak", "cp " + s + " /tmp/x 2>/dev/null",
		"echo x >> out/" + record.SnapshotHistoryName, "echo x > " + s + ".bak", "sed -i x " + s + ".bak",
		"tee -a log < " + s, "tee -a log <" + s, `tee log < "` + s + `"`, "S=" + s + "; tee log < $S",
		"git restore --staged " + s, "git restore -S -- " + s, "git restore -s HEAD --staged " + s, "git restore --staged -q " + s,
		`python3 -c "print(open('` + s + `').read())"`, `python3 -c "open('` + s + `','r')"`,
		"python3 - <<'EOF'\np='" + s + "'\nh='h'\nL=open(p).read()\nopen(h,'a').write(L)\nEOF",
		"grep x " + s + " > /tmp/out 2>&1", "validate --only " + shcmdSnapName + " 2>&1 | head", "render --write " + s,
		"S=" + s + "; cat $S > f", "S=" + s + "; cp $S f", "for f in " + s + "; do cat $f; done", "if [ 3 -gt 2 ]; then cat " + s + "; fi",
	})
}

func TestShcmdSnapshotThroughVariable(t *testing.T) {
	s := shcmdTestSnap
	shcmdTable(t, shcmdSnapshot, []string{
		"S=" + s + "; sed -i '' \"s/a/b/\" \"$S\"", "S='" + s + "'\necho x > ${S}", "export S=" + s + "; tee $S", "S=" + s + " && cp f $S 2>/dev/null",
		"S=" + s + "; T=$S; echo x > \"$T\"", "N=" + shcmdSnapName + "; echo x > \"out/$N\"", "S=" + s + "; bash -c \"echo x > $S\"",
		"for f in a " + s + "; do sed -i x $f; done", "S=" + s + "; git restore $S",
	}, []string{
		"S=" + s + ".bak; echo x > $S", "S=" + s + "; echo x > $SS", "S=" + s + "; echo x > $S.bak", "S=" + s + "; echo x > $S/y",
		"echo x > $S; S=" + s,
	})
}

func TestShcmdSnapshotInAnyLetterCase(t *testing.T) {
	up := "out/PIPELINE-SNAPSHOT" + ".MD"
	shcmdTable(t, shcmdSnapshot, []string{
		"echo x > " + up, "sed -i x out/Pipeline-Snapshot" + ".md", "p=" + up + "; echo x > \"$p\"", "echo x > out/pipeline-\u017fnapshot" + ".md",
	}, []string{
		"echo x > " + up + ".bak", "echo x > out/PIPELINE-SNAPSHOT-HISTORY" + ".MD", "echo x > out/p\u0131peline-snapshot" + ".md",
	})
}

func TestShcmdSnapshotSanctionedWriter(t *testing.T) {
	s := shcmdTestSnap
	old := "scripts/x/" + shcmdOldSnapUpdate
	for _, w := range []string{old, shcmdProgram + " snapshot update"} {
		shcmdTable(t, shcmdSnapshot, []string{
			w + " --activity x; sed -i '' 's/a/b/' " + s, w + " --activity x && echo y > " + s, w + " --activity x | tee " + s,
			w + " --activity x & echo y > " + s, w + " --activity x\necho y > " + s, w + " --activity x > " + s,
			w + " --activity \"say \\\" > " + s + "\"",
			w + ` --activity "$(echo y > ` + s + `)"`, w + " --activity \"`echo y > " + s + "`\"",
			w + " --activity $'x\\''; sed -i '' s/a/b/ " + s + " #'", w + " --activity $'x\\''; cp /dev/null " + s + " #'",
			w + " --activity $'x\\''; cp /dev/null " + s + " 2>/dev/null #'",
			"'" + strings.SplitN(w, " ", 2)[0] + " '; sed -i '' s/a/b/ " + s + " #'",
			"nohup bash " + w + " --activity 'x > " + s + "'", "env " + w + " --activity 'x > " + s + "'", "\rbash " + w + " --activity 'x > " + s + "'",
			"BASH_ENV=f " + w + " --activity 'echo y > " + s + "'", "x/not-" + w[strings.LastIndexByte(w, '/')+1:] + " --activity 'echo y > " + s + "'",
		}, []string{
			"bash " + w + " --snapshot " + s + " --activity 'fixed the > " + s + " redirect'",
			w + " --snapshot " + s + ` --open-item "tee ` + s + ` was used"`, "A=x bash " + w + " --activity 'perl -pi on " + s + "'",
			w + ` --activity "a$'b" --open-item 'tee ` + s + `'`, w + " --activity x 2>&1",
		})
	}
	shcmdTable(t, shcmdSnapshot, []string{
		"bash " + old + ".bak --activity 'echo y > " + s + "'", shcmdProgram + " snapshot show --activity 'echo y > " + s + "'",
	}, []string{
		"bash x/" + shcmdOldSnapRotate + " h --absorb " + s + " --note 'x > " + s + "'", "'" + old + "' --activity 'echo y > " + s + "'",
		"'" + shcmdProgram + "' snapshot rotate --note 'x > " + s + "'",
	})
}
