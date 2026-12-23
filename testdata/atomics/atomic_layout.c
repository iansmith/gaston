/* Size and alignment of _Atomic types and where members of them lie, as in
   gcc: the size of the plain type, and the alignment of the integer of that
   size if there is one. */
#include <stddef.h>
#include <stdio.h>

struct s2 { char c[2]; };
struct s3 { char c[3]; };
struct s4 { char c[4]; };
struct s5 { char c[5]; };
struct s8 { char c[8]; };
struct s12 { int n[3]; };
struct s16 { char c[16]; };
union u { char c[6]; short s; };
enum e { A, B };

struct members {
	char a; _Atomic char c;
	char b; _Atomic short s;
	char d; _Atomic int i;
	char e; _Atomic long l;
	char f; _Atomic struct s2 s2;
	char g; _Atomic struct s3 s3;
	char h; _Atomic struct s4 s4;
	char j; _Atomic struct s8 s8;
	char k; _Atomic struct s16 s16;
	char m; _Atomic(double) dbl;
	char n; _Atomic(void *) ptr;
	char o; _Atomic __int128 wide;
	char p;
};

#define P(T) printf(#T " %d %d  %d %d\n", (int)sizeof(_Atomic T), (int)_Alignof(_Atomic T), \
	(int)sizeof(_Atomic(T)), (int)_Alignof(_Atomic(T)))
#define O(m) printf(" %d", (int)offsetof(struct members, m))

static _Atomic struct s4 arr4[3];
static _Atomic char lone;

int main(void)
{
	P(_Bool); P(char); P(signed char); P(unsigned char); P(short); P(unsigned short);
	P(int); P(unsigned); P(long); P(unsigned long); P(long long); P(unsigned long long);
	P(float); P(double); P(long double); P(__int128); P(unsigned __int128);
	P(void *); P(char *); P(int (*)(void)); P(enum e);
	P(struct s2); P(struct s3); P(struct s4); P(struct s5); P(struct s8); P(struct s12); P(struct s16); P(union u);
	printf("members"); O(c); O(s); O(i); O(l); O(s2); O(s3); O(s4); O(s8); O(s16); O(dbl); O(ptr); O(wide); O(p);
	printf(" %d %d\n", (int)sizeof(struct members), (int)_Alignof(struct members));
	printf("objects %d %d %d\n", (int)sizeof arr4, (int)sizeof lone, (int)((unsigned long)&arr4 % 4));
	return 0;
}
