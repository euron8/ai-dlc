import json,glob,os,collections,re
B='/Users/n8/git/graph/_bmad-output/implementation-artifacts/'
ev=collections.defaultdict(lambda:[0,0,0,0])  # evals, nonpass, cites-script
bysp=collections.defaultdict(lambda:collections.defaultdict(lambda:[0,0]))
nn=collections.Counter()
SC=re.compile(r'gate-run/|verdict\.sh|validate-[a-z-]+|check-[a-z-]+\.sh|exit(ed)? [0-9]|rc=|printed')
for sp in (321,322,323,324):
    for f in sorted(glob.glob(B+'s%d/gate-adjudication/*.verdict.json'%sp)):
        if os.path.basename(f).startswith('implementation-'): continue
        j=json.load(open(f)); nn[sp]+=1
        for v in j['verdicts']:
            c=v['check_id']; e=ev[c]; e[0]+=1
            if v['verdict']!='PASS': e[1]+=1
            if SC.search(v.get('evidence','')): e[2]+=1
            b=bysp[c][sp]; b[0]+=1; b[1]+= (v['verdict']!='PASS')
print('nonces',dict(nn))
print('check evals nonpass cites-script | per-sprint evals/nonpass')
tot=[0,0,0]
for c in sorted(ev,key=lambda x:(len(x),x)):
    e=ev[c]; tot[0]+=e[0]; tot[1]+=e[1]; tot[2]+=e[2]
    print(c,e[0],e[1],e[2],'|',{s:tuple(v) for s,v in sorted(bysp[c].items())})
print('TOTAL',tot)
