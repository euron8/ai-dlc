import json,glob,re,collections,datetime as dt,statistics as st
R='/Users/n8/git/graph/_bmad-output/implementation-artifacts/'
P=lambda s: dt.datetime.strptime(s,'%Y%m%dT%H%M%SZ').replace(tzinfo=dt.timezone.utc).timestamp()
for sp in (324,325,326):
    by=collections.defaultdict(list)
    for f in sorted(glob.glob(R+f's{sp}/gate-adjudication/*.verdict.json')):
        n=f.split('/')[-1].replace('.verdict.json','')
        gt=re.sub(r'-\d{8}T.*','',n); d=json.load(open(f))
        g=dt.datetime.strptime(d['generated_at'],'%Y-%m-%dT%H:%M:%SZ').replace(tzinfo=dt.timezone.utc).timestamp()
        by[gt].append((g-P(n.split('-')[-1]))/60)
    print('s',sp,{k:(len(v),round(sum(v)),round(st.median(v),1)) for k,v in by.items()},'total nonce->verdict min',round(sum(sum(v) for v in by.values())))
