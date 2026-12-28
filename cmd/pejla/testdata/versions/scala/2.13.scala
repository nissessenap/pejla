// Valid in Scala 2.13.18, but not in 2.12.21.
package versions213

import scala.util.Using
import java.io.{StringReader => Reader}

class Shop {
  // want Shop.numbers: arguments 1, complexity 2, length 1, nesting 1
  def numbers(a: Int): Int = if (a > 1_000_000) 0xff_ff else 1

  // want Shop.literal: arguments 2, complexity 3, conditional 1, length 1, nesting 1
  def literal(flag: true, size: 3): Int = if (flag && size > 2) size else 0

  // want Shop.byName: arguments 1, complexity 3, length 5, nesting 1
  def byName(a: Int)(implicit next: => Ordering[Int]): Int =
    a match {
      case 1 => 2
      case b if b > 2 => 3
      case _ => next.compare(a, 1)
    }

  // want Shop.interpolated: arguments 1, complexity 3, length 4, nesting 2
  def interpolated(text: String): Int = text match {
    case s"$a-$b" => if (a == b) 1 else 2
    case _ => 0
  }

  // want Shop.procedure: arguments 1, complexity 1, length 1
  def procedure(a: Int) { println(a) }

  // want Shop.quoted: arguments 1, complexity 2, length 4, nesting 1
  def quoted(reader: Reader): Int = Using.resource(reader) { r =>
    while (r.read() > 0) println(s"${"a"}\t$r")
    r.read()
  }

  // want Shop.symbol: complexity 1, length 1
  def symbol = 'old

  // want Shop.loop: arguments 1, complexity 3, conditional 1, length 4, nesting 1
  def loop(a: Int): Unit = {
    var left = a
    do {
      left -= 1
    } while (left > 0 && left != 5)
  }
}
