import subprocess, re, sys
G = '/Users/n8/git/graph'; SHA = '4a66b7ce2'
def show(p):
    return subprocess.run(['git', '-C', G, 'show', f'{SHA}:{p}'], capture_output=True, text=True, errors='replace').stdout
base = 'docs/reviews/s324/'
for name in sys.argv[1:]:
    t = show(base + name)
    print('=====', name, len(t.split('\n')), 'lines')
    for i, l in enumerate(t.split('\n'), 1):
        if re.match(r'^(#### |### (Critical|Important)|\*\*Verdict|Verdict|Instances:|\*\*Finding Class|Finding Class|\*\*Class|Class:|## Verdict|.*(NEEDS_REWORK|Result:))', l) or re.match(r'^- \*\*Class', l):
            print(f'{i}: {l[:330]}')
