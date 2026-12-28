"""New in Python 3.15."""

lazy import json
lazy import os.path as path, sys
lazy from typing import (
    Any,  # why
    Iterable,
)
from functools import lazy
from os import sep

lazy = lazy or sep


def flat(lists: Iterable[list[Any]], maps):
    all = [*x for x in lists if x]
    unique = {*x for x in lists for y in x if y or x}
    joined = {**m for m in maps}
    lazily = (*x for x in lists)
    print(*x for x in lists)
    return [*all, *unique], {**joined, "a": 1}, lazily
