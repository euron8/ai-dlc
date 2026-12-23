import re, sys
t=open('/private/tmp/claude-501/s/993211726063/scratchpad/stories-ts.AM2Pmz/esc.md').read()
parts=re.split(r'(?m)^(?=## )',t)
for p in parts:
    h=p.split('\n')[0]
    if 'S327' not in h: continue
    if not re.search(r'stor|STOR|XDIR|P[2-7]-|CEILING|SERIAL|p[2-7] ',h): continue
    st=re.search(r'(?im)^\**status\**:?\**\s*(.*)$',p)
    times=sorted(set(re.findall(r'2026-12-(?:1[5-9]|2[0-3])T\d\d:\d\d',p)))
    print('##',h[3:120])
    print('  status:',st.group(1)[:80] if st else '-','| times:',times[:6], '| Recommended:',len(re.findall('Recommended',p)),'| rev:',re.findall(r'(?i)reversib\w+',p)[:2])
