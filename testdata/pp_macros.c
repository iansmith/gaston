/* Macro expansion and directives, seen from a running program. The file
   includes itself once. */
#ifndef PP_MACROS_INNER
#define PP_MACROS_INNER
extern int printf(const char *fmt, ...);

int from_inner = 1 +
#include "pp_macros.c"
	;

/* A parameter name inside a literal is not a parameter. */
#define LITERAL(s, d) printf("s=%d d 's'\n", d + 's' - 's')

/* # of a string literal and of a character constant. */
#define STR(x) #x
#define XSTR(x) STR(x)

/* The operands of ## are not expanded; the result is. */
#define ab 12
#define a 1
#define b 2
#define CAT(x, y) x ## y
#define XCAT(x, y) CAT(x, y)

/* A member that is also a macro naming itself, as si_pid in signal.h, passed
   through nested macro arguments. */
struct sig { struct { struct { int si_pid; } in; } f; };
#define si_pid f.in.si_pid
#define ID(x) x
#define SET(l, r) ID(l) = ID(ID(r))

/* The body starts on the next line. */
#define BODY \
	(3 + \
	 4)
#define CALL(x) \
\
	((x) * 2)

#define LOG(fmt, args...) printf("[" fmt "]\n", ## args)
#define VLOG(fmt, ...) printf("<" fmt ">\n", ## __VA_ARGS__)

#define UNIQUE(p) XCAT(p, __COUNTER__)
int UNIQUE(v) = 10, UNIQUE(v) = 20;

#define LEVEL 1
#pragma push_macro("LEVEL")
#undef LEVEL
#define LEVEL 2
int inner_level = LEVEL;
#pragma pop_macro("LEVEL")

int main(void)
{
	struct sig s;
	LITERAL(5, 6);
	printf("%s %s %s\n", STR("q\n" 'c' '\\'), XSTR(ab  +  CAT(a, b)), STR( x   y ));
	printf("%d %d\n", CAT(a, b), XCAT(a, b));
	SET(s.si_pid, 41);
	SET(s.si_pid, s.si_pid + 1);
	printf("%d %d\n", s.si_pid, (&s)->si_pid);
	printf("%d %d %d\n", BODY, CALL(BODY), from_inner);
	LOG("none");
	LOG("%d %s", 1, "two");
	VLOG("none");
	VLOG("%d", 3);
	printf("%d %d %d %d\n", v0, v1, LEVEL, inner_level);
#line 500 "renamed.c"
	printf("%d %s\n", __LINE__, __FILE__);
	return 0;
}
#else
41
#endif
