// Prints a line of JSON for each file, with what ESLint says about every function in it. The names of the files come on stdin, one on each line.
// Complexity, nesting, arguments and the length of the file are ESLint's own rules. It has none that count as we do for the others, so
// those are written here, on typescript-eslint's parser.
import { readFileSync } from "node:fs";
import { availableParallelism } from "node:os";
import { extname } from "node:path";
import { isMainThread, parentPort, Worker, workerData } from "node:worker_threads";
import parser from "@typescript-eslint/parser";
import { Linter } from "eslint";
import { builtinRules } from "eslint/use-at-your-own-risk";

const isFunction = (n) => ["FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression"].includes(n.type);

function functionAround(n) {
  while (n && !isFunction(n)) n = n.parent;
  return n;
}

// builtin runs a rule in ESLint, and gives what it would have reported to found.
function builtin(name, options, found) {
  return (context) => {
    const report = { value: (problem) => found(problem.node, problem.data) };
    return builtinRules.get(name).create(Object.create(context, { report, options: { value: [options] } }));
  };
}

function firstToken(n, source) {
  let from = n;
  const parent = n.parent;
  if (["MethodDefinition", "Property"].includes(parent.type) && parent.value === n && (parent.method || parent.kind !== "init")) from = parent;
  if (n.type === "FunctionDeclaration" && ["ExportNamedDeclaration", "ExportDefaultDeclaration"].includes(parent.type)) from = parent;
  const decorators = from.decorators ?? [];
  return decorators.length ? source.getTokenAfter(decorators.at(-1)) : source.getFirstToken(from);
}

function bodyLength(n, source) {
  const lines = new Set();
  const add = (at, all) => at.value.split("\n").forEach((text, i) => (all || text.trim()) && lines.add(at.loc.start.line + i));
  const tokens = source.getTokens(n.body);
  for (const t of n.body.type === "BlockStatement" ? tokens.slice(1, -1) : tokens) add(t, t.type !== "JSXText");
  return lines.size;
}

const describes = (called) =>
  called.type === "Identifier" ? called.name === "describe"
  : called.type === "MemberExpression" ? called.property.name === "describe" || describes(called.object)
  : called.type === "CallExpression" && describes(called.callee);

const isGroupOfTests = (n, parent = n.parent) =>
  parent.type === "CallExpression" && parent.arguments.includes(n) && (["suite", "context"].includes(parent.callee.name) || describes(parent.callee));

// These are statements of their own in Go, so not a part of the condition around them.
const standsAlone = (n) =>
  isFunction(n) || ["ConditionalExpression", "ClassExpression", "JSXElement", "JSXFragment", "JSXExpressionContainer", "PropertyDefinition"].includes(n.type);

function countLogic(n) {
  let outermost = n;
  for (let at = n; at && !standsAlone(at); at = at.parent) if (at.type === "LogicalExpression" && at.operator !== "??") outermost = at;
  outermost.signs = (outermost.signs ?? 0) + 1;
  return outermost;
}

function functionsIn(code, filename) {
  const values = new Map();
  const set = (n, rule, value) => n && values.set(n, { ...values.get(n), [rule]: Math.max(value, values.get(n)?.[rule] ?? 0) });
  const functions = [];
  const result = { functions, fileLength: 0 };
  const deepest = new Map(), conditions = [];
  const rules = {
    complexity: builtin("complexity", { max: 0 }, (n, d) => isFunction(n) && set(n, "complexity", d.complexity)),
    depth: builtin("max-depth", { max: 0 }, (n, d) => {
      const f = functionAround(n);
      if (f && d.depth > (deepest.get(f)?.depth ?? 0)) deepest.set(f, { depth: d.depth, line: n.loc.start.line });
    }),
    params: builtin("max-params", { max: 0, countThis: "never" }, (n, d) => set(n, "arguments", d.count)),
    lines: builtin("max-lines", { max: 0 }, (_, d) => (result.fileLength = d.actual)),
    own: (context) => ({
      LogicalExpression: (n) => n.operator !== "??" && conditions.push(n),
      ":matches(FunctionDeclaration, FunctionExpression, ArrowFunctionExpression)": (n) => functions.push(n),
      "Program:exit": () => {
        const source = context.sourceCode;
        for (const [i, n] of functions.entries()) {
          const first = firstToken(n, source).loc.start;
          const { depth = 0, line: deepLine = 0 } = deepest.get(n) ?? {};
          const outer = n.parent.type === "MethodDefinition" ? n.parent : n;
          functions[i] = {
            node: n, first_line: first.line, column: first.column + 1, last_line: n.loc.end.line,
            values: { complexity: 0, nesting: depth, ...(isGroupOfTests(n) ? {} : { length: bodyLength(n, source) }), conditional: 0, ...(outer.override ? {} : { arguments: 0 }) },
            lines: depth ? { nesting: deepLine } : {},
          };
        }
      },
    }),
  };
  const plugin = { rules: Object.fromEntries(Object.entries(rules).map(([name, create]) => [name, { create }])) };
  const config = {
    files: ["**/*.{ts,tsx,mts,cts}"], plugins: { pejla: plugin }, linterOptions: { noInlineConfig: true },
    languageOptions: { parser, parserOptions: { ecmaFeatures: { jsx: extname(filename) === ".tsx" } } },
    rules: Object.fromEntries(Object.keys(rules).map((name) => [`pejla/${name}`, "error"])),
  };
  const fatal = new Linter().verify(code, config, { filename: `a${extname(filename)}` }).find((m) => m.fatal || m.message.startsWith("No matching configuration"));
  if (fatal) return { error: `${fatal.line}: ${fatal.message}` };
  for (const n of conditions) countLogic(n);
  for (const f of functions) {
    const { arguments: count, ...rest } = values.get(f.node) ?? {};
    Object.assign(f.values, rest);
    if ("arguments" in f.values && count) f.values.arguments = count;
    f.node.listed = f;
  }
  for (const n of conditions) {
    const f = belongsTo(n)?.listed;
    const better = f && (n.signs > f.values.conditional || (n.signs === f.values.conditional && n.loc.start.line < f.lines.conditional));
    if (better) [f.values.conditional, f.lines.conditional] = [n.signs, n.loc.start.line];
  }
  for (const f of functions) delete f.node;
  return result;
}

// belongsTo gives the function that n is evaluated in. The value of a property in a class is in none, and the name of a method is in the one around the class.
function belongsTo(n) {
  for (let child = n, at = n.parent; at; child = at, at = at.parent) {
    if (isFunction(at)) return at;
    if (at.type === "StaticBlock" || (["PropertyDefinition", "AccessorProperty"].includes(at.type) && at.value === child)) return null;
  }
  return null;
}

if (isMainThread) {
  const names = readFileSync(0, "utf8").split("\n").filter(Boolean);
  const threads = availableParallelism();
  for (let i = 0; i < threads; i++) {
    const worker = new Worker(new URL(import.meta.url), { workerData: names.filter((_, n) => n % threads === i) });
    worker.on("message", (line) => process.stdout.write(line + "\n"));
  }
} else {
  for (const name of workerData) {
    parentPort.postMessage(JSON.stringify({ file: name, ...functionsIn(readFileSync(name, "utf8").replace(/^\uFEFF/, ""), name) }));
  }
}
