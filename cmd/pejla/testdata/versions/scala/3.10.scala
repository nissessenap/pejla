// Valid in Scala 3.10.1, but not in 3.9.0.
package versions310

// want space: arguments 1, complexity 2, length 1, nesting 1
def space(a: String): String =
  if a == "a\sb" then s"$a\s" else "\s"

// want longSpace: arguments 1, complexity 4, length 4, nesting 2
def longSpace(a: String): String =
  a match
    case "\s" => a
    case b if b.isEmpty => "\s\s"
    case _ => s"${if a.isBlank then "\s" else a}\s"
