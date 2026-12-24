/* A static function that is declared inline is compiled only if something
 * that is compiled refers to it, as under gcc -O0: undef() has no definition,
 * every function that calls it is one that gcc does not emit, and both
 * compilers link this file. The others run: ondemand.want is the output of
 * gcc's program. */
#include <stdio.h>

void undef(int);

static int ran;
static void note(int bit) { ran |= 1 << bit; }

/* Nothing refers to these. */
static inline void unused(void) { undef(1); }
static __inline__ int unused_value(int x) { undef(2); return x; }
static void declared_later(void);
inline void declared_later(void) { undef(3); }
static inline void declared_first(void);
void declared_first(void) { undef(4); }
static __attribute__((always_inline)) void always(void) { undef(5); }
static inline __attribute__((noinline)) void never(void) { undef(6); }
static inline void renamed(void) __asm__("ondemand_renamed");
static inline void renamed(void) { undef(7); }

/* Each refers to the next, and nothing to the first. */
static inline void chain3(void) { undef(8); }
static inline void chain2(void) { chain3(); undef(9); }
static inline void chain1(void) { chain2(); undef(10); }
static inline void itself(int n) { if (n) itself(n - 1); undef(11); }
static inline void each_other_b(int n);
static inline void each_other_a(int n) { if (n) each_other_b(n - 1); undef(12); }
static inline void each_other_b(int n) { if (n) each_other_a(n - 1); undef(13); }
static inline void in_static_local_target(void) { undef(14); }
static inline void in_static_local(void) { static void (*p)(void) = in_static_local_target; p(); }

/* The references to these are in code that is not compiled, or are none. */
static inline void behind_zero(void) { undef(15); }
static inline void behind_known(void) { undef(16); }
static inline void in_sizeof(void) { undef(17); }
static inline void after_return(void) { undef(18); }
static inline void name_only(void) { undef(19); }
static inline void comma_left(void) { undef(20); }
static inline void other_case(void) { undef(21); }
static inline int in_typeof(void) { undef(22); return 0; }

/* These are referred to, each in another way. */
static inline void called(void) { note(0); }
static inline void called_twice(void) { note(1); }
static inline void from_inline(void) { note(2); }
static inline void calls_inline(void) { from_inline(); note(3); }
static inline void defined_below(void);
static inline void in_initializer(void) { note(4); }
void (*pointer)(void) = in_initializer;
static inline void in_static_initializer(void) { note(5); }
static void (*static_pointer)(void) = in_static_initializer;
static inline void in_table_a(void) { note(6); }
static inline void in_table_b(void) { note(7); }
static struct { const char *name; void (*fn)(void); } table[] = {{"a", in_table_a}, {"b", in_table_b}};
static inline void in_literal(void) { note(8); }
void (**literal)(void) = (void (*[])(void)){in_literal};
static inline void address_taken(void) { note(9); }
static inline void in_local_static(void) { note(10); }
static inline void through_star(void) { note(11); }
static inline void in_conditional(void) { note(12); }
static inline void alias_target(void) { note(13); }
void alias_name(void) __attribute__((alias("alias_target")));
static inline void alias_target_renamed(void) __asm__("ondemand_symbol");
static inline void alias_target_renamed(void) { note(14); }
void alias_of_symbol(void) __attribute__((alias("ondemand_symbol")));
static inline int recursive(int n) { return n < 2 ? n : recursive(n - 1) + recursive(n - 2); }
static inline __attribute__((always_inline)) void always_called(void) { note(15); }
static inline void from_plain_static(void) { note(16); }
static void plain_static(void) { from_plain_static(); }
static inline void counted(void) { note(17); }
static inline void passed(void) { note(18); }
static void call(void (*fn)(void)) { fn(); }
static inline void returned(void) { note(19); }
static void (*give(void))(void) { return returned; }
static inline void assigned(void) { note(20); }
static inline __attribute__((used)) void kept(void) { note(30); }

/* A static function that is not inline is compiled, used or not, and what
 * it calls with it. */
static inline void from_unused_static(void) { note(31); }
static void unused_static(void) { from_unused_static(); }

static int reached(int argc)
{
	static void (*local)(void) = in_local_static;
	void (*p)(void) = address_taken;
	void (*q)(void);

	called();
	called_twice(); called_twice();
	calls_inline();
	defined_below();
	pointer(); static_pointer(); table[0].fn(); table[1].fn(); literal[0]();
	p(); local(); (*through_star)(); (argc ? in_conditional : in_conditional)();
	alias_name(); alias_of_symbol();
	always_called(); plain_static(); call(passed); give()(); counted();
	q = assigned; q();

	if (0) behind_zero();
	if (argc && 0) behind_known();
	(void)sizeof(in_sizeof(), 1);
	(void)name_only; &name_only; name_only;
	(comma_left, argc);
	switch (2) { case 1: other_case(); break; case 2: break; }
	{ __typeof__(in_typeof()) v = 0; (void)v; }
	return recursive(10);
	after_return();
}

static inline void defined_below(void) { note(21); }

int main(int argc, char **argv)
{
	int fib = reached(argc);
	printf("%d %#x\n", fib, ran);
	return 0;
}
