import glob,re,collections
R='/Users/n8/git/graph/_bmad-output/implementation-artifacts/'
for sp in (323,324,325,326):
    c=collections.defaultdict(collections.Counter)
    for f in glob.glob(R+f's{sp}/gate-transition/*.plan'):
        m=re.match(r'(\d+-\d+)-(g1|g2|g3|gclose)-p(\d+)\.plan$',f.split('/')[-1])
        if m: c[m.group(1)][m.group(2)]+=1
    n=len(c)
    print('s',sp,'stories',n,{g:(sum(c[s][g] for s in c),round(sum(c[s][g] for s in c)/n,2)) for g in('g1','g2','g3','gclose')} if n else 'NO PLANS')
