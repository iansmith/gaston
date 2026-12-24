/* A call of a function that is declared not to return ends the flow of
 * control, as under gcc -O0, which builds the flow graph first: what follows
 * the call is not compiled. undef() has no definition, and both compilers
 * link this file. calls.want is the output of gcc's program. */
#include <setjmp.h>
#include <stdio.h>

int undef(int);

static jmp_buf env;
static int calls;

/* Every way to say it. */
__attribute__((noreturn)) void before(int);
void after(int) __attribute__((noreturn));
void underscores(int) __attribute__((__noreturn__));
extern void first(int), second(int) __attribute__((noreturn));
__attribute__((noreturn)) void both1(int), both2(int);
_Noreturn void keyword(int);
void _Noreturn keyword_inside(int);
[[noreturn]] void standard(int);
[[__noreturn__]] void standard_underscores(int);
[[_Noreturn]] void standard_keyword(int);
[[gnu::noreturn]] void gnu(int);
[[__gnu__::__noreturn__]] void gnu_underscores(int);
[[deprecated("a]]b"), noreturn]] void listed(int);
void declarator [[noreturn]] (int);
typedef void fn(int);
fn through_typedef __attribute__((noreturn));
void later(int);
static void in_block(int);
static __attribute__((noreturn, cold)) void defined(int v);

/* An attribute that conflicts with it and comes first wins over GNU's
 * noreturn, but not over the standard one or the keyword. */
__attribute__((const, noreturn)) int conflict(int);
__attribute__((pure)) int conflict_later(int);
__attribute__((noreturn)) int conflict_later(int);
__attribute__((noreturn, const)) void first_wins(int);
__attribute__((noreturn)) int declarator_first(int) __attribute__((pure));
__attribute__((pure)) void declarator_wins(int) __attribute__((noreturn));
__attribute__((malloc)) _Noreturn void *keyword_wins(int);
[[gnu::const]] [[noreturn]] void standard_wins(int);

/* What follows the call. */
static void statements(int x)
{
	switch (x) {
	case 0: before(x); undef(0);
	case 1: after(x); undef(1); break;
	case 2: underscores(x); undef(2);
	case 3: second(x); undef(3);
	case 4: both1(x); undef(4);
	case 5: both2(x); undef(5);
	case 6: keyword(x); undef(6);
	case 7: keyword_inside(x); undef(7);
	case 8: standard(x); undef(8);
	case 9: standard_underscores(x); undef(9);
	case 10: standard_keyword(x); undef(10);
	case 11: gnu(x); undef(11);
	case 12: gnu_underscores(x); undef(12);
	case 13: listed(x); undef(13);
	case 14: declarator(x); undef(14);
	case 15: through_typedef(x); undef(15);
	case 16: later(x); undef(16); /* the declaration that says so follows */
	case 17: in_block(x); undef(17);
	case 18: defined(x); undef(18);
	case 19: (keyword)(x); undef(19);
	case 20: first_wins(x); undef(20);
	case 21: declarator_wins(x); undef(21);
	case 22: keyword_wins(x); undef(22);
	case 23: standard_wins(x); undef(23);
	}
	printf(" end");
}

/* These return. */
static void returning(int x)
{
	first(x);
	printf(" first");
	printf(" %d", conflict(x));
	printf(" %d", conflict_later(x));
	printf(" %d", declarator_first(x));
}

_Noreturn void later(int);

/* The expression that the call is part of, and the statement that this is
 * part of. */
