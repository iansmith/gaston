/* A C file for clang to write assembly of (TestMacOSAsmOfCompiler): one of
   each thing that makes clang write another directive or another way to take
   an address. It includes nothing, and is not run. */
extern int printf(const char *, ...);
extern int ext_var;
extern int ext_fn(int);
static int counter;
int glob = 5;
int zeroed[16];
const char *names[] = {"one", "two", "three"};
double scale = 1.5;
__thread int tls_var = 3;
__thread int tls_zero;
static const int table[] = {1, 2, 3, 4};
static const long wide[] = {1L << 40, 2L << 40};
struct pt { long x, y; };
__attribute__((weak)) int weak_fn(int x) { return x + 1; }
__attribute__((visibility("hidden"))) int hidden_fn(int x) { return x * 2; }
__attribute__((used, section("__DATA,__mine"))) static int mine = 7;
__attribute__((constructor)) static void at_start(void) { counter = 1; }
extern int weak_ref(void) __attribute__((weak_import));
static int helper(int x) { return x * table[x & 3] + counter++; }
long sum(struct pt *p, int n) { long s = 0; for (int i = 0; i < n; i++) s += p[i].x * p[i].y + wide[i & 1]; return s; }
double fscale(double d) { return d * scale + 2.25; }
float halves(float *f, int n) { float s = 0; for (int i = 0; i < n; i++) s += f[i] * 0.5f; return s; }
void widen(long *out, const int *in, int n) { for (int i = 0; i < n; i++) out[i] = in[i]; }
void bytes(unsigned char *d, const unsigned char *a, const unsigned char *b, int n) { for (int i = 0; i < n; i++) d[i] = a[i] ^ b[i]; }
/* A variable whose name in the assembly, _numbered.v1, ends as a vector
   register is written. */
int numbered(void) { static int v1; return ++v1; }
int sw(int x)
{
	switch (x) {
	case 0: return 10;
	case 1: return 22;
	case 2: return 31;
	case 3: return 47;
	case 4: return 55;
	case 5: return 61;
	case 6: return ext_fn(x);
	default: return ext_var;
	}
}
int (*pick(int x))(int) { return x ? weak_fn : hidden_fn; }
int main(int argc, char **argv)
{
	tls_var += argc + tls_zero;
	if (weak_ref)
		counter += weak_ref();
	printf("%s %d %f\n", names[argc % 3], helper(argc) + weak_fn(glob) + hidden_fn(ext_var) + zeroed[argc & 15], fscale(argc));
	return sw(argc) + (int)sum((struct pt *)argv, 0) + pick(argc)(mine);
}
