// Valid in Scala 3.3.9, but not in 2.13.18.
package versions33

import scala.annotation.{tailrec as recursive, *}
import scala.quoted.*

enum Size(val cm: Int):
  case Small extends Size(1)
  case Large extends Size(2)

  // want Size.isLarge: arguments 1, complexity 2, length 1, nesting 1
  def isLarge(limit: Int): Boolean =
    if cm > limit then true else false

opaque type Price = Int

trait Show[A]:
  // want Show.show: arguments 1, complexity 1
  extension (a: A) def show(prefix: String): String

given Show[Int] with
  extension (a: Int)
    // want Show[Int].show: arguments 1, complexity 2, length 1, nesting 1
    def show(prefix: String): String =
      if a > 0 then prefix else s"$prefix$a"

given listShow[A](using inner: Show[A]): Show[List[A]] with
  extension (all: List[A])
    // want listShow.show: arguments 1, complexity 3, length 3, nesting 1
    def show(prefix: String): String =
      var text = prefix
      for a <- all if a != null do text += inner.show(a)("")
      text

extension [A](all: List[A])(using Show[A])
  // want showAll: arguments 1, complexity 1, length 3
  def showAll(limit: Int): String =
    all.map: a =>
      a.show("")
    .mkString
end extension

// want union: arguments 2, complexity 3, length 3, nesting 1
def union(a: Int | String, b: Show[Int] & Matchable): Int = a match
  case n: Int if n > 1 => n
  case _: (Int | String) => 0

type Element[A] = A match
  case List[b] => b
  case Int => Int

val lambda = [A] => (a: A, b: Show[A] ?=> Int) => 1

// want inlined: arguments 1, complexity 2, length 1, nesting 1
inline def inlined(inline a: Int): Int =
  inline if a > 1 then 1 else 2

// want matched: complexity 2, length 3, nesting 1
inline def matched[A]: Int =
  inline scala.compiletime.erasedValue[A] match
    case _: Int => 1
    case _ => 2

// want quotes: arguments 1, complexity 2, length 3, nesting 1
def quotes(a: Expr[Int])(using Quotes): Expr[Int] =
  a match
    case '{ 1 } => '{ $a + 2 }
    case _ => a

// want control: arguments 1, complexity 5, length 13, nesting 2
def control(all: Seq[Int]*): Int =
  var sum = 0
  while
    sum += 1
    sum < 10
  do
    try println(Seq(all.flatten*))
    catch case e: Exception => println(e)
  if sum > 1 then
    sum
  else if sum < 0 then
    -sum
  else
    0
end control

// want nothing: complexity 1, length 1
infix def nothing[A <: AnyKind]: Int = 1

// want run: arguments 1, complexity 1, length 1
@main def run(first: Int): Unit =
  println(first)

class Outer(size: Size):
  export size.{cm, isLarge as large}
  // want Outer.open: complexity 3, length 3, nesting 1
  def open: Boolean = size match
    case Size.Small => true
    case Size.Large => false
  end open
