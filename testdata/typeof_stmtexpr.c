/* Statement expressions as operands of typeof and sizeof where the type or the
   size is needed while the program is parsed. The operands are not evaluated,
   and what they declare hides nothing outside of them. */
int printf(const char*,...);
#define T(x) _Generic(x,char:"char",short:"short",int:"int",long:"long",double:"double",char*:"char*",float:"float",default:"other")
long q; int calls; static int f(void){calls++;return 1;}
static void types(void) {
 int n=5; double q;
 struct { typeof(({ int x; x; })) m; } s;
 struct { typeof(({ short q=1; q; })) m; } s1;
 struct { typeof(({ char *q; { short q; q; } q; })) m; } s2;
 struct { typeof(({ short q; { char *q; q; } q; })) m[3]; } s3;
 struct { typeof(({ f(); q; })) *m; typeof(q) k; } s4;
 struct { typeof(({ struct in { char c[7]; } v; v; })) m; char e; } s5;
 struct { typeof(({ float r=0; for(int i=0;i<3;i++) r+=i; if(r>1) f(); r; })) m; } s6;
 struct { typeof(({ typeof(({ long z; z; })) y; y; })) m; } s7;
 struct { typeof(({ int a[n]; a[0]; })) m; } s8;
 struct { typeof(({ static char k; k; })) m; } s9;
 struct { typeof(({ goto l; l: 3L; })) m; } s10;
 struct { typeof(({ enum { AA=3 } e; (char)AA; })) m; } s11;
 struct { typeof(({ typedef short TT; TT t; t; })) m; } s12;
 struct { typeof(({ switch(n){case 1: break; default: f();} while(0); &n; })) m; } s13;
 struct { typeof(({ extern int calls; calls; })) m : 3; } s14; 
 struct { typeof(({ (void)0; (struct {int a,b;}){1,2}; })) m; } s15;
 void pr(typeof(({ short z; z; })) p, int k);
 typeof(({ long z; z; })) (*fp)(typeof(({ char *z; z; })));
 struct { typeof(({ struct in2 { char c[3]; } v; struct { int a[n]; struct in2 x; } w; w; })) m; typeof(({ struct { struct { union { char z; long y; } u; } q; } v; v.q.u; })) k, *kp, ka[2]; } s16;
 s16.ka[1].y=4; s16.kp=s16.ka; s15.m.b=9; s5.m.c[6]=3;
 void pq(typeof(({ struct loc { int i; } v; v; })) *p, typeof(({ union { int i[4]; } v; &v; })) r);
 for(int i=0;i<2;i++) { struct { typeof(({ struct { int i,j; } v; v; })) m; } in={{i,2}}; if(i) printf("%d %d %zu %ld %d\n",in.m.i,in.m.j,sizeof s16,s16.kp[1].y,s15.m.b+s5.m.c[6]); }
 if(n) { struct { typeof(({ struct { int i,j,k; } v; v; })) m; } in; printf("%zu\n",sizeof in); }
 printf("%s %s %s %s %s %s %zu %s %s %s\n",T(s.m),T(s1.m),T(s2.m),T(s3.m[0]),T(*s4.m),T(s4.k),sizeof s5,T(s6.m),T(s7.m),T(s8.m));
 printf("%s %s %s %s %zu %zu %zu\n",T(s9.m),T(s10.m),T(s11.m),T(s12.m),sizeof s13,sizeof s14,sizeof s15);
 printf("%d %s %d\n",calls,T(fp(0)),(int)sizeof(typeof(pr)*));
}
int ee = 1;
static void names(void) { int n=3; double q=1;
 struct { typeof(({ short q; q; })+q) m; typeof((({ char *q; q; }), q)) n; typeof(({ extern int ee; { long ee=2; ee; } ee; })) o; typeof(({ short a; ({ char *a; a; }); a; })) p; } s;
 typeof(({ char *w; { short w; } w; })) d; typeof(({ char q[7]; { long q[n]; } &q; })) *arr; typedef typeof(({ char q; { long q; } q; })) TD;
 extern typeof(({ int q; { char q; } q; })) ee;
 int z[sizeof(({ char q; { long q; } q; }))]; static int zz[sizeof(({ char q; { long q; } q; }))];
 struct { typeof(({ int a[n]; { char a; } a; })) p; typeof(({ int a[n][2]; { char a; } &a; })) p2;} v;
 printf("%s %s %s %s %s %zu %zu %s %zu %zu %zu\n",T(s.m),T(s.n),T(s.o),T(s.p),T(d),sizeof **arr,sizeof(TD),T(ee),sizeof z,sizeof zz,sizeof *v.p2); }
static int sizes(int n){ enum { A = sizeof(({ short q; q; })) }; _Static_assert(A==2,""); switch(n){ case sizeof(({ int q; q; })): return 1; } int v[({ int k=n; k+1; })]; struct { int b : sizeof(({ short q; q; })); int w[sizeof(({long q;q;}))]; } s; _Static_assert(sizeof s==36,""); return sizeof v; }
int main(void) {
 types();
 names();
 printf("%d %d\n", sizes(4), sizes(5));
 return 0;
}
