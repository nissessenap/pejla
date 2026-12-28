package pejla

import java.nio.file.{Files, Path, Paths}
import java.util.Optional
import scala.collection.mutable.ListBuffer
import scala.jdk.CollectionConverters._
import scalafix.interfaces.{Scalafix, ScalafixDiagnostic, ScalafixError, ScalafixMainCallback}

/** Runs the real Scalafix, as `scalafix:off` is handled there and not in the rule. */
class PejlaTest extends munit.FunSuite {
  private val scalafix = Scalafix.classloadInstance(getClass.getClassLoader)

  private case class Result(errors: Set[ScalafixError], found: List[ScalafixDiagnostic]) {
    def ids: List[String] = found.map(d => d.lintID.get.categoryID).sorted
    def messages: List[String] = found.map(_.message).sorted
  }

  private def run(code: String, config: String = "", scalaVersion: String = "2.13.18", rule: String = "Pejla"): Result = {
    val dir: Path = Files.createTempDirectory(Path.of("target").toAbsolutePath, "pejla")
    val source = Files.writeString(dir.resolve("A.scala"), code)
    val conf = Files.writeString(dir.resolve("scalafix.conf"), config)
    val found = ListBuffer.empty[ScalafixDiagnostic]
    val callback: ScalafixMainCallback = (d: ScalafixDiagnostic) => { found += d; () }
    val errors = scalafix
      .newArguments()
      .withRules(List(rule).asJava)
      .withConfig(Optional.of(conf))
      .withWorkingDirectory(dir)
      .withPaths(List(source).asJava)
      .withScalaVersion(scalaVersion)
      .withMainCallback(callback)
      .run()
    Result(errors.toSet, found.toList)
  }

  private val everything = "Pejla { complexity = 0, nesting = 0, arguments = 0, length = 0, conditional = 0 }"

  /** The values of each function, by its name. */
  private def values(code: String, scalaVersion: String = "2.13.18"): Map[String, Map[String, Int]] = {
    val Message = raw"(\w+) (\d+), limit 0, lines \d+-\d+(?:, \w+ at line \d+)?: (.*)\(.*".r
    run(code, everything, scalaVersion).messages
      .collect { case Message(metric, value, name) => (name, metric -> value.toInt) }
      .groupMap(_._1)(_._2)
      .map { case (name, metrics) => name -> metrics.toMap }
  }

  private def check(metric: String, expected: Int, body: String)(implicit loc: munit.Location): Unit =
    assertEquals(values(s"object A {\n$body\n}")("A.f")(metric), expected, body)

  private val tooMany = "def f(a: Int, b: Int, c: Int, d: Int, e: Int): Int = a"

  test("complexity") {
    check("complexity", 1, "def f = 1")
    check("complexity", 4, "def f = if (a && b || c) 1 else 2")
    check("complexity", 3, "def f = if (a.&&(b)) 1 else 2")
    check("complexity", 3, "def f = { while (a) b; do b while (a) }")
    check("complexity", 3, "def f = for (x <- xs if x > 1) println(x)")
    check("complexity", 1, "def f = for (x <- xs) yield x")
    check("complexity", 2, "def f = x match { case 1 => 1; case _ => 2 }")
    check("complexity", 2, "def f = x match { case 1 => 1; case y => y }")
    check("complexity", 3, "def f = x match { case 1 if y => 1; case y if y > 2 => 2; case _ => 3 }")
    check("complexity", 1, "def f = x match { case y @ _ => y }")
    check("complexity", 2, "def f = x match { case a && b => 1; case _ => 2 }")
    assertEquals(values("object A { def &&(a: Int) = a }")("A.&&")("complexity"), 1)
    check("complexity", 2, "def f = try a catch { case e: Exception => b }")
  }

