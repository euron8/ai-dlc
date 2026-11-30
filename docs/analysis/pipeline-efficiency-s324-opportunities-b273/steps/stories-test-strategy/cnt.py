import subprocess, re, collections, sys
T = sys.argv[1] if len(sys.argv) > 1 else 'c3e9dadf0'
SP = sys.argv[2] if len(sys.argv) > 2 else 's324'
R = '/Users/n8/git/graph'
def git(*a):
    return subprocess.run(['git', '-C', R] + list(a), capture_output=True, text=True).stdout
files = git('ls-tree', '-r', '--name-only', T, '--', '_bmad-output/planning-artifacts/%s/shards' % SP, '_bmad-output/party-mode/%s' % SP).splitlines()
rx = re.compile(r'^#{2,4}\s*(?:[\w.#-]*\s*)?(?:F-?\d+|[\w-]+#F-\d+)\s*[—–-]+\s*(CRITICAL|MAJOR|MINOR)\b', re.M)
rx2 = re.compile(r'^#{2,4}\s.*?[—–-]\s*(CRITICAL|MAJOR|MINOR)\b', re.M)
groups = collections.defaultdict(lambda: collections.Counter())
disp = collections.defaultdict(lambda: collections.Counter())
for f in files:
    if not f.endswith('.md'): continue
    parts = f.split('/')
    if 'party-mode' in f:
        m = re.match(r'stories-(sm|dev|architect|tea)-(\w+)\.md', parts[-1])
        if not m: continue
        g = 'party-stories'
    else:
        g = parts[4] if len(parts) > 5 else 'x'
    t = git('show', '%s:%s' % (T, f))
    for m in rx2.finditer(t):
        groups[g][m.group(1)] += 1
    for m in re.finditer(r'^- disposition:\s*([\w-]+)', t, re.M):
        disp[g][m.group(1)] += 1
for g in sorted(groups):
    if re.search(r'stor|strat|elic|party', g):
        print(g.ljust(36), dict(groups[g]), dict(disp[g]))
