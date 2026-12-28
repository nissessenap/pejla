import json from "./a.json" with { type: "json" };
export const f = async <T>(a: T) => a satisfies T;
await f(json);
export * as b from "b";
