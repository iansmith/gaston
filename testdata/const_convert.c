/* Constant initializers convert like the same assignments at run time. */
extern int printf(const char *fmt, ...);
union db { double d; unsigned long u; };
static unsigned long B(double d) { union db b; b.d = d; return b.u; }
#define P(x) printf("%ld\n", (long)(x))
#define D(x) printf("%lx\n", B(x))
#define INT(t,N,e) t g##N = e;
#define LIST(X) X(unsigned char,0,300) X(int,1,0x100000005ul) X(signed char,2,-1) X(signed char,3,200) X(short,4,70000) X(unsigned short,5,-1) \
 X(unsigned,6,-1) X(long,7,-1) X(unsigned long,8,-1) X(long,9,4294967295u + 1) X(long,10,2147483647 * 2u) X(long,11,-1 / 2u) X(int,12,-7 / 2) X(int,13,-7 % 3) \
 X(long,14,-1u >> 28) X(long,15,-16 >> 2) X(long,16,1u << 31) X(int,17,-1 < 0u) X(int,18,-1 < 0ul) X(int,19,(signed char)-1 < 0) X(int,20,(signed char)255 < 0) \
 X(int,21,3.99) X(int,22,-3.99) X(unsigned,23,3e9) X(unsigned long,24,1.5e19) X(unsigned char,25,200.5) X(int,26,(int)3.7 + 1) X(long,27,~0u) X(long,28,~0) X(long,29,-(unsigned)1) \
 X(int,30,1.5 > 1) X(int,31,!0.5) X(int,32,0.5 && 1) X(long,33,1 ? -1 : 0u) X(int,34,sizeof(1 ? 1 : 1.0)) X(int,35,sizeof('a')) X(int,36,'\x7f') X(long,37,(unsigned short)-1 + 1) \
 X(long,38,(short)40000) X(long,39,0xffffffff) X(long,40,-0x80000000) X(int,41,-1 >= sizeof(int)) X(long,42,1L << 40) X(long,43,(int)0x80000000 >> 31) X(int,44,(unsigned char)~0 == 255) X(long,45,07777777777777) X(int,46,0.1f == 0.1)
#define FL(X) X(float,60,1/3.0) X(double,61,1/3) X(double,62,1/3.0f) X(float,63,16777217) X(double,64,-1u) X(double,65,0.1f) X(double,66,0.1f + 0.2f) X(double,67,0.1f * 3) X(float,68,0xffffffffffffffff) \
 X(double,69,18446744073709551615ul) X(double,70,-0.0) X(double,71,1 ? 1 : 2.0) X(float,72,0.1) X(double,73,(float)0.1) X(double,74,(int)2.9) X(double,75,'a') X(double,76,1.0/0.0) X(double,77,(float)1e-40) X(double,78,1e10f)
LIST(INT) FL(INT)
#define ST(t,N,e) { static t s = e; t a = e; if (s != a || s != g##N) printf("static/auto differ at %d\n", N); }
struct s { unsigned char c; float f; int i; unsigned b : 3; int sb : 3; } gs = { 300, 0.1, 2.9, 15, 7 };
unsigned char ga[3] = { 256, 257, 2.5 }; short gsa[2] = { 65537, -1 }; float gfa[2] = { 1, 0.1 }; double gda[2] = { 1, 0.1f };
enum { A = -1, B2 = 1u << 3 }; int en = A < 0;
#define PI(t,N,e) P(g##N);
#define PD(t,N,e) D(g##N);
int main(void) {
  LIST(PI) FL(PD) LIST(ST) FL(ST)
  P(gs.c); D(gs.f); P(gs.i); P(gs.b); P(gs.sb); P(ga[0]); P(ga[1]); P(ga[2]); P(gsa[0]); P(gsa[1]); D(gfa[0]); D(gfa[1]); D(gda[0]); D(gda[1]); P(en); P(B2);
  return 0; }
