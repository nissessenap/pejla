import org.antlr.v4.runtime.*; import org.antlr.v4.runtime.atn.*; import java.nio.file.*; import java.util.*; import java.util.concurrent.*; import java.util.concurrent.atomic.*;
public class H { // lexer parser rule list timeoutSeconds
 public static void main(String[] a) throws Exception {
  var L=Class.forName(a[0]).getConstructor(CharStream.class); var P=Class.forName(a[1]).getConstructor(TokenStream.class); var R=Class.forName(a[1]).getMethod(a[2]);
  var files=Files.readAllLines(Path.of(a[3])); long limit=Long.parseLong(a[4])*1000;
  var ok=new AtomicInteger(); var bad=new AtomicInteger(); var slow=new AtomicInteger(); long t0=System.currentTimeMillis();
  var q=new ConcurrentLinkedQueue<>(files); var out=Collections.synchronizedList(new ArrayList<String>()); var ths=new ArrayList<Thread>();
  for(int i=0;i<4;i++){ var th=new Thread(null,()->{ String f; while((f=q.poll())!=null){ final String ff=f; String[] err={null}; long s=System.currentTimeMillis();
    class Late extends RuntimeException{}
    try{ var el=new BaseErrorListener(){ public void syntaxError(Recognizer<?,?> r,Object o,int l,int c,String m,RecognitionException e){ if(err[0]==null) err[0]=l+":"+c+" "+m; throw new org.antlr.v4.runtime.misc.ParseCancellationException(); } };
     var lx=(Lexer)L.newInstance(CharStreams.fromPath(Path.of(ff))); lx.removeErrorListeners(); lx.addErrorListener(el);
     var ts=new CommonTokenStream(lx); var p=(Parser)P.newInstance(ts); p.removeErrorListeners(); p.addErrorListener(el);
     R.invoke(p);
     if(ts.LA(1)!=Token.EOF && err[0]==null) err[0]="stopped early at line "+ts.LT(1).getLine();
    }catch(Throwable e){ if(err[0]==null){ Throwable c=e; while(c.getCause()!=null)c=c.getCause(); err[0]=c.toString(); } }
    long d=System.currentTimeMillis()-s; if(d>limit) slow.incrementAndGet();
    if(err[0]==null) ok.incrementAndGet(); else bad.incrementAndGet();
    out.add((err[0]==null?"OK":"BAD")+"\t"+d+"\t"+ff+"\t"+(err[0]==null?"":err[0].replaceAll("\\s+"," ").substring(0,Math.min(120,err[0].replaceAll("\\s+"," ").length()))));
  }},"w",1L<<29); ths.add(th); th.setDaemon(true); th.start(); }
  long end=t0+Long.parseLong(a[5])*1000; for(var th:ths) th.join(Math.max(1,end-System.currentTimeMillis()));
  Files.write(Path.of(a[3]+"."+a[6]),out);
  System.out.printf("%s: %d of %d files read, %d rejected, %d not finished, %d took over %ss each, %.1f s%n",a[6],ok.get(),files.size(),bad.get(),files.size()-ok.get()-bad.get(),slow.get(),a[4],(System.currentTimeMillis()-t0)/1000.0);
  System.exit(0);
 }}
