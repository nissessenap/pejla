# Proof of concept: ANTLR (2026-12-28)

Throwaway code, never for `main`. The same counting rules as in `../own-linter`, on ANTLR's public grammars for Python 3.15 and Java.
Pure Go, no C compiler. The generated parsers are not here. To make them, take `python/python3_15`, `golang` and `java/java`
from [grammars-v4](https://github.com/antlr/grammars-v4) `a58b4877`, run ANTLR 4.13.1 with `-Dlanguage=Go`, and put them in `pypar`, `gopar` and `javapar`.

`H.java` reads a list of files with any of the grammars, with ANTLR's Java version.
