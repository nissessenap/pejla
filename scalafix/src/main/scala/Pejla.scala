package pejla

import java.nio.ByteBuffer
import java.nio.channels.FileChannel
import java.nio.file.{Path, Paths, StandardOpenOption}
import java.util.concurrent.FutureTask
import metaconfig.{ConfDecoder, ConfError, Configured}
import metaconfig.generic.{deriveDecoder, deriveSurface, Surface}
import scala.annotation.tailrec
import scala.meta._
import scala.meta.tokens.{Token, Tokens}
import scalafix.v1._

/** The first bad value of each, so 5 arguments is a problem. 0 reports every function. */
case class Limits(complexity: Int = 9, nesting: Int = 4, arguments: Int = 5, length: Int = 70, conditional: Int = 2)

object Limits {
  implicit val surface: Surface[Limits] = deriveSurface
  implicit val decoder: ConfDecoder[Limits] = deriveDecoder(Limits()).noTypos
}

/** For people. pejla only reads the position and the metric, to see what is not accepted. The rest it gets from the list. */
case class Problem(metric: String, value: Int, limit: Int, position: Position, where: String) extends Diagnostic {
  def message: String = s"$metric $value, limit $limit, $where"
  override def categoryID: String = metric
}

/** pejla looks for copies, and not this rule. This is on a comment that accepts one, which hides it, so that Scalafix doesn't call the comment unused. */
case class AcceptedCopy(position: Position) extends Diagnostic {
  def message: String = "a copy is accepted here"
  override def categoryID: String = "copy"
}

object AcceptedCopy {
  // As Scalafix reads it.
  private val Off = raw"\s?scalafix:off\s?(.*?)(?:;.*)?".r

  def allIn(tokens: Tokens): List[AcceptedCopy] = tokens.toList.collect {
    case c @ Token.Comment(Off(rules)) if rules.trim.split(raw"\s*,\s*").contains("Pejla.copy") => AcceptedCopy(c.pos)
  }
}

/** One file, as pejla gives it to Scalafix as source. How to count is described in docs/reference/counting-rules.md. */
class Pejla(limits: Limits) extends SyntacticRule("Pejla") {
  def this() = this(Limits())

  override def description: String = "Finds functions that are complex, deeply nested or long, or have many arguments or long conditions"
  override def isLinter: Boolean = true
  override def withConfiguration(config: Configuration): Configured[Rule] =
    if (list.forall(_.isAbsolute)) config.conf.getOrElse("Pejla")(limits).map(new Pejla(_))
    else ConfError.message("PEJLA_LIST must be an absolute path").notOk

  /** A file to add every function to, with its values. Not in the config, as then a repo could write to any file. */
  private val list: Option[Path] = sys.env.get("PEJLA_LIST").map(Paths.get(_))

  override def fix(implicit doc: SyntacticDocument): Patch = {
    // A long chain of operators is as deep as it is long, too much for a normal stack.
    val tree = doc.tree
    val task = new FutureTask(() => {
      val functions = Function.allIn(tree)
      list.foreach(write(_, Json.file(functions)))
      functions.flatMap(problems)
    })
    new Thread(null, task, "pejla", 1L << 30).start()
    (task.get() ++ AcceptedCopy.allIn(doc.tokens)).map(Patch.lint).asPatch
  }

  private def write(list: Path, line: String): Unit = {
    // In one go, as a build can run the rule on several modules at the same time.
    val bytes = ByteBuffer.wrap(s"$line\n".getBytes("UTF-8"))
    val file = FileChannel.open(list, StandardOpenOption.CREATE, StandardOpenOption.APPEND)
    try while (bytes.hasRemaining) file.write(bytes)
    finally file.close()
  }

