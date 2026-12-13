import json,glob,re,collections
R='/Users/n8/git/graph/_bmad-output/implementation-artifacts/'
for sp in (324,325,326):
    ids=collections.Counter(); n=0; carried=0; rows=0
    for f in sorted(glob.glob(R+f's{sp}/gate-adjudication/implementation-*.verdict.json')):
        d=json.load(open(f)); n+=1
        for x in d['verdicts']:
            ids[x['check_id']]+=1; rows+=1
            if re.search(r'carr(y|ied)[- ]?forward|carried from|unchanged since|carried PASS',x['evidence'],re.I): carried+=1
    print(sp,'files',n,'rows',rows,'rows/file',round(rows/n,1),'carry-forward-worded rows',carried,'check ids',dict(sorted(ids.items())))
