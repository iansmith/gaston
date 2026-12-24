// The attributes that change the layout, the symbols or the code, in the
// places where [[gnu::a]] and __attribute__((a)) mean the same: before the
// declaration, after the name of an object or a member, and after struct.
// (After the parameters of a function [[gnu::a]] is for the type of the
// function, and is ignored.) A(a) is the attribute a in one of the two ways
// of writing it: brackets.c, old.c.
#include <stdio.h>
#include <stdlib.h>

struct A(packed) pk { char c; int i; };
struct A(aligned(16)) al { char c; };
struct mem { char c; int i A(packed); char d; long l A(aligned(32)); };
A(aligned(64)) char buf;
char buf2 A(aligned(64));
A(mode(DI)) int wide;
int narrow A(mode(QI));
typedef int word A(mode(HI));

A(section("mysec")) int in_section = 7;
int in_section2 A(section("mysec")) = 8;
extern int __start_mysec[], __stop_mysec[];

A(weak) int absent(void);
A(weak) int present(void) { return 5; }

A(visibility("hidden")) int hidden(int x) { return x * 2; }

static int order;
A(constructor) static void first(void) { order = order * 10 + 1; }
A(constructor) static void second(void) { order = order * 10 + 2; }
A(destructor) static void last(void) { printf("destructor\n"); }

A(used) static int kept = 9;

int target(int x) { return x + 40; }
A(alias("target")) int other(int x);
extern int target_object;
int target_object = 6;
extern int other_object A(alias("target_object"));

static void release(int *p) { printf("release %d\n", *p); }

A(noreturn) static void stop(int status);
static void stop(int status) { exit(status); }

A(always_inline) static inline int twice(int x) { return 2 * x; }

// Without gnu_inline no function is defined here, and nothing is linked.
A(gnu_inline) inline int plus1(int x) { return x + 1; }

A(returns_twice) int again(int x);
int again(int x) { return x; }

int main(void) {
	printf("packed %zu %zu aligned %zu %zu\n", sizeof(struct pk), _Alignof(struct pk),
		sizeof(struct al), _Alignof(struct al));
	printf("member %zu %zu %zu %zu\n", sizeof(struct mem), _Alignof(struct mem),
		__builtin_offsetof(struct mem, i), __builtin_offsetof(struct mem, l));
	printf("object %d %d\n", (int)((unsigned long)&buf % 64), (int)((unsigned long)&buf2 % 64));
	printf("mode %zu %zu %zu\n", sizeof wide, sizeof narrow, sizeof(word));
	printf("section %d %d %d\n", (int)(__stop_mysec - __start_mysec), __start_mysec[0], __start_mysec[1]);
	printf("weak %d %d\n", absent == 0, present());
	printf("hidden %d constructor %d used %d\n", hidden(4), order, kept);
	printf("alias %d %d %d\n", other(2), other_object, other == target);
	{
		A(cleanup(release)) int a = 1;
		int b A(cleanup(release)) = 2;
		printf("cleanup %d\n", a + b);
	}
	printf("inline %d %d %d\n", twice(4), plus1(4), again(4));
	stop(0);
}
