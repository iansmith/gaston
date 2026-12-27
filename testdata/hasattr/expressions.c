/* __builtin_has_attribute: expressions that name nothing. The answers are those of gcc 13
   (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define A __attribute__
[[maybe_unused]] int mu;
[[deprecated("m")]] int dm;
struct [[deprecated]] SDS{int a;} sds;
struct [[gnu::may_alias]] SMA{int a;} sma;
int cf(int) A((const));
int nr(void) A((noreturn));
int f(void) A((weak));
static A((always_inline)) inline int ai(void){return 0;} void uu(void) A((unused));
typedef int IA A((aligned(16)));
IA ia;
const IA cia;
IA*pia;
IA fia(void);
struct S0{int a;};
struct S0 A((may_alias)) s0m;
struct S0 A((aligned(16))) s0a;
int (*cp)(int) A((const,noreturn));
int d2[2] A((aligned(16),unused));
extern int nda A((weak));
int nda;
int (*pw)(void) A((warn_unused_result));
int hot1(void) A((hot));
char sbuf[4] A((nonstring));
struct {char x[3] A((nonstring,aligned(2),deprecated));
int A((unused)) u,v;} ms;
float A((vector_size(16))) fv;
typedef struct {int a;} __attribute__((packed,may_alias)) PMA;
PMA pmav, *ppma;
union U {int a;} A((packed));
union U uu1;
int (*arrf[2])(void) A((noreturn));
enum E{Z}A((aligned(8)));
volatile int vol A((aligned(8)));
int*restrict rp A((aligned(16)));
int main(void){
	NO(mu,unused)
	YES(dm,deprecated)
	YES(dm,deprecated("m"))
	NO(dm,deprecated("n"))
	YES(sds,deprecated)
	YES(struct SDS,deprecated)
	YES(sma,may_alias)
	NO(*cf,const)
	NO(*nr,noreturn)
	YES(*f,weak)
	NO(&f,weak)
	YES(*uu,unused)
	YES((f),weak)
	YES(ai,always_inline)
	NO(ai,artificial)
	YES(IA,aligned)
	YES(IA,aligned(16))
	NO(IA,aligned(8))
	YES(ia,aligned)
	YES(cia,aligned)
	YES(*pia,aligned)
	YES(fia(),aligned)
	YES(fia,aligned)
	NO(s0m,may_alias)
	YES(s0a,aligned)
	YES(cp,const)
	NO(*cp,const)
	NO(cp,noreturn)
	NO(*cp,noreturn)
	YES(d2,unused)
	NO(d2[0],unused)
	YES(nda,weak)
	NO(pw,warn_unused_result)
	YES(*pw,warn_unused_result)
	YES(hot1,hot)
	YES(sbuf,nonstring)
	YES(ms.x,nonstring)
	YES(ms.x,aligned(2))
	YES(ms.x,deprecated)
	YES(ms.u,unused)
	YES(ms.v,unused)
	YES(ms,aligned)
	NO(ms.x[0],aligned)
	YES(fv,vector_size)
	NO(fv[1],vector_size)
	YES(pmav,packed)
	YES(pmav,may_alias)
	NO(ppma->a,may_alias)
	YES(*ppma,packed)
	YES(PMA,packed)
	YES(uu1,packed)
	YES(union U,packed)
	YES(vol,aligned(8))
	YES(rp,aligned)
	NO(1,unused)
	NO(1+1,aligned)
	NO("x",aligned)
	NO((char)1,aligned)
	YES(ia=1,aligned)
	YES((ia),aligned)
	NO(cf(1),const)
	NO(mu,packed)
	NO(mu,vector_size)
	NO(mu,transparent_union)
	NO(f,aligned)
	NO(int,aligned)
	NO(int,packed)
	NO(int*,aligned)
	NO(int(int),noreturn)
	NO(int(*)(int),nonnull)
	YES(enum E,aligned)
	NO(__func__,aligned)
	YES(({ia;}),aligned)
	YES(_Generic(1,int:ia),aligned)
	YES(sma=sma,may_alias)
}
