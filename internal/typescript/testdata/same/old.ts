/// <reference path="a.d.ts" />
// How people wrote TypeScript for versions from 1 to 5.
module Shop {
  export module Cart.Items {
    export function total(items: Array<Item>): number {
      var sum = 0;
      for (var i = 0; i < items.length; i++) { sum += (<any>items[i]).price || 0; }
      return <number>sum;
    }
  }
}
declare module "shop" { export default Shop; }
import legacy = Shop.Cart;
declare var $: any;
const enum Size { Small = 1 << 0, Large = Size.Small | 2 }
abstract class Page {
  public static title: string;
  private _items: { [key: string]: (a: number) => string } = {};
  constructor(@Inject(Http) private http: Http) { }
  protected abstract render(): void;
  load = (id) => { var self = this; return $.get(id).then(function (r) { if (r && r.ok) self.render(); }); }
}
function isPage(a: any): a is Page { with (a) { return title && true } }
var async = 1, of = 2, type = 3, declare = async, namespace = of, yield1 = <T>(a: T) => a;
let sure!: string; sure!.length;
(function () { "use strict"; label: while (type) { break label } })();
Page.prototype.render = function () { delete this.a, void 0 };
