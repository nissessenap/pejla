# Valid code that tree-sitter alone reads wrong or not at all, or that looks like it.
import lazy, os
from lazy import cached
from os.lazy import other


def signs(a):
    +a
    if a: +b
    c =+1; c = a|+1, {+1: +2}, [+x for x in a if x], +a if +b else +c
    return 1.+1E+5


def subjects(a, b, c):
    match [a]:
        case 1: return b
    match (a).b:
        case 1: return b
    match (a or b)[0](1) :
        case [1, *_] if a and b: return b
    match ():
        case (*_, 1): return b
    match (x for x in a if b):
        case {1: _, **d}: return b
    match (*a, b), c:
        case A(b=-1): return b
    match (
        a # why
    ):
        case b: return b
    match[a]: int
    match (a).b: int = 3
    match(a)


def stars(a):
    [*b, c] = a[*(a), *b, *[1]], a[lambda x, *, y: 1, *(a)], a[1:2, *-(b)]
    for [*b, c] in a: return [*a, *(b)], [*(a)]
    return [
  # further out
        a, # why
        # and more
    lambda *, x: a and b
            # further in
        ]


def broken_lines(a):
    b = 1 \

    c = 1 \
      + 2 \
  + 3
    if a: \
        return 1
    \
  return a \
      or b


def breaks_first(a, b):
    c = 1
\
    if a and b:
        if c: return 1
    \
\
  return 2


def tabs(a, b):
    	if a:
          return b
    	return a and b


def docstring():
    ("Text."
     "More.")
    return """


    """


def no_docstring():
    ("Text.",)
    return 0777.5 + 1e-07 + .0777 + 00 + 0777j


def long_types(
    a: Annotated[dict[str, # why
        int], Doc("a, b]")],
    b: Literal["a", "b]"] | None = None,
    c: t.Annotated[Literal[1], 2] = 1,
    *d: Annotated[Annotated[int, 1], 2],
    e: "Literal['a'] | A",
    f: list["t.Annotated[str, Field(pattern='^a')]"] = 1,
    g: "" = 1,
) -> Literal[1]: raise a.lazy from b


def texts(a):
    return f"{a:\"}" f'{a:\'>5}' f"{a:=^80} {a!r:=>5} {a:=} {(a:=5)} {a:=={f'{a or 1:=5}'}}" f"{a[1:2]:=,}" f"{a:=010}" f"{lambda_:{a or 1}}" rf"{a:\d}" f"{ {'a': 1}['a'] }"
