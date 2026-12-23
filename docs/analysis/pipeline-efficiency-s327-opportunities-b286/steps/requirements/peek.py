import json,collections
for f in ['segs','spawns','units','classes','tools']:
    L=open(f'out/{f}.jsonl').readlines()
    print(f,len(L),L[0][:900])
import csv
r=list(csv.reader(open('out/steps.csv')))
print(r[0])
for x in r[1:]:
    if x[0] in('325','327','s325','s327'): print(x)
