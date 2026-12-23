/* Bit-field packing, neighbours and signedness, enums included. */
int printf(const char *, ...);
typedef unsigned char u8;
enum pos { A, B, C = 200 };
enum neg { M = -1, N, O };
typedef enum { X, Y, Z = 3 } anon;
struct e { enum pos p : 8; enum neg n : 2; anon a : 2; unsigned u : 1; };
struct straddle { int a : 20; int b : 20; short c; char d : 3; };
struct mix { char c; int a : 4; int b : 4; short s : 9; char t; long l : 37; };
struct zero { char a : 3; int : 0; char b : 3; short : 0; char c; };
struct pad { int a : 3; int : 5; int b : 7; };
struct __attribute__((packed)) pk { char c; int a : 13; long b : 41; unsigned d : 5; char e; };
union ub { int a : 5; unsigned b : 12; char c; };

int main(void)
{
	static struct e s = {C, M, Z, 1};
	struct e v;
	struct straddle st;
	struct mix m = {1, -3, 5, -200, 'x', 1L << 35};
	struct pk k;
	union ub u;
	v.p = C; v.n = M; v.a = Z; v.u = 1;
	printf("%d %d %d %d\n", v.p == C, v.n == M, v.a, v.u);
	printf("%d %d %d %d\n", s.p, s.n, s.a, s.u);
	v.p++; v.n++; v.a -= 2; printf("%d %d %d %d\n", v.p, v.n, v.a, v.u);
	st.a = -5; st.b = 300000; st.c = -1; st.d = 5; printf("%d %d %d %d %d\n", st.a, st.b, st.c, st.d, (int)sizeof st);
	printf("%d %d %d %d %c %ld %d\n", m.c, m.a, m.b, m.s, m.t, (long)m.l, (int)sizeof m);
	m.a = 7; m.s++; m.l = -1; printf("%d %d %d %d %c %ld\n", m.c, m.a, m.b, m.s, m.t, (long)m.l);
	k.c = 9; k.e = 8; k.a = -4000; k.b = 1L << 39; k.d = 31; printf("%d %d %ld %d %d %d\n", k.c, k.a, (long)k.b, k.d, k.e, (int)sizeof k);
	k.b = -1; k.d = 0; printf("%d %d %ld %d %d\n", k.c, k.a, (long)k.b, k.d, k.e);
	u.b = 0xfff; printf("%d %d %d\n", u.a, u.b, (int)sizeof u);
	{
		static struct e s1 = {C, M, Z, 1};
		static struct mix s2 = {1, -3, 5, -200, 'x', 1L << 35};
		static struct zero s3 = {1, 2, 3};
		static struct pad s4 = {1, 2};
		static struct pk s5 = {1, -2, 3, 4, 5};
		int i;
#define BYTES(obj) printf("%s %d:", #obj, (int)sizeof obj); for (i = 0; i < (int)sizeof obj; i++) printf(" %02x", ((u8 *)&obj)[i]); printf("\n")
		BYTES(s1); BYTES(s2); BYTES(s3); BYTES(s4); BYTES(s5);
	}
	return 0;
}
