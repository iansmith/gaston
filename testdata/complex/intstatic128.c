/* Static objects of complex types with parts of 128 bits, whose initializers
   gcc folds as those with narrower parts (intstatic.c). */
void putl(long v);
void putx(unsigned long v);
void puts_(const char *s);
void nl(void);

typedef __int128 T;

#define HEX(v) (putx((unsigned long)((v) >> 64)), putx((unsigned long)(v)))
#define P(z) (puts_(#z), puts_(" = "), HEX(__real__(z)), HEX(__imag__(z)), nl())
#define W(hi, lo) (((T)(hi) << 64) | (lo))

static const _Complex __int128 a0 = W(0x01020304050607, 0x08090a0b0c0d0e0full) + W(0x10203040506070, 0x8090a0b0c0d0e0f0ull) * 1i;
_Complex __int128 a1 = -(5 + (T)7 * 1i);
_Complex __int128 a2 = ~(5 + (T)7 * 1i);
_Complex __int128 a3 = 1 - W(1, 0) * 1i;
_Complex __int128 a4 = (W(3, 1) + W(0, 5) * 1i) * (W(0, 9) - W(2, 4) * 1i);
_Complex __int128 a5 = (W(0x7000, 1) + W(0x5000, 5) * 1i) / (W(0, 9) - W(0, 4) * 1i);
_Complex __int128 a6 = (W(0x7000, 1) + W(0x5000, 5) * 1i) / (W(0, 4) - W(0, 9) * 1i);
_Complex __int128 a7 = (W(0x7000, 1) + W(0x5000, 5) * 1i) / (T)-3;
_Complex __int128 a8 = (_Complex __int128)(-1 - 2i) * 3;
_Complex __int128 a9 = -W(1, 0) - 1i;
_Complex unsigned __int128 b0 = (_Complex unsigned __int128)(-1 - 2i);
_Complex unsigned __int128 b1 = (_Complex unsigned __int128)(-1 - 2i) / (_Complex unsigned __int128)(3 - 1i);
_Complex unsigned __int128 b2 = (_Complex unsigned __int128)(-1 - 2i) * (_Complex unsigned __int128)(-3 + 1i);
_Complex long c0 = (W(3, 1) + W(4, 5) * 1i) / W(1, 0);
int e0 = W(1, 5) + 2i == W(1, 5) + 2i, e1 = W(1, 5) + 2i == W(2, 5) + 2i;
int e2 = W(1, 5) + W(2, 0) * 1i != W(1, 5) + W(3, 0) * 1i;

int main(void)
{
	P(a0); P(a1); P(a2); P(a3); P(a4); P(a5); P(a6); P(a7); P(a8); P(a9);
	P(b0); P(b1); P(b2);
	putl(__real__ c0); putl(__imag__ c0);
	putl(e0); putl(e1); putl(e2);
	return 0;
}
