"""Counts as pejla does, but with Python's own parser. Only used to compare with, in compare_test.go.

It reads names of files from stdin, and writes one line of JSON for each: its functions, or null if Python can't read it.
"""

import ast
import bisect
import functools
import io
import json
import multiprocessing
import re
import sys
import tokenize
import warnings

FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef)
DEFINITIONS = (*FUNCTIONS, ast.ClassDef)
LOOPS_AND_IFS = (ast.If, ast.While, ast.For, ast.AsyncFor)
LEVELS = (*LOOPS_AND_IFS, ast.Try, ast.TryStar, ast.Match)
COMPREHENSIONS = (ast.ListComp, ast.SetComp, ast.DictComp, ast.GeneratorExp)
OWN_EXPRESSION = (*COMPREHENSIONS, ast.Lambda, ast.IfExp)
NOT_CODE = {tokenize.NL, tokenize.NEWLINE, tokenize.COMMENT, tokenize.INDENT, tokenize.DEDENT, tokenize.ENDMARKER, tokenize.ENCODING}
STRING_STARTS = {tokenize.FSTRING_START, getattr(tokenize, "TSTRING_START", None)}
STRING_ENDS = {tokenize.FSTRING_END, getattr(tokenize, "TSTRING_END", None)}


@functools.cache
def children(node):
    """Those inside a node in the order they are written, but no decorators."""
    found = []
    for child in ast.iter_child_nodes(node):
        if child in getattr(node, "decorator_list", []):
            continue
        found += [child] if hasattr(child, "lineno") else children(child)
    return sorted(found, key=lambda n: (n.lineno, n.col_offset))


def own(node):
    return [c for c in children(node) if not isinstance(c, FUNCTIONS)]


def matches_all(pattern):
    if isinstance(pattern, ast.MatchAs):
        return pattern.pattern is None or matches_all(pattern.pattern)
    return isinstance(pattern, ast.MatchOr) and matches_all(pattern.patterns[-1])


def branches(node):
    total = sum(branches(c) for c in own(node))
    if isinstance(node, (*LOOPS_AND_IFS, ast.ExceptHandler, ast.IfExp)):
        total += 1
    elif isinstance(node, ast.BoolOp):
        total += len(node.values) - 1
    elif isinstance(node, COMPREHENSIONS):
        total += sum(len(g.ifs) for g in node.generators)
    elif isinstance(node, ast.Match):
        total += sum(c.guard is not None or not matches_all(c.pattern) for c in node.cases)
    return total


def logic(node):
    words, longest, line = 0, 0, 0
    for c in own(node):
        inside, most, at = logic(c)
        if not isinstance(c, OWN_EXPRESSION):
            words += inside
        if most > longest:
            longest, line = most, at
    if isinstance(node, ast.BoolOp):
        words += len(node.values) - 1
        if words >= longest:
            longest, line = words, node.lineno
    return words, longest, line


