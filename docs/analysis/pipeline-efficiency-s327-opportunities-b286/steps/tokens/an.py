"""an.py: all tables from spawns_x.jsonl at roll.py prices (ROLL_PRICE_FIX on). python3 -I an.py <section...>"""
import json, sys, re, collections, statistics, datetime
D='/private/tmp/claude-501/s/993211726063/scratchpad/tokens-subagent.W32KnP/'
P={'opus':(4,20,0.2,8),'sonnet':(2,10,0.1,4),'haiku':(.1,.5,.01,.2),'fable':(8,40,0.2,16)}
R=[json.loads(l) for l in open(D+'spawns_x.jsonl')]
SP=(324,325,326,327)
def fam(m): return next((f for f in P if f in (m or '')),'sonnet')
def cost(c,h=False):
    i,o,cr,cw1=P[fam(c[7])]; w1=c[6]; w5=c[2]-c[6]
    w=(c[2]*cw1) if h else (w5*1.25*i+w1*cw1)
    return (c[1]*i+c[4]*o+c[3]*cr+w)/1e6
def advc(a):
    i,o,cr,cw=P[fam(a[1])]; return (a[2]*i+a[3]*o+a[4]*cr+a[5]*1.25*i)/1e6
def seat(r):
    ro=r['role']; d=r['description'].lower(); b=r['brief']
    m=re.search(r'(?:Deliverable|Brief|brief)[^\n]{0,20}?:\s*(\S+)',b); p=(m.group(1) if m else '')
    all_=(p+' '+' '.join(re.findall(r'\S*(?:shards|rounds|party-mode)/\S+',b))[:600]).lower()
    k=d+' '+all_
    if 'dispatcher' in ro or 'dispatch' in d: return 'dispatcher'
    if 'gate-adjudicator' in ro: return 'adjudicator'
    if ro=='analyst': return 'analyst'
    if 'fan-in' in d or 'fanin' in d or 'fanin' in all_ or 'fan in' in d: return 'fan-in'
    if ro.startswith('remediator'):
        if re.search(r'lane[- ]?\d',k) or 'serial' in all_: return 'remediator lane (serial)'
        return 'remediator part/shard'
    if ro.startswith('adversary'):
        if 'elicitation' in k: return 'elicitation adversary'
        if 'cross' in k: return 'adversarial cross shard'
        if 'shard' in k or re.search(r'-p\d/|member|story \d',k): return 'adversarial shard'
        return 'adversary (other: whole-doc/gate)'
    if 'party' in k or re.match(r'(pm|architect|tea|dev|sm|qa)[ -]?\d+$',d.strip()) or re.match(r'(pm|architect|tea|dev|sm) (cross|\d+)',d): return 'party seat'
    if 'chain' in d or 'author' in d or 'draft' in d: return 'author chain'
    if ro in ('general-purpose','protected-path-editor'): return ro
    if ro.startswith(('dev','qa','code-reviewer','ops','db')): return 'build/review/ops'
    return 'other '+ro
def rnd(r):
    m=re.search(r'(?:shards|rounds)/([a-z-]+?(?:p\d+|party|elicitation)(?:-repair)?(?:-p\d+)?)(?:[/.-])',r['brief'])
    if m: return m.group(1)
    m=re.search(r'party-mode/s\d+/([a-z-]+?)-(?:pm|architect|tea|dev|sm|qa)',r['brief'])
    if m: return m.group(1)+'-party'
    m=re.search(r'\bp(\d)\b',r['description'])
    return (r['step']+' p'+m.group(1)) if m else r['step']+' (other)'
for r in R:
    r['seat']=seat(r); r['d5']=sum(cost(c) for c in r['calls']); r['d1']=sum(cost(c,True) for c in r['calls'])
    r['adv']=sum(advc(a) for a in r['advs'])
    if r['step']=='unjoined' and r['description'].lower().startswith(('dispatch','stories')): r['step']='stories-test-strategy'
def S(s): return [r for r in R if r['sprint']==s]
def med(x): return statistics.median(x) if x else 0
def p90(x): x=sorted(x); return x[int(.9*(len(x)-1))] if x else 0
def table(key,s,topn=40):
    g=collections.defaultdict(list)
    for r in S(s): g[key(r)].append(r)
    print(f'--- s{s}: n, $5m, $1h, adv$, med$5m, p90$5m, med calls')
    for k,v in sorted(g.items(),key=lambda kv:-sum(r['d5']+r['adv'] for r in kv[1]))[:topn]:
        print(f'{str(k):55s} {len(v):4d} {sum(r["d5"] for r in v):7.1f} {sum(r["d1"] for r in v):7.1f} {sum(r["adv"] for r in v):6.1f} {med([r["d5"] for r in v]):5.2f} {p90([r["d5"] for r in v]):5.2f} {med([len(r["calls"]) for r in v]):4.0f}')
def base():
    for s in SP:
        x=S(s); a=[y for r in x for y in r['advs']]
        print(f's{s} n {len(x)} 5m {sum(r["d5"] for r in x):.1f} 1h {sum(r["d1"] for r in x):.1f} adv {sum(r["adv"] for r in x):.1f} iters {len(a)} tokB {sum(c[1]+c[2]+c[3]+c[4] for r in x for c in r["calls"])/1e9:.2f} hours {sum(r["minutes"] for r in x)/60:.1f} 1h-tier-tok {sum(c[6] for r in x for c in r["calls"])}')
        t=[0,0,0,0]
        for r in x:
            for c in r['calls']:
                i,o,cr,cw1=P[fam(c[7])]; t[0]+=c[1]*i/1e6; t[1]+=c[2]*1.25*i/1e6; t[2]+=c[3]*cr/1e6; t[3]+=c[4]*o/1e6
        print('   $5m split in/write/read/out',[round(v,1) for v in t])
def roles():
    for s in SP: table(lambda r:r['seat'],s)
    table(lambda r:(r['seat'],r['model_ran']),327)
    table(lambda r:r['role'],327)
    table(lambda r:(r['role'],r['model_ran']),325)
    table(lambda r:(r['role'],r['model_ran']),326)
    table(lambda r:r['model_ran'],327)
    print('UNRESOLVED',[(r['seat'],r['description']) for r in S(327) if r['seat'].startswith('other')][:20])
def steps():
    table(lambda r:r['step'],327); table(lambda r:r['step'],325); table(lambda r:r['step'],324)
    table(lambda r:rnd(r),327,80)
    for st in ('requirements','stories-test-strategy','architecture','carry-over-evaluation'):
        for s in (324,325,327):
            x=[r for r in S(s) if r['step']==st]
            print(st,s,len(x),round(sum(r['d5'] for r in x),1),round(sum(r['adv'] for r in x),1),'rounds',len({rnd(r) for r in x}))
    table(lambda r:r['seat']+' | '+r['step'],327,12)
globals_={k:v for k,v in globals().items()}
if __name__=='__main__':
    for a in sys.argv[1:]: globals()[a]()
