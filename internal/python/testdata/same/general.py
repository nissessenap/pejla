#!/usr/bin/env python3
# Syntax that is older than the versions that are maintained.
from __future__ import annotations

import os; import sys

limit = 1 if os and sys else \
    2


# About f.
@decorator(lambda a: a or b)
# in between

@other.one
def f(a, /, b: int = 1, *args, c: dict[str, int] | None = None, **kwargs) -> int:
    '''Text.

    More of it.'''
    # A comment
    if a and b or not c and (a or b):
        return 1
    elif b if a else c:

        x = """
        text

        """
    else:
        if a: return [y for y in a if y if b or c]
    while (z := next(a)) or f(a and b):
        for i, in z: break
        else: continue
    else:
        pass
    assert a, "b"
    def inner(self, *, d):
        "Text."
        nonlocal a; return lambda q=a or b: q and a and b
    class Local(Base, metaclass=Meta):
        r"""Text."""
        if a:
            def method(self): return self
            @staticmethod
            def static(self, a): "Text."
            @classmethod
            async def cls(cls, *a):
                async with a as b, c: await b
                async for x in a:
                    yield x
                return
        def __call__(*, a): ...
        def nothing(): ...
	# a comment with a tab
    try:
        pass
    except (A, B) as e: raise C from e
    except:
        return
    else: pass
    finally:
        with (open(a) as b, open(c)): del b[1:2, ...]
    return a \
        and b

  # further out
    # and in again


def match(match, case, type, _):
    match match, case:
        case 1 | 2, _: pass
        case {"a": [x, *_], **rest} if x and rest: pass
        case Point(x=0, y=-1.5+2j) | "a" "b" | None: pass
        case a.b: pass
        case (_): pass
    match x:
        case [a]: pass
        case _ if a: pass
        case (a | b) as c: pass
    match x:
        case a,: pass
    match x:
        case _ as c: pass
    match = type[case]; print(match, file=_)
    type = 1
    match[1] = case


class A:
    b = f"{f}" u"c"; c = rb'\''.d
    e = lambda self: 1

    def g(self,
          h, # why
          i,
          ):

        # first

        return {**h, 'a': i}, {*i}, {a: b for a, b in h if a}


if limit:
  def two():
    x = [
  1, # less
      2]
    return (yield), 0x_ff, 1_0.0e-5j, ...  ;
else:
	def tab():
		if a:
		        return 1
		return a if b and c else (d or e) if f or g and h else i


def å(ä: "ö😀"): return "😀"; 
def last(a=b or c, *_, d: list[
    int  # why
] = 1): return a<b>c, a if a else b, not a


def no_docstring(): f"a"


def further_out():
    if a:
        b = (c.
    d and
# why
e(
))
        return f"""{
c or d
}""" + (a
    )


def docstring():
    "a" 'b'
    b"c"
    return "d"
