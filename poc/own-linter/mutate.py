import random,os,re,glob,sys,ast,json
random.seed(7)
def files(rs,ext):
    out=[]
    for r in rs:
        for d,ds,fs in os.walk(f"/tmp/repos/{r}"):
            ds[:]=[x for x in ds if x!=".git"]
            out+= [os.path.join(d,f) for f in fs if f.endswith(ext)]
    return sorted(out)
for name,rs,ext,pat in [("mscala",["gitbucket","cromwell","otoroshi","lila"],".scala",r"[(){}\[\]=,:]|=>|\bcase\b|\bdef\b|\bval\b"),("mpy",["django"],".py",r"[(){}\[\]=,:]|\bin\b|\bdef\b|\bif\b|\n +")]:
    os.makedirs(f"/tmp/repos/{name}",exist_ok=True)
    log={}
    i=0
    for f in random.sample(files(rs,ext),1100):
        s=open(f,encoding="utf8",errors="replace").read()
        if ext==".py":
            try: ast.parse(s)
            except Exception: continue
        m=list(re.finditer(pat,s))
        if len(s)<300 or not m or i==500: continue
        x=random.choice(m)
        t=s[:x.start()]+("\n   " if x[0].startswith("\n") else "")+s[x.end():]
        n=f"{i}{ext}"; open(f"/tmp/repos/{name}/{n}","w").write(t); i+=1
        log[n]=[f[11:],s[:x.start()].count("\n")+1,x[0]]
    json.dump(log,open(f"/tmp/poc/{name}.log","w")); print(name,i)
