cd /tmp/antlr/j; unset JAVA_TOOL_OPTIONS _JAVA_OPTIONS
r(){ java -Xmx5g -cp $1:.:../antlr-4.13.2.jar H $2 $3 $4 ../$5.list 10 90 $6 2>&1 | grep -v Picked; }
r go GoLexer GoParser sourceFile go antlr-go
r scala3 Scala3Lexer Scala3Parser compilationUnit scala3 antlr-scala3
r scala2 ScalaLexer ScalaParser compilationUnit scala2 antlr-scala2
r scala3 Scala3Lexer Scala3Parser compilationUnit scala2 antlr-scala3-on-2
r py PythonLexer PythonParser file_input py antlr-py
r ts TypeScriptLexer TypeScriptParser program ts antlr-ts
r java JavaLexer JavaParser compilationunit java antlr-java
r java27 Java27Lexer Java27Parser start_ java antlr-java27
r kotlin KotlinLexer KotlinParser kotlinFile kotlin antlr-kotlin
r rust RustLexer RustParser crate rust antlr-rust
