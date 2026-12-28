"""New in Python 3.15 too, but ruff 0.17.8 can't read it."""


def signs(x):
    match x:
        case +1 | +2.5: return +1
        case A(_=1, b=+1): pass
        case A(_=-1): pass
        case [+1, a] if a or x: return x
