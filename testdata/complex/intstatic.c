/* Static objects of complex types with integer parts: what a constant
   expression may be made of and its value. gcc folds a quotient of constants
   with the method of intarith.c whatever the divisor is. */
void putl(long v);
void putx(unsigned long v);
void puts_(const char *s);
void nl(void);

#define P(z) (puts_(#z), puts_(" = "), putx((long long)__real__(z)), putx((long long)__imag__(z)), nl())

_Complex int z0;
_Complex int z1 = 5;
_Complex int z2 = 2i;
_Complex int z3 = 7 + 3i;
_Complex int z4 = { 4 };
_Complex int z5 = -(7 + 3i);
_Complex int z6 = ~(7 + 3i);
_Complex int z7 = +(7 - 3i);
_Complex int z8 = 2.9 + 3.9i;
_Complex int z9 = -2.9f;
_Complex int z10 = (7 + 3i) * (2 - 5i);
_Complex int z11 = (7 + 3i) / (2 - 5i);
_Complex int z12 = (2 - 5i) / (7 + 3i);
_Complex int z13 = (7 + 3i) / 2i;
_Complex int z14 = (7 + 3i) / 2;
_Complex int z15 = 20 / (2 + 1i);
_Complex int z16 = (4 + 2i) / (2 + 1i);
_Complex int z17 = (7 + 3i) + 1 - 2i;
_Complex int z18 = 2147483647 + 2147483647i + (1 + 1i);
_Complex int z19 = (2000000000 + 2000000000i) * (3 + 3i);
_Complex int z20 = (-2147483647 - 1 + 0i) / -1i;
_Complex int z21 = 1 ? 3i : 4;
_Complex int z22 = 0 ? 3i : 4;
_Complex int z23 = (7 + 3i == 7 + 3i) + (7 + 3i != 7) * 1i;
_Complex int z24 = (_Complex char)(300 + 513i);
_Complex int z25 = (_Complex unsigned char)(-1 - 2i);
_Complex int z26 = (_Complex double)(1.5 + 2.5i) * 2;
_Complex int z27 = (char)(300 + 2i);
_Complex int z28 = sizeof(_Complex int) + _Alignof(_Complex short) * 1i;
_Complex int z29 = (7 + 3i) * 1.5;
_Complex int z30 = 'a' * 1i;
_Complex int z31 = !(0 + 0i) + !(0 + 1i) * 1i;
_Complex int z32 = (0 + 1i) && 1;
_Complex int z33 = (0 + 0i) ? 1 : 2;
_Complex int z34 = __real__(7 + 3i) * 10 + __imag__(7 + 3i);
_Complex int z35 = (int)(7.5 + 3i) + (long)(2 + 9i) * 1i;

