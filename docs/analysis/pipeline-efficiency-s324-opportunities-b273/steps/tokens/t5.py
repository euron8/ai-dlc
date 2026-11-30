import sys, statistics, collections
sys.path.insert(0, '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/hand-tokens.kPVjzJ')
from lib import *
from t1lib import dol
R3 = load(323); R4 = [r for r in load(324) if r['start'] >= '2026-11-22T17:44:05Z']
DIS = {'adversary':'-','architect':'-','dev':'-','dev-escalated':'-','pm-escalated':'-','remediator':'Agent','tea':'Agent','pm':'Agent','analyst':'Agent','qa':'Skill,Agent','code-reviewer':'Skill,Agent','code-reviewer-escalated':'Skill,Agent','gate-adjudicator':'Skill,Agent','sm':'Skill,Agent','ops':'Skill,Agent','pre-reviewer':'Skill,Agent'}
print('bytes: F0*2.5 minus visible(tools+sys+tail0 all blocks) = residual (skills list, env, hooks, agents listing); s324 E2+ roles')
use = collections.defaultdict(lambda: [0, 0, 0]); 
for r in R4:
    for t in r['tools']:
        if t[0] == 'Skill' and not t[5]: use[r['role']][0] += 1
        if t[0] == 'Agent' and not t[5]: use[r['role']][1] += 1
    use[r['role']][2] += 1
res = {}
for role in DIS:
    v = [r for r in R4 if r['role'] == role and r['calls'] and r['comp'].get('sys') is not None and r['comp'].get('tail')]
    if len(v) < 3: continue
    xs = []
    for r in v:
        c = r['calls'][0]; F = c[1] + c[2] + c[3]
        vis = r['comp']['tools_bytes'] + sum(r['comp']['sys']) + sum(sum(t[1]) for t in r['comp']['tail'][:1])
        xs.append(F * 2.5 - vis)
    res[role] = statistics.median(xs)
    print(f'{role:24s} dis={DIS[role]:12s} n {len(v):4d} residual {res[role]:8.0f} B   Skill uses {use[role][0]} Agent uses {use[role][1]} of {use[role][2]} spawns')
# opportunity: roles that never use Skill/Agent and do not disallow Skill: tokens = (res[role] - res_ref) / 2.5 where ref = median residual of Skill-disallowing roles
ref = statistics.median(res[r] for r in res if 'Skill' in DIS[r])
print('reference residual of Skill-disallowing roles', ref)
tot = 0
for role in res:
    if 'Skill' in DIS[role]: continue
    v = [r for r in R4 if r['role'] == role and r['calls']]
    gap = (res[role] - ref) / 2.5
    tools_gap = (18224 - 10988) / 2.5 if DIS[role] == '-' else 0   # Agent-only roles already shed Agent def
    d5 = sum((gap * ({'opus': 5, 'sonnet': 2.5}[r['model']] + (len(r['calls']) - 1) * {'opus': .5, 'sonnet': .25}[r['model']]) / 1e6) for r in v if r['model'] in ('opus', 'sonnet'))
    d5b = sum(((gap + 0) * ({'opus': 5, 'sonnet': 2.5}[r['model']] + (len(r['calls']) - 1) * {'opus': .5, 'sonnet': .25}[r['model']]) / 1e6) for r in v if r['model'] in ('opus', 'sonnet'))
    tot += d5
    print(f'  {role:22s} spawns {len(v):4d} extra tokens/spawn {gap:7.0f} $5m {d5:6.1f}   (Skill uses {use[role][0]})')
print('total $5m', round(tot, 1))
