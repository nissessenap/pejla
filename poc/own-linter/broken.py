import json,ast,collections
def show(n,orac,ours,log):
    c=collections.Counter((k in orac,k in ours) for k in log)
    print(n,{"both reject":c[1,1],"only reference rejects":c[1,0],"only tree-sitter rejects":c[0,1],"both accept":c[0,0]})
    for a,b in ((1,0),(0,1)):
        l=[k for k in log if (k in orac,k in ours)==(bool(a),bool(b))]
        print(" ref,ts",a,b,[(k,*log[k]) for k in l[:9]])
        if a: print("  tokens",collections.Counter(log[k][2].strip() for k in l))
L=json.load(open("/tmp/poc/mscala.log")); o={x["File"] for x in json.load(open("/tmp/poc/out/mscala.json")) if x.get("Error")}
b=json.load(open("/tmp/base/mscala.json"));show("scala",{s["file"] for s in b["skipped"] if s["reason"]=="broken"},o,L)
L=json.load(open("/tmp/poc/mpy.log")); o={x["File"] for x in json.load(open("/tmp/poc/out/mpy.json")) if x.get("Error")}
bad=set()
for k in L:
    try: ast.parse(open(f"/tmp/repos/mpy/{k}").read())
    except Exception: bad.add(k)
show("py",bad,o,L)
