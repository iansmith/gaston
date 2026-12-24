/* A tentative definition at file scope may have the type of an enum that is
   defined further on (GNU C), as it may have a struct type that is: the object
   has the size and the alignment of the complete type. */
int printf(const char *, ...);
enum wide a, *ap = &a;
static enum wide b;
enum wide c;
volatile enum wide d;
typedef enum wide W;
W e;
static const enum wide k;
enum wide aligned16 __attribute__((aligned(16)));
enum narrow n1;
enum narrow n2;
enum wide a;
enum wide { W0 = -1L << 40, W1 = 1L << 40 };
enum narrow { N0, N1 = 200 } __attribute__((packed));
enum wide c = W1;
int main(void) {
	a = W1, b = W0, d = W1, e = W0, n1 = N1, n2 = N1;
	printf("%d %d %d %d %d %d\n", (int)sizeof a, (int)sizeof b, (int)sizeof d, (int)sizeof e, (int)sizeof k, (int)sizeof n1);
	printf("%d %d %d %d %d %d\n", *ap == W1, b == W0, c == W1, d == W1, e < 0, k == 0);
	printf("%d %d %d %d\n", n1, n2, (int)_Alignof(aligned16), (int)((unsigned long)&aligned16 % 16));
	return 0;
}
