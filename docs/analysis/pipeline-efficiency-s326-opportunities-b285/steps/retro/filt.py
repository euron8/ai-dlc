import sys,re
f=sys.argv[1]
for l in open(f).read().split('\n')[1:]:
    r=l.split('\t')
    if len(r)<6: continue
    ts,dur,th,tool,err,s=r
    keep = tool in('Agent','mcp__advisor__consult','SendMessage','Monitor') or float(th)>240 or float(dur)>120 or re.search(r'retro-(open|close|gate)|git push|gh pr|gate-run|steps/retro\.md|sprint-status|finish|validate',s)
    if keep: print(ts,'d%.0f t%.0f'%(float(dur),float(th)),tool[:14],err,s[:130])