  private def problems(f: Function): List[Problem] = {
    val lines = s"lines ${f.position.startLine + 1}-${f.position.endLine + 1}"
    val (nesting, deepest) = f.nesting
    val (conditional, longest) = f.conditional
    def at(word: String, line: Int) = if (line > 0) s"$lines, $word at line $line" else lines
    def problem(metric: String, value: Int, limit: Int, where: String = lines) =
      Option.when(value >= limit)(Problem(metric, value, limit, f.position, s"$where: ${f.signature}"))
    List(
      problem("complexity", f.complexity, limits.complexity),
      problem("nesting", nesting, limits.nesting, at("deepest", deepest)),
      f.arguments.flatMap(problem("arguments", _, limits.arguments)),
      problem("length", f.length, limits.length),
      problem("conditional", conditional, limits.conditional, at("longest", longest))
    ).flatten
  }
}

/** What pejla reads: one line for each file, also for one without functions. By hand, as a rule that is given as source can't have dependencies. */
object Json {
  def file(functions: List[Function])(implicit doc: SyntacticDocument): String = {
    val comments = doc.tokens.toList.collect { case c: Token.Comment => c }
    def lines(tokens: List[Token]) = tokens.flatMap(t => t.pos.startLine to t.pos.endLine).toSet
    val onlyComment = lines(comments) -- lines(Function.code(doc.tokens).toList)
    // The comments right above a function belong to it.
    @tailrec def docLine(line: Int): Int = if (onlyComment(line - 1)) docLine(line - 1) else line
    val forScalafix = comments.filter(_.value.trim.startsWith("scalafix:"))
    fields(
      "file" -> string(doc.input.syntax),
      "functions" -> list(functions.map(f => function(f, docLine(f.tree.pos.startLine)))),
      "comments" -> list(forScalafix.map(c => fields("line" -> s"${c.pos.startLine + 1}", "column" -> s"${c.pos.startColumn + 1}", "text" -> string(c.value))))
    )
  }

  private def function(f: Function, docLine: Int): String = {
    val (nesting, deepest) = f.nesting
    val (conditional, longest) = f.conditional
    val values = List("complexity" -> f.complexity, "nesting" -> nesting, "length" -> f.length, "conditional" -> conditional) ++
      f.arguments.map("arguments" -> _)
    val lines = List("nesting" -> deepest, "conditional" -> longest).filter(_._2 > 0)
    fields(
      "name" -> string(f.name),
      "parameters" -> list(f.parameters.map(string)),
      "doc_line" -> s"${docLine + 1}",
      "first_line" -> s"${f.position.startLine + 1}",
      "column" -> s"${f.position.startColumn + 1}",
      "last_line" -> s"${f.position.endLine + 1}",
      "values" -> numbers(values),
      "lines" -> numbers(lines), // where to look
      "suppressed" -> list(f.suppressed.map(string))
    )
  }

  private def numbers(all: List[(String, Int)]): String = fields(all.map { case (key, n) => key -> n.toString }: _*)

  private def fields(all: (String, String)*): String = all.map { case (key, value) => s"${string(key)}:$value" }.mkString("{", ",", "}")

  private def list(all: List[String]): String = all.mkString("[", ",", "]")

  private def string(s: String): String = s.map {
    case c @ ('"' | '\\') => s"\\$c"
    case c if c < ' '      => f"\\u${c.toInt}%04x"
    case c                 => c.toString
  }.mkString("\"", "", "\"")
}

/** Every `def`, also those without a body and those inside another. */
class Function(val tree: Tree, ownName: String, mods: List[Mod], clauses: List[Term.ParamClause], body: Option[Tree]) {

  /** Without the annotations before it. All problems are here, so that one comment covers everything about the function. */
  val position: Position = {
    val after = mods.takeWhile(_.is[Mod.Annot]).lastOption.fold(tree.pos.start)(_.pos.end)
    val start = Function.code(tree.tokens).map(_.start).find(_ >= after).getOrElse(tree.pos.start)
    Position.Range(tree.pos.input, start, tree.pos.end)
  }

  /** Such as `Server.start(String, Int)`. */
  def signature: String = name + parameters.mkString("(", ", ", ")")

  /** With the types around it, such as `Server.start`. */
  def name: String = {
    def around(t: Tree): List[String] = t.parent.toList.flatMap(p => around(p) ++ nameOf(p))
    (around(tree) :+ ownName).mkString(".")
  }

