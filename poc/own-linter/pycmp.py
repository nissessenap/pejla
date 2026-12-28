import json,sys,re,collections
for r in sys.argv[1:]:
    d=json.load(open(f"/tmp/poc/{r}.ruff")); 
    A={};bad=set()
    for x in d:
        f=x["filename"].split(f"/repos/{r}/")[1]
        if x["code"]!="C901": bad.add(f); continue
        A[(f,x["location"]["row"],x["location"]["column"])]=int(re.search(r"\((\d+) >",x["message"])[1])
    o=json.load(open(f"/tmp/poc/out/{r}.json")); err={x["File"]:x["Error"] for x in o if x.get("Error")}
    O={(x["File"],f["First"],f["Column"]):f["Complexity"] for x in o for f in (x["Functions"] or [])}
    diff=[(k,A[k],O.get(k)) for k in A if k[0] not in err and A[k]!=O.get(k)]
    print(r,"ruff",len(A),"ours",len(O),"bad ruff",bad,"bad ours",err,"compared",sum(k[0] not in err for k in A),"diff",len(diff),diff[:12],"extra",[k for k in O if k not in A][:5])
