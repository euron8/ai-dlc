import sys,datetime,collections
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-gates.Mkf44a/old/'
sp=sys.argv[1]
rows=[l.rstrip('\n').split('\t') for l in open(D+'plans.tsv')]
rows=[r for r in rows if r[0]==sp]
rows.sort(key=lambda r:(r[1],int(r[5])))
for r in rows:
    print(r[1],'g'+r[2],'p'+r[3],r[4][:9],datetime.datetime.utcfromtimestamp(int(r[5])).strftime('%m-%d %H:%M'),r[6])
print('--reviews')
for l in open(D+'reviews.tsv'):
    r=l.rstrip('\n').split('\t')
    if r[0]==sp: print(r[1],r[2],'p'+r[3],r[4][:9],r[5],r[6],r[7])
