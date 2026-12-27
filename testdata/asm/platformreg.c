/* A variable in X18 without a value has what is in the register: the static
   chain of a call. */
int printf(const char *, ...);
__attribute__((noinline)) void *chain(void) { register void *c __asm__("x18"); return c; }
__attribute__((noinline)) unsigned low(int a, int b) { int s = a * b; register unsigned c __asm__("w18"); return c + s; }
__attribute__((noinline)) long set(void) { register long c __asm__("x18") = 7; return c; }
#define CALL(r, f, a, b) do { register long x0 __asm__("x0") = a; register long x1 __asm__("x1") = b; register long x18 __asm__("x18") = 0x100000005; \
	__asm__("blr %3" : "+r"(x0), "+r"(x1), "+r"(x18) : "r"(f) : "x2","x3","x4","x5","x6","x7","x8","x9","x10","x11","x12","x13","x14","x15","x16","x17","x30","memory","cc"); r = x0; } while (0)
int main(void) { long r; CALL(r, chain, 0, 0); printf("%lx\n", r); CALL(r, low, 3, 4); printf("%d\n", (int)r); CALL(r, set, 0, 0); printf("%ld\n", r); return 0; }
