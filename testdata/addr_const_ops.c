/* Constant expressions with two addresses in the same object: what their
   offsets give is a constant (difference, comparison), and so is x | x. The
   sum of two addresses is not (see TestGNUExtensionErrors): it used to fold
   to the sum of the offsets. */
int printf(const char *, ...);
int g, arr[5];
struct s { int a; long b; } sv;
static long or = (long)&g | (long)&g, and = (long)&arr[2] & (long)&arr[2], xor = (long)&g ^ (long)&g;
static long diff = (long)&arr[4] - (long)&arr[1], pdiff = &arr[4] - &arr[1], mdiff = (char *)&sv.b - (char *)&sv;
static int eq = (long)&g == (long)&g, lt = (long)&arr[1] < (long)&arr[2], gt = &arr[1] > &arr[2], ne = &sv.b != (long *)&sv, le = (long)&arr[3] <= (long)&arr[3];
static long both = ((long)&g | (long)&g) == (long)&g, land = (long)&g && (long)&g;
int main(void) {
	printf("%d %d %ld\n", or == (long)&g, and == (long)&arr[2], xor);
	printf("%ld %ld %ld\n", diff, pdiff, mdiff);
	printf("%d %d %d %d %d %ld %ld\n", eq, lt, gt, ne, le, both, land);
	return 0;
}
