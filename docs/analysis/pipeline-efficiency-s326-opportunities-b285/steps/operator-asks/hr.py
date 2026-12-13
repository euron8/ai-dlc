import json
R=json.load(open("pwrows.json"))
tot=0;n=0
for o,h,la in R:
    if "ai-dlc resume" in la.lower() or "/ai-dlc resume" in la:
        n+=1; tot+=o["gap"]; print(o["sprint"],o["cls"],o["iso"][5:16],o["step"],round(o["gap"]/60,1),"|",h[:50].replace("\n"," "))
print("n",n,"hours",round(tot/3600,2))
print("control: records total",len(R),"with 'merge' in human text",sum(1 for o,h,la in R if 'merge' in h.lower()))