  test("nesting") {
    check("nesting", 0, "def f = 1")
    check("nesting", 1, "def f = if (a) 1 else if (b) 2 else 3")
    check("nesting", 1, "def f = if (a) 1 else if (if (b) c else d) 2 else 3")
    check("nesting", 2, "def f = if (a) 1 else { if (b) 2 else 3 }")
    check("nesting", 1, "def f = if (x match { case 1 => true; case _ => false }) 1 else 2")
    check("nesting", 3, "def f = for (x <- xs) try { x match { case 1 => 1 } } finally b")
    check("nesting", 1, "def f = for (x <- xs) yield if (x) 1 else 2")
    check("nesting", 1, "def f = xs.map { x => if (x) 1 else 2 }")
    check("nesting", 1, "def f = xs.map { case (a, b) => if (a) 1 else 2 }")
    check("nesting", 2, "def f = xs.map { case 1 => if (a) 1 else 2; case _ => 3 }")
  }

  test("arguments") {
    check("arguments", 3, "def f(a: Int, b: Int)(c: Int)(implicit d: Int) = a")
    check("arguments", 1, "def f(a: Int): Int")
    assertEquals(values("class A { override def f(a: Int) = a }")("A.f").get("arguments"), None)
    assertEquals(values("class A(a: Int) { def this(a: Int, b: Int) = this(a) }")("A.this")("arguments"), 2)
  }

  test("conditional") {
    check("conditional", 0, "def f = if (a) 1 else 2")
    check("conditional", 0, "@a(b && c) def f = 1")
    check("conditional", 1, "def f = { val x = a && b; c || d }")
    check("conditional", 3, "def f = if (a && !(b || c) && d) 1 else 2")
    check("conditional", 2, "def f = a.&&(b).||(c)")
    check("conditional", 1, "def f = a && xs.exists(x => x || b)")
    check("conditional", 1, "def f = a && xs.exists(_ || b)")
    check("conditional", 2, "def f = a && xs.exists { x => x || b || c }")
    check("conditional", 1, "def f = g(a && b, a || b)")
    check("conditional", 2, "def f = a && g(b || c)")
    check("conditional", 1, "def f = a && (if (b || c) d else e)")
    check("conditional", 2, "def f = x match { case y if a && b && c => 1 }")
    check("conditional", 0, "def f = { def g = a && b; g }")
    val found = run("object A {\n  def f =\n    if (a && b || c) 1 else 2\n}")
    assertEquals(found.messages, List("conditional 2, limit 2, lines 2-3, longest at line 3: A.f()"))
  }

  test("length has only lines with code in the body") {
    check("length", 1, "def f = a")
    check("length", 1, "def f(\n  a: Int,\n  b: Int\n): Int =\n  a")
    check("length", 1, "def f(\n  a: Int\n) = {\n  a\n}")
    check("length", 2, "def f = {\n  { a }\n  b }")
    check("length", 3, "def f = xs.map { x =>\n  x\n}")
    check("length", 1, "def f: Int => Int = {\n  case a => a\n}")
    check("length", 4, "def f = {\n  a\n}.g {\n  b }")
    check("length", 0, "def f = {\n}")
    assertEquals(values("object A:\n  def f =\n    {\n      a\n    }.g\n    b\n", "3.3.6")("A.f")("length"), 4)
    assertEquals(values("object A:\n  def f = {\n    { a }\n    b\n  }\n", "3.3.6")("A.f")("length"), 2)
    check("length", 0, "def f: Int")
    assertEquals(values("class A(a: Int) {\n def this(\n) = {\n  this(1)\n  b\n }\n}")("A.this")("length"), 2)
    check("length", 2, "def f = {\n  // no\n\n  a /* yes */\n  /* no\n   no */\n  b\n}")
    check("length", 3, "def f = \"\"\"a\n\nb\"\"\"")
  }

  test("a function inside another counts on its own") {
    val found = values("object A { def f = { def g(a: Int) = if (a > 1) 1 else 2; g(1) } }")
    assertEquals(found("A.f")("complexity"), 1)
    assertEquals(found("A.f")("nesting"), 0)
    assertEquals(found("A.f.g")("complexity"), 2)
  }

  test("Scala 3") {
    val code = "object A:\n  def f(a: Int)(using b: Int): Int =\n    if a > 1 then\n      1\n    else 2\n"
    assertEquals(values(code, "3.3.6")("A.f"), Map("complexity" -> 2, "nesting" -> 1, "arguments" -> 1, "length" -> 3, "conditional" -> 0))
    assertEquals(values("object A:\n  def f = a.match\n    case 1 => 2\n", "3.3.6")("A.f")("nesting"), 1)
  }

