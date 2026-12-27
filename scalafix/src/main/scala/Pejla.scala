package pejla

import java.nio.file.{Files, Paths, StandardOpenOption}
import metaconfig.{ConfDecoder, ConfError, Configured}
import metaconfig.generic.{deriveDecoder, deriveSurface, Surface}
import scala.meta._
import scala.meta.tokens.Token
import scalafix.v1._

/** The limits are the first bad value of each, so 5 arguments is a problem. 0 reports every function.
  *
  * `list` is the absolute path of a file to add every problem to, also those that `scalafix:off` hides.
  */
case class Settings(
    complexity: Int = 9,
    nesting: Int = 4,
    arguments: Int = 5,
    length: Int = 70,
    conditional: Int = 2,
    list: Option[String] = None
)

object Settings {
  implicit val surface: Surface[Settings] = deriveSurface
  implicit val decoder: ConfDecoder[Settings] = deriveDecoder(Settings()).noTypos
}

/** pejla reads `message`, so a change to it is a change for pejla too. */
case class Problem(metric: String, value: Int, limit: Int, position: Position, where: String) extends Diagnostic {
  def message: String = s"$metric $value, limit $limit, $where"
  override def categoryID: String = metric
}

/** One file, as pejla gives it to Scalafix as source. How to count is described in docs/reference/counting-rules.md. */
class Pejla(settings: Settings) extends SyntacticRule("Pejla") {
  def this() = this(Settings())

  override def description: String = "Finds functions that are complex, deeply nested or long, or have many arguments or long conditions"
  override def isLinter: Boolean = true
  override def withConfiguration(config: Configuration): Configured[Rule] =
    config.conf.getOrElse("Pejla")(settings).andThen { s =>
      if (s.list.forall(Paths.get(_).isAbsolute)) Configured.ok(new Pejla(s))
      else ConfError.message("Pejla.list must be an absolute path").notOk
    }

  override def fix(implicit doc: SyntacticDocument): Patch = {
    val found = Function.allIn(doc.tree).flatMap(problems)
    settings.list.foreach(write(_, found))
    found.map(Patch.lint).asPatch
  }

  /** As Scalafix prints them, but without the severity, as a config can change that. */
  private def write(list: String, found: List[Problem]): Unit = synchronized {
    val lines = found.map { p =>
      val at = p.position
      s"${at.input.syntax}:${at.startLine + 1}:${at.startColumn + 1}: [Pejla.${p.metric}] ${p.message}\n"
    }
    Files.writeString(Paths.get(list), lines.mkString, StandardOpenOption.CREATE, StandardOpenOption.APPEND)
    ()
  }

  private def problems(f: Function): List[Problem] = {
    val lines = s"lines ${f.position.startLine + 1}-${f.position.endLine + 1}"
    val (nesting, deepest) = f.nesting
    val (conditional, longest) = f.conditional
    def at(word: String, line: Int) = if (line > 0) s"$lines, $word at line $line" else lines
    def problem(metric: String, value: Int, limit: Int, where: String = lines) =
      Option.when(value >= limit)(Problem(metric, value, limit, f.position, s"$where: ${f.signature}"))
    List(
      problem("complexity", f.complexity, settings.complexity),
      problem("nesting", nesting, settings.nesting, at("deepest", deepest)),
      f.arguments.flatMap(problem("arguments", _, settings.arguments)),
      problem("length", f.length, settings.length),
      problem("conditional", conditional, settings.conditional, at("longest", longest))
    ).flatten
  }
}

/** Every `def`, also those without a body and those inside another. */
class Function(val tree: Tree, name: String, mods: List[Mod], clauses: List[Term.ParamClause]) {

  /** Without the annotations before it. All problems are here, so that one comment covers everything about the function. */
  val position: Position = {
    val after = mods.takeWhile(_.is[Mod.Annot]).lastOption.fold(tree.pos.start)(_.pos.end)
    val start = code.map(_.start).find(_ >= after).getOrElse(tree.pos.start)
    Position.Range(tree.pos.input, start, tree.pos.end)
  }

  private def code: Iterator[Token] = withoutComments(tree).filterNot(_.is[Token.Trivia])

  private def withoutComments(t: Tree): Iterator[Token] = t.tokens.iterator.filterNot(t => t.is[Token.Comment] || t.text.isEmpty)

  /** With the types around it, such as `Server.start(String, Int)`. What an extension is for comes first, as in `isBig(Int)`. */
  def signature: String = {
    def around(t: Tree): List[String] = t.parent.toList.flatMap(p => around(p) ++ nameOf(p))
    val types = (extended ++ clauses).flatMap(_.values).map(_.decltpe.fold("")(text))
    (around(tree) :+ name).mkString(".") + types.mkString("(", ", ", ")")
  }

  private def text(t: Tree): String = withoutComments(t).map(_.text).mkString.replaceAll("\\s+", " ")

  private def extended: List[Term.ParamClause] =
    Iterator.iterate(tree.parent)(_.flatMap(_.parent)).take(2).flatten.collectFirst { case e: Defn.ExtensionGroup => e }
      .toList.flatMap(_.paramClauseGroup).flatMap(_.paramClauses)

  private def nameOf(t: Tree): Option[String] = t match {
    case _: Ctor.Secondary                                     => Some("this")
    case g: Defn.Given if g.name.value.isEmpty                 => Some(g.templ.inits.map(i => text(i.tpe)).mkString(" with "))
    case g: Defn.Given                                         => Some(g.name.value)
    case d: Stat.WithMods with Member if d.name.value.nonEmpty => Some(d.name.value)
    case _                                                     => None
  }

  /** None for an override, as its author can't change them. */
  def arguments: Option[Int] =
    if (mods.exists(_.is[Mod.Override])) None
    else Some(clauses.filterNot(isImplicit).map(_.values.size).sum)

  private def isImplicit(clause: Term.ParamClause): Boolean =
    clause.mod.nonEmpty || clause.values.exists(_.mods.exists(m => m.is[Mod.Implicit] || m.is[Mod.Using]))

  def complexity: Int = {
    def count(t: Tree): Int = own(t).map(count).sum + (t match {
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
  def nesting: (Int, Int) = {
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
  def conditional: (Int, Int) = {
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

  /** The parts of `t` that don't belong to another function. */
  private def own(t: Tree): List[Tree] = t.children.filter(Function.of(_).isEmpty)

  /** Lines with code, so neither blank ones nor comments. */
  def length: Int = code
    .filter(_.start >= position.start)
    .flatMap(t => t.pos.startLine to t.pos.endLine)
    .toSet
    .size
}

object Function {
  def allIn(tree: Tree): List[Function] = of(tree).toList ++ tree.children.flatMap(allIn)

  def of(tree: Tree): Option[Function] = tree match {
    case d: Defn.Def       => Some(new Function(d, d.name.value, d.mods, clauses(d.paramClauseGroups)))
    case d: Decl.Def       => Some(new Function(d, d.name.value, d.mods, clauses(d.paramClauseGroups)))
    case d: Defn.Macro     => Some(new Function(d, d.name.value, d.mods, clauses(d.paramClauseGroups)))
    case d: Ctor.Secondary => Some(new Function(d, "this", d.mods, d.paramClauses.toList))
    case _                 => None
  }

  private def clauses(groups: List[Member.ParamClauseGroup]) = groups.flatMap(_.paramClauses)
}