static int expressions(int x)
{
	int v = 7;

	switch (x) {
	case 0: v = (printf(" comma"), keyword(x), 20); undef(21); break;
	case 1: x ? keyword(1) : gnu(2); undef(22); break;
	case 2: v = 1 ? (keyword(x), 1) : 2; undef(23); break;
	case 3: v = 0 ? 2 : (keyword(x), 1); undef(24); break;
	case 4: (void)(1 && (keyword(x), 1)); undef(25); break;
	case 5: (void)(0 || (keyword(x), 1)); undef(26); break;
	case 6: v += (keyword(x), 1) + v; undef(27); break;
	case 7: v = -(keyword(x), 1); undef(28); break;
	case 8: printf(" %d", (keyword(x), 1)); undef(29); break;
	case 9: (void)(long)(keyword(x), 1); undef(30); break;
	case 10: (&v)[(keyword(x), 0)] = 2; undef(31); break;
	case 11: if ((keyword(x), 1)) undef(32); else undef(33); undef(34); break;
	case 12: while ((keyword(x), 1)) undef(35); undef(36); break;
	case 13: for (; (keyword(x), 1); undef(37)) undef(38); undef(39); break;
	case 14: for (keyword(x);; undef(40)) undef(41); undef(42); break;
	case 15: for (int i = (keyword(x), 1); i; undef(43)) undef(44); undef(45); break;
	case 16: switch ((keyword(x), 1)) { case 1: undef(46); break; default: undef(47); } undef(48); break;
	case 17: { int w = (keyword(x), 1); undef(49 + w); } undef(50); break;
	case 18: { int w[2] = { 1, (keyword(x), 1) }; undef(51 + w[0]); } break;
	case 19: do printf(" do"); while ((keyword(x), 1)); undef(52); break;
	case 20: if (x) keyword(x); else gnu(x); undef(53); break;
	case 21: { keyword(x); undef(54); } undef(55); break;
	case 22: if (x) { keyword(x); undef(56); } printf(" not reached"); break;
	/* Not every execution calls it in these. */
	case 23: (void)(x && (keyword(x), 1)); printf(" and"); break;
	case 24: (void)(x == 24 || (keyword(x), 1)); printf(" or"); break;
	case 25: v = x ? 3 : (keyword(x), 1); printf(" cond"); break;
	case 26: (void)sizeof(keyword(x), 1); printf(" sizeof"); break;
	case 27: v = __builtin_constant_p((keyword(x), 1)); printf(" builtin"); break;
	case 28: if (x == 0) keyword(x); printf(" if"); break;
	case 29: while (x == 0) keyword(x); printf(" while"); break;
	}
	return v;
}

/* A label after the call is reached all the same. */
static void labels(int x)
{
	if (x)
		goto in;
	keyword(x);
	undef(60);
in:
	printf(" in");
	if (x == 1)
		goto arm;
	if ((keyword(x), 1)) {
		undef(61);
	arm:
		printf(" arm");
	}
	printf(" out");
}

int main(void)
{
	for (volatile int x = 0; x < 24; x++) {
		if (setjmp(env) == 0)
			statements(x);
		printf("\n");
	}
	if (setjmp(env) == 0)
		returning(1);
	printf("\n");
	for (volatile int x = 0; x < 30; x++) {
		if (setjmp(env) == 0)
			printf(" = %d", expressions(x));
		printf("\n");
	}
	for (volatile int x = 0; x < 3; x++) {
		if (setjmp(env) == 0)
			labels(x);
		printf("\n");
	}
	printf("%d calls\n", calls);
	return 0;
}

static _Noreturn void leave(const char *name, int v)
{
	calls++;
	printf(" %s(%d)", name, v);
	longjmp(env, 1);
}

static void in_block(int v)
{
	extern void in_block(int) __attribute__((noreturn));
	leave("in_block", v);
}

void before(int v) { leave("before", v); }
void after(int v) { leave("after", v); }
void underscores(int v) { leave("underscores", v); }
void first(int v) { printf(" first(%d)", v); }
void second(int v) { leave("second", v); }
void both1(int v) { leave("both1", v); }
void both2(int v) { leave("both2", v); }
void keyword(int v) { leave("keyword", v); }
void keyword_inside(int v) { leave("keyword_inside", v); }
void standard(int v) { leave("standard", v); }
void standard_underscores(int v) { leave("standard_underscores", v); }
void standard_keyword(int v) { leave("standard_keyword", v); }
void gnu(int v) { leave("gnu", v); }
void gnu_underscores(int v) { leave("gnu_underscores", v); }
void listed(int v) { leave("listed", v); }
void declarator(int v) { leave("declarator", v); }
void through_typedef(int v) { leave("through_typedef", v); }
void later(int v) { leave("later", v); }
static void defined(int v) { leave("defined", v); }
int conflict(int v) { return v + 10; }
int conflict_later(int v) { return v + 20; }
void first_wins(int v) { leave("first_wins", v); }
int declarator_first(int v) { return v + 30; }
void declarator_wins(int v) { leave("declarator_wins", v); }
void *keyword_wins(int v) { leave("keyword_wins", v); }
void standard_wins(int v) { leave("standard_wins", v); }
