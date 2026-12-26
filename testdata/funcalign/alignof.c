/* _Alignof of a function: what the declarations up to there ask for, at least
   4, also where the compiler needs the value while it reads the declarations;
   and sizeof and _Alignof of the type of a function. */
int printf(const char *, ...);
#define SIZE(e) ((int)sizeof(char[e]))

__attribute__((aligned(64))) void f(void) {}
int a1[_Alignof(f)], a2[__alignof__(*f)];
enum { X = _Alignof(f) };
void plain(void) {}
int low(void) __attribute__((aligned(2)));
int low(void) { return 0; }

int late(void);
int b1[_Alignof(late)];
static int before(void) { return _Alignof(late); }
int late(void) __attribute__((aligned(32)));
int b2[_Alignof(late)];
static int after(void) { return _Alignof(late); }
int late(void) { return 0; }

__attribute__((aligned(64))) int self(void)
{
	static int v[_Alignof(self)];
	enum { Q = _Alignof(self) };
	return SIZE(sizeof v) + Q;
}
typedef int fn(void);
fn viatypedef __attribute__((aligned(32)));
extern __typeof__(self) viatypeof __attribute__((aligned(16)));
int copied(void) __attribute__((copy(self)));
static __attribute__((aligned(128))) int st(void) { return 1; }
_Static_assert(_Alignof(st) == 128 && _Alignof(__typeof__(st)) == 4, "");
struct __attribute__((aligned(32))) sa { int x; };
struct sa result(void) { struct sa s = { SIZE(_Alignof(result)) }; return s; }

int (*p)(void);
fn *q;

int main(void)
{
	int in(void) __attribute__((aligned(512)));
	int u[_Alignof(in)];
	static int s = _Alignof(f);
	printf("%d %d %d %d %d\n", (int)sizeof a1 / 4, (int)sizeof a2 / 4, X, s, (int)sizeof u / 4);
	printf("%d %d %d %d\n", (int)_Alignof(plain), SIZE(_Alignof(plain)), (int)_Alignof(low), SIZE(_Alignof(low)));
	printf("%d %d %d %d\n", (int)sizeof b1 / 4, before(), (int)sizeof b2 / 4, after());
	printf("%d %d %d %d %d %d\n", self(), SIZE(_Alignof(viatypedef)), SIZE(_Alignof(viatypeof)), SIZE(_Alignof(copied)), st(), result().x);
	printf("%d %d %d %d\n", (int)_Alignof(fn), (int)_Alignof(__typeof__(f)), (int)_Alignof(__typeof__(*p)), (int)_Alignof(__typeof__(p)));
	printf("%d %d %d %d\n", (int)sizeof(fn), (int)sizeof(__typeof__(f)), (int)sizeof(__typeof__(*q)), (int)sizeof(__typeof__(&f)));
	return 0;
}