  /** The type of each. What an extension is for comes first, as in `isBig(Int)`. */
  def parameters: List[String] = (extended ++ clauses).flatMap(_.values).map(_.decltpe.fold("")(text))

  private def text(t: Tree): String = Function.withoutComments(t.tokens).map(_.text).mkString.replaceAll("\\s+", " ")

  private def extended: List[Term.ParamClause] =
    Iterator.iterate(tree.parent)(_.flatMap(_.parent)).take(2).flatten.collectFirst { case e: Defn.ExtensionGroup => e }
      .toList.flatMap(_.paramClauseGroup).flatMap(_.paramClauses)

  private def nameOf(t: Tree): Option[String] = t match {
    case _: Ctor.Secondary                                     => Some("this")
    case g: Defn.Given if g.name.value.isEmpty                 => Some(g.templ.inits.map(i => text(i.tpe)).mkString(" with "))
    case g: Defn.Given                                         => Some(g.name.value)
    case g: Defn.GivenAlias if g.name.value.isEmpty            => Some(text(g.decltpe))
    case g: Defn.GivenAlias                                    => Some(g.name.value)
    case d: Stat.WithMods with Member if d.name.value.nonEmpty => Some(d.name.value)
    case _                                                     => None
  }

  /** What each `@SuppressWarnings` on it, or on something around it, says. Scalafix obeys those too. */
  def suppressed: List[String] =
    Iterator.iterate(Option(tree))(_.flatMap(_.parent)).takeWhile(_.nonEmpty).flatten
      .collect { case t: Stat.WithMods => t.mods }.flatten
      .collect { case a: Mod.Annot if a.init.tpe.syntax.endsWith("SuppressWarnings") => a }
      .flatMap(_.collect { case Lit.String(rule) => rule })
      .toList

  /** None for an override, as its author can't change them. */
  def arguments: Option[Int] =
    if (mods.exists(_.is[Mod.Override])) None
    else Some(clauses.filterNot(isImplicit).map(_.values.size).sum)

  private def isImplicit(clause: Term.ParamClause): Boolean =
    clause.mod.nonEmpty || clause.values.exists(_.mods.exists(m => m.is[Mod.Implicit] || m.is[Mod.Using]))

  lazy val complexity: Int = {
    def count(t: Tree): Int = own(t).map(count).sum + (t match {
      case p: Pat.ExtractInfix                           => -(if (isLogicName(p.op)) 1 else 0) // not an operator
      case _: Term.If | _: Term.While | _: Term.Do | _: Term.For | _: Enumerator.Guard => 1
      case Case(pattern, None, _) if matchesAll(pattern) => 0
      case n: Term.Name if isLogicName(n)                => 1
      case _: Case                                       => 1
      case _                                             => 0
    })
    // Without the name, as a function can be called `&&`.
    1 + own(tree).filterNot(_.is[Term.Name]).map(count).sum
  }

  private def matchesAll(pattern: Pat): Boolean = pattern match {
    case _: Pat.Wildcard | _: Pat.Var => true
    case Pat.Bind(_, inner)           => matchesAll(inner)
    case _                            => false
  }

  /** The depth, and the first line that is that deep. */
  lazy val nesting: (Int, Int) = {
    def blocks(t: Tree, depth: Int): List[(Int, Int)] = {
      val inside = t match {
        case _: Term.If | _: Term.While | _: Term.Do | _: Term.For => depth + 1
        case _: Term.MatchLike | _: Term.TryClause                 => depth + 1
        case f: Term.PartialFunction if f.cases.size > 1           => depth + 1
        case _                                                     => depth
      }
      // A match starts with what it looks at, which can be a long chain of calls.
      val line = t match {
        case m: Term.MatchLike => m.tokens.find(w => w.is[Token.KwMatch] && w.start >= m.expr.pos.end).getOrElse(m.tokens.head).pos.startLine
        case _                 => t.pos.startLine
      }
      val here = if (inside > depth) List((inside, line + 1)) else Nil
      here ++ own(t).flatMap(c => blocks(c, if (isBeside(t, c)) depth else inside))
    }
    own(tree).flatMap(blocks(_, 0)).maxByOption(_._1).getOrElse((0, 0))
  }

