// Valid in Scala 2.13.18.
package gap

class A {
  def inline(a: Int): Int = a

  def f(a: Int): Int = inline { a }
}
