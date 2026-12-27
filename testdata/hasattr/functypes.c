/* __builtin_has_attribute: the attributes of function types; members of packed structures. The answers are those of gcc 13
   (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define A __attribute__
typedef int I16 A((aligned(16)));
struct P {char c;
int i;
int bf:3;
I16 a;
struct {int x;} n;
int ar[2];
char ca[2];
_Alignas(8) int al;
short s;
char *p;
enum {Q1} e;
long long :0;
} A((packed));
struct P p;
#pragma pack(1)
struct K {char c;
int i;} k;
#pragma pack()
void ff(const char*,...) A((format(printf,1,2),nonnull,sentinel));
typedef void FT(const char*,...) A((format(printf,1,2),nonnull));
FT ft;
FT*pft;
void (*pfn)(const char*,...) A((format(printf,1,2),nonnull));
struct {void (*m)(const char*,...) A((format(printf,1,2),noreturn));} fs;
int *rnn(int) A((returns_nonnull,alloc_size(1),malloc,const));
enum E {EE A((deprecated,unused))};
enum A((deprecated,unused)) ED {ED1};
enum ED ed;
typedef int MA A((may_alias));
MA ma;
const MA cma;
MA*pma;
typedef MA MB;
typedef struct{int v;} A((aligned(16))) SA16;
struct{SA16 x[2];} w;
struct {struct {I16 q;} z;} ww;
union {I16 a;} ui;
int al4 A((aligned(4)));
struct SX{int a;} A((aligned(4)));
struct SX sx;
int arr2[2][2];
typeof(int A((aligned(8)))) tt;
int main(void){
	YES(p,packed)
	YES(p,aligned)
	NO(p.c,packed)
	NO(p.i,packed)
	NO(p.bf,packed)
	NO(p.a,packed)
	YES(p.a,aligned)
	NO(p.n,packed)
	NO(p.ar,packed)
	NO(p.ca,packed)
	NO(p.al,packed)
	YES(p.al,aligned)
	NO(p.s,packed)
	NO(p.p,packed)
	NO(p.e,packed)
	NO(k,packed)
	NO(k.i,packed)
	YES(ff,format)
	YES(*ff,format)
	YES(*ff,nonnull)
	NO(&ff,format)
	YES(FT,format)
	YES(ft,format)
	NO(pft,format)
	YES(*pft,format)
	YES(*pft,nonnull)
	NO(pfn,format)
	YES(*pfn,format)
	NO(pfn,nonnull)
	YES(*pfn,nonnull)
	NO(fs.m,format)
	YES(fs.m,noreturn)
	YES(*fs.m,format)
	YES(typeof(ff),format)
	YES(ff,sentinel)
	YES(typeof(ff),sentinel)
	YES(rnn,returns_nonnull)
	YES(*rnn,returns_nonnull)
	YES(*rnn,alloc_size)
	YES(*rnn,malloc)
	NO(rnn(1),returns_nonnull)
	NO(EE,deprecated)
	NO(EE,unused)
	YES(enum ED,deprecated)
	YES(ed,deprecated)
	YES(ed,unused)
	NO(ED1,deprecated)
	YES(MA,may_alias)
	YES(ma,may_alias)
	YES(cma,may_alias)
	NO(pma,may_alias)
	YES(*pma,may_alias)
	YES(MB,may_alias)
	YES(w,aligned)
	YES(w.x,aligned)
	YES(w.x[0],aligned)
	YES(ww,aligned)
	YES(ww.z,aligned)
	YES(ui,aligned)
	YES(ui,aligned(16))
	NO(ui,aligned(8))
	YES(al4,aligned(4))
	YES(sx,aligned(4))
	YES(tt,aligned)
}
