// Valid in TypeScript 7.1.2, but not in 7.0.2.

declare module "*.wasm";

declare module "*" with { type: "text" } {
  const text: string;
  export default text;
}

// want run: arguments 2, complexity 4, conditional 1, length 6, nesting 2
async function run(times: number, wanted: boolean) {
  const program = await import.source("./shop.wasm");
  for (let i = 0; i < times; i++) {
    if (wanted && program) {
      console.log(i);
    }
  }
}

// want first: arguments 1, complexity 2, length 1
const first = <const T extends readonly unknown[]>(all: T): T[0] => all[0] ?? run;

// want Shop.open: complexity 3, conditional 1, length 1
// want Shop.close: arguments 1, complexity 2, length 4, nesting 1
class Shop {
  accessor names = ["a"] satisfies string[];
  #open = false;

  open = (): boolean => this.#open && this.names?.length > 1;

  close(anyway: boolean) {
    // want Shop.close.file.[Symbol.dispose]: complexity 1
    using file = { [Symbol.dispose]() {} };
    if (anyway) {
      this.#open = false;
    }
  }
}
