/* fma, and the library functions that call it. */
#include <math.h>
#include <stdio.h>

static void show(const char *name, double v)
{
	union { double d; unsigned long u; } bits;
	bits.d = v;
	printf("%s %016lx\n", name, bits.u);
}

/* Rounded where libraries differ in the last digits. */
static void round13(const char *name, double v)
{
	printf("%s %.13g\n", name, v);
}

int main(void)
{
	static const double x[] = {0.12, 0.5, 0.97, 1.0, 1.03, 2.0, 10.0, 12.34, 1e-300, 1e300};
	double (*fp)(double, double, double) = fma;
	double e = 0x1p-40;
	float ef = 0x1p-20f;
	int i;

	/* Each is 0 if the product is rounded first. */
	show("fma", fma(1 + e, 1 - e, -1));
	show("fma pointer", fp(1 + e, 1 - e, -1));
	show("fmaf", fmaf(1 + ef, 1 - ef, -1));
	show("fmaf once", fmaf(-0x1.001p-81f, 0x1.ffe002p-70f, 0x1.0002p-133f));
	show("fma zero", fma(-0x1p-1000, 0x1p-100, 0));
	show("fmal", (double)fmal(2.5L, 2, 7));
	for (i = 0; i < sizeof x / sizeof *x; i++) {
		show("log", log(x[i]));
		show("log2", (log2)(x[i]));
		show("log10", log10(x[i]));
		show("pow", pow(x[i], 0.12));
		if (x[i] < 100 && x[i] > 0.01) {
			round13("tgamma", tgamma(x[i]));
			round13("lgamma", lgamma(x[i]));
		}
	}
	return 0;
}