class File:
    def __init__(self, code):
        self.tree = ast.parse(code)
        self.lines = code.replace("\r\n", "\n").split("\n")
        self.functions = []
        self.read_tokens(code)

    def read_tokens(self, code):
        self.comments, self.code = set(), []  # where the tokens are
        strings = []
        for t in tokenize.generate_tokens(io.StringIO(code).readline):
            if t.type == tokenize.COMMENT:
                self.comments.add(t.start[0])
            elif t.type in STRING_STARTS:
                strings.append(t.start)
            elif t.type in STRING_ENDS:
                self.code.append((strings.pop(), t.end[0]))
            elif t.type not in NOT_CODE:
                self.code.append((t.start, t.end[0]))
        self.code.sort()
        self.code_lines = {line for start, last in self.code for line in range(start[0], last + 1)}

    def place(self, line, column):
        """Python's columns are bytes, and those of tokens are characters."""
        if self.lines[line - 1].isascii():
            return line, column
        return line, len(self.lines[line - 1].encode()[:column].decode())

    def between(self, *place):
        """On one line, and without comments. A # in a string is not seen as such, but then the test fails."""
        first, start = self.place(*place[:2])
        last, end = self.place(*place[2:])
        lines = self.lines[first - 1 : last]
        lines[-1] = lines[-1][:end]
        lines[0] = lines[0][start:]
        code = "\n".join(lines)
        return " ".join(re.sub("#.*", "", code).split())

    def type_text(self, annotation):
        """Without the values in Literal and Annotated, also when the type is in quotes."""
        cuts = []  # where from and to, and what to have there
        for n in ast.walk(annotation):
            name = isinstance(n, ast.Subscript) and ast.unparse(n.value).split(".")[-1]
            if name == "Literal":
                cuts.append((n.value.end_lineno, n.value.end_col_offset, n.end_lineno, n.end_col_offset, ""))
            elif name == "Annotated" and isinstance(n.slice, ast.Tuple):
                first = n.slice.elts[0]
                cuts.append((first.end_lineno, first.end_col_offset, n.end_lineno, n.end_col_offset - 1, ""))
            elif isinstance(n, ast.Constant) and isinstance(n.value, str) and re.search("Literal|Annotated", n.value):
                inside = File(n.value)
                text = self.between(n.lineno, n.col_offset, n.end_lineno, n.end_col_offset)
                quote = re.match("\"\"\"|'''|.", text)[0]
                text = quote + inside.type_text(inside.tree.body[0].value) + quote
                cuts.append((n.lineno, n.col_offset, n.end_lineno, n.end_col_offset, text))
        line, column, text = annotation.lineno, annotation.col_offset, ""
        for cut in sorted(cuts):
            if cut[:2] >= (line, column):
                text += self.between(line, column, *cut[:2]) + cut[4]
                line, column = cut[2:4]
        return text + self.between(line, column, annotation.end_lineno, annotation.end_col_offset)

    def nesting(self, node, depth=0):
        deepest = (depth, node.lineno) if isinstance(node, LEVELS) else (0, 0)
        for c in own(node):
            line, column = self.place(c.lineno, c.col_offset)
            is_elif = isinstance(node, ast.If) and isinstance(c, ast.If) and self.lines[line - 1].startswith("elif", column)
            inside = self.nesting(c, depth + (isinstance(c, LEVELS) and not is_elif))
            if inside[0] > deepest[0]:
                deepest = inside
        return deepest

    def length(self, function):
        first, last = function.body[0], function.body[-1]
        start = min([first, *getattr(first, "decorator_list", [])], key=lambda n: n.lineno)
        begin, end = self.place(start.lineno, start.col_offset), self.place(last.end_lineno, last.end_col_offset)
        texts = [n.body[0] for n in ast.walk(function) if isinstance(n, DEFINITIONS) and ast.get_docstring(n, clean=False) is not None]
        texts = [(self.place(t.lineno, t.col_offset), self.place(t.end_lineno, t.end_col_offset)) for t in texts]
        lines = set()
        inside = slice(bisect.bisect_left(self.code, (begin, 0)), bisect.bisect_left(self.code, (end, 0)))
        for at, until in self.code[inside]:
            if not any(s <= at < e for s, e in texts):
                lines.update(range(at[0], until + 1))
        return len(lines)

    def doc_line(self, function):
        line = min([function.lineno, *(d.lineno for d in function.decorator_list)])
        while line - 1 in self.comments and line - 1 not in self.code_lines:
            line -= 1
        return line

    def measure(self, function, name, in_class):
        a = function.args
        decorators = {ast.unparse(d).split(".")[-1] for d in function.decorator_list}
        positional = [*a.posonlyargs, *a.args]
        if in_class and "staticmethod" not in decorators:
            positional = positional[1:]
        parameters = [*positional, *filter(None, [a.vararg]), *a.kwonlyargs, *filter(None, [a.kwarg])]
        nesting, deepest = self.nesting(function)
        _, conditional, longest = logic(function)
        values = {"complexity": 1 + branches(function), "nesting": nesting, "length": self.length(function), "conditional": conditional}
        if not decorators & {"override", "overload"}:
            values["arguments"] = len(parameters)
        line = self.lines[function.lineno - 1]
        return {
            "name": name,
            "parameters": [self.type_text(p.annotation) if p.annotation else "" for p in parameters],
            "doc_line": self.doc_line(function),
            "first_line": function.lineno,
            "column": 1 + len(line[: self.place(function.lineno, function.col_offset)[1]].encode("utf-16-le")) // 2,
            "last_line": function.end_lineno,
            "values": values,
            "lines": {k: v for k, v in {"nesting": deepest, "conditional": longest}.items() if v},
        }

    def visit(self, node, around="", in_class=False):
        for child in ast.iter_child_nodes(node):
            if isinstance(child, FUNCTIONS):
                self.functions.append(self.measure(child, around + child.name, in_class))
            if isinstance(child, DEFINITIONS):
                self.visit(child, around + child.name + ".", isinstance(child, ast.ClassDef))
            else:
                self.visit(child, around, in_class)
        return self.functions


def read(name):
    warnings.simplefilter("ignore")
    sys.setrecursionlimit(20000)
    children.cache_clear()
    try:
        with open(name, encoding="utf-8-sig", newline="") as f:
            file = File(f.read())
        return file.visit(file.tree)
    except (SyntaxError, ValueError):
        return None


if __name__ == "__main__":
    with multiprocessing.Pool() as pool:
        for functions in pool.imap(read, sys.stdin.read().splitlines(), chunksize=50):
            print(json.dumps(functions))
