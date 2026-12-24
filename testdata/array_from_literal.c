/* GNU C: an array with static storage is initialized from a compound literal
   of its type, as if from the literal's brace-enclosed list. */
int printf(const char *, ...);
struct s {
	int a[2];
	int b;
};
typedef int A[2];
enum e { E0, E1 };

int a[2] = (int[2]){1, 2};
int u[] = (int[]){3, 4, 5};
const int c[2] = (int[2]){6, 7};
int k[2] = (const int[2]){8, 9};
char s[] = (char[]){"abc"};
char s4[4] = (char[]){"xyz"};
int m[2][2] = {(int[2]){1, 2}, {3, 4}};
int m2[2][2] = (int[2][2]){{5, 6}, {7}};
struct s v = {(int[2]){10, 11}, 12}, w = {.a = (int[2]){13, 14}};
A ta = (A){15, 16}, tb[2] = {(A){17, 18}, (A){19}};
int *p[2] = {(int[2]){20, 21}, a}; /* a pointer takes the literal's address */
enum e ea[2] = (unsigned[2]){1, 0};
int paren[2] = ((int[2]){30, 31});

int main(void) {
	static int b[] = (int[]){22, 23, 24};
	static char t[] = (char[]){"ab"};
	static struct {
		int a[2];
	} sv = {(int[2]){25, 26}};
	printf("%d %d | %d %d %d %d | %d %d | %d %d\n", a[0], a[1], u[0], u[1], u[2], (int)sizeof u, c[0], c[1], k[0], k[1]);
	printf("%s %d %s %d\n", s, (int)sizeof s, s4, (int)sizeof s4);
	printf("%d %d %d %d | %d %d %d %d\n", m[0][0], m[0][1], m[1][0], m[1][1], m2[0][0], m2[0][1], m2[1][0], m2[1][1]);
	printf("%d %d %d | %d %d %d\n", v.a[0], v.a[1], v.b, w.a[0], w.a[1], w.b);
	printf("%d %d | %d %d %d %d\n", ta[0], ta[1], tb[0][0], tb[0][1], tb[1][0], tb[1][1]);
	printf("%d %d %d | %d %d | %d %d\n", p[0][0], p[0][1], p[1] == a, ea[0], ea[1], paren[0], paren[1]);
	printf("%d %d %d %d | %s %d | %d %d\n", b[0], b[1], b[2], (int)sizeof b, t, (int)sizeof t, sv.a[0], sv.a[1]);
	return 0;
}
