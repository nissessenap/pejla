// Package scalafix has our Scala rule, so that pejla can carry it.
package scalafix

import _ "embed"

// Rule is the source of the rule. Scalafix compiles it.
//
//go:embed src/main/scala/Pejla.scala
var Rule []byte
