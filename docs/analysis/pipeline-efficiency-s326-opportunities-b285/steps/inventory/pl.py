import re,sys
t=open('/Users/n8/git/ai-dlc-285-efficiency/docs/backlog.md').read().split('\n')
ids=sys.argv[1:]
cur=None
for i,l in enumerate(t,1):
    m=re.match(r'## (BL-\d+)',l)
    if m: cur=m.group(1)
    if cur in ids and re.match(r'\*\*(PARTIAL|LANDED)[^*]*\*\*',l):
        print(cur,i,l[:240])
