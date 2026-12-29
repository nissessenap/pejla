/** Small functions with known problems. The tests in cmd/pejla check that pejla finds them. */
object Sample {
  def healthy(a: Int, b: Int): Int = if (a > b) a else b

  def manyArguments(a: Int, b: Int, c: Int, d: Int, e: Int): Int = a + b + c + d + e

  def deep(a: Int): Int =
    if (a > 1) {
      if (a > 2) {
        if (a > 3) {
          if (a > 4) 4 else 3
        } else 2
      } else 1
    } else 0

  def complex(a: Int): String = a match {
    case 1 => "one"
    case 2 => "two"
    case 3 => "three"
    case 4 => "four"
    case 5 => "five"
    case 6 => "six"
    case 7 => "seven"
    case 8 => "eight"
    case _ => "many"
  }

  def longCondition(a: Int, b: Int): Boolean = a > 1 && b > 1 && a != b && a != 2

  // pejla:accept arguments; the callers need all of them
  def accepted(a: Int, b: Int, c: Int, d: Int, e: Int): Boolean = a > b && b > c && c > d && d > e

  // scalafix:off Pejla.arguments; that is for Scalafix, and pejla has its own
  def acceptedForScalafix(a: Int, b: Int, c: Int, d: Int, e: Int): Int = a + b + c + d + e
  // scalafix:on Pejla.arguments

  // Just below the limits, so nothing is found below here.

  def almostTooManyArguments(a: Int, b: Int, c: Int, d: Int): Int = a + b + c + d

  def almostTooDeep(a: Int): Int =
    if (a > 1) {
      if (a > 2) {
        if (a > 3) 3 else 2
      } else 1
    } else 0

  def almostTooComplex(a: Int): String = a match {
    case 1 => "one"
    case 2 => "two"
    case 3 => "three"
    case 4 => "four"
    case 5 => "five"
    case 6 => "six"
    case 7 => "seven"
    case _ => "many"
  }

  def shortCondition(a: Int, b: Int): Boolean = a > 1 && b > 1 && a != b
}
