/* -Woverflow with -pedantic: a constant that a signed type does not have and
   the unsigned type of its width has is then no longer taken for meant,
   unless the constant itself has that width. See
   TestOverflowConversionPedantic. */
int a1 = 4294967295, a2 = 4294967295u, a3 = 0xffffffff, a4 = 4294967295L, a5 = 0x80000000, a6 = 0x80000000L;
int b1 = 4294967296, b2 = 2147483648, b3 = -2147483648, b4 = (unsigned)-1, b5 = (unsigned char)200;
signed char c1 = 200, c2 = 200u, c3 = 200L, c4 = 255, c5 = 256, c6 = '\377', c7 = (char)200, c8 = (unsigned char)200;
short d1 = 40000, d2 = 65535, d3 = (unsigned short)65535, d4 = 0xffff, d5 = 65536;
long e1 = 18446744073709551615u, e2 = 0x8000000000000000;
unsigned f1 = -1, f2 = -1L, f3 = 4294967295, f4 = 4294967296;
unsigned char g1 = -1, g2 = 255, g3 = -128, g4 = -129;
char h1 = 200, h2 = -1;
_Bool i1 = 2;
enum n { N = -1, M } j1 = 4294967295, j2 = 0xffffffff;
enum u { U, V = 4000000000 } k1 = -1;
int k3 = (enum u)4000000000;
struct s { int b : 4; signed char c : 4; long l : 40; unsigned u : 4; } l1 = {15, 15, 0xffffffffff, -1}, l2 = {8, 7, 0x8000000000, 15}, l3 = {16, 16, 0x10000000000, 16};
int m1[2] = {4294967295, 1}, m2 = 1 ? 4294967295 : 0;
void g(int, short, signed char);
int n1(void) { g(4294967295, 40000, 200); return 4294967295; }
int n2(int x) { x = 4294967295; x += 4294967295; return x; }
int n3(int x) { switch (x) { case 4294967295: return 1; case 0x80000000: return 2; } return (int)4294967295; }
int n4(void) { return __extension__ 4294967295; }
int n5(void) { return sizeof(int[4294967295 ? 1 : 2]); }
__extension__ int o1 = 4294967295;
int o2 = __extension__ (4294967295);
int o3 = 4294967295;
