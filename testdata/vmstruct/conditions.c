// Conditions on sizes and offsets that only the running program knows, among them 0, in the places where a compiler folds.
#include <stdio.h>
static void f0(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; int k; asm("mov %w0, %w1" : "=r"(k) : "r"(s.z)); asm("mov %w0, #3" : "=r"(s.a[1])); if (s.a[1] != 3) __builtin_abort();
}
static void f1(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; __builtin_memcpy(s.a, (int[2]){ 1, 2 }, 8); if (s.a[1] != 2) __builtin_abort();
}
static void f2(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; int x = ({ int k = 3; s.z = k; s.z; }) + ({ S *p = &s; p; })->z; if (x != 6) __builtin_abort();
}
static void f3(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; static int k = _Alignof(S), o = __builtin_offsetof(S, a); if (k != 4 || o != 4) __builtin_abort();
}
static void f4(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; if (__builtin_offsetof(S, z) != 4 + 4 * n || sizeof s != 8 + 4 * n) __builtin_abort();
}
static void f5(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; if ((char *)&((S *)16)->z - (char *)16 != 4 + 4 * n) __builtin_abort();
}
static void f6(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; int *q = &((S *)&s)[0].z; *q = 5; if (s.z != 5) __builtin_abort();
}
static void f7(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; unsigned char *c = (void *)&s; for (int i = 0; i < sizeof s; i++) c[i] = i; S t; t = s; if (__builtin_memcmp(&s, &t, sizeof s)) __builtin_abort();
}
static void f8(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; if ((long)&((S *)0)->z != 4 + 4 * n) __builtin_abort();
}
static void f9(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; if (&((S *)-(4 + 4L * n))->z) __builtin_abort();
}
static void f10(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; struct Q { int a[n - n]; int z; } q; if (&((struct Q *)0)->z) __builtin_abort(); if (__builtin_offsetof(struct Q, z)) __builtin_abort(); if (&q.z != q.a) __builtin_abort();
}
static void f11(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; struct Q { int a[n - n]; } q[3]; if (sizeof q) __builtin_abort(); if (&q[1] != &q[0]) __builtin_abort(); if (sizeof(struct Q)) __builtin_abort();
}
static void f12(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; if (&s.z != &s.a[n]) __builtin_abort(); if (&s.z == &s.a[n - 1]) __builtin_abort();
}
static void f13(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; S *p = &s; if ((char *)(p + 1) - (char *)p != sizeof s) __builtin_abort(); if (&p[2] - &p[0] != 2) __builtin_abort(); if (!(p + 1 > p)) __builtin_abort();
}
static void f14(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; int v[2] = { 7, 8 }; if (v[sizeof(struct { char a[n - n]; }) == 0] != 8) __builtin_abort(); if (*(v + !sizeof(struct { char a[n - n]; })) != 8) __builtin_abort();
}
static void f15(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; int k = sizeof(struct { char a[n - n]; }) ? 1 : 2; if (k != 2) __builtin_abort(); while (sizeof(struct { char a[n - n]; })) __builtin_abort();
}
static void f16(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; if (sizeof(struct { char a[n - n]; }) || 0) __builtin_abort(); if (!(sizeof(struct { char a[n - n]; }) == 0 && 1)) __builtin_abort();
}
static void f17(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; switch (sizeof(struct { char a[n - n]; })) { case 0: break; default: __builtin_abort(); }
}
static void f18(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; for (; sizeof(struct { char a[n - n]; }); ) __builtin_abort(); do n--; while (sizeof(struct { char a[1 - 1 + n - n]; }));
}
static void f19(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; static S *p; if (p) __builtin_abort(); p = &s; if (p != &s) __builtin_abort(); p = 0;
}
static void f20(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; _Bool b = !!sizeof s; const char *p = sizeof s > 3 ? "a" : "b"; if (!b || *p != 'a') __builtin_abort();
}
static void f21(int n) {
	typedef struct S { char c; int a[n]; int z; } S;
	S s; s.z = 1; S *a[2] = { &s }; a[1] = &*a[0]; if (a[1]->z != 1 || (*a[1]).z != 1 || (&s)->z != 1 || (*&s).z != 1 || a[0][0].z != 1) __builtin_abort();
}
int main(void) {
	for (int n = 2; n < 6; n++) {
		f0(n);
		f1(n);
		f2(n);
		f3(n);
		f4(n);
		f5(n);
		f6(n);
		f7(n);
		f8(n);
		f9(n);
		f10(n);
		f11(n);
		f12(n);
		f13(n);
		f14(n);
		f15(n);
		f16(n);
		f17(n);
		f18(n);
		f19(n);
		f20(n);
		f21(n);
		printf("%d\n", n);
	}
	return 0;
}
