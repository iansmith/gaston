/* "aligned" more than once: for a type the last one counts, for a variable or a
   member the strictest. */
#include <stdio.h>

#define A(n) __attribute__((aligned(n)))
typedef int T1 A(32) A(16);
typedef int A(32) T2 A(16);
typedef int *A(32) T3 A(16);
typedef int (A(32) A(16) T4);
struct s1 {int a;} A(32) A(16);
struct A(32) s2 {int a;} A(16);
struct A(32) A(16) s3 {int a;};
int v1 A(32) A(16);
int *A(32) v2 A(16);
int *A(32) A(16) v3;
int (A(32) A(16) v4);
int (A(32) v5) A(16);
int A(32) (A(16) v6);
T1 A(8) w1;
T1 *A(2) w2;
int *A(2) w3;
int (A(2) w4);
typedef int T5 A(2);
typedef T1 T6 A(4);
struct m {char c;
int A(2) a;
int *A(2) b;
T5 d;
int (A(2) e);
int f A(16) A(32) A(8);
};

int old[] = {
	_Alignof(T1), _Alignof(T2), _Alignof(T3), _Alignof(T4), _Alignof(struct s1), _Alignof(struct s2),
	_Alignof(struct s3), __alignof__(v1), __alignof__(v2), __alignof__(v3), __alignof__(v4),
	__alignof__(v5), __alignof__(v6), __alignof__(w1), __alignof__(w2), __alignof__(w3),
	__alignof__(w4), _Alignof(T5), _Alignof(T6), _Alignof(int A(32) A(16)), _Alignof(int A(16) A(32)),
	_Alignof(int A(2)), _Alignof(int *A(2)), _Alignof(int *A(32) A(16)), _Alignof(int (A(32) *A(2))),
	__builtin_offsetof(struct m,a), __builtin_offsetof(struct m,b), __builtin_offsetof(struct m,d),
	__builtin_offsetof(struct m,e), __builtin_offsetof(struct m,f), _Alignof(struct m),
};

/* The same in brackets. */
#define P(n) [[gnu::aligned(n)]]
typedef int Tb1 P(32) P(16);
typedef int P(32) Tb2 P(16);
P(32) typedef int Tb3 P(16);
typedef int *P(32) P(16) Tb4;
typedef int P(32) P(16) Tb5;
struct P(32) P(16) sb1 {int a;};
struct P(16) P(32) sb2 {int a;};
struct P(32) sb3 {int a;} __attribute__((aligned(16)));struct P(32) __attribute__((aligned(16))) sb4 {int a;} ;
typedef int Tb0 P(16);
typedef Tb0 Tb6 P(4);
typedef Tb0 P(4) Tb7;
typedef __attribute__((aligned(32))) int Tb8, Tb9 __attribute__((aligned(16)));
P(32) int vb1 P(16);
int vb2 P(32) P(16);
int P(16) vb3 P(8);
struct sb5;
struct P(32) sb5;
struct P(16) sb5 {int a;};

int brackets[] = {
	_Alignof(Tb1), _Alignof(Tb2), _Alignof(Tb3), _Alignof(Tb4), _Alignof(Tb5), _Alignof(struct sb1),
	_Alignof(struct sb2), _Alignof(struct sb3), _Alignof(struct sb4), _Alignof(Tb6), _Alignof(Tb7),
	_Alignof(Tb8), _Alignof(Tb9), __alignof__(vb1), __alignof__(vb2), __alignof__(vb3),
	_Alignof(Tb0 __attribute__((aligned(4)))), _Alignof(struct sb5),
};

int main(void)
{
	for (unsigned i = 0; i < sizeof old / sizeof *old; i++)
		printf("%d ", old[i]);
	printf("\n");
	for (unsigned i = 0; i < sizeof brackets / sizeof *brackets; i++)
		printf("%d ", brackets[i]);
	printf("\n");
	return 0;
}