  /** Most `&&` and `||` in one expression, also in the arguments of a call, and the first line that has that many. */
  lazy val conditional: (Int, Int) = {
    def inside(t: Tree): List[Tree] = own(t).flatMap(c => c :: inside(c))
    def count(t: Tree): Int = (if (isLogic(t)) 1 else 0) + own(t).filterNot(isCode).map(count).sum
    inside(tree).filter(isLogic).map(t => (count(t), t.pos.startLine + 1)).maxByOption(_._1).getOrElse((0, 0))
  }

  private def isLogic(t: Tree): Boolean = t match {
    case i: Term.ApplyInfix                          => isLogicName(i.op)
    case Term.Apply.After_4_6_0(s: Term.Select, _) => isLogicName(s.name)
    case _                                           => false
  }

  private def isLogicName(name: Term.Name): Boolean = name.value == "&&" || name.value == "||"

  /** What Go would have in a function or a statement of its own, so it is not a part of the expression around it. */
  private def isCode(t: Tree): Boolean = t match {
    case _: Term.FunctionTerm | _: Term.PartialFunction | _: Term.AnonymousFunction | _: Term.Block => true
    case _: Term.If | _: Term.MatchLike | _: Term.TryClause | _: Term.For | _: Term.ForYield       => true
    case _: Template                                                                                => true
    case _                                                                                          => false
  }

  /** What an `if`, loop or `match` looks at is not inside it, and an `else if` is as deep as its `if`. */
  private def isBeside(block: Tree, child: Tree): Boolean = block match {
    case b: Term.If        => (b.cond eq child) || ((b.elsep eq child) && child.is[Term.If])
    case b: Term.While     => b.expr eq child
    case b: Term.Do        => b.expr eq child
    case b: Term.MatchLike => b.expr eq child
    case b: Term.For       => !(b.body eq child)
    case _                 => false
  }

  /** The parts of `t` that don't belong to another function or an annotation. */
  private def own(t: Tree): List[Tree] = t.children.filter(c => Function.of(c).isEmpty && !c.is[Mod.Annot])

  /** Lines with code in the body, so neither blank ones nor comments. Its own braces don't count either. */
  lazy val length: Int = body.iterator
    .flatMap { b =>
      val all = Function.code(b.tokens).toList
      val isBlock = b.is[Term.Block] || b.is[Ctor.Block] || b.is[Term.PartialFunction]
      // In Scala 3 a block can have no braces, and start with a part that has.
      if (isBlock && all.headOption.exists(t => t.is[Token.LeftBrace] && b.children.forall(_.pos.start > t.start))) all.drop(1).dropRight(1) else all
    }
    .flatMap(t => t.pos.startLine to t.pos.endLine)
    .toSet
    .size
}

object Function {
  def code(tokens: Tokens): Iterator[Token] = withoutComments(tokens).filterNot(_.is[Token.Trivia])

  def withoutComments(tokens: Tokens): Iterator[Token] = tokens.iterator.filterNot(t => t.is[Token.Comment] || t.text.isEmpty)

  def allIn(tree: Tree): List[Function] = of(tree).toList ++ tree.children.flatMap(allIn)

  def of(tree: Tree): Option[Function] = tree match {
    case d: Defn.Def       => Some(new Function(d, d.name.value, d.mods, clauses(d.paramClauseGroups), Some(d.body)))
    case d: Decl.Def       => Some(new Function(d, d.name.value, d.mods, clauses(d.paramClauseGroups), None))
    case d: Defn.Macro     => Some(new Function(d, d.name.value, d.mods, clauses(d.paramClauseGroups), Some(d.body)))
    case d: Ctor.Secondary => Some(new Function(d, "this", d.mods, d.paramClauses.toList, Some(d.body)))
    case _                 => None
  }

  private def clauses(groups: List[Member.ParamClauseGroup]) = groups.flatMap(_.paramClauses)
}
