import collections,sys
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-retro.gjvGZL/'
def load(f): return [l.rstrip('\n').split('\t') for l in open(D+f)][1:]
def stats(name,rows,start):
    rs=[r for r in rows if r[0]>=start]
    c=collections.Counter(r[3] for r in rs)
    err=sum(1 for r in rs if r[4]=='1')
    adv=sum(1 for r in rs if r[3].startswith('mcp__advisor'))
    ag=collections.Counter(r[5].split('|')[0].strip() for r in rs if r[3] in('Agent','Task'))
    push=[r for r in rs if r[3]=='Bash' and ' git push' in r[5]+' ' ]
    retroreads=[r for r in rs if r[3]=='Read' and r[5].endswith('steps/retro.md')]
    retroreads_err=sum(1 for r in retroreads if r[4]=='1')
    print(name,'start',start,'n',len(rs),'err',err,'advisor',adv,'agents',dict(ag),'retro.md reads',len(retroreads),'err',retroreads_err)
    print('  tools',dict(c.most_common(8)))
    print('  pushes',[(r[0],r[1],r[4]) for r in push])
    thinkL=sum(float(r[2]) for r in rs if float(r[2])>0)
    dur=sum(float(r[1]) for r in rs)
    big=sum(float(r[2]) for r in rs if float(r[2])>900)
    print('  sum dur min %.1f sum think min %.1f, think>900s min %.1f'%(dur/60,thinkL/60,big/60))
stats('s324',load('tl_s324.tsv'),'18:38:46')
stats('s323',load('tl_s323.tsv'),'01:36:11')
stats('s322',load('tl_s322.tsv'),'09:21:52')
stats('s321',load('tl_s321.tsv'),'18:42:35')
