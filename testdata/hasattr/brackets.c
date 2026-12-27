/* __builtin_has_attribute: attributes in brackets and on enums. The answers are those of gcc 13
   (TestHasAttributeBuiltin). */
#define YES(...) _Static_assert(__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define NO(...) _Static_assert(!__builtin_has_attribute(__VA_ARGS__), #__VA_ARGS__);
#define A __attribute__
struct S {int a;} A((visibility("hidden"),warn_if_not_aligned(8)));
struct S s;
 int w A((unused,unused));
typedef int WT A((warn_if_not_aligned(8)));
WT wt;
int shadow A((unused));
void g(void);
extern void g(void) A((cold));
static int fw(int);
static int A((noinline)) fw(int a){return __builtin_has_attribute(fw,noinline);} enum A((packed,unused)) EP {EP1};
enum EP ep;
enum A((aligned(8))) EA {EA1};
enum EA ea;
struct A((unused)) FS {int A((unused)) x;
int y;} A((deprecated)) fs;
[[gnu::unused]] int b1, b2 [[gnu::deprecated]];
struct [[gnu::unused]] BS {int a [[deprecated]];} bs;
enum [[gnu::unused]] BE {BE1};
int arr[2][2] A((unused));
int prm([[gnu::unused]] int a, int b [[gnu::unused]]){YES(a,unused) YES(b,unused)
return 0;}

int main(void){ prm(1,2);
fw(1);
int shadow=0;

	YES(s,visibility)
	YES(struct S,visibility("hidden"))
	YES(w,unused)
	NO(shadow,unused)
	YES(g,cold)
	YES(ep,packed)
	YES(ep,unused)
	YES(ea,aligned)
	YES(fs,unused)
	YES(fs,deprecated)
	YES(fs.x,unused)
	NO(fs.y,unused)
	YES(b1,unused)
	YES(b2,unused)
	YES(b2,deprecated)
	NO(b1,deprecated)
	YES(bs,unused)
	YES(bs.a,deprecated)
	YES(enum BE,unused)
	YES(arr,unused)
	NO(arr[0],unused)
	NO(arr[0][0],unused)
	NO(&arr,unused)
	NO(sizeof(shadow),unused)
	YES(struct {int a;} A((unused)),unused)
	NO(__typeof__(fs.x),unused)
	YES((&fs)->x,unused)
	YES((*&fs).x,unused)
}
