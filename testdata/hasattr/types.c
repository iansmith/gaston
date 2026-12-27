/* __builtin_has_attribute: typedef names, structures, objects and scopes. The answers are those of gcc 13
   (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define A __attribute__
typedef int TU A((unused));
TU tu;
typedef int TD A((deprecated));
TD td;
typedef int TV A((vector_size(16)));
TV tv;
TV*ptv;
typedef int TW;
TW tw;
struct SU {int a;} A((unused));
struct SU su;
struct SD {int a;} A((deprecated("x")));
struct SD sd;
struct SM {int a;} A((may_alias));
struct SM sm;
typedef struct SM TSM;
struct SI {int a;} A((designated_init));
struct SI si;
union TR {int*a;
long*b;} A((transparent_union));
union TR tr;
typedef union {int*a;
long*b;} TR2 A((transparent_union));
TR2 tr2;
struct S0 {int a;
int A((packed)) b;
short c A((packed));
int d A((unused));
_Alignas(16) int e;
int fl[] A((aligned(8)));} s0;
typedef struct SM SMC;
const struct SM csm;
volatile TU vtu;
_Alignas(32) int al;
_Alignas(1) char al1;
int plain;
struct S0 arr[2];
int va[3] A((aligned(64)));
TV f(void);
TU*ptu;
int*A((aligned(16))) pal;
int*A((may_alias)) pma;
int A((aligned(16)))*pz;
struct SU *psu;
typedef TU TTU;
struct{TU m;
TV v;
struct SM s;} in;
extern int x1;
extern int x1 A((unused));
int x1;

struct A((aligned(1))) S1 {char c;};
struct S1 s1;
struct NA {int A((aligned(16))) q;};
struct NA na;
typedef int F0(int*) A((nonnull));
F0 f0;
typedef int F1(void) A((const,pure,unused,deprecated,warn_unused_result));
F1 f1;
F1*pf1;
void two(int);
void two(int) A((unused));
void lab(void);
int A((const)) cf(int),cg(int);
int m1 A((unused)),m2;
static int sv A((used));
int sec A((section("q")));
typedef enum {E9} A((packed)) TE;
typedef char TA[4] A((aligned(4)));
TA ta;
typedef int const TCA A((aligned(16)));
int par(int p A((unused)), A((unused)) int q, TU r, int n){ int plain A((unused));
{ int plain;
	NO(plain,unused) }
	YES(plain,unused)
	{ extern int x1; YES(x1,unused) }
	{ extern int x1 A((aligned(16))); YES(x1,aligned) }
	YES(x1,aligned) YES(p,unused) YES(q,unused) NO(r,unused) NO(n,unused)
	static int ls A((unused)); YES(ls,unused)
	int v[n] A((aligned(32))); YES(v,aligned(32)) NO(par,noinline)
	return 0;
}
int main(void){ int la A((unused));
par(1,2,3,5);
	NO(TU,unused)
	NO(tu,unused)
	NO(TTU,unused)
	NO(ptu,unused)
	NO(*ptu,unused)
	NO(vtu,unused)
	NO(TD,deprecated)
	NO(td,deprecated)
	YES(TV,vector_size)
	YES(TV,vector_size(16))
	NO(TV,vector_size(8))
	YES(tv,vector_size(16))
	YES(*ptv,vector_size)
	NO(ptv,vector_size)
	YES(f(),vector_size)
	NO(f,vector_size)
	YES(tv+tv,vector_size)
	NO(tv[0],vector_size)
	YES(struct SU,unused)
	YES(su,unused)
	YES(struct SD,deprecated)
	YES(sd,deprecated)
	YES(struct SD,deprecated("x"))
	YES(struct SM,may_alias)
	YES(sm,may_alias)
	YES(TSM,may_alias)
	YES(csm,may_alias)
	YES(si,designated_init)
	YES(struct SI,designated_init)
	YES(union TR,transparent_union)
	YES(tr,transparent_union)
	YES(TR2,transparent_union)
	YES(tr2,transparent_union)
	NO(s0.a,packed)
	YES(s0.b,packed)
	YES(s0.c,packed)
	YES(s0.d,unused)
	YES(s0.e,aligned)
	YES(s0.e,aligned(16))
	YES(s0.fl,aligned)
	YES(s0,aligned)
	NO(s0,packed)
	YES(s0,aligned(16))
	YES(struct S0,aligned)
	NO(arr,packed)
	YES(al,aligned)
	YES(al,aligned(32))
	YES(al1,aligned)
	YES(al1,aligned(1))
	NO(plain,aligned)
	NO(plain,aligned(4))
	YES(va,aligned(64))
	NO(va[0],aligned)
	YES(pal,aligned)
	YES(pma,may_alias)
	NO(*pma,may_alias)
	YES(pz,aligned)
	NO(*pz,aligned)
	YES(*psu,unused)
	NO(psu,unused)
	NO(psu->a,unused)
	NO(in.m,unused)
	YES(in.v,vector_size)
	YES(in.s,may_alias)
	NO(in,may_alias)
	YES(x1,unused)
	YES(s1,aligned)
	YES(struct S1,aligned(1))
	YES(na,aligned)
	YES(struct NA,aligned)
	YES(na.q,aligned)
	YES(F0,nonnull)
	YES(f0,nonnull)
	NO(F1,const)
	NO(F1,pure)
	NO(F1,unused)
	NO(F1,deprecated)
	YES(F1,warn_unused_result)
	NO(f1,const)
	YES(f1,unused)
	YES(f1,warn_unused_result)
	NO(pf1,const)
	NO(pf1,warn_unused_result)
	YES(two,unused)
	YES(cf,const)
	YES(cg,const)
	YES(m1,unused)
	NO(m2,unused)
	YES(sv,used)
	YES(sec,section)
	YES(sec,section("q"))
	NO(sec,section("r"))
	YES(TE,packed)
	YES(ta,aligned)
	YES(TA,aligned)
	NO(ta[0],aligned)
	YES(TCA,aligned)
	NO(E9,packed)
	YES(la,unused)
	NO(TU*,unused)
	NO(TU[2],unused)
	NO(struct SM[2],may_alias)
	YES(int A((aligned(16))),aligned)
	YES(int A((vector_size(16))),vector_size)
	NO(const TU,unused)
	YES(struct A((packed)) {int a;},packed)
	NO(tu++,unused)
	NO((TU)1,unused)
	NO(sm.a,may_alias)
	YES((sm),may_alias)
	NO(tu=1,unused)
	NO(1?tu:tu,unused)
	NO(TD,deprecated("x"))
	NO(typeof(tu),unused)
	NO(typeof(plain),unused)
	YES(typeof(su),unused)
	NO(plain,mode)
	NO(main,noreturn)
	NO(plain,weakref)
	NO(plain,noinline)
}
