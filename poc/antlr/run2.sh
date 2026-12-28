cd /tmp/antlr/j; unset JAVA_TOOL_OPTIONS _JAVA_OPTIONS
r(){ java -Xmx4g -cp $1:.:../antlr-4.13.2.jar H $2 $3 $4 ../$5.list 10 80 $6 $7 2>&1 | grep -v Picked; }
r cs CSharpLexer CSharpParser compilation_unit csharp antlr-cs
r scala3 Scala3Lexer Scala3Parser compilationUnit scala2 antlr-scala3-migration --3.0-migration
r scala3 Scala3Lexer Scala3Parser compilationUnit scala3 antlr-scala3-migration --3.0-migration
