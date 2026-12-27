/* __builtin_has_attribute: arguments of attributes given together or in two declarations. The answers are those of gcc 13
   (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define A __attribute__
struct S{int a;} A((aligned));
struct S s;
void *f(int,int,char*) A((assume_aligned(16),alloc_size(1,2),patchable_function_entry(2,1),zero_call_used_regs("all")));
void*f2(int,int) A((assume_aligned(16,8),alloc_size(1)));
int v A((aligned(8)));int v A((aligned(4)));
void g(const char*,...) A((__format__(__printf__,1,2),sentinel(1)));
void ct(void) A((constructor,destructor(300)));
void nn(int*,int*,int*) A((nonnull(1),nonnull(3)));
struct P{char c A((packed));
int b:3 A((packed));
char d[2] A((packed));
struct{int q;}e A((packed));
} p;
enum E{Z}A((aligned(8),packed));
enum A((aligned(8))) E2{Z2};
void opt(void) A((optimize(2)));
void o2(void) A((optimize("O2","unroll-loops")));
int al A((aligned));
void oh(void) A((error("a" "b")));
typedef int T A((aligned(2)));
T t;
T A((aligned(64))) t64;
void tg(void) A((target("arch=armv8-a")));void fa(char*) A((access(__read_only__,1)));
int main(void){
	YES(s,aligned(16))
	NO(s,aligned(8))
	NO(struct S,aligned(16))
	NO(f,assume_aligned(32))
	YES(f,assume_aligned(16,1))
	YES(f2,assume_aligned(16))
	YES(f2,assume_aligned(16,0))
	NO(f,alloc_size(3))
	YES(f,alloc_size(2,1))
	NO(f2,alloc_size(2))
	YES(f2,alloc_size(1,2))
	NO(f,patchable_function_entry(3))
	YES(f,patchable_function_entry(1))
	YES(f,patchable_function_entry(2,0))
	YES(f,patchable_function_entry(2,1))
	YES(v,aligned(8))
	YES(v,aligned(4))
	YES(g,format(printf,1,2))
	NO(g,format(__printf__,1,2))
	YES(g,sentinel(1))
	NO(g,sentinel(0))
	YES(g,sentinel)
	NO(ct,constructor(65535))
	YES(ct,destructor(300))
	YES(ct,destructor(0x12c))
	YES(nn,nonnull(1))
	YES(nn,nonnull(3))
	NO(nn,nonnull(2))
	YES(nn,nonnull(1,3))
	NO(nn,nonnull)
	YES(p.c,packed)
	YES(p.b,packed)
	YES(p.d,packed)
	YES(p.e,packed)
	YES(enum E,aligned(8))
	NO(enum E,aligned(4))
	NO(enum E,aligned(1))
	NO(enum E,packed)
	YES(enum E2,aligned)
	YES(opt,optimize(2))
	NO(opt,optimize("O2"))
	NO(opt,optimize("2"))
	YES(o2,optimize("O2"))
	YES(o2,optimize("O2","unroll-loops"))
	YES(o2,optimize("unroll-loops"))
	NO(al,aligned(16))
	YES(oh,error("ab"))
	NO(oh,error("a"))
	YES(oh,error)
	YES(t,aligned(2))
	YES(t64,aligned(2))
	YES(t64,aligned(64))
	YES(tg,target("arch=armv8-a"))
	NO(tg,target("arch=armv8.1-a"))
	NO(fa,access(read_only,1))
	YES(fa,access)
	YES(f,zero_call_used_regs("all"))
}
