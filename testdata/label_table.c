#include <stdio.h>

/* The address of a label (gcc extension) in the initializer of an object with
   static storage duration. */

static int run(const char *code)
{
	static const void *const ops[] = { &&inc, &&dbl, &&neg, [5] = &&end };
	int x = 1;
	goto *ops[*code++ - '0'];
inc:	x++; goto *ops[*code++ - '0'];
dbl:	x *= 2; goto *ops[*code++ - '0'];
neg:	x = -x; goto *ops[*code++ - '0'];
end:	return x;
}

/* two functions with labels of the same names, one in a section of its own */
__attribute__((section(".text.other"))) int other(int i)
{
	static void *t[2][2] = { { &&inc, &&dbl }, { &&dbl, &&end } };
	goto *t[i / 2][i % 2];
inc:	return 100;
dbl:	return 200;
end:	return 300;
}

__attribute__((weak)) int weak(int i)
{
	static struct { char c; void *p; const char *name; } t[] = {
		{ 'a', &&a, "first" }, { 'b', &&b, "second" }, { .name = "third", .p = &&c } };
	goto *t[i].p;
a:	printf("a %s\n", t[i].name); return 1;
b:	printf("b %s\n", t[i].name); return 2;
c:	printf("c %s %d\n", t[i].name, t[i].c); return 3;
}

static inline int copied(int i)
{
	static int calls;
	static void *t[] = { &&a, &&b };
	calls++;
	goto *t[i];
a:	return calls * 10;
b:	return calls * 10 + 1;
}

int renamed(int i) __asm__("renamed_symbol");
int renamed(int i)
{
	static void *t[] = { &&a, &&b };
	goto *t[i];
a:	return 7;
b:	return 8;
}

static int misc(void)
{
	static long asint = (long)&&here;
	static char *offset = (char *)&&here + 4;
	static void *cond = 1 ? &&here : 0;
	static _Bool set = &&here;
	int r = 0;
here:
	r += asint == (long)&&here;
	r += offset - (char *)&&here == 4;
	r += cond == &&here;
	r += set;
	return r;
}

/* a label in code that is otherwise unreachable */
static int unreachable(int go)
{
	static void *t[] = { &&out, &&in };
	goto *t[go];
	if (0) {
in:		return 5;
	}
out:	return 6;
}

int main(void)
{
	printf("%d %d\n", run("0125"), run("5"));
	printf("%d %d %d %d\n", other(0), other(1), other(2), other(3));
	printf("%d %d %d\n", weak(0), weak(1), weak(2));
	printf("%d %d\n", copied(0), copied(1));
	printf("%d %d\n", renamed(0), renamed(1));
	printf("%d\n", misc());
	printf("%d %d\n", unreachable(0), unreachable(1));
	return 0;
}
