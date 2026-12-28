import json,re
A={}
for l in open('/tmp/cks/out.txt'):
    m=re.match(r'\[ERROR\] /tmp/repos/guavaj/(.*?):(\d+):(?:(\d+):)? Cyclomatic Complexity is (\d+)',l)
    if m: A[(m[1],int(m[2]),int(m[3] or 1))]=int(m[4])
print(len(A))
for t in ('ts','antlr'):
    o=json.load(open('/tmp/poc/out/j.'+t)); bad={x['File'] for x in o if x.get('Error')}
    O={(x['File'],f['First'],f['Column']):f['Complexity'] for x in o for f in x['Functions'] or []}
    d=[(k,v,O.get(k)) for k,v in A.items() if k[0] not in bad and O.get(k)!=v]
    print(t,len(O),'compared',sum(k[0] not in bad for k in A),'unread',len(bad),sorted(bad)[:4],'diff',len(d),d[:8],'extra',[k for k in O if k not in A][:4])
