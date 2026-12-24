/* The values and types of enumeration constants beyond int, which GNU C
   has: inside the definition of the enum, where a constant has the type of
   its expression, and after it, where all have the type of the enum. The
   expected output is gcc 13's. K tells a type: 1 int, 2 unsigned, 3 long,
   4 unsigned long. */
#include <stdio.h>
enum { X = 3000000000, Xx = 1 }; enum { Y = 18446744073709551615u };
#define K(x) _Generic(x, int: 1, unsigned: 2, long: 3, unsigned long: 4, long long: 5, unsigned long long: 6, __int128: 7, unsigned __int128: 8, default: 9)

#define T(e) printf("%d: %s size %d neg %d val %llx\n", __LINE__, #e, (int)sizeof(e), (e) - (e) - 1 < 0, (unsigned long long)(e))
#define P(e) printf("%d: %s\n", __LINE__, (e) > 0 ? "positive" : "not positive")
enum a { A = 18446744073709551615u };
enum b { B1 = 1, B = 9223372036854775808u };
enum c { C = 4294967295, C2 };
enum d { D = -1, D2 = 4294967295 };
enum f { F = 9223372036854775807, F0 = -1 };
enum g { G = 2147483647, G2 };
enum h { H = 1u, H2 = 2L, H3 = sizeof(int) };
enum j { J = -1, J2 = 18446744073709551615u, J3 = 5 };
enum i { I = 0xfffffffffffffff0, I2, I3 = I2 - I, I4 = I > 0 };
static void values(void)
{
	T(A); P(A); T((enum a)0); T(B1); T(B); P(B); T((enum b)0); T(C); P(C); T(C2); T((enum c)0); T(D); T(D2); P(D2); T((enum d)0);
	T(F); T(F0); P(F0); T((enum f)0); T(G); T(G2); P(G2); T((enum g)0); T(H); T(H2); T(H3); T((enum h)0); T(I); P(I); T(I2); T(I3); T(I4);
	T(J); P(J); T(J2); P(J2); T(J3); T((enum j)0); printf("%d %d %g\n", J < J2, J2 == A, (double)J2 + J);
	enum j w = J2, *wp = &w; printf("%d %d", *wp == J2, w > J3); *wp = J; printf(" %d %d\n", *wp == J2, w < J3);
	struct { char c; enum j m; } js = {1, J2}; printf("%zu %d\n", sizeof js, js.m == J2);
	switch (js.m) { case J: puts("J"); break; case J2: puts("J2"); break; default: puts("other"); }
	enum { L = 18446744073709551615u, M = 3 }; T(L); P(L); T(M);
	printf("%d %d %d\n", A > 5, B > 1L, (long)A < 0);
	printf("%g %g\n", (double)A, (double)B);
	printf("%llu\n", (unsigned long long)(A / 2)); printf("%llu\n", (unsigned long long)(A % 10)); printf("%llx\n", (unsigned long long)(A >> 4));
	enum a v = A; printf("%d %d\n", v > 0, v == A);
	switch (v) { case A: puts("A"); break; default: puts("other"); }
	static double sd = A; static int si = A > 5; printf("%g %d\n", sd, si);
	int arr[I2 - I + 2]; printf("%zu\n", sizeof arr);
	printf("%d\n", _Generic(A, unsigned long: 1, long: 2, int: 3, unsigned: 4, default: 5));
	printf("%d\n", _Generic(B1, unsigned long: 1, long: 2, int: 3, unsigned: 4, default: 5));
	printf("%d\n", _Generic(C2, unsigned long: 1, long: 2, int: 3, unsigned: 4, default: 5));
	printf("%d\n", _Generic(D2, unsigned long: 1, long: 2, int: 3, unsigned: 4, default: 5));
	printf("%d\n", _Generic(F0, unsigned long: 1, long: 2, int: 3, unsigned: 4, default: 5));
}

