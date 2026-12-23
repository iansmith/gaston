int printf(const char *, ...);
typedef int myint; typedef char *str; enum e1 { A }; enum e2 { B }; struct s1 { int a; }; struct s2 { int a; };
typedef struct s1 s1t; union u1 { int a; };
int arr[5]; extern int open_arr[]; int f(int); char c; const int ci = 1; int *ip; const int *cip; myint mi; double d;
#define T(a, b) printf("%d", __builtin_types_compatible_p(a, b))
int main(void) {
	int n = 3; int vla[n];
	T(int, int); T(int, myint); T(int, const int); T(const int, volatile int); T(int, unsigned); T(int, long); T(char, signed char); T(char, unsigned char); printf("\n");
	T(long, unsigned long); T(unsigned long, long unsigned int); T(int *, int *); T(int *, const int *); T(int *const, int *); T(char *, str); T(void *, char *); T(int *, myint *); printf("\n");
	T(int[5], int[5]); T(int[5], int[6]); T(int[], int[5]); T(int[5], int *); T(typeof(arr), int[5]); T(typeof(open_arr), int[]); T(typeof(arr), typeof(&arr[0])); T(typeof(ip), typeof(&arr[0])); printf("\n");
	T(enum e1, enum e1); T(enum e1, enum e1 *); T(enum e1, int); T(enum e1, unsigned); T(struct s1, struct s1); T(struct s1, struct s2); T(struct s1, s1t); T(struct s1 *, s1t *); printf("\n");
	T(int (int), int (int)); T(int (int), int (long)); T(typeof(f), int (int)); T(typeof(&f), int (*)(int)); T(int (*)(int), int (*)(void)); T(int (*)(), int (*)(int)); T(void (*)(void), int (*)(void)); T(double, long double); printf("\n");
	T(typeof(c), char); T(typeof(ci), int); T(typeof(cip), int *); T(typeof(*cip), int); T(typeof(mi), int); T(typeof(d + 1), double); T(typeof(c + 1), int); T(typeof(1u), unsigned); printf("\n");
	T(typeof(vla), int[3]); T(typeof(vla), int[4]); T(float, double); T(_Bool, int); T(union u1, struct s1); T(typeof("abc"), char[4]); T(typeof(sizeof 1), unsigned long); T(__int128, long); printf("\n");
	T(int **, int **); T(int **, const int **); T(int *[2], int *[2]); T(int (*)[2], int (*)[3]); T(int (*)[], int (*)[3]); T(const char, char); T(short, short int); T(unsigned short, short); printf("\n");
	{ typedef enum { hot, dog } dingos; typedef enum { janette, laura } cranberry; typedef enum e1 e1t; enum neg { M = -1 };
	  T(enum e1, enum e2); T(dingos, cranberry); T(dingos, dingos); T(typeof(dingos), typeof(cranberry)); T(e1t, enum e1); T(e1t, enum e2); T(const dingos, dingos); T(dingos *, cranberry *);
	  T(enum neg, int); T(enum neg, unsigned); T(enum neg, enum e1); T(dingos, unsigned); T(typeof(hot), int); T(typeof(hot), typeof(laura)); T(typeof(dog), unsigned); T(dingos *, unsigned *); printf("\n"); }
	{ const enum e1 ce = A; enum e2 v2 = B; long long ll = 0;
	  T(typeof(ce), enum e1); T(typeof(ce), enum e2); T(typeof(v2), enum e2); T(typeof(v2), unsigned); T(typeof(v2), int); T(typeof(&v2), enum e2 *); T(typeof(&v2), enum e1 *); T(typeof(v2 + 1), unsigned); printf("\n");
	  T(long, long long); T(unsigned long, unsigned long long); T(long long, long long int); T(typeof(ll), long long); T(typeof(ll), long); T(long long *, long *); T(long long, signed long long); T(typeof(&ll), long long *); printf("\n");
	  T(volatile int, int); T(int *volatile, int *); T(volatile int *, int *); T(int *restrict, int *); T(const volatile char, char); T(const char *const, const char *); T(char *const *, char **); T(char **const, char **); printf("\n"); }
	printf("%d %d\n", (int)sizeof(__builtin_types_compatible_p(int, int)), __builtin_types_compatible_p(typeof(n++), int) + n);
	{ enum { K = __builtin_types_compatible_p(int, myint) }; static int si = __builtin_types_compatible_p(long, int); char a[__builtin_types_compatible_p(char, char) + 1];
	  printf("%d %d %d\n", K, si, (int)sizeof a); }
	return 0;
}
