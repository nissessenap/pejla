// Valid in Scala 2.13.18.
package gap

class Rule { def &&[A](other: A): Rule = this }

class A {
  def both(a: Rule, b: Int): Rule = a &&[Int] b
}
