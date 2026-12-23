"""Executed (paired, non-error) calls after the requirements step (2026-12-15T15:10:30Z to the pin) naming each requirements output."""
import json, glob, os, collections
D = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
KEYS = {'SPEC.md(s327)': 'epic-fvs-closure/SPEC.md', 'prd.md': 'planning-artifacts/prd.md', 'locked-requirements': 's327/locked-requirements', 'requirements-context': 's327/requirements-context',
        'adversarial records': 's327/requirements-adversarial-p', 'elicitation/party records': 's327/requirements-elicitation', 'party': 's327/requirements-party',
        'repair records': 's327/requirements-repair', 'resolution records': 's327/requirements-resolution', 'changelog-requirements': 'changelog-requirements', 'CONTROL-absent': 's327/zzqx-none'}
lo, hi = '2026-12-15T15:10:30', '2026-12-23T06:00:00'
res = collections.defaultdict(collections.Counter)
agents = collections.defaultdict(set)
for f in glob.glob(D + '/*.jsonl') + glob.glob(D + '/*/subagents/**/*.jsonl', recursive=True):
    if os.path.getmtime(f) < 1797000000 - 30 * 86400:
        continue
    uses = {}
    for l in open(f):
        d = json.loads(l)
        c = (d.get('message') or {}).get('content')
        if not isinstance(c, list):
            continue
        ts = d.get('timestamp', '')
        for b in c:
            if b.get('type') == 'tool_use' and lo <= ts < hi:
                uses[b['id']] = (b['name'], json.dumps(b.get('input')))
            elif b.get('type') == 'tool_result' and b.get('tool_use_id') in uses and not b.get('is_error'):
                n, inp = uses[b['tool_use_id']]
                for k, s in KEYS.items():
                    if s in inp:
                        kind = 'Read' if n == 'Read' or 'ctx_execute_file' in n else 'write' if n in ('Edit', 'Write') else 'other'
                        res[k][kind] += 1
                        agents[k].add(os.path.basename(f))
for k in KEYS:
    print(k, dict(res[k]), 'transcripts', len(agents[k]))