static void types(void)
{
{ enum e { A = 1, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 1, CN, KN = K(CN), KC = K(C) }; enum g { D = 1 }; enum h { H = 1, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 1", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 1u, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 1u, CN, KN = K(CN), KC = K(C) }; enum g { D = 1u }; enum h { H = 1u, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 1u", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 1L, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 1L, CN, KN = K(CN), KC = K(C) }; enum g { D = 1L }; enum h { H = 1L, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 1L", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 1UL, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 1UL, CN, KN = K(CN), KC = K(C) }; enum g { D = 1UL }; enum h { H = 1UL, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 1UL", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = (char)1, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = (char)1, CN, KN = K(CN), KC = K(C) }; enum g { D = (char)1 }; enum h { H = (char)1, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = (char)1", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = (_Bool)1, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = (_Bool)1, CN, KN = K(CN), KC = K(C) }; enum g { D = (_Bool)1 }; enum h { H = (_Bool)1, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = (_Bool)1", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 2147483647, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 2147483647, CN, KN = K(CN), KC = K(C) }; enum g { D = 2147483647 }; enum h { H = 2147483647, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 2147483647", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 2147483647u, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 2147483647u, CN, KN = K(CN), KC = K(C) }; enum g { D = 2147483647u }; enum h { H = 2147483647u, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 2147483647u", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 2147483647L, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 2147483647L, CN, KN = K(CN), KC = K(C) }; enum g { D = 2147483647L }; enum h { H = 2147483647L, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 2147483647L", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 2147483648, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 2147483648, CN, KN = K(CN), KC = K(C) }; enum g { D = 2147483648 }; enum h { H = 2147483648, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 2147483648", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 4294967294u, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 4294967294u, CN, KN = K(CN), KC = K(C) }; enum g { D = 4294967294u }; enum h { H = 4294967294u, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 4294967294u", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 4294967295u, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 4294967295u, CN, KN = K(CN), KC = K(C) }; enum g { D = 4294967295u }; enum h { H = 4294967295u, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 4294967295u", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 4294967295, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 4294967295, CN, KN = K(CN), KC = K(C) }; enum g { D = 4294967295 }; enum h { H = 4294967295, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 4294967295", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 4294967295UL, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 4294967295UL, CN, KN = K(CN), KC = K(C) }; enum g { D = 4294967295UL }; enum h { H = 4294967295UL, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 4294967295UL", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 9223372036854775807UL, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 9223372036854775807UL, CN, KN = K(CN), KC = K(C) }; enum g { D = 9223372036854775807UL }; enum h { H = 9223372036854775807UL, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 9223372036854775807UL", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = -1, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = -1, CN, KN = K(CN), KC = K(C) }; enum g { D = -1 }; enum h { H = -1, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = -1", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = -2147483648, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = -2147483648, CN, KN = K(CN), KC = K(C) }; enum g { D = -2147483648 }; enum h { H = -2147483648, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = -2147483648", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = -2147483649, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = -2147483649, CN, KN = K(CN), KC = K(C) }; enum g { D = -2147483649 }; enum h { H = -2147483649, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = -2147483649", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 2147483647LL, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 2147483647LL, CN, KN = K(CN), KC = K(C) }; enum g { D = 2147483647LL }; enum h { H = 2147483647LL, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 2147483647LL", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = (__int128)1, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = (__int128)1, CN, KN = K(CN), KC = K(C) }; enum g { D = (__int128)1 }; enum h { H = (__int128)1, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = (__int128)1", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = 4294967295u + 1, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = 4294967295u + 1, CN, KN = K(CN), KC = K(C) }; enum g { D = 4294967295u + 1 }; enum h { H = 4294967295u + 1, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = 4294967295u + 1", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
{ enum e { A = X, KA = K(A), N, NN = N, B = A, Z = 0 }; enum f { C = X, CN, KN = K(CN), KC = K(C) }; enum g { D = X }; enum h { H = X, HM = -1 };
printf("%-55s in-def %d next-in-def %d value %llx next %llx | after: K %d size %d enum K %d size %d | with -1: K %d size %d enumK %d\n", "A = X", (int)KA, (int)KN, (unsigned long long)A, (unsigned long long)CN, K(C), (int)sizeof(enum f), K((enum g)0), (int)sizeof(enum g), K(H), (int)sizeof(enum h), K((enum h)0)); }
}

int main(void)
{
	values();
	types();
	return 0;
}
