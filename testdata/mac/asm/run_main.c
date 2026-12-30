/* A program with assembly for macOS in it and beside it (TestMacOSAsmRuns):
   run_asm.s is a file of assembly, run_cpp.S one that is preprocessed. It
   prints run.want, whoever compiles and assembles which part. */
#include <stdio.h>

long from_file(long);        /* run_asm.s */
const char *text_of(void);   /* run_asm.s */
long table_sum(void);        /* run_asm.s */
long weak_default(void);     /* run_asm.s, weak there, and nowhere else */
double half(double);         /* run_asm.s */
long tls_next(void);         /* run_asm.s: a thread-local variable of its own */
long from_cpp(long);         /* run_cpp.S */
extern long asm_counter;     /* run_asm.s, in a section of its own */
long c_value = 40;           /* which run_asm.s reads through the table of addresses */
long c_twice(long x) { return 2 * x; } /* which run_asm.s calls */

__asm__(".globl _in_c_file\n"
	".p2align 2\n"
	"_in_c_file:\n"
	"	adrp x8, _c_value@PAGE\n"
	"	ldr x8, [x8, _c_value@PAGEOFF]\n"
	"	add x0, x0, x8\n"
	"	ret\n");
long in_c_file(long);

static long inline_add(long a, long b)
{
	long r;
	__asm__("adds %0, %1, %2\n	cinc %0, %0, cs" : "=r"(r) : "r"(a), "r"(b) : "cc");
	return r;
}

static long inline_global(void)
{
	long *p;
	__asm__("adrp %0, _asm_counter@GOTPAGE\n	ldr %0, [%0, _asm_counter@GOTPAGEOFF]" : "=r"(p));
	return *p;
}

static int inline_jump(long x)
{
	__asm__ goto("tbnz %0, #0, %l1" : : "r"(x) : : odd);
	return 0;
odd:
	return 1;
}

int main(void)
{
	long first = tls_next(); /* before the second call, whoever compiles */

	printf("from_file %ld\n", from_file(1));
	printf("text_of %s\n", text_of());
	printf("table_sum %ld\n", table_sum());
	printf("weak_default %ld\n", weak_default());
	printf("half %.2f\n", half(5.0));
	printf("tls_next %ld %ld\n", first, tls_next());
	printf("from_cpp %ld\n", from_cpp(5));
	printf("asm_counter %ld\n", asm_counter);
	printf("in_c_file %ld\n", in_c_file(2));
	printf("inline_add %ld %ld\n", inline_add(3, 4), inline_add(-1, 1));
	printf("inline_global %ld\n", inline_global());
	printf("inline_jump %d %d\n", inline_jump(6), inline_jump(7));
	return 0;
}
