// Valid in Scala 2.13.18.
package gap

trait B { type S; def x: () => Int }

class A {
  def outer(a: Int): Any = new B {
    type S = Int
    val x = () => a
    val f = (s: String) =>
      new B {
        type S = Int
        val x = () => a
        val y = 1
      }
  }
}