_Complex char c1 = 200 + 100i;
_Complex char c2 = (100 + 50i) * (3 + 7i);
_Complex char c3 = (_Complex char)(100 + 50i) * (_Complex char)(3 + 7i);
_Complex char c4 = (_Complex char)(200 + 50i) / (_Complex char)(3 + 7i);
_Complex signed char sc1 = 200 + 100i;
_Complex signed char sc2 = (_Complex signed char)(100 + 50i) * (_Complex signed char)(3 + 7i);
_Complex signed char sc3 = (_Complex signed char)(100 + 50i) + (_Complex signed char)(100 + 50i);
_Complex signed char sc4 = (_Complex signed char)(100 + 50i) / (_Complex signed char)(3 - 7i);
_Complex unsigned char uc1 = -1 - 2i;
_Complex short s1 = 70000 + 3i;
_Complex unsigned short us1 = (_Complex unsigned short)(65535 + 2i) * (_Complex unsigned short)(65535 + 2i);
_Complex unsigned u1 = (7u + 3ui) / 2ui;
_Complex unsigned u2 = (7u + 3ui) / (2u + 5ui);
_Complex unsigned u3 = (2u + 5ui) / (7u + 3ui);
_Complex unsigned u4 = -(7u + 3ui);
_Complex unsigned u5 = (7u + 3ui) - (8u + 4ui);
_Complex unsigned u6 = (7 + 3i) / 2ui;
_Complex long l1 = 0x7000000000000000 + 5i;
_Complex long l2 = (0x7000000000000000 + 5i) * 2;
_Complex long l3 = (0x7000000000000000 + 5li) / (7 + 3i);
_Complex long l4 = 4294967296i * 4294967296i;
_Complex unsigned long ul1 = -1 - 2i;
_Complex unsigned long ul2 = (18446744073709551615ul + 3uli) / (2 + 5i);
_Complex long long ll1 = 3lli * 3lli;
_Complex unsigned long long ull1 = 3ulli / 2i;
_Complex __int128 w1 = 7 + 3i;
_Complex unsigned __int128 w2 = -1 - 2i;
_Complex float f1 = 7 + 3i;
_Complex double d1 = (7 + 3i) / (2 - 5i);
_Complex double d2 = (7 + 3i) / (2.0 - 5i);
_Complex long double ld1 = (7 + 3i) * 2i;
double d3 = 7 + 3i;
int i1 = 7.5 + 3i;
int i2 = (7 + 3i) / (2 - 5i);
char arr[(int)(3 + 4i)];
char arr2[sizeof(2i) + __imag__ 3i];
enum { E = (int)((7 + 3i) * (2 - 5i)), F = __imag__(7 + 3i), G = (7 + 3i) == (7 + 3i) };
struct { int n : (int)(5 + 1i); } bits;

_Complex int za[4] = { 1, 2i, 3 + 4i, [3] = (1 + 1i) * (1 + 1i) };
struct s { char c; _Complex short z; _Complex long w; int n; } st = { 1, 2 + 3i, 4i, 5 };
struct s sa[2] = { [1].z = 70000 - 1i, [1].w = 5, [0] = { .w = 1 - 1i } };
union { _Complex int z; long l; } un = { 0x12345678 + 0x1abcdef0i };
static const _Complex int k = 3 + 4i;
_Complex int *pz = &za[2];

static _Complex unsigned local(int n)
{
	static _Complex unsigned acc = 1 + 1ui;
	acc *= n + 1i;
	return acc;
}

int main(void)
{
	P(z0); P(z1); P(z2); P(z3); P(z4); P(z5); P(z6); P(z7); P(z8); P(z9); P(z10); P(z11); P(z12); P(z13); P(z14); P(z15);
	P(z16); P(z17); P(z18); P(z19); P(z20); P(z21); P(z22); P(z23); P(z24); P(z25); P(z26); P(z27); P(z28); P(z29); P(z30);
	P(z31); P(z32); P(z33); P(z34); P(z35);
	P(c1); P(c2); P(c3); P(c4); P(sc1); P(sc2); P(sc3); P(sc4); P(uc1); P(s1); P(us1); P(u1); P(u2); P(u3); P(u4); P(u5); P(u6);
	P(l1); P(l2); P(l3); P(l4); P(ul1); P(ul2); P(ll1); P(ull1); P(w1); P(w2);
	putx(__real__ w2 >> 64); putx(__imag__ w2 >> 64); nl();
	P(f1); P(d1); P(d2); P(ld1);
	putl(d3); putl(i1); putl(i2); putl(sizeof arr); putl(sizeof arr2); putl(E); putl(F); putl(G);
	bits.n = 31; putl(bits.n);
	P(za[0]); P(za[1]); P(za[2]); P(za[3]);
	putl(st.c); P(st.z); P(st.w); putl(st.n); P(sa[0].z); P(sa[0].w); P(sa[1].z); P(sa[1].w);
	P(un.z); putx(un.l); nl(); P(k); P(*pz);
	P(local(2)); P(local(3));
	switch (2) { case (int)(2 + 5i): putl(1); break; default: putl(0); }
	return 0;
}
