import json,glob,collections,re
R='/Users/n8/git/graph/_bmad-output/implementation-artifacts/'
for sp in (324,325,326):
    by=collections.defaultdict(lambda:[0,0,collections.Counter(),collections.Counter()])
    for f in sorted(glob.glob(R+f's{sp}/gate-adjudication/*.verdict.json')):
        gt=re.sub(r'-\d{8}T.*','',f.split('/')[-1])
        d=json.load(open(f)); v=d['verdicts']
        a=by[gt]; a[0]+=1; a[1]+=len(v)
        for x in v:
            a[2][x['verdict']]+=1
            if x['verdict'] not in('PASS','SKIP'): a[3][(x['check_id'],x['verdict'])]+=1
    print('== s',sp)
    for g,a in by.items(): print(g,'files',a[0],'rows',a[1],dict(a[2]),'nonPASS/SKIP by check',dict(a[3]))
