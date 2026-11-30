import subprocess, re, sys, collections
G = '/Users/n8/git/graph'
SHA = '4a66b7ce2'
def git(*a):
    return subprocess.run(['git', '-C', G] + list(a), capture_output=True, text=True, errors='replace').stdout
def ls(sprint):
    return [p for p in git('ls-tree', '-r', '--name-only', SHA, '--', 'docs/reviews/' + sprint).split('\n') if p]
def show(p):
    return git('show', f'{SHA}:{p}')
for sprint in ['s320', 's321', 's322', 's323', 's324', 'ZZNOPE-8f3a1q']:
    paths = ls(sprint)
    qa = [p for p in paths if re.search(r'qa-validation(-p\d+)?\.md$', p) and '/shards/' not in p]
    cr = [p for p in paths if re.search(r'code-review(-p\d+)?\.md$', p) and '/shards/' not in p]
    # sprint-review etc excluded: only story passes (name starts with digit-digit or index)
    nf = ni = 0; withf = []
    nvf = 0
    passes = collections.defaultdict(int)
    for p in qa:
        t = show(p)
        has_find = False
        sect = None
        for l in t.split('\n'):
            m = re.match(r'^### (Critical|Important)', l)
            if m:
                sect = m.group(1); continue
            if re.match(r'^### ', l):
                sect = None
            if sect and l.startswith('#### '):
                has_find = True
        has_inst = any(l.startswith('Instances:') for l in t.split('\n'))
        verdict = 'NEEDS_REWORK' if re.search(r'NEEDS_REWORK', t[:3000]) else ('PASS' if re.search(r'\bPASS\b', t[:3000]) else '?')
        withf.append((p.split('/')[-1], has_find, has_inst, verdict))
        if has_find:
            nf += 1
            if has_inst: ni += 1
    ninst = sum(1 for x in withf if x[2])
    print(sprint, 'paths', len(paths), 'qa files', len(qa), 'code-review files', len(cr), '| files with Crit/Imp finding', nf, 'of which Instances', ni, '| files with Instances line', ninst, 'of', len(qa))
    if sprint == 's324':
        for x in sorted(withf):
            print('   ', x)
