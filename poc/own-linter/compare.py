import json,sys,collections
M=["complexity","nesting","arguments","length","conditional"]
tot=collections.Counter()
ex=collections.defaultdict(list)
for r in sys.argv[1:]:
    base=json.load(open(f"/tmp/base/{r}.json")); ours=json.load(open(f"/tmp/poc/out/{r}.json"))
    err={x["File"]:x["Error"] for x in ours if x.get("Error")}
    ext="scala" if any(x["File"].endswith("scala") for x in ours) else "go"
    A={(f["file"],f["first_line"],f["column"]):f for f in base["functions"] if f["file"].endswith(ext)}
    O={(x["File"],f["First"],f["Column"]):f for x in ours for f in (x["Functions"] or [])}
    bb=[s["file"] for s in base["skipped"] if s["reason"]=="broken"]
    skipped={s["file"] for s in base["skipped"]}
    c=collections.Counter()
    c["functions"]=len(A); c["in_unread"]=sum(k[0] in err for k in A)
    for k,a in A.items():
        if k[0] in err: continue
        if k not in O: c["missing"]+=1; ex["missing"].append((r,k,a["name"])); continue
        o=O[k]; c["both"]+=1
        if a["last_line"]!=o["Last"]: c["last"]+=1; ex["last"].append((r,k,a["last_line"],o["Last"]))
        for m in M:
            v=a["values"].get(m); w=o[m.capitalize()]
            if v is None: continue
            c["n_"+m]+=1
            if v!=w: c["d_"+m]+=1; ex[m].append((r,k,a["name"],v,w))
    for k,o in O.items():
        if k not in A and k[0] not in skipped: c["extra"]+=1; ex["extra"].append((r,k,o["Name"]))
    print(r,"files",len(ours),"unread",len(err),"base-broken",len(bb),dict(c))
    for f,e in list(err.items())[:40]: ex["err"].append((r,f,e))
    tot.update(c)
print("TOTAL",dict(tot))
for m,l in ex.items(): 
    print("==",m,len(l)); [print("  ",*x) for x in l[::max(1,len(l)//14)][:14]]