  test("names in Scala 3, and types with comments") {
    def names(code: String) = values(s"object A {\n$code\n}", "3.3.6").keySet
    assertEquals(names("given x: Ord[Int] with { def f(a: Int) = a }\ngiven Ord[Long] with { def f(a: Int) = a }"), Set("A.x.f", "A.Ord[Long].f"))
    assertEquals(names("given Ord[Int] = new Ord[Int] { def f = 1 }"), Set("A.Ord[Int].f"))
    val found = run("object A {\nextension (a: Int) def z(b: String) = 1\nextension (a: Long) { def z = 1; def y = 2 }\n}", "Pejla.length = 1", "3.3.6").messages
    assertEquals(found.map(_.split(": ").last).sorted, List("A.y(Long)", "A.z(Int, String)", "A.z(Long)"))
    val commented = run("object A { def f(a: Map[Int, // why\n String]) = a }", "Pejla.length = 1").messages
    assert(commented.head.endsWith("A.f(Map[Int, String])"), commented)
  }

  test("what Scalafix prints: value, limit, lines, function and position") {
    val code = "object A {\n\n  def f(a: Int, b: => List[Int]) =\n    if (a > 1)\n      1\n}\n"
    val found = run(code, "Pejla.nesting = 1").found
    assertEquals(found.map(_.message), List("nesting 1, limit 1, lines 3-5, deepest at line 4: A.f(Int, => List[Int])"))
    assertEquals(found.head.lintID.get.ruleName, "Pejla")
    // Scalafix counts these from 0.
    assertEquals((found.head.position.get.startLine, found.head.position.get.startColumn), (2, 2))
  }

  test("the deepest line of a match is where the word is") {
    val found = run("object A {\n  def f = a\n    .b match { case 1 => 1 }\n}", "Pejla.nesting = 1").messages
    assert(found.head.contains("deepest at line 3"), found)
    val below = run("object A {\n  def f = a\n    match { case 1 => 1 }\n}", "Pejla.nesting = 1", "3.3.6").messages
    assert(below.head.contains("deepest at line 3"), below)
  }

  test("a limit in the config") {
    assertEquals(run(s"object A { $tooMany }").ids, List("arguments"))
    assertEquals(run(s"object A { $tooMany }", "Pejla.arguments = 6"), Result(Set.empty, Nil))
  }

  test("the default limits: just below is healthy, and at the limit is a problem") {
    def ifs(n: Int) = s"def f = { ${"if (a) b; " * n}}"
    def nested(n: Int) = s"def f = ${"if (a) { " * n}${"} " * n}"
    def and(n: Int) = s"def f = a${" && a" * n}"
    def lines(n: Int) = s"def f = {\n${"a\n" * n}}"
    def arguments(n: Int) = s"def f(${List.tabulate(n)(i => s"a$i: Int").mkString(", ")}) = 1"
    for {
      (metric, limit, code) <- List[(String, Int, Int => String)](
        ("complexity", 9, n => ifs(n - 1)), ("nesting", 4, nested), ("arguments", 5, arguments), ("length", 70, lines), ("conditional", 2, and))
    } {
      assertEquals(run(s"object A {\n${code(limit - 1)}\n}"), Result(Set.empty, Nil), metric)
      val at = run(s"object A {\n${code(limit)}\n}")
      assertEquals(at.ids, List(metric))
      assert(at.messages.head.startsWith(s"$metric $limit, limit $limit, "), at.messages)
      assertEquals(at.errors, Set(ScalafixError.LinterError))
    }
  }

  // Each has the same problem in `g`, to see that only `f` is suppressed.
  private val other = tooMany.replace("f(", "g(")

  test("scalafix:off and scalafix:on") {
    for (rule <- List("", " Pejla", " Pejla.arguments")) {
      val code = s"object A {\n// scalafix:off$rule\n$tooMany\n// scalafix:on$rule\n$other\n}"
      val found = run(code)
      assertEquals(found.ids, List("arguments"), code)
      assert(found.messages.head.contains("A.g("), found.messages)
    }
  }

