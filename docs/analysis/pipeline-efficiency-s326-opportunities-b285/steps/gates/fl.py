import json,glob,re
R='/Users/n8/git/graph/_bmad-output/implementation-artifacts/'
for sp in (325,326):
    for f in sorted(glob.glob(R+f's{sp}/gate-adjudication/*.verdict.json')):
        d=json.load(open(f))
        for x in d['verdicts']:
            if x['verdict'] not in ('PASS','SKIP'): print(sp,f.split('/')[-1][:30],x['check_id'],x['verdict'],'|',x['evidence'][:330].replace('\n',' '))
