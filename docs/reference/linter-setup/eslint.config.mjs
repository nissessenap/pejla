import tseslint from "typescript-eslint";
import sonarjs from "eslint-plugin-sonarjs";
export default [{
  files: ["**/*.ts"],
  linterOptions: { reportUnusedDisableDirectives: "error" },
  languageOptions: { parser: tseslint.parser },
  plugins: { sonarjs },
  rules: {
    complexity: ["error", 9],
    "max-depth": ["error", 3],
    "max-nested-callbacks": ["error", 3],
    "max-params": ["error", 4],
    "max-lines-per-function": ["error", { max: 70, skipComments: true, skipBlankLines: true }],
    "max-lines": ["error", { max: 1000, skipComments: true, skipBlankLines: true }],
    "sonarjs/cognitive-complexity": ["error", 15],
    "sonarjs/expression-complexity": ["error", { max: 3 }],
    "sonarjs/nested-control-flow": ["error", { maximumNestingLevel: 3 }],
    "sonarjs/no-identical-functions": "error",
    // Bumpy road, as config: 2+ sibling blocks that each hold a nested block.
    "no-restricted-syntax": ["error", {
      selector: "BlockStatement > :matches(IfStatement,ForStatement,ForOfStatement,ForInStatement,WhileStatement):has(BlockStatement > :matches(IfStatement,ForStatement,ForOfStatement,ForInStatement,WhileStatement)) ~ :matches(IfStatement,ForStatement,ForOfStatement,ForInStatement,WhileStatement):has(BlockStatement > :matches(IfStatement,ForStatement,ForOfStatement,ForInStatement,WhileStatement))",
      message: "bumpy road" }],
  },
}];