  test("scalafix:ok") {
    val found = run(s"object A {\n$tooMany // scalafix:ok Pejla.arguments\n$other\n}")
    assertEquals(found.ids, List("arguments"))
    assert(found.messages.head.contains("A.g("), found.messages)
  }

  test("scalafix:ok works on the first and last line of a function, and not inside it") {
    val f = tooMany.stripSuffix("a")
    val ok = "// scalafix:ok Pejla.arguments"
    def problems(function: String) = run(s"object A {\n$function\n}").ids.count(_ == "arguments")
    assertEquals(problems(s"$f { $ok\na\n}"), 0)
    assertEquals(problems(s"$f {\na\n} $ok"), 0)
    assertEquals(problems(s"$f {\na $ok\n}"), 1)
  }

  test("scalafix:ok on the first line in Scala 3") {
    val code = s"object A:\n  ${tooMany.stripSuffix("a")} // scalafix:ok Pejla.arguments\n    val b = a\n    b\n"
    assertEquals(run(code, scalaVersion = "3.3.6"), Result(Set.empty, Nil))
  }

  test("a function starts after its annotations") {
    val code = s"object A {\n@deprecated(\n  \"a\")\n// c\nprivate $tooMany // scalafix:ok Pejla.arguments\n}"
    assertEquals(run(code), Result(Set.empty, Nil))
    val found = run(code.replace("ok", "no"), "Pejla.length = 1").messages
    assert(found.exists(_.startsWith("length 1, limit 1, lines 5-5")), found)
    assertEquals(run(s"object A {\n@SuppressWarnings(Array(\"scalafix:Pejla\"))\n$tooMany\n}"), Result(Set.empty, Nil))
  }

  test("scalafix:off for one thing leaves the others") {
    val code = s"object A {\n// scalafix:off Pejla.arguments\n$tooMany\n}"
    assertEquals(run(code, "Pejla.length = 1").ids, List("length"))
  }

  test("a comment that accepts a copy is not unused") {
    val twice = "// scalafix:off Pejla.copy; one\nval a = 1\n// scalafix:on Pejla.copy\n// scalafix:off Pejla.copy; two\nval b = 1"
    for (comment <- List("// scalafix:off Pejla.copy", "// scalafix:off Pejla.copy; twins", "/* scalafix:off Pejla.copy; twins */", twice))
      assertEquals(run(s"object A {\n$comment\nval c = 1\n}"), Result(Set.empty, Nil), comment)
  }

  test("other comments that hide nothing are still unused") {
    val comments = List(
      "// scalafix:off Pejla.nesting; Pejla.copy", "// scalafix:off Pejla.nesting, Pejla.copy; deep", "// scalafix:ok Pejla.copy", "// scalafix:off Pejla.copy the reason")
    for (comment <- comments) {
      val found = run(s"object A {\n$comment\nval c = 1\n}")
      assertEquals(found.messages, List("Unused Scalafix suppression, this can be removed"), comment)
      assertEquals(found.errors, Set.empty[ScalafixError], comment)
    }
  }

  test("a comment that accepts a copy leaves the other problems") {
    assertEquals(run(s"object A {\n// scalafix:off Pejla.copy; twins\n$tooMany\n}").ids, List("arguments"))
  }

  /** The lines that a run adds to the list, without the folder. */
  private def listed(code: String, scalaVersion: String = "2.13.18"): List[String] = {
    val before = list().size
    run(code, scalaVersion = scalaVersion)
    list().drop(before).map(_.replaceFirst("\"file\":\"/[^\"]*/A.scala\"", "\"file\":\"A.scala\""))
  }

