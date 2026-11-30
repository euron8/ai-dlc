import json, re, collections
S = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/out.efQCR6/spawns.jsonl'
PASS_RE = re.compile(r'(?:(?<![A-Za-z])p|[Pp]ass[ _-])(\d+)')
ST = {322: 8, 323: 18, 324: 19}
agg = collections.defaultdict(lambda: [0, 0.0, 0, 0.0])
for l in open(S):
    r = json.loads(l)
    n = r['sprint']
    if n not in ST: continue
    st = r['step']; st = st[16:-1] if st.startswith('gate-validation[') else st
    if st != 'implementation': continue
    if not r['role'].startswith('code-reviewer'): continue
    m = PASS_RE.search(r['description'])
    p = int(m.group(1)) if m else 1
    k = (n, 'pass1' if p == 1 else 'pass2+')
    a = agg[k]; a[0] += 1; a[1] += r['usd']
    if p > 1: a[2] += 1
for n in ST:
    for ps in ('pass1', 'pass2+'):
        c, u, _, _ = agg[(n, ps)]
        print(f's{n} {ps}: {c} code-reviewer spawns, ${u:.2f}, per story ${u / ST[n]:.2f}')
    tot = agg[(n, 'pass1')][1] + agg[(n, 'pass2+')][1]
    print(f's{n} total ${tot:.2f} per story ${tot / ST[n]:.2f}')
