import a = require("a");
function f(b = a) { return arguments.length || b }
export = f;
