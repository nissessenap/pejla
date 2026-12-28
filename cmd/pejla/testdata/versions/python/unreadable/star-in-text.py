# Valid in Python 3.12, but not in 3.11.
def f(a): return f"{a["b", *(c)]}"
