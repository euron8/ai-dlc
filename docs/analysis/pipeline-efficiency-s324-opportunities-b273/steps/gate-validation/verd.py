import json,glob,os,collections,re
B='/Users/n8/git/graph/_bmad-output/implementation-artifacts/'
print('sprint gate_type nonce generated n_verdicts verdict_counts shards fails')
tot=collections.defaultdict(collections.Counter)
for sp in (321,322,323,324):
    for f in sorted(glob.glob(B+'s%d/gate-adjudication/*.verdict.json'%sp)):
        nm=os.path.basename(f)
        if nm.startswith('implementation-'): continue
        try: j=json.load(open(f))
        except Exception as e: print(sp,nm,'ERR',e); continue
        vs=j.get('verdicts',[])
        c=collections.Counter(v['verdict'] for v in vs)
        sh=len(glob.glob(f.replace('.verdict.json','.part-*.jsonl')))
        fails=[(v['check_id'],v.get('evidence','')[:160].replace('\n',' ')) for v in vs if v['verdict']!='PASS']
        print(sp,j.get('gate_type'),j.get('gate_nonce'),j.get('generated_at'),len(vs),dict(c),sh,j.get('catalog'))
        for fl in fails: print('    NONPASS',fl)
        tot[sp].update(c)
print(dict(tot))
