import sys
f=sys.argv[1]; mode=sys.argv[2]
rows=[l.rstrip('\n').split('\t') for l in open(f)][1:]
for i,r in enumerate(rows):
    ts,dur,think,tool,err,s=r[:6]
    if mode=='big':
        if float(think)>100 or float(dur)>45 or tool in('Agent','Task','Skill') : print(i,ts,'d%s t%s'%(dur,think),tool,err,s[:150])
    elif mode=='range':
        a,b=int(sys.argv[3]),int(sys.argv[4])
        if a<=i<=b: print(i,ts,'d%s t%s'%(dur,think),tool,err,s[:170])
