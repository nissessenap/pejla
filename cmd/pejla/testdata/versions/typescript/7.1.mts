// Valid in TypeScript 7.1.2, but not in 7.0.2.
/// <reference path="./7.1.ts" />

import source program from "./shop.wasm";
import text from "./shop.txt" with { type: "text" };
import defer * as self from "./7.1.mjs";

// want load: arguments 1, complexity 3, conditional 1, length 4, nesting 1
export async function load(again: boolean): Promise<unknown> {
  if (again || !program) {
    return import.source("./other.wasm");
  }
  return self.load(text === "again");
}
