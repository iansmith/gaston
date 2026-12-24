/* -Wsizeof-array-argument: sizeof of a parameter that is declared as an array
   is the size of a pointer. gcc 13 warns wherever the sizeof stands, evaluated
   or not, and names the pointer type. Every line here has the warnings of
   gcc 13, or none: see TestSizeofArrayArgumentWarning. */
typedef int arr_t[4];
typedef int *ptr_t;
struct s { int m[4]; };
int y;
void f1(int a[]) { y = sizeof(a); }
void f2(int a[4]) { y = sizeof(a); }
void f3(int a[4]) { y = sizeof a; }
void f4(int a[static 4]) { y = sizeof(a); }
void f5(int n, int a[n]) { y = sizeof(a); }
void f6(int a[][4]) { y = sizeof(a); }
void f7(int a[][4]) { y = sizeof(*a); }
void f8(int a[][4]) { y = sizeof(a[0]); }
void f9(arr_t a) { y = sizeof(a); }
void f10(int *a) { y = sizeof(a); }
void f11(ptr_t a) { y = sizeof(a); }
void f12(char a[]) { y = sizeof(a) / sizeof(a[0]); }
void f13(char a[]) { y = sizeof((a)); }
void f14(char a[]) { y = sizeof(a + 0); }
void f15(char a[]) { y = sizeof(&a); }
void f16(char a[]) { y = sizeof(*a); }
void f17(char a[]) { y = sizeof(a[0]); }
void f18(const char a[]) { y = sizeof(a); }
void f19(char a[const]) { y = sizeof(a); }
void f20(struct s a[2]) { y = sizeof(a); }
void f21(int a[4]) { y = _Alignof(a); }
void f22(int a[4]) { __typeof__(a) b; y = sizeof(b); }
void f23(int a[4]) { y = sizeof(__typeof__(a)); }
void f24(int a[4]) { y = 0 ? sizeof(a) : 1; }
void f25(int a[4]) { y = sizeof(sizeof(a)); }
void f26(int a[4]) { y = 1 || sizeof(a); }
void f27(void (*a)(int[4])) { y = sizeof(a); }
void f28(int a[4]) { int *b = a; y = sizeof(b); }
void f29(int a[4]) { { int a[4]; y = sizeof(a); } }
void f30(int a[4]) { y = sizeof(a) * 2; y += sizeof(a); }
void f31(a) int a[4]; { y = sizeof(a); }
void f32(int (a)[4]) { y = sizeof(a); }
void f33(int (*a)[4]) { y = sizeof(a); y = sizeof(*a); }
void f34(int a[4]) { y = sizeof(a[0]) * 4; }
#define COUNT(x) (sizeof(x) / sizeof((x)[0]))
void f35(int a[4]) { y = COUNT(a); }
void f36(int a[4]) { if (0) y = sizeof(a); }
void f37(int a[4]) { y = __builtin_offsetof(struct s, m[sizeof(a)]); }
void f38(int a[4]) { static int k = sizeof(a); y = k; }
void f40(int a[4]) { y = sizeof(a, 1); }
void f41(int a[4]) { y = sizeof(1, a); }
void f42(int a[4]) { y = sizeof(1 ? a : a); }
void f43(int a[4]) { y = sizeof(__extension__ a); }
void f44(int a[4]) { y = sizeof(*&a); }
void f45(int a[4]) { y = sizeof(typeof(a)); }
int f47(int a[4]) { return sizeof(a); }
void f48(int a[4]) { y = __alignof__(a); }
void f49(register int a[4]) { y = sizeof(a); }
void f50(int a[4]) { y = sizeof(a) == sizeof(int *); }
typedef unsigned char u8;
typedef struct s s_t;
union u { int i; };
enum e { E0 };
void t1(unsigned char a[]) { y = sizeof(a); }
void t2(long long a[]) { y = sizeof(a); }
void t3(const int a[]) { y = sizeof(a); }
void t4(volatile int a[]) { y = sizeof(a); }
void t5(int a[const]) { y = sizeof(a); }
void t6(int a[restrict]) { y = sizeof(a); }
void t7(int a[const restrict 4]) { y = sizeof(a); }
void t8(int a[volatile]) { y = sizeof(a); }
void t9(int *a[]) { y = sizeof(a); }
void t10(int (*a[])(void)) { y = sizeof(a); }
void t11(int a[][2][3]) { y = sizeof(a); }
void t12(struct s a[]) { y = sizeof(a); }
void t13(union u a[]) { y = sizeof(a); }
void t14(enum e a[]) { y = sizeof(a); }
void t15(arr_t a[2]) { y = sizeof(a); }
void t17(_Bool a[]) { y = sizeof(a); }
void t18(float a[]) { y = sizeof(a); }
void t19(double a[]) { y = sizeof(a); }
void t20(long double a[]) { y = sizeof(a); }
void t21(char *a[]) { y = sizeof(a); }
void t22(const char *const a[]) { y = sizeof(a); }
void t23(void *a[]) { y = sizeof(a); }
void t24(_Complex double a[]) { y = sizeof(a); }
void t25(__int128 a[]) { y = sizeof(a); }
void t27(unsigned long a[]) { y = sizeof(a); }
void t28(signed char a[]) { y = sizeof(a); }
void t29(short a[]) { y = sizeof(a); }
void t30(unsigned short a[]) { y = sizeof(a); }
void t31(unsigned a[]) { y = sizeof(a); }
void t32(long a[]) { y = sizeof(a); }
void t33(unsigned long long a[]) { y = sizeof(a); }
void t36(__typeof__(int[4]) a) { y = sizeof(a); }
void t37(char a[]) { y = ({ sizeof(a); }); }
void t38(char a[]) { int k = sizeof(a); y = k; }
void t39(char a[]) { int k[2] = { [1] = sizeof(a) }; y = k[1]; }
void t41(char a[]) { switch (y) { case sizeof(a): y = 0; } }
void t45(char a[]) { { char a[4]; y = sizeof(a); } y = sizeof(a); }
void t47(char a[]) { y = sizeof(a)[0]; }
void t48(char a[]) { y = sizeof (a)[0]; }
void t50(char a[]) { y = (int)sizeof(a); }
void t51(char a[]) { for (unsigned i = 0; i < sizeof(a); i++) y++; }
void t52(char a[]) { __builtin_memset(a, 0, sizeof(a)); }
void t53(char a[], char b[]) { y = sizeof(a) + sizeof(b); }
void t54(char a[]) { y = sizeof(a) + sizeof(a); }
void t55(unsigned __int128 a[]) { y = sizeof(a); }
void t56(const volatile int a[]) { y = sizeof(a); }
void t57(int *const a[]) { y = sizeof(a); }
void t58(int (*a[2])[3]) { y = sizeof(a); }
void t59(void (*a[])(int, char *)) { y = sizeof(a); }
void t60(int a[static const 4]) { y = sizeof(a); }
void t61(char a[]) { y = _Generic(a, char *: sizeof(a), default: 0); }
void t62(char a[]) { y = _Generic(sizeof(a), default: 0); }
void t63(char a[]) { y = __builtin_constant_p(sizeof(a)); }
void t64(char a[]) { y = __builtin_types_compatible_p(__typeof__(sizeof(a)), unsigned long); }
void t65(float _Complex a[]) { y = sizeof(a); }
void t66(struct s (*a[])[2]) { y = sizeof(a); }
void t67(int a[][4]) { y = sizeof(a) + sizeof(*a) + sizeof(a[0]); }
void t68(const char a[const]) { y = sizeof(a); }
void t69(char const *volatile a[]) { y = sizeof(a); }
void t70(char a[]) { y = sizeof(a)--; }
static void t71(char a[]) { y = sizeof(a); }
static inline void t72(char a[]) { y = sizeof(a); }
void t73(char a[], ...) { y = sizeof(a); }
void (*t74(char a[]))(void) { y = sizeof(a); return 0; }
void t75(a, b) char a[]; int b; { y = sizeof(a) + sizeof(b); }
void t76(a) char *a; { y = sizeof(a); }
void t77(a) arr_t a; { y = sizeof(a); }
void v1(void (*a[])(int, char *, long)) { y = sizeof(a); }
void v2(void (*a[])()) { y = sizeof(a); }
void v3(void (*a[])(int, ...)) { y = sizeof(a); }
void v4(int *(*a[])(void)) { y = sizeof(a); }
void v5(int (*(*a[])(void))[3]) { y = sizeof(a); }
void v6(int *const volatile restrict a[]) { y = sizeof(a); }
void v7(int a[const volatile restrict]) { y = sizeof(a); }
void v8(_Complex long double a[]) { y = sizeof(a); }
void v9(_Complex int a[]) { y = sizeof(a); }
void v10(void (*a[])(int x[3], const int y, void (*)(void), struct s *)) { y = sizeof(a); }
void v12(int n, int a[n][3]) { y = sizeof(a); }
void v14(_Atomic int a[]) { y = sizeof(a); }
void v17(void (*a[])(enum e, union u *)) { y = sizeof(a); }
void v18(int (*a[][2])(void)) { y = sizeof(a); }
void v19(_Complex a[]) { y = sizeof(a); }
int main(int argc, char *argv[]) { return sizeof(argv) != sizeof(char **); }
