// Case ranges in a switch whose value is known only when the program runs,
// in every integer type: each function has ranges at both ends of its type,
// around zero and in between, and is called with values on and beside every
// bound, which come from volatile objects. A value is found in a range in the
// order of its type: above 2^63 for unsigned long long, above 2^127 for
// unsigned __int128, below zero for the signed types.
#include <stdio.h>

typedef __int128 i128;
typedef unsigned __int128 u128;

#define SIGNED(name, T, MIN, MAX) \
	static int name(T x) { \
		switch (x) { \
		case MIN ... MIN + 2: return 1; \
		case MIN + 3 ... MIN + 3: return 2; \
		case -20 ... -11: return 3; \
		case -10 ... -1: return 4; \
		case 0: return 5; \
		case 1 ... 9: return 6; \
		case 10 ... 10: return 7; \
		case 20 ... 30: return 8; \
		case MAX - 5 ... MAX - 1: return 9; \
		case MAX: return 10; \
		} \
		return 0; \
	} \
	static void run_##name(void) { \
		static volatile T v[] = { MIN, MIN + 1, MIN + 2, MIN + 3, MIN + 4, -21, -20, -11, -10, -1, 0, 1, 9, 10, 11, \
			19, 20, 30, 31, MAX - 6, MAX - 5, MAX - 1, MAX }; \
		printf("%-10s", #name); \
		for (unsigned i = 0; i < sizeof v / sizeof v[0]; i++) \
			printf(" %d", name(v[i])); \
		printf("\n"); \
	}

#define UNSIGNED(name, T, MAX, HALF) \
	static int name(T x) { \
		switch (x) { \
		case 0 ... 2: return 1; \
		case 3: return 2; \
		case 10 ... 20: return 3; \
		case HALF - 4 ... HALF - 1: return 4; \
		case HALF ... HALF + 4: return 5; \
		case HALF + 10 ... MAX - 10: return 6; \
		case MAX - 5 ... MAX - 1: return 7; \
		case MAX: return 8; \
		} \
		return 0; \
	} \
	static void run_##name(void) { \
		static volatile T v[] = { 0, 1, 2, 3, 4, 9, 10, 20, 21, HALF - 5, HALF - 4, HALF - 1, HALF, HALF + 4, \
			HALF + 5, HALF + 9, HALF + 10, HALF + 11, MAX - 11, MAX - 10, MAX - 9, MAX - 6, MAX - 5, MAX - 1, MAX }; \
		printf("%-10s", #name); \
		for (unsigned i = 0; i < sizeof v / sizeof v[0]; i++) \
			printf(" %d", name(v[i])); \
		printf("\n"); \
	}

#define I128_MAX ((i128)(~(u128)0 >> 1))
#define I128_MIN (-I128_MAX - 1)
#define U128_MAX (~(u128)0)
#define U128_HALF ((u128)1 << 127)

SIGNED(schar, signed char, -128, 127)
SIGNED(sshort, short, -32768, 32767)
SIGNED(sint, int, (-2147483647 - 1), 2147483647)
SIGNED(slong, long, (-9223372036854775807L - 1), 9223372036854775807L)
SIGNED(sllong, long long, (-9223372036854775807LL - 1), 9223372036854775807LL)
SIGNED(s128, i128, I128_MIN, I128_MAX)
UNSIGNED(uchar, unsigned char, 255, 128)
UNSIGNED(ushort, unsigned short, 65535, 32768)
UNSIGNED(uint, unsigned, 4294967295u, 2147483648u)
UNSIGNED(ulong, unsigned long, 18446744073709551615ul, 9223372036854775808ul)
UNSIGNED(ullong, unsigned long long, 18446744073709551615ull, 9223372036854775808ull)
UNSIGNED(u128_, u128, U128_MAX, U128_HALF)
// Plain char is unsigned here, and has the values of unsigned char.
UNSIGNED(pchar, char, 255, 128)

// The labels have the type of the promoted operand: a char is compared as an
// int, and what its type has no value for is never chosen.
static int letter(char c)
{
	switch (c) {
	case 'a' ... 'f': return 1;
	case 'g' ... 'z': return 2;
	case 'A' ... 'Z': return 3;
	case '0' ... '9': return 4;
	case 128 ... 255: return 5;
	case 0 ... 31: return 6;
	}
	return 0;
}

// A range that only the wider type has: the value is not truncated before it
// is compared.
static int high(unsigned long long x, long long y)
{
	int r = 0;
	switch (x) {
	case 0x100000000ull ... 0x1ffffffffull: r = 1; break;
	case 0x8000000000000000ull ... 0x8000000000000010ull: r = 2; break;
	case 0xfffffffffffffff0ull ... 0xffffffffffffffffull: r = 3; break;
	case 0 ... 0xffffffffull: r = 4; break;
	}
	switch (y) {
	case -0x200000000ll ... -0x100000001ll: r += 10; break;
	case -0x100000000ll ... -1: r += 20; break;
	case 0 ... 0xffffffffll: r += 30; break;
	case 0x100000000ll ... 0x7fffffffffffffffll: r += 40; break;
	}
	return r;
}

int main(void)
{
	run_schar(); run_sshort(); run_sint(); run_slong(); run_sllong(); run_s128();
	run_uchar(); run_ushort(); run_uint(); run_ulong(); run_ullong(); run_u128_(); run_pchar();

	static volatile char text[] = "af gz AZ 09 @[`{ \x80\xff\x01\x1f\x7f";
	printf("letter    ");
	for (unsigned i = 0; i < sizeof text; i++)
		printf(" %d", letter(text[i]));
	printf("\n");

	static volatile unsigned long long xs[] = { 0, 0xffffffffull, 0x100000000ull, 0x1ffffffffull, 0x200000000ull,
		0x7fffffffffffffffull, 0x8000000000000000ull, 0x8000000000000010ull, 0x8000000000000011ull,
		0xffffffffffffffefull, 0xfffffffffffffff0ull, 0xffffffffffffffffull };
	printf("high      ");
	for (unsigned i = 0; i < sizeof xs / sizeof xs[0]; i++)
		printf(" %d", high(xs[i], (long long)xs[i]));
	printf(" %d %d\n", high(1, -0x200000000ll), high(1, -0x200000001ll));
	return 0;
}
