/* __builtin_has_attribute: structures that are defined already; functions with an aligned result. The answers are those of gcc 13
   (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define A __attribute__
struct S0{int a;};
struct S0 v1 A((may_alias));
struct S0 A((may_alias)) v2;
struct S0 A((unused)) v3;
A((may_alias)) struct S0 v4;
struct S0 A((unused)) v5, v6 A((deprecated));
int A((may_alias)) i1;
A((unused)) int i2,i3;
enum E0{Q0};
enum E0 A((may_alias)) e1;
enum E0 A((unused)) e2;
struct S0 A((unused)) *p1;
struct S0 A((may_alias)) *p2;
typedef struct S0 TS;
TS A((may_alias)) v7;
struct S0 A((may_alias)) fs(void);
struct {int A((may_alias)) m;
struct S0 A((may_alias)) n;
struct S0 A((unused)) o;
struct S0 q A((may_alias));} mm;
typedef int IA A((aligned(16)));
IA fia(void);
IA*fpia(void);
IA (*pfia)(void);
typedef struct{int a;}A((aligned(16))) SA;
SA fsa(void);
typedef int V4 A((vector_size(16)));
V4 fv(void);
typedef int IM A((may_alias));
IM fim(void);
struct SU{int a;}A((unused));
struct SU fsu(void);
struct SU *psu;
typedef int FI(void);
FI*pfi A((format(printf,1,0)));
typedef void VA(const char*,...) A((sentinel));
VA va;
VA*pva;
void (*pv2)(const char*,...) A((sentinel));
void nn(int*,int*,int*) A((nonnull(1)));
int ga A((aligned(8),aligned(16)));
int gb A((copy(ga)));
int gc A((aligned(16),aligned(8)));
int gd A((copy(gc)));
struct PA{char c;
int n A((aligned(8)));}A((packed,aligned(4)));
struct PA pa;
struct PB{int n A((aligned(8)));};
struct PB pb;

int main(void){
	NO(v1,may_alias)
	NO(v2,may_alias)
	YES(v3,unused)
	NO(v4,may_alias)
	YES(v5,unused)
	YES(v6,unused)
	YES(v6,deprecated)
	NO(v5,deprecated)
	YES(i1,may_alias)
	YES(i2,unused)
	YES(i3,unused)
	NO(e1,may_alias)
	YES(e2,unused)
	YES(p1,unused)
	YES(p2,may_alias)
	NO(v7,may_alias)
	YES(fs,may_alias)
	YES(mm.m,may_alias)
	NO(mm.n,may_alias)
	YES(mm.o,unused)
	NO(mm.q,may_alias)
	YES(fia,aligned)
	YES(fia,aligned(16))
	YES(*fia,aligned)
	YES(fpia,aligned)
	NO(pfia,aligned)
	NO(*pfia,aligned)
	NO(IA(void),aligned)
	NO(fsa,aligned)
	NO(fsa,aligned(16))
	NO(fsa,aligned(4))
	NO(fv,vector_size)
	NO(fim,may_alias)
	NO(fsu,unused)
	YES(va,sentinel)
	YES(*pva,sentinel)
	YES(*pv2,sentinel)
	NO(pv2,sentinel)
	YES(VA,sentinel)
	YES(nn,nonnull(1,2))
	YES(nn,nonnull(2,1))
	NO(nn,nonnull(2,3))
	NO(gb,aligned(8))
	YES(gb,aligned(16))
	NO(gc,aligned(8))
	NO(gd,aligned(8))
	YES(gd,aligned(16))
	YES(pa,aligned(4))
	YES(pa,aligned(8))
	NO(struct PA,aligned(8))
	YES(struct PA,aligned(4))
	YES(pa.n,aligned(8))
	YES(struct PB,aligned(8))
	NO(struct PB,aligned(4))
	YES(pb,aligned(8))
	YES(typeof(pa),aligned(4))
	NO(typeof(pa),aligned(8))
	NO(typeof(fia),aligned)
	YES(typeof(*psu),unused)
	NO(IA,aligned(4))
	NO(struct PA[2],aligned(4))
	YES(struct PA[2],aligned)
	YES(const struct PA,packed)
	YES(const struct PA,aligned(4))
}
