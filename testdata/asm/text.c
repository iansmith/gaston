/* Assembler text in a C file: asm at file scope, and statements with labels,
   directives, relocations and other sections, that see each other's names and
   those of the C code. */
#include <stdio.h>

asm(".macro twice r\n add \\r, \\r, \\r\n .endm\n.equ SEVEN, 7");
asm(".text\n.globl asmadd\n.type asmadd,%function\n"
    "asmadd: add w0, w0, w1\n b 1f\n nop\n1: ret\n .size asmadd,.-asmadd\n"
    "loc: ldr w0, =0x12345678\n ret\n");
int asmadd(int, int);
int loc(void);

__attribute__((used)) static int st(int x) { return x * 3; }
__attribute__((used)) static int counter = 5;
__attribute__((used)) static const char msg[] = "xhello";
int viaalias(int);
asm(".globl viaalias\n .set viaalias, st");
extern int tab[];
asm(".section .rodata\n.balign 4\ntab: .word 1,2,3,after-tab\nafter:.previous");
extern const void *ptrs[];
asm(".data\n.balign 8\nptrs: .quad counter, st, msg+1\n.text");

__attribute__((section(".text.hot"))) int hot(int x)
{
	int n = 0;
	asm("cbz %w0, 2f\n"
	    "1: add %w1, %w1, #2\n subs %w0, %w0, #1\n b.ne 1b\n"
	    "2:" : "+r"(x), "+r"(n) : : "cc");
	return n;
}

static int max(int a, int b)
{
	asm("cmp %w0, %w1\n\tb.ge 1f\n\tmov %w0, %w1\n1:" : "+r"(a) : "r"(b) : "cc");
	return a;
}

/* A section left by .text, where the function is. */
static __attribute__((noinline)) char *message(void)
{
	char *p;
	asm(".section .rodata\n.Lmsg: .asciz \"a message\"\n.text\n adrp %0, .Lmsg\n add %0, %0, :lo12:.Lmsg" : "=r"(p));
	return p;
}

int main(void)
{
	long x = 10, y;
	extern void *my, *end_of_my;

	asm("twice %0" : "+r"(x));
	printf("%ld\n", x);
	asm("mov %0, #SEVEN" : "=r"(y));
	printf("%ld\n", y);
	printf("%d %#x %d\n", asmadd(3, 4), loc(), viaalias(5));
	printf("%d %d %d\n", tab[0], tab[2], tab[3]);
	printf("%d %d %s\n", *(int *)ptrs[0], ((int (*)(int))ptrs[1])(4), (char *)ptrs[2]);
	asm("adrp %0, counter\n ldr %w0, [%0, :lo12:counter]" : "=r"(y));
	printf("%ld\n", y);
	asm("mov x0, #4\n bl %c1\n mov %0, x0" : "=r"(y) : "S"(st)
	    : "x0", "x1", "x2", "x3", "x4", "x5", "x6", "x7", "x8", "x9", "x10", "x11", "x12", "x13", "x14",
	      "x15", "x16", "x17", "x30", "cc", "memory");
	printf("%ld\n", y);
	/* An entry of a table in another section, as of the exceptions of a kernel. */
	asm(".pushsection .mydata,\"aw\"\n.balign 8\n.globl my\nmy: .quad 9f\n .globl end_of_my\nend_of_my:\n.quad 9f - 8f\n.popsection\n"
	    "8: nop\n9: nop\n");
	printf("%d %d\n", my > (void *)main, (int)(long)end_of_my);
	asm("b 5f\n.asciz \"abcd\"\n.balign 16\n5:");
	asm("adr %0, 7f\n b 8f\n7: .string \"in text\"\n8:" : "=r"(y));
	puts((char *)y);
	asm("ldr %0, =counter" : "=r"(y));
	printf("%d\n", *(int *)y);
	asm("ldr %0, 1f\n b 2f\n .balign 8\n1: .quad %c1+4\n2:" : "=r"(y) : "i"(tab));
	printf("%d\n", *(int *)y);
	asm("mov %w0, #%c1" : "=r"(y) : "i"(sizeof(long)));
	printf("%d\n", (int)y);
	asm("ldr %w0, %a1" : "=r"(y) : "r"(&counter));
	printf("%d\n", (int)y);
	x = 3;
	asm("1: subs %0, %0, #1\n b.ne 1b" : "+r"(x) : : "cc");
	y = (long)message();
	printf("%ld %s\n", x, (char *)y);
	asm(".rept 3\n add %0, %0, #2\n .endr\n .if 1\n add %0, %0, #100\n .else\n .error \"no\"\n .endif" : "+r"(x));
	printf("%ld\n", x);
	printf("%d %d %d\n", hot(9), max(3, 8), max(9, 2));
	return 0;
}
