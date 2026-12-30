/* A C file with assembly for macOS at file scope and in statements
   (TestMacOSAsmUnitObject): the sections that the assembly names, what its
   directives say of the symbols, and the ways to take an address, beside the
   code of the C functions. unit_more.s has what it leaves undefined. */
long counted = 7;
static long hidden_value = 3;
extern long elsewhere;
long from_asm(void);
long private_one(void);
long weak_one(void);

__asm__(".globl _from_asm\n"
	".p2align 2\n"
	"_from_asm:\n"
	"	adrp x8, _counted@PAGE\n"
	"	ldr x0, [x8, _counted@PAGEOFF]\n"
	"	adrp x8, _elsewhere@GOTPAGE\n"
	"	ldr x8, [x8, _elsewhere@GOTPAGEOFF]\n"
	"	ldr x8, [x8]\n"
	"	add x0, x0, x8\n"
	"	adrp x8, Lconstant@PAGE\n"
	"	ldr x8, [x8, Lconstant@PAGEOFF]\n"
	"	add x0, x0, x8\n"
	"	ret\n"
	".private_extern _private_one\n"
	".globl _private_one\n"
	"_private_one: mov x0, #11 ; a comment\n"
	"	ret\n"
	".weak_definition _weak_one\n"
	".globl _weak_one\n"
	"_weak_one: mov x0, #13 %% ret\n");

__asm__(".section __TEXT,__literal8,8byte_literals\n"
	".p2align 3\n"
	"Lconstant: .quad 100\n"
	".section __DATA,__mine,regular,no_dead_strip\n"
	".globl _table\n"
	"_table: .quad _counted, _from_asm, _elsewhere + 8\n"
	"	.long _from_asm - .\n"
	"	.long Lend - _table\n"
	"Lend:\n"
	".no_dead_strip _table\n"
	".weak_reference _maybe\n"
	".quad _maybe\n"
	".text\n"
	".subsections_via_symbols\n");

long add_one(long x)
{
	long r;
	__asm__("add %0, %1, #1" : "=r"(r) : "r"(x));
	return r;
}

long *address(void)
{
	long *p;
	__asm__("adrp %0, %c1@PAGE\n	add %0, %0, %c1@PAGEOFF" : "=r"(p) : "s"(&hidden_value));
	return p;
}

long choose(long x)
{
	__asm__ goto("cbz %0, %l1" : : "r"(x) : : zero);
	return from_asm();
zero:
	return private_one() + weak_one();
}

long called(void)
{
	long r;
	__asm__("bl _from_asm\n	mov %0, x0" : "=r"(r) : : "x0", "x1", "x2", "x3", "x4", "x5", "x6", "x7", "x8", "x9", "x10", "x11",
		"x12", "x13", "x14", "x15", "x16", "x17", "x30", "memory", "cc");
	return r;
}

/* A weak function, which another file may define anew, and one of this file
   alone: a call in assembly to the first is the linker's to place, as a call
   in C is, and one to the second is not. The third name has in it what would
   be a vector register if it stood alone. */
__attribute__((weak)) long weak_c(long x) { return x + 1; }
static long local_c(long x) { return x + 2; }

long calls(long x)
{
	long r;
	__asm__("mov x0, %1\n	bl _weak_c\n	bl _local_c\n	bl _other.v2\n	mov %0, x0" : "=r"(r) : "r"(x) : "x0", "x1", "x2", "x3", "x4",
		"x5", "x6", "x7", "x8", "x9", "x10", "x11", "x12", "x13", "x14", "x15", "x16", "x17", "x30", "memory", "cc");
	return r + local_c(x);
}

int main(void) { return (int)(add_one(*address()) + choose(0) + called() + calls(1)); }
