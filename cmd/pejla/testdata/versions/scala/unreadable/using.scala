// Valid in Scala 2.13.18.
package gap

class A {
  def f(using: Int): Int = if (using > 1) using else 1
}
