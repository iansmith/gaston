/* __builtin_has_attribute: variables, functions, types and members. The answers are those of gcc 13
   (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
void abort(void);
int foo(int);
int r1(void) __attribute__((weak));
int r1(void) __attribute__((aligned(32),pure));
int r1(void){return 1;}
extern int e1 __attribute__((aligned(8)));
int e1 __attribute__((aligned(32)));
_Noreturn void n1(void);
[[gnu::const]] int c1(int);
[[nodiscard]] int nd(void);
[[deprecated]] int dd;
[[noreturn]] void nn(void);
[[gnu::aligned(16)]] int ga;
typedef int I16 __attribute__((aligned(16),may_alias));
I16 vi;
typedef I16 J;
J vj;
typedef struct {int x;} __attribute__((aligned(16))) SA;
SA sa;
typedef SA SB;
SA *psa;
SA asa[2];
const SA csa;
struct __attribute__((packed,aligned(4))) PA { char c;
I16 m;
int n __attribute__((aligned(8),deprecated));
int bf:3;
} pa;
struct PA *ppa;

void nr(int*a,int*b) __attribute__((nonnull));
void n12(int*,int*) __attribute__((nonnull(1,2)));
void*as(int,int) __attribute__((alloc_size(1,2)));
void ctor(void) __attribute__((constructor));
int sec(void) __attribute__((section("a""b")));
typedef void FT(void) __attribute__((noreturn));
FT ft;
FT *pft;
void (*pfn)(void) __attribute__((noreturn));

#pragma GCC visibility push(hidden)
int pv;

#pragma GCC visibility pop
typedef enum __attribute__((packed)) {E1} PE;
PE pe;
enum E2 {E3 __attribute__((deprecated))};
int un __attribute__((unused));
 extern inline __attribute__((gnu_inline,always_inline,artificial)) int gi(void){return 1;}
void*__attribute__((malloc)) mm(void);
int __attribute__((vector_size(8))) v8;
int dp(void) __attribute__((deprecated("a"),warn_unused_result));
static int st(void) __attribute__((noinline,noclone,used,cold));
static int st(void){return 0;} void snt(int,...) __attribute__((sentinel));
int al8 __attribute__((aligned(1+7)));
int cp __attribute__((copy(al8)));
int common __attribute__((nocommon));
char ns[4] __attribute__((nonstring));
int ret2(void) __attribute__((returns_twice,leaf,nothrow));
int main(void){ int loc __attribute__((aligned(16),unused));
register int rg asm("x9");
	YES(r1,weak)
	YES(r1,aligned)
	YES(r1,aligned(32))
	YES(r1,pure)
	YES(e1,aligned(8))
	YES(e1,aligned(32))
	YES(n1,noreturn)
	YES(c1,const)
	NO(nd,warn_unused_result)
	YES(dd,deprecated)
	YES(nn,noreturn)
	YES(ga,aligned(16))
	YES(I16,may_alias)
	YES(vi,aligned)
	YES(vi,aligned(16))
	YES(vi,may_alias)
	YES(J,aligned)
	YES(vj,aligned(16))
	YES(sa,aligned)
	YES(SA,aligned)
	YES(SA,aligned(16))
	YES(SB,aligned)
	YES(*psa,aligned)
	YES(asa,aligned)
	YES(asa[0],aligned)
	YES(csa,aligned)
	YES(const SA,aligned)
	NO(psa,aligned)
	YES(struct PA,packed)
	YES(struct PA,aligned(4))
	YES(pa,aligned(4))
	NO(pa.c,packed)
	YES(pa.m,aligned)
	YES(pa.n,aligned(8))
	YES(pa.n,deprecated)
	NO(pa.bf,packed)
	YES(ppa->n,aligned)
	NO(ppa->n,packed)
	YES(*ppa,packed)
	YES(nr,nonnull)
	YES(nr,nonnull(1))
	NO(n12,nonnull)
	YES(n12,nonnull(1))
	YES(n12,nonnull(2))
	YES(n12,nonnull(1,2))
	YES(as,alloc_size(1))
	YES(as,alloc_size(1,2))
	YES(as,alloc_size(2))
	YES(ctor,constructor)
	NO(ctor,constructor(1000))
	YES(sec,section("ab"))
	NO(FT,noreturn)
	NO(ft,noreturn)
	NO(pft,noreturn)
	NO(*pft,noreturn)
	YES(pfn,noreturn)
	NO(*pfn,noreturn)
	NO(pv,visibility)
	NO(pv,visibility("hidden"))
	YES(PE,packed)
	YES(pe,packed)
	NO(E3,deprecated)
	YES(gi,gnu_inline)
	YES(gi,always_inline)
	YES(gi,artificial)
	YES(mm,malloc)
	YES(v8,vector_size)
	YES(v8,vector_size(8))
	NO(dp,deprecated("b"))
	YES(dp,deprecated("a"))
	YES(dp,warn_unused_result)
	YES(st,noinline)
	YES(st,noclone)
	YES(st,used)
	YES(st,cold)
	NO(st,hot)
	YES(snt,sentinel)
	NO(snt,sentinel(0))
	NO(snt,sentinel(1))
	YES(al8,aligned(8))
	YES(cp,aligned(8))
	NO(cp,copy)
	YES(common,nocommon)
	YES(ns,nonstring)
	YES(ret2,returns_twice)
	YES(ret2,leaf)
	YES(ret2,nothrow)
	YES(loc,aligned)
	YES(loc,unused)
	YES(abort,noreturn)
	NO(foo,noreturn)
	NO(int,may_alias)
	YES(un,__unused__)
	NO(loc+1,unused)
	NO(n1(),noreturn)
	NO(psa->x,aligned)
	NO(3,packed)
	NO("a",nonstring)
	NO(&pa,packed)
	YES((struct PA){0},packed)
	NO((SA*)0,aligned)
	YES(vi++,aligned)
	YES((0,vi),aligned)
	NO(sizeof(int),aligned)
}
