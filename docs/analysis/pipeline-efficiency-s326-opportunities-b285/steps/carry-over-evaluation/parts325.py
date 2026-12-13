import json,collections,re
exec(open('rounds.py').read().split("print('== spawns")[0])
import datetime
def T(s): return datetime.datetime.fromisoformat(s.replace('Z','+00:00'))
def part(d,st):
    if st.startswith('gate'): return '9 gate adjudicators'
    if d.startswith('Day-0 carry'): return '1 analyst'
    if 'reachability' in d: return '3 live read (ops)'
    if d.startswith('Party cross') or d.startswith('Party ') and 'repair' not in d: return '2 party review'
    if d.startswith(('Party repair','Serial lane','Fan-in')): return '4 party repair+serial+fan-in'
    if d.startswith('Elicitation'): return '5a elicitation review'
    if d.startswith(('Elic repair','Elic serial')): return '5b elicitation repair'
    if d.startswith('Adv p1'): return '6a pass1 review'
    if d.startswith(('Rep1','Pass1')): return '6b pass1 repair'
    if d=='Adversarial pass 2': return '7a pass2 review'
    if d.startswith('Pass2'): return '7b pass2 repair'
    if d=='Adversarial pass 3': return '8a pass3 review'
    if d.startswith('Pass3'): return '8b pass3 repair'
    return '??'+d
def run(sprint):
    A=collections.defaultdict(lambda:[0,0.0,0.0,0.0,'9','0'])
    for s in sp:
        if s['sprint']!=sprint or 'carry-over-evaluation' not in s['step']: continue
        a=b=0
        for k,d in U[s['unit']].items():
            f=fam(k.split('|',1)[1]); a+=usd(d,P,f); b+=usd(d,P5,f)
        o=A[part(s['description'],s['step'])]; o[0]+=1;o[1]+=s['minutes'];o[2]+=a;o[3]+=b
        o[4]=min(o[4],s['start']); o[5]=max(o[5],s['end'])
    tot=[0,0,0,0]
    for k in sorted(A):
        o=A[k]; w=(T(o[5])-T(o[4])).total_seconds()/60
        print('s%d %-30s n=%3d agentmin=%5.0f 1h=%6.1f 5m=%6.1f wall=%5.1f  %s-%s'%(sprint,k,o[0],o[1],o[2],o[3],w,o[4][11:16],o[5][11:16]))
        for i in range(4): tot[i]+=o[i]
    print('total',tot)
run(325)
