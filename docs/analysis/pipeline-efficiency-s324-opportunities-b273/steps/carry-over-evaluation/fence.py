import subprocess,re
G='/Users/n8/git/graph'; F='_bmad-output/planning-artifacts/s324/carry-over-evaluation.md'
for c in ['b00756c1e','3c4d631a7','31d96ad74','901caf36a','ee95cb292','71b954f80','2d58f0c18','d2708a559']:
    t=subprocess.run(['git','-C',G,'show',c+':'+F],capture_output=True,text=True).stdout
    fb=0;n=0;inb=False;fn=0
    for l in t.split('\n'):
        if l.startswith('```derived'): inb=True;n+=1;fn+=1;continue
        if inb and l.startswith('```'): inb=False;continue
        if inb: fb+=len(l)+1
    print(c,len(t),'lines',t.count('\n'),'derived fences',n,'fence bytes',fb,'%.0f%%'%(100*fb/len(t)))
