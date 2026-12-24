/* Arithmetic of the complex types with integer parts, over a table of values
   that wrap, for each of the thirteen part types. gcc computes in the part type
   itself: a product by the plain formula, and a quotient with the method it
   uses for floating parts at -O0, in integer operations:

	if (|br| < |bi|) { r = br / bi; d = br * r + bi; (ar * r + ai) / d, (ai * r - ar) / d }
	else             { r = bi / br; d = bi * r + br; (ai * r + ar) / d, (ai - ar * r) / d }

   which is not the quotient rounded toward zero: (7+3i) / (2-5i) is 0+1i.
   A line is a sum over the second operands; with -DDETAIL every result is
   printed. No divisor is zero: the 128-bit division is a function. */
void putl(long v);
void putx(unsigned long v);
void puts_(const char *s);
void nl(void);

#define N 9
static volatile long vals[N] = { 0, 1, -1, 3, -7, 100, 0x7f, -0x8000, 0x7fffffff };
static volatile long wide[N] = { 0, 2, -3, 0x80, 0x1234, -0x80000000L, 0x100000001, 0x7ffffffffffffff0, -0x4000000000000001 };

static unsigned long sum;

static void add(unsigned long bits)
{
	sum = (sum ^ bits) * 0x100000001b3 + (sum >> 47);
#ifdef DETAIL
	putx(bits);
#endif
}

#define TABLE(name, T, out) \
static void name(void) \
{ \
	int i, j, k, l, op; \
	for (op = 0; op < 9; op++) { \
		sum = 0; \
		for (i = 0; i < N; i++) for (j = 0; j < N; j++) { \
			volatile _Complex T a; \
			__real__ a = vals[i] + wide[j]; __imag__ a = wide[i] - vals[j]; \
			for (k = 0; k < N; k++) for (l = 0; l < N; l++) { \
				volatile _Complex T b; \
				volatile T s = wide[k] + vals[l]; \
				_Complex T z; \
				__real__ b = vals[k] ^ wide[l]; __imag__ b = wide[k] + vals[l]; \
				if (op >= 4 && op != 8 && (op == 5 || op == 6 ? s == 0 : b == 0)) continue; \
				switch (op) { \
				case 0: z = a + b; break; \
				case 1: z = a - b; break; \
				case 2: z = a * b; break; \
				case 3: z = s * a - b * s + (a == b) + (a != s) * 1i; break; \
				case 4: z = a / b; break; \
				case 5: z = a / s; break; \
				case 6: z = b; z /= s; z -= a; break; \
				case 7: z = s / b; break; \
				default: z = a; z *= b; z += s; z = -z + ~b; break; \
				} \
				out(__real__ z); out(__imag__ z); \
			} \
		} \
		puts_(#T); putl(op); putx(sum); nl(); \
	} \
}

#define OUT(v) add((long)(v))
#define OUT128(v) (add((unsigned long)(v)), add((unsigned long)((unsigned __int128)(v) >> 64)))

TABLE(tc, char, OUT)
TABLE(tsc, signed char, OUT)
TABLE(tuc, unsigned char, OUT)
TABLE(ts, short, OUT)
TABLE(tus, unsigned short, OUT)
TABLE(ti, int, OUT)
TABLE(tu, unsigned, OUT)
TABLE(tl, long, OUT)
TABLE(tul, unsigned long, OUT)
TABLE(tll, long long, OUT)
TABLE(tull, unsigned long long, OUT)

/* The 128-bit types, from operands that use the upper half. */
#define TABLE128(name, T) \
static void name(void) \
{ \
	int i, j, k, l, op; \
	for (op = 0; op < 6; op++) { \
		sum = 0; \
		for (i = 0; i < N; i++) for (j = 0; j < N; j++) { \
			volatile _Complex T a; \
			__real__ a = (T)wide[i] * wide[j] + vals[i]; __imag__ a = ((T)vals[j] << 70) - wide[i]; \
			for (k = 0; k < N; k++) for (l = 0; l < N; l++) { \
				volatile _Complex T b; \
				volatile T s = ((T)wide[k] << 40) + vals[l]; \
				_Complex T z; \
				__real__ b = (T)vals[k] * wide[l]; __imag__ b = (T)wide[k] * 0x10001 + vals[l]; \
				if (op >= 4 && (op == 5 ? s == 0 : b == 0)) continue; \
				switch (op) { \
				case 0: z = a + b; break; \
				case 1: z = a - b; break; \
				case 2: z = a * b; break; \
				case 3: z = s * a - b * s + (a == b) + (a != s) * 1i; z = -z + ~b; break; \
				case 4: z = a / b; break; \
				default: z = a / s; break; \
				} \
				OUT128(__real__ z); OUT128(__imag__ z); \
			} \
		} \
		puts_(#T); putl(op); putx(sum); nl(); \
	} \
}

TABLE128(ti128, __int128)
TABLE128(tu128, unsigned __int128)

int main(void)
{
	tc(); tsc(); tuc(); ts(); tus(); ti(); tu(); tl(); tul(); tll(); tull(); ti128(); tu128();
	return 0;
}
