/* Conversions between integers and floating point, FP arithmetic and comparison. */
extern int printf(const char *fmt, ...);
union db { double d; unsigned long u; };
static unsigned long B(double d) { union db b; b.d = d; return b.u; }
#define P(x) printf("%ld\n", (long)(x))
#define D(x) printf("%lx\n", B(x))
double gd; float gf; struct s { float f; double d; int i; unsigned char c; } st;
double take_d(double d) { return d; }
float take_f(float f) { return f; }
int take_i(int i) { return i; }
unsigned long take_ul(unsigned long u) { return u; }
unsigned char take_uc(unsigned char u) { return u; }
double ret_d(int x) { return x; }
int ret_i(double x) { return x; }
float ret_f(double x) { return x; }
unsigned ret_u(double x) { return x; }
int main(void) {
    int i = 7, k = -3; unsigned u = 4000000000u; unsigned long ul = 0xfffffffffffff800ul; long l = -5;
    short sh = -2; unsigned char uc = 250; signed char c = 200; double d = 2.75, z = 0.0, nan = z / z, inf = 1.0 / z; float f = 0.1f;
    int x = d; P(x); x = -2.75; P(x); d = i; D(d); d = k; D(d); d = u; D(d); d = ul; D(d); d = l; D(d);
    d = sh; D(d); d = uc; D(d); d = c; D(d); d = 2.75;
    D(f); f = 0.1; D(f); f = 1 / 3.0; D(f); f = 16777217; D(f); f = ul; D(f); f = 9007199791611905l; D(f);
    P((unsigned)3e9); P((unsigned long)1.5e19 > 0x8000000000000000ul); P((long)-1e10); P((unsigned char)200.7); P((short)-300.9); P((signed char)-5.5);
    d += i; D(d); d -= k; D(d); d *= u; D(d); d /= 3; D(d); d = 1.5; i += d; P(i); i *= 1.5; P(i); i -= 0.5; P(i); uc += 1.5; P(uc); uc = 10; uc *= 25.7; P(uc);
    f = 1; f += 1; D(f); f *= 0.1; D(f); f /= 3; D(f); f++; D(f); ++f; D(f); f--; D(f); D(f++); D(--f);
    d = 1.5; d++; D(d); D(d--); D(d); D(-d); D(-z); D(-f); D(+f);
    D(i + d); D(d + i); D(i / 2.0); D(1 / 2 + d); D(f + f); D(f + d); D(f * 3); D(0.1f + 0.2f); D(0.1f + 0.2); D(0.1f == 0.1); D(f / 3);
    P(d < 2); P(2 > d); P(d == 1.5); P(d != 1); P(i < 1.5); P(u > 1.5); P(k < u + 0.0); P(-1 < 0.5f);
    P(nan < 1); P(nan <= 1); P(nan > 1); P(nan >= 1); P(nan == nan); P(nan != nan); P(!(nan < 1)); P(inf > 1e308); P(1 < nan); P(1 >= nan);
    P(!d); P(!z); P(!-z); P(nan ? 1 : 0); P(d ? 1 : 2); P(z ? 1 : 2); P(d && z); P(z || f); P(0.5 ? 1 : 2);
    if (0.25) P(1); else P(0); if (z) P(1); else P(0); while (d > 0.3) d -= 0.4; D(d); for (f = 0; f < 1; f += 0.25) P(f * 100);
    D(take_d(3)); D(take_d(u)); D(take_f(0.1)); D(take_f(7)); P(take_i(9.99)); P(take_i(-9.99)); P(take_ul(1e19) == 10000000000000000000ul); P(take_uc(255.5));
    D(ret_d(5)); P(ret_i(5.9)); D(ret_f(0.1)); P(ret_u(4e9));
    D(1 ? 1 : 2.5); D(i ? 1 : 2.5); D(i ? f : 1); D(d = i = 3.7); D(d = f = 0.1); P(i = 3.99); D(f = 0.1);
    st.f = 0.1; st.d = 1; st.i = 4.5; st.c = 65.5; D(st.f); D(st.d); P(st.i); P(st.c); st.f += 1; st.d *= 2; st.i += 1.6; st.f++; D(st.f); D(st.d); P(st.i);
    gd = 3; gf = 0.7; gd += gf; D(gd); gf -= 1; D(gf); gd++; D(gd);
    { double *dp = &gd; *dp += 1; D(*dp); *dp = i; D(gd); (*dp)++; D(gd); D((*dp)--); }
    { double a[3] = {1, 2, 3}; a[1] += 1; a[i - 1] = 7; D(a[1]); D(a[2]); a[0]++; D(a[0]); }
    { float a[2] = {1, 0.1}; a[0] += 0.1; D(a[0]); D(a[1]); }
    D(1e2f); D(1.0L); D(5 / 2); D(5 / 2.0f); P(sizeof(1.0f)); P(sizeof(f + 1)); P(sizeof(f + 1.0)); P(sizeof(1.0f * 2)); D(0x1p-3); D(.5e1); D(1e-320); D(3.4028235e38f);
    P((int)1e2); P(3.0 == 3); P((int)(0.1f * 10)); D((float)0.1); D((double)(float)0.1); D((double)0.1f); D((float)16777217); D((int)2.9 + 0.5); switch ((int)2.5) { case 2: P(22); break; default: P(0); }
    return 0;
}
