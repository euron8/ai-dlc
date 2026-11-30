import re
keys="11-23T22:06 11-24T04:33 11-25T04:04 11-25T04:23 11-25T16:27 11-25T18:57 11-26T04:17 11-26T05:01 11-26T10:22 11-27T02:40 11-27T22:36 11-28T20:19 11-28T20:36 11-28T22:37".split()
tot=0;idle=0;n=0
rows={}
for l in open("ask_split.out"):
    f=l.rstrip("\n").split("\t")
    if len(f)>5 and f[0]=="s324" and re.match(r"2026-",f[1]): rows[f[1][5:16]]=f
for k in keys:
    f=rows[k]; tot+=float(f[2]); idle+=float(f[3]); n+=1
print(n,"asks naming lanes: wait",round(tot),"lane-idle",round(idle))
# the 'dead' lanes: any with active_at_ask>0
print([(k,rows[k][5],rows[k][4]) for k in keys])
