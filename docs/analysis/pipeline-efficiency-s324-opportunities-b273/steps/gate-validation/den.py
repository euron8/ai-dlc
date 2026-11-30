import re,datetime
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-gate-validation.nYCs5I/gcalls324.out'
L=[l.rstrip('\n') for l in open(D)]
def t(s):
    h,m,sec=s[:8].split(':'); return int(h)*3600+int(m)*60+int(sec)
rows=[]
for l in L:
    if l.startswith('####') or not re.match(r'\d\d:\d\d:\d\d',l): rows.append(None); continue
    rows.append((t(l),l))
tot=0;n=0
for i,r in enumerate(rows):
    if r and 'advisor-gate: DENIED' in r[1] and ('gate-run' in r[1] or 'gate-checkpoint' in r[1]):
        # next gate-run/gate-checkpoint line not ERR
        for j in range(i+1,len(rows)):
            if rows[j] is None: break
            if ('gate-run.sh' in rows[j][1] or 'gate-checkpoint' in rows[j][1]) and ' ERR ' not in rows[j][1][:14]:
                d=(rows[j][0]-r[0])%86400; print(r[1][:8],'->',rows[j][1][:8],d,'s'); tot+=d; n+=1; break
print(n,'denials, total',tot,'s =',round(tot/60,1),'min deny->retry')
