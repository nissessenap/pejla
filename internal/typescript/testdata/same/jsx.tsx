// JSX, where text can look like code.
export const List = ({ items = [], empty }: Props) => (
  <>

    {items.length > 0 && !empty && (
      <ul className={a && b ? "c" : `d ${e || f}`} data-x="it's" {...rest}>

        Don't && stop // here /* or here
        {items.map((item) => item.ok && <li key={item.id} onClick={() => { if (item) select(item) }}>{item.name || "?"}</li>)}
        {/* a comment */}
      </ul>
    )}
    <ns:tag a:b="1" /> &amp;&amp;
  </>
);

function Generic<T extends object>() {
  const f = <U,>(a: U) => <Other<T> value={a} render={function () { return a || <b>`</b> }} />;
  return f && <Menu.Item>{
    f ? <a /> : null
  }</Menu.Item>;
}
