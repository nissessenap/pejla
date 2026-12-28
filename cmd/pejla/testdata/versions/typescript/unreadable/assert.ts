// Valid in TypeScript 5.9.3, but not in 7.1.2.
import * as self from "./assert.js" assert { type: "script" };

export const a = 1;
export const b = self.a;
