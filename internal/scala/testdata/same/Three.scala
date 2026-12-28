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
