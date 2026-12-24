struct s1 { int a, b[3]; struct { int c; } in; };
int *r1(void) { int l; return &l; } int *r2(int p) { return &p; } int *r3(void) { int a[3]; return a; } int *r4(void) { int a[3]; return a + 1; }
int *r5(void) { int a[3]; return &a[1]; } int *r6(void) { struct s1 v; return &v.in.c; } int *r7(void) { struct s1 v; return v.b; } int *r8(struct s1 *p) { return &p->a; }
long r9(void) { int l; return (long)&l; } long r10(void) { int l; return (long)&l + 1; } long r11(void) { int l; return 1 + (long)&l; } long r12(void) { int l; return &l - (int *)0; }
int *r13(void) { static int l; return &l; } int *r14(void) { extern int l; return &l; } int *r15(int c) { int l; return c ? &l : 0; } int *r16(void) { int l; return (0, &l); }
void *r17(void) { lab: return &&lab; } int *r18(void) { return (int[]){1}; } int *r19(void) { return &(int){1}; } int *r20(int a[3]) { return a; } int **r21(int a[3]) { return &a; }
int *r22(void) { int a[3]; return 1 + a; } int *r23(void) { int a[3]; return a - 1; } int *r24(void) { int a[2][3]; return a[1]; } int *r25(int n) { int a[n]; return a; }
int r26(void) { int l; return &l == 0; } int r27(void) { int l; return (int)(long)&l; } void *r28(void) { int l; return ({ &l; }); } int *r29(void) { int l; int *r = &l; return r; }
_Complex double *r30(void) { _Complex double z; return &z; } double *r31(void) { _Complex double z; return &__real__ z; } int *r32(int n) { int a[n][n]; return a[n-1]; } int *r33(void) { int l; return &*&l; }
_Bool r34(void) { int l; return &l; } long r35(void) { int l; return -(long)&l; } char *r36(void) { char b[3]; return (char *)(void *)b; } long r37(void) { int l; return (long)&l & ~7; } int *r38(int n) { int a[3]; return a - n; }
long r39(void) { int a[3]; return a - (int*)0; } long r40(void) { int l; return (long)&l - 8; } union u { int *p; }; 
/* Through conversions and other operators. */
struct s2 { int a, b[3]; struct { int c; } in; }; int n;
int *q1(void) { int l; return (int *)(long)&l; }
int *q2(void) { int l; return (int *)((long)&l + 1); }
int *q5(void) { int l; return (n++, &l); }
int *q6(void) { int l; return ({ n++; &l; }); }
int *q7(void) { int l; return ({ int k; &l; }); }
int *q8(void) { int l; return ({ &l; }); }
int *q9(void) { int l; return ({ (&l); }) + 1; }
int *q10(void) { int l; return &(&l)[1]; }
int *q11(void) { struct s2 v; return &(&v)->a; }
int *q12(void) { struct s2 v[2]; return &v[n].b[n]; }
int *q13(void) { struct s2 v[2]; return (*v).b; }
int *q14(void) { struct s2 v[2]; return v[1].b + n; }
int *q15(void) { int *l; return *&l; }
int *q16(void) { int *l[2]; return l[1]; }
int *q18(int c) { int a[2]; return 1 ? a : 0; }
int *q19(void) { register int l; int a[2]; return &a[0] + n - 1; }
void q20(void) { int l; return (void)&l; }
const int *q21(void) { int l; return &l; }
int *q22(void) { static int l; int a[2]; return &l + a[0]; }
int *q24(void) { int l; return __extension__ &l; }
char *q25(void) { return __func__; }
int (*q26(void))[2] { int a[2]; return &a; }
int *q27(int n) { int a[2][n]; return *a; }
int *q28(void) { static __thread int l; return &l; }
int *q29(void) { int l; return (int *)&l; }
int *q31(void) { int l, *p; return p = &l; }
int *q32(void) { int l; { return &l; } }
int *q33(void) { union { int i; int *p; } u; return u.p; }
int *q34(void) { struct s2 v; return &(v.in).c; }
int *q35(void) { return &((struct s2){ 1 }).a; }
int *q36(void) { int a[2]; return &n + (a - a); }
int *q37(int i) { int a[4]; return i + a; }
int *q38(int i) { int a[4]; return i + 2 + a; }
int *q39(int i) { int a[4]; return &a[i] - i; }
struct s2 *q40(void) { struct s2 v; return &v; }
int *q41(int i) { int a[4]; return &*a; }
void *q42(int i) { __label__ x; x: return (char *)&&x + 1; }
void *q44(int i) { int a[4]; return (void *)((unsigned long)a & ~15ul); }
/* Elements and members. */
struct s { int a, b[3]; struct { int c[2]; } in[2]; };
int *p1(int i) { struct s v[2]; return &v[i].in[1].c[i]; }
int *p2(int i) { struct s v[2]; return (*(v + 1)).b; }
int *p3(int i) { struct s v[2]; return (v + 1)->b; }
int *p4(int i) { struct s v[2]; return (v + 1)[i].b; }
int *p5(int i) { struct s v[2]; return &(v + 1)[i].a; }
struct s *p6(int i) { struct s v[2]; return &(v + 1)[i]; }
int *p7(int i) { int v[2][3]; return *(v + 1); }
int *p8(int i) { int v[2][3]; return *v; }
int *p9(int i) { int v[2][3]; return &v[1][i]; }
int *p10(int i) { int v[2][3]; return &(*v)[i]; }
int *p11(int i) { int v[2][3]; return (*v) + i; }
int *p12(int i) { int v[2][3]; return &(*(v + 1))[i]; }
int *p13(int n) { int v[2][n]; return &(*v)[1]; }
int *p14(int n) { struct s v; return (*&v).b; }
int *p15(int n) { struct s v[n]; return v[1].b; }
int *p17(int n) { struct s v[2]; return v->b; }
int *p18(int n) { struct s v[2]; return 1[v].b; }
void *p19(int n, ...) { __builtin_va_list ap; __builtin_va_start(ap, n); return &ap; }
int (*p20(int n))(int) { int (*f)(int); return f; }
struct s p21(void) { struct s v; return v; }
char **p22(char *a) { return &a; }
