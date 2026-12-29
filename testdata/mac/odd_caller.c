/* An argument of 16-byte alignment in general registers: macOS lets it start
 * in an odd register, where AAPCS64 goes on to the next even one. */
void putl(long v);

typedef __int128 i128;
struct wide { i128 a; };
struct aligned { long a, b; } __attribute__((aligned(16)));

long after_one(int a, i128 b, long c);
long after_three(long a, long b, long c, i128 d, long e, long f);
long in_struct(char a, struct wide b, long c);
long by_alignment(char a, struct aligned b, long c);
long last_registers(long a, long b, long c, long d, long e, long f, long g, i128 h, long i);
long split(long a, long b, long c, long d, long e, long f, long g, long h, char i, i128 j, char k);
long unnamed(int n, ...);

int main(void)
{
	i128 v = ((i128)0x1122334455667788 << 64) | 0x99aabbccddeeff00;
	struct wide w = { v + 1 };
	struct aligned s = { 123456789, -987654321 };

	putl(after_one(3, v, 5));
	putl(after_three(1, 2, 3, v, 4, 5));
	putl(in_struct('a', w, 6));
	putl(by_alignment('b', s, 7));
	putl(last_registers(1, 2, 3, 4, 5, 6, 7, v, 8)); /* one register is left: h is on the stack */
	putl(split(1, 2, 3, 4, 5, 6, 7, 8, 'i', v, 'k'));
	putl(unnamed(2, 9, v, 10, w));
	return 0;
}
