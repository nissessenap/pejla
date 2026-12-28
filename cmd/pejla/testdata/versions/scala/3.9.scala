// Valid in Scala 3.9.0, but not in 3.3.9.
package versions39

import scala.quoted.*
import scala.Conversion.into

trait Order[A]:
  // want Order.compare: arguments 2, complexity 1
  def compare(a: A, b: A): Int

trait Label[A]:
  // want Label.of: arguments 1, complexity 1
  def of(a: A): String

type Box = { var number: Int }

// want binary: arguments 1, complexity 2, length 1, nesting 1
def binary(a: Int): Int = if a > 0b1000_0010 then 0B1 else 0

// A type parameter after the others.
// want interleaved: arguments 4, complexity 2, length 1, nesting 1
def interleaved[A](a: A)[B >: A](b: B, c: B)[C](c2: C): B =
  if a == b then b else c

// want named: arguments 2, complexity 2, length 1, nesting 1
def named[A: Order as order](a: A, b: A): Int =
  if order.compare(a, b) > 0 then 1 else 2

// want several: arguments 1, complexity 2, length 1, nesting 1
def several[A: {Order as order, Label}](a: A): String =
  if order.compare(a, a) > 0 then "" else summon[Label[A]].of(a)

given Order[Int]:
  // want Order[Int].compare: arguments 2, complexity 3, length 1, nesting 1
  def compare(a: Int, b: Int): Int =
    if a < b then -1 else if a > b then 1 else 0

given [A: Order as order] => Order[List[A]]:
  // want Order[List[A]].compare: arguments 2, complexity 3, conditional 1, length 1, nesting 1
  def compare(a: List[A], b: List[A]): Int =
    if a.isEmpty || b.isEmpty then 0 else order.compare(a.head, b.head)

given pair: [A, B] => (first: Order[A], second: Order[B]) => Order[(A, B)]:
  // want pair.compare: arguments 2, complexity 2, length 2, nesting 1
  def compare(a: (A, B), b: (A, B)): Int =
    val c = first.compare(a._1, b._1)
    if c != 0 then c else second.compare(a._2, b._2)

given later: () => Label[Int] = new Label[Int]:
  // want later.of: arguments 1, complexity 2, length 1, nesting 1
  def of(a: Int): String = if a > 1 then "many" else "one"

type Person = (name: String, age: Int)

// want tuple: arguments 1, complexity 3, length 4, nesting 1
def tuple(person: Person): Int =
  person match
    case (age = a) if a > 18 => 1
    case (name = "Bo", age = _) => 2
    case _ => (name = "Al", age = 3).age

// want aliasFirst: arguments 1, complexity 2, length 6
def aliasFirst(limit: Int): Seq[Int] =
  for
    all = List(1, 2, 3)
    a <- all
    if a < limit
    b = a + 1
  yield b

// want checked: arguments 1, complexity 2, length 2, nesting 1
def checked(a: Option[Int]): Int =
  a.runtimeChecked match
    case Some(b) if b > 1 => b

into trait Name
into opaque type Id = Int

// want converted: arguments 1, complexity 2, length 1, nesting 1
def converted(names: into[Seq[Name]]): Int =
  if names.isEmpty then 0 else 1

// want quoted: arguments 1, complexity 2, length 3, nesting 1
def quoted(a: Expr[Any])(using Quotes): Int =
  a match
    case '{ type t; $b: List[t] } => 1
    case _ => 0

case class Setting(option: Label[Int], default: option.type)
