package a.b

// What is only valid in Scala 2, and most else that can be counted.
object Two extends App with C {
  def procedure(a: Int) { println(a) }
  val symbol = 'symbol
  def xml = <a b="1">{ if (a && b) 1 }

    text
  </a>
  def loop() = { do println(1) while (a || b) }
  def typed[A[_], B <: C](a: A[B] => B, b: => C, c: String*)(implicit d: D[A], e: E) = l.map { x: A => x }

  /** With text.
    * over lines
    */
  @tailrec @a.B("x && y", c = 1) // why
  private final def annotated: Unit = {

    // a comment
    if (a && b) 1 else if (c) 2 else { 3 }
    while (a) b
    for (i <- a if i > 2 && i < 4; j = 2; k <- if (b) c else d) println(1)
    for { i <- a; if i } yield if (i) 1 else 2
    x match { case _ => 1; case y if z && w => 2; case (a, b) => 3; case y @ _ => 4; case A(x) && b => 5; case _: Int | (_: Int) => 1 }
    long
      .chain(1)
      .of(2) match {
      case `x` => 1
      case X   => 2
      case x   => 3
    }
    try { if (a) 1 } catch { case e: E if e.a => 1; case _ => 2 } finally if (b) 2
    try a catch handler
    x.map { case 1 => 2; case 2 => if (a) 3 }
    x.map { case (a, b) => if (a) 3 }
  }

  def short = {
    a && b.exists(_ || c) && f(_ && d)
    a || { b && c } || g(h, i || _)
    a.&&(b).||(c && d)
    a && f(x = _ && b, (_, c && d))
    a && (b, c || _)
    a && b(c)(_ + 1, d || e)
    !(a && !(b || c))
    s"${a && b} ${if (a) s"$c" else "d"}"
    (a, b) => a && b
    g _
    f(xs: _*) && d
  }
  def &&(x: Int): Int = 1
  def || : Int = 2
  override def toString(): String = "a"
  abstract class In[A](val a: Int = { def inArgument = 1; inArgument }) extends B(a) { self: C =>
    def this(a: Int, b: Int) = { this(a); println(b) }
    def noBody(a: Int): Int
    def `in backticks`(`a b`: Int) = 1
    trait T { type X = { def inType(a: Int): Int } }
  }
  val anonymous = new A with B { def inAnonymous = 1 }
  val (h, i) = { def inPattern = 1; 1 }
  def outer(a: Int) = {
    def inner(b: Int) = { if (a) if (b) 1 }
    class Local { def f = while (a) b }
    if (a) 1
  }
  def text = """a

    if (a && b)
  """
  def recover = { a }.recover { case _ => 1 }
  def unicode = { val å = "😀"; def after = 1; å }
  def macros: Int = macro impl[A]
  def none = {}
  def cases: A = { case 1 => 1; case 2 => 2 }
}

package object p { def inPackage = 1 }

object Braces {
  def imports(x: Int) = {
    import a._
    {
      if (x > 1) c
    }
  }

  def link(x: Int) = {
    <div>
      <a href="http://a.b">http://a.b</a>
      {if (x > 1) x}
    </div>
  }

  def returns(x: Int) = {
    if (a) return
    {
      if (x > 1) c
    }
  }

  def body(x: Int): C = new D
  {
    if (x > 1) c
  }

  def nested(x: Int) = {
    def inner(x: Int): Int =
    {
      if (x > 1) c
    }
    def second(x: Int,
        y: Int): Int = // why
    {
      if (x > 1) c
    }
    inner(1)
    if (d) e
  }

  def otherImports(x: Int) = { import a._
    { if (x > 1) c }
    b.map { implicit s => import b._
      { if (c) d }
    }
    a; import b._
    { if (c) d }
    import a.b,
      c.d
    { if (c) d }
    import a.{
      b
    }
    new D
    {
      if (c) d
    }
    <a><img src='//b/c'/>
      {if (b) c}</a>
  }

  def elseBelow(x: Int) = {
    if (a) {
      b
    } else
    {
      c
    }
    if (d) {
      e
    }
  }

  def export(x: Int): Int = lock.synchronized
  {
    if (c) a
  }
}
