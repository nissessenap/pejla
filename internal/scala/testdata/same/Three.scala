object A:
  def f(a: Int) =
    f(xs: _*)
    f(ys*)
    g _
    x.map(_.foo)
    x.map(a || (_ && b))
    x.map: 
      case 1 => 2
      case 2 => 3
    x.map: y =>
      y
    inline x match
      case Foo => 1
      case `bar` => 1
      case List(_*) => 1
      case x => 1
    val z: List[_] = x.asInstanceOf[Map[_, _]]
    if a then b
    else (if c then d else e)
    if a then b
    else
      if c then d
      else e
    for
      x <- y
      if x > 2 && x < 3
      z = 1
    do println(1)
    try a
    catch case e: E => 1
    a match
      case 1 => 1
    end match
    s"""a
  
    ${b}"""
    f(x = a && _)
    <a>x

    {y && z}</a>
  end f
  def g =
  {
    1
  }
  def h = { case 1 => 1 }
  extension (a: Int)
    def e = 1
  given (using a: Int): Ord[Int](3) with X with
    def q = 1
  given a: Int = { def r = 2; 1 }

// Lines that start with {, in indented code.
object Braces:
  def first(x: Int) =
    { if x > 1 then a }
    if x > 2 then b
    def inner = 1
    inner

  def afterThen(x: Int) =
    if a then
      { if x > 1 then a }
      if x > 2 then b
    c

  def afterTry(x: Int) =
    try
      { if x > 1 then a }
      if x > 2 then b
    finally
      { c }
      d

  def afterArrow(x: Int) =
    b.map: y =>
      { if x > 1 then a }
      if x > 2 then b

  def afterWhile(x: Int) =
    while
      { y = 1 }
      x > 2
    do ()

  def whileBelow(x: Int) =
    while
    {
      y += 1
      y < x
    }
    do ()

  def longStart(x: Int,
                y: Int) =
    { if x > 1 then a }
    if x > 2 then b

extension (x: Int)
  def one(y: Int) = 1
end extension
extension (x: Long)
  def two(y: Int) = 1
