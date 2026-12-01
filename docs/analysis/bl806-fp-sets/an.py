import json,re,sys,datetime as dt
d=json.load(open(sys.argv[1]))
L=d['lines']
def ts(s,fmt): return dt.datetime.strptime(s,fmt).replace(tzinfo=dt.timezone.utc).timestamp()
DATE=re.compile(r'(\d{4}-\d{2}-\d{2})')
BARE=re.compile(r'(?<![0-9T:~])(\d\d):(\d\d)(?::(\d\d))?Z')
# class 2: dated tilde
TD=re.compile(r'~\s*(\d{4}-\d{2}-\d{2})T(\d\d):(\d\d)(?::(\d\d))?Z')
def fires1(t,ct):
    res=[]
    for m in BARE.finditer(t):
        hh,mm=int(m.group(1)),int(m.group(2))
        if hh>23 or mm>59: continue
        pre=t[:m.start()]
        dm=DATE.findall(pre)
        day=dm[-1] if dm else dt.datetime.fromtimestamp(ct,dt.timezone.utc).strftime('%Y-%m-%d')
        try: base=ts(day,'%Y-%m-%d')
        except: continue
        v=base+hh*3600+mm*60+int(m.group(3) or 0)
        if v-ct>600:
            # previous-day rollover: if dated from commit date and >12h ahead, roll back a day
            if not dm and v-ct>43200: v-=86400
            if v-ct>600: res.append((m.start(),m.group(0),v-ct))
    return res
def fires2(t,ct):
    res=[]
    for m in TD.finditer(t):
        v=ts(m.group(1)+'T'+m.group(2)+':'+m.group(3),'%Y-%m-%dT%H:%M')
        if v-ct>600: res.append((m.start(),m.group(0),v-ct))
    return res
if __name__=='__main__':
    # controls
    assert fires1('x 23:59Z',86400*100+43300), 'ctl'
    c1=[(t,h,ct,f) for t,h,ct in L for f in [fires1(t,ct)] if f]
    c2=[(t,h,ct,f) for t,h,ct in L for f in [fires2(t,ct)] if f]
    nb=sum(1 for t,h,ct in L if BARE.search(t)); nt=sum(1 for t,h,ct in L if TD.search(t))
    print('lines',len(L),'with bare',nb,'with ~dated',nt)
    print('class1 fire lines',len(c1),'class2 fire lines',len(c2))
    json.dump([[t,h,ct,f] for t,h,ct,f in c1],open(sys.argv[2],'w'))
    json.dump([[t,h,ct,f] for t,h,ct,f in c2],open(sys.argv[3],'w'))
