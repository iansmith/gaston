/* A static object of 128 bits takes the value of its initializer, converted
   from the type the initializer has: -1 fills an unsigned __int128 with ones,
   and an unsigned long with its upper bit set does not make a signed one
   negative. A floating value converts toward zero, to all 128 bits. */
void putl(long v);
void putx(unsigned long v);
void puts_(const char *s);
void nl(void);

#define P(x) (puts_(#x), puts_(" = "), putx((unsigned long)((x) >> 64)), putx((unsigned long)(x)), nl())

unsigned __int128 u1 = -1;
unsigned __int128 u2 = 0xffffffffffffffffUL;
unsigned __int128 u3 = -1L;
unsigned __int128 u4 = (char)200;
unsigned __int128 u5 = (signed char)200;
unsigned __int128 u6 = 4294967295u;
unsigned __int128 u7 = -2147483647 - 1;
unsigned __int128 u8 = (__int128)-3;
unsigned __int128 u9 = 1e30;
unsigned __int128 u10 = -1.5;
unsigned __int128 u11 = 3.4e38f;
__int128 s1 = 0xffffffffffffffffUL;
__int128 s2 = -5;
__int128 s3 = 0x8000000000000000;
__int128 s4 = -0x7fffffffffffffffL - 1;
__int128 s5 = (unsigned char)255;
__int128 s6 = (unsigned __int128)-1;
__int128 s7 = -1e30;
__int128 s8 = 1.7e38;
__int128 s9 = (unsigned short)-1;
__int128 s10 = (__int128)(unsigned __int128)-7;
__int128 s11 = 1 ? -1 : 0u;
__int128 s12 = 1 ? -1 : 0;
long l1 = (__int128)-1;
long l2 = (unsigned __int128)0xffffffffffffffffUL;
unsigned u = (unsigned __int128)-1;
double d1 = (__int128)-1;
double d2 = (unsigned __int128)-1;
double d3 = (__int128)1e30;
float f1 = (unsigned __int128)-1;
double d4 = (unsigned __int128)0xffffffffffffffffUL;
struct s { char c; __int128 a; unsigned __int128 b; long l; } st = { 1, -2, -3, -4 };
unsigned __int128 arr[3] = { -1, [2] = 0xffffffffffffffffUL };
static unsigned __int128 inner(void) { static unsigned __int128 x = -9; return x; }

int main(void)
{
	P(u1); P(u2); P(u3); P(u4); P(u5); P(u6); P(u7); P(u8); P(u9); P(u10); P(u11);
	P(s1); P(s2); P(s3); P(s4); P(s5); P(s6); P(s7); P(s8); P(s9); P(s10); P(s11); P(s12);
	putl(l1); putl(l2); putl(u);
	putl(d1); putl(d2 == 0x1p128); putl(d3 == 1e30); putl(f1 == 0x1p128f); putl(d4 == 0x1p64);
	putl(st.c); P(st.a); P(st.b); putl(st.l); P(arr[0]); P(arr[1]); P(arr[2]); P(inner());
	return 0;
}
