name         := "pejla-scalafix"
organization := "com.github.nissessenap"
// Scalafix loads rules built for the same Scala version as its own CLI.
scalaVersion := "2.13.18"
scalacOptions ++= Seq("-deprecation", "-Werror", "-Wunused", "-release:11")

val scalafixVersion = "0.14.10"
libraryDependencies ++= Seq(
  "ch.epfl.scala" %% "scalafix-core" % scalafixVersion % Provided,
  "ch.epfl.scala" % "scalafix-cli" % scalafixVersion % Test cross CrossVersion.full,
  "org.scalameta" %% "munit" % "1.3.7" % Test
)

// Scalafix compiles a rule that is given as source, and needs the real class path for it.
Test / fork := true
Test / envVars := Map("PEJLA_LIST" -> (target.value / "list.txt").getAbsolutePath)