  test("the list has every function with its values, also what is suppressed") {
    val code = s"object A {\n$tooMany // scalafix:ok Pejla.arguments; why\n@deprecated override def g(a: Int) =\n    if (a > 1)\n      a > 2 && b\n}"
    val f = """{"name":"A.f","parameters":["Int","Int","Int","Int","Int"],"doc_line":2,"first_line":2,"column":1,"last_line":2,""" +
      """"values":{"complexity":1,"nesting":0,"length":1,"conditional":0,"arguments":5},"lines":{},"suppressed":[]}"""
    val g = """{"name":"A.g","parameters":["Int"],"doc_line":3,"first_line":3,"column":13,"last_line":5,""" +
      """"values":{"complexity":3,"nesting":1,"length":2,"conditional":1},"lines":{"nesting":4,"conditional":5},"suppressed":[]}"""
    val comment = s"""{"line":2,"column":${tooMany.length + 2},"text":" scalafix:ok Pejla.arguments; why"}"""
    assertEquals(listed(code), List(s"""{"file":"A.scala","functions":[$f,$g],"comments":[$comment]}"""))
  }

  test("a file without functions is in the list, and one that can't be parsed is not") {
    val empty = """{"file":"A.scala","functions":[],"comments":[]}"""
    assertEquals(listed("object A { val a = \"// scalafix:off\" }"), List(empty))
    assertEquals(listed(""), List(empty))
    assertEquals(listed("object A { def"), Nil)
  }

  test("a function in the list has the line where its comments and annotations start") {
    def docLine(before: String) = {
      val line = listed(s"object A {\n  val a = 1 // one\n${before}def f = 1\n}").head
      raw""""doc_line":(\d+)""".r.findFirstMatchIn(line).get.group(1).toInt
    }
    assertEquals(docLine(""), 3)
    assertEquals(docLine("/** Text.\n  *\n  */\n"), 3)
    assertEquals(docLine("// No.\n\n// Yes.\n/* Yes. */\n@a\n"), 5)
    assertEquals(docLine("\n@a\n@b\n"), 4)
  }

  test("a function in the list has what @SuppressWarnings on it or around it says") {
    val code = "@SuppressWarnings(Array(\"a\")) object A {\n@b(\"c\") @SuppressWarnings(Array(\"scalafix:Pejla\", \"d\")) def f = 1\ndef g = 1\n}"
    val line = listed(code).head
    assert(line.contains(""""suppressed":["scalafix:Pejla","d","a"]"""), line)
    assert(line.contains(""""suppressed":["a"]"""), line)
  }

  test("odd names and types in the list are valid JSON") {
    def f(function: String) = {
      val line = listed(s"object A { $function }", "3.3.6").head
      line.substring(line.indexOf("\"name\""), line.indexOf(",\"doc_line\""))
    }
    assertEquals(f("def `a(b, c)`(d: Int) = 1"), """"name":"A.a(b, c)","parameters":["Int"]""")
    assertEquals(f("def g(a: \"a, b\", c: (Int, String) => Int) = 1"), """"name":"A.g","parameters":["\"a, b\"","(Int, String) => Int"]""")
    val control = 1.toChar
    assertEquals(f(s"""def g(a: "\\n", b: "$control") = 1"""), """"name":"A.g","parameters":["\"\\n\"","\"""" + "\\u0001" + """\""]""")
  }

  // In build.sbt, as it can only be set from outside.
  private def list(): List[String] = {
    val file = Path.of(sys.env("PEJLA_LIST"))
    if (Files.exists(file)) Files.readAllLines(file).asScala.toList else Nil
  }

  test("a very long expression") {
    val sum = List.fill(5000)("a").mkString(" + ")
    assertEquals(values(s"object A { def f = $sum }")("A.f")("complexity"), 1)
  }

  test("Scalafix can load the rule from its source, as pejla will") {
    val source = Paths.get("src/main/scala/Pejla.scala").toUri.toString
    val code = s"object A {\n$tooMany // scalafix:ok Pejla.arguments\n$other\n}"
    val found = run(code, rule = source)
    assertEquals(found.errors, Set(ScalafixError.LinterError))
    assertEquals(found.messages, run(code).messages)
  }

  test("a file that can't be parsed, and a misspelled limit, are errors") {
    assertEquals(run("object A { def").errors, Set(ScalafixError.ParseError))
    assert(run("object A", "Pejla.complexty = 3").errors.nonEmpty)
  }
}
