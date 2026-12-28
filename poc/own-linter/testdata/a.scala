class A {
  @foo def this(a: Int) = { this(); println(a) }
  override protected def f(a: Int, b: String)(implicit c: X): Int = try {
    if (a > 1 && b || xs.exists(_.a && _.b)) 1 else if (a.&&(c)) 2 else for (x <- y if x; z = 1) { s"${a && b} $c" }
  } catch { case e: Foo => 1; case NonFatal(e) => 2; case _ => 3 }
}
