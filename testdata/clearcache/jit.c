/* A program that writes functions into memory and runs them: after each
   write it calls __clear_cache on the bytes written, without which the
   processor may run what was there before. It uses the builtin, the function
   under its own name (libgcc's), a pointer to it, the routine behind it and a
   function of another file (jit_flush.c). The test compares the output with
   that of gcc's program. */
#include <stdio.h>
#include <sys/mman.h>

void __clear_cache(void *begin, void *end);
void __aarch64_sync_cache_range(void *begin, void *end);
void flush(void *begin, void *end);

typedef long (*adder)(long);

#define RET 0xd65f03c0u

/* add x0, x0, #n */
static unsigned add(unsigned n) { return 0x91000000u | (n & 0xfff) << 10; }

/* Writes at code a function that adds count numbers, first and the ones
   after it, to its argument; returns the end of the function. */
static unsigned *write_adder(unsigned *code, int count, unsigned first)
{
	int i;
	for (i = 0; i < count; i++)
		code[i] = add(first + i);
	code[count] = RET;
	return code + count + 1;
}

int main(void)
{
	unsigned long size = 1 << 16;
	unsigned *code = mmap(0, size, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
	void (*clear)(void *, void *) = __clear_cache;
	long sum, round;
	int count, at;

	if (code == MAP_FAILED) {
		puts("mmap failed");
		return 1;
	}

	/* the same address written again and again: what runs is the last */
	for (sum = round = 0; round < 3000; round++) {
		unsigned *end = write_adder(code, 1, round);
		__builtin___clear_cache(code, end);
		sum += ((adder)code)(1000000);
	}
	printf("builtin %ld\n", sum);

	/* functions of 2 to 1094 instructions, over many cache lines, that begin
	   anywhere in a line */
	for (sum = 0, count = 1; count < 3000; count = 3 * count + 1)
		for (at = 0; at < 40; at += 3) {
			unsigned *begin = code + at, *end = write_adder(begin, count, at + count);
			__clear_cache(begin, end);
			sum += ((adder)begin)(count);
		}
	printf("by name %ld\n", sum);

	for (sum = round = 0; round < 500; round++) {
		char *begin = (char *)(code + 5000 + round % 7);
		char *end = (char *)write_adder((unsigned *)begin, 3, round);
		switch (round % 3) {
		case 0: clear(begin, end); break;
		case 1: __aarch64_sync_cache_range(begin, end); break;
		case 2: flush(begin, end); break;
		}
		sum += ((adder)begin)(-round);
	}
	printf("pointer, routine, other file %ld\n", sum);

	/* nothing to do: an empty range, and one that ends before it begins */
	__clear_cache(code, code);
	__builtin___clear_cache((char *)code + 64, (char *)code);
	clear(0, 0);
	puts("empty ranges");
	return 0;
}
