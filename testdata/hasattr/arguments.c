/* __builtin_has_attribute: with arguments. The answers are those of gcc 13
   (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define A __attribute__
void f1(const char*,...) A((format(printf,1,2)));
void f2(int*,int*) A((access(read_only,1)));
void*f3(int,int) A((alloc_align(1),assume_aligned(16,8),malloc,optimize("O2"),no_sanitize("address","thread"),zero_call_used_regs("used")));

static void gone(int*p){} void ini(void) A((constructor(200),destructor));
void vis(void) A((visibility("hidden"),weak));
extern int xa A((alias("tgt")));
int tgt;
int na A((aligned));
struct {int a A((aligned));
char b A((nonstring));
int fl[] ;} m;
int three A((aligned(8),aligned(16),aligned(4)));
void v2(void) A((section(".text.a"),aligned(64),patchable_function_entry(2,1)));
inline void in1(void);
static A((always_inline)) inline int ai(void){return 0;} void u(void) A((unused,__unused__,__noinline__,noinline));
void g1(int*) A((nonnull(1)));
void g1(int*) A((nonnull));
int*rn(void) A((returns_nonnull));
enum {EN=16};
int en A((aligned(EN)));
 __thread int th A((tls_model("initial-exec")));
int cv A((copy(three)));
int ex A((aligned(1+7)));
_Noreturn void nr(void);
[[noreturn]] void nr2(void);
void nb(void) A((noreturn));
extern int al16 A((aligned(sizeof(long))));
int main(void){ void*p=0;
int cl A((cleanup(gone)))=0;
lab: A((unused));

	YES(f1,format)
	YES(f1,format(printf,1,2))
	YES(f1,format(printf,1,0))
	NO(f1,format(__printf__,1,2))
	NO(f1,format(gnu_printf,1,2))
	NO(f1,format(scanf,1,2))
	YES(f2,access)
	NO(f2,access(read_only,1))
	NO(f2,access(write_only,1))
	NO(f2,access(read_only,2))
	YES(f3,alloc_align)
	YES(f3,alloc_align(1))
	NO(f3,alloc_align(2))
	YES(f3,assume_aligned(16))
	YES(f3,assume_aligned(16,8))
	YES(f3,assume_aligned(8))
	YES(f3,malloc)
	YES(f3,optimize)
	YES(f3,optimize("O2"))
	NO(f3,optimize("O1"))
	YES(f3,no_sanitize)
	YES(f3,zero_call_used_regs("used"))
	NO(f3,zero_call_used_regs("all"))
	YES(ini,constructor)
	YES(ini,constructor(200))
	NO(ini,constructor(201))
	YES(ini,destructor)
	YES(vis,visibility)
	YES(vis,visibility("hidden"))
	NO(vis,visibility("default"))
	YES(xa,alias)
	YES(xa,alias("tgt"))
	NO(xa,alias("x"))
	YES(na,aligned)
	NO(na,aligned(16))
	NO(na,aligned(8))
	YES(m.a,aligned)
	NO(m.a,aligned(16))
	NO(m.b,nonstring)
	NO(three,aligned(4))
	YES(three,aligned(8))
	YES(three,aligned(16))
	NO(three,aligned(32))
	YES(v2,section(".text.a"))
	YES(v2,aligned(64))
	YES(v2,patchable_function_entry(2,1))
	YES(v2,patchable_function_entry(2))
	NO(in1,gnu_inline)
	YES(ai,always_inline)
	YES(u,unused)
	YES(u,noinline)
	YES(u,__noinline__)
	NO(g1,nonnull)
	YES(g1,nonnull(1))
	YES(rn,returns_nonnull)
	YES(en,aligned(EN))
	YES(en,aligned(16))
	YES(th,tls_model)
	YES(th,tls_model("initial-exec"))
	NO(th,tls_model("local-exec"))
	YES(cv,aligned(16))
	NO(cv,aligned(8))
	YES(ex,aligned(8))
	YES(cl,cleanup)
	YES(cl,cleanup(gone))
	YES(nr,noreturn)
	YES(nr2,noreturn)
	YES(nb,noreturn)
	YES(al16,aligned(8))
}
