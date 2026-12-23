"""Per requirements spawn: first-request context tokens (fixed), peak context, bytes returned by calls naming the subject, lines of prd read."""
import json, glob, os, re, collections, statistics as st
D = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
sp = [json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/spawns.jsonl')]
def analyse(a):
    f = glob.glob(f'{D}/*/subagents/{a}.jsonl') + glob.glob(f'{D}/*/subagents/**/{a}.jsonl', recursive=True)
    if not f: return None
    uses, res, first, peak, brief = {}, {}, None, 0, 0
    for l in open(f[0]):
        d = json.loads(l); m = d.get('message') or {}; c = m.get('content')
        u = m.get('usage')
        if u:
            n = u.get('input_tokens', 0) + u.get('cache_read_input_tokens', 0) + u.get('cache_creation_input_tokens', 0)
            if n:
                first = first or n; peak = max(peak, n)
        if d.get('type') == 'user' and isinstance(c, str) and not brief: brief = len(c)
        if isinstance(c, list):
            for b in c:
                if b.get('type') == 'tool_use': uses[b['id']] = (b['name'], json.dumps(b.get('input')))
                if b.get('type') == 'tool_result' and not b.get('is_error'):
                    t = b.get('content')
                    if isinstance(t, list): t = ''.join(x.get('text', '') for x in t if isinstance(x, dict))
                    res[b['tool_use_id']] = len(str(t).encode())
    prd = spec = other = 0; total = 0
    for k, (n, inp) in uses.items():
        if k not in res: continue
        total += res[k]
        if n in ('Edit', 'Write'): continue
        if 'prd.md' in inp: prd += res[k]
        elif 'SPEC.md' in inp: spec += res[k]
    return dict(first=first, peak=peak, prd=prd, spec=spec, total=total)
g = collections.defaultdict(list)
for d in sp:
    if d['sprint'] == 327 and d['step'] == 'requirements':
        r = analyse(d['unit'])
        x = d['description'].lower()
        k = 'seat' if ' seat ' in x else 'adversary' if d['role'] == 'adversary' else 'remediator' if d['role'] == 'remediator' else 'author/analyst'
        if r: g[k].append(r)
for k, v in g.items():
    print(k, len(v), {q: (round(st.median([x[q] for x in v])), round(sum(x[q] for x in v))) for q in v[0]})
    print('   spawns reading any prd', sum(1 for x in v if x['prd']), 'spec', sum(1 for x in v if x['spec']), 'prd>100KB', sum(1 for x in v if x['prd'] > 100000))
