import json,collections
M=json.load(open("mech.json"))
# class: A needed/unforeseeable (operator redirect or operator-supplied value), B same decision answered before,
# C took marked recommendation, D no recommendation marked (U = UNBADGED by Rule 11), E not a decision
K={}
def s(c,t,ns,rec): 
    for n in ns: K[n]=(c,t,rec)
# rec: could the pipeline have proceeded on a recommendation (Y/N/live-op)
s("C","",[1,7,17,18,19,20,30,32,38,42,45,48,51,53,57,58,63,66,71,74,75,76,37],"Y")
s("C","live-prod write; authorization",[31,41],"Y")
s("C","lead error corrected",[33,49],"Y")
s("C","3 of 4 took rec; Q4 operator rejected UNBADGED",[52],"Y")
s("C","2 of 3 took rec",[62],"Y")
s("C","mixed",[],"Y")
s("D","UNBADGED by Rule 11",[2,3,4,5,6,9,11,12,13,15,16,24,25,27,29,35,36,43,44,50,55,56,61,65,68,69,70,72,73,78],"N")
s("D","UNBADGED, operator rejected the question",[21],"N")
s("B","repeat of operator's own locked/earlier answer",[22,40,64,77,79],"Y")
s("A","operator took non-recommended option or typed a redirect",[8,10,34,46,47,59,67],"-")
s("E","status / no action needed",[14],"Y")
s("E","hook-denied re-ask, nothing reached operator",[23,26,28,39,54,60],"-")
for o in M:
    n=o["n"]; c=K.get(n)
    if not c: print("UNCLASSED",n)
rows=[]
for o in M:
    c=K[o["n"]]; rows.append((o["n"],o["sprint"],o["start"][5:16],o["step"],round(o["wait"]/60,1),c[0],c[1],c[2]))
json.dump(rows,open("table.json","w"))
agg=collections.defaultdict(lambda:[0,0.0])
for r in rows: agg[(r[1],r[5])][0]+=1; agg[(r[1],r[5])][1]+=r[4]
for k in sorted(agg): print(k,agg[k][0],round(agg[k][1],1),"min",round(agg[k][1]/60,2),"h")
