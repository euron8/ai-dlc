p='/private/tmp/claude-501/s/993211726063/scratchpad/arch.HNFePr/'
for n,a,b in [('coe','12:00','13:17'),('arch','20:00','21:12')]:
    o=open(p+n+'.flt','w')
    for l in open(p+n+'.tsv'):
        r=l.rstrip('\n').split('\t')
        if a<=r[0][:5]<=b:
            if r[2]=='Read' or 'sleep' in r[4] or r[4].startswith('date'): continue
            o.write(f"{r[0][:8]} {r[1][:8]} {r[2][:5]} {'E ' if r[3]=='True' else ''}{r[4][:100]}"+(f" >> {r[5][:90]}" if r[3]=='True' else '')+'\n')
