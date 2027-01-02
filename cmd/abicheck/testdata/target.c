/* What the C front end knows of the target. */
#include <stdarg.h>
#include <arm_neon.h>
#include <float.h>
#include <limits.h>
#include <stddef.h>
va_list global; int sizes[] = { sizeof(va_list), _Alignof(va_list), sizeof(long double), _Alignof(long double), (char)-1 < 0, sizeof(wchar_t), (wchar_t)-1 < 0,
	_Alignof(max_align_t), __BIGGEST_ALIGNMENT__, sizeof(long), LDBL_DIG, CHAR_MAX, _Alignof(float32x4x3_t), sizeof(float32x4x3_t), offsetof(va_list, __gr_offs), offsetof(va_list, __vr_offs) };
struct hfa1 { float a; }; struct hfa2 { double a, b; }; struct hfa3 { float a[3]; }; struct hfa4 { struct hfa2 a, b; }; struct hfa5 { double a[5]; };
struct mix { int a; float b; }; struct i12 { int a[3]; }; struct i16 { long a, b; }; struct big { long a[3]; }; struct hva { float32x4_t a, b; };
struct hvam { float32x2_t a, b, c; }; struct quads { long double a, b; }; union hu { double a; float b; }; struct al16 { _Alignas(16) long a; }; struct c1 { char a; }; struct e {};
struct h16 { __fp16 a, b; }; struct bf { int a : 3; long b : 40; };
#define PASS(T, n) T n##_id(int i, T x, double d, T y, char c, T z) { return i ? x : c ? y : z; } T n##_call(T *p) { return n##_id(1, p[0], 2.5, p[1], 3, p[2]); } \
	T n##_va(int k, ...) { va_list a, b; va_start(a, k); va_copy(b, a); T r = va_arg(a, T); while (k--) r = va_arg(b, T); va_end(a); va_end(b); return r; } T n##_vc(T *p) { return n##_va(3, p[0], 1.5, p[1], p[2]); }
PASS(struct hfa1, hfa1) PASS(struct hfa2, hfa2) PASS(struct hfa3, hfa3) PASS(struct hfa4, hfa4) PASS(struct hfa5, hfa5) PASS(struct mix, mix)
PASS(struct i12, i12) PASS(struct i16, i16) PASS(struct big, big) PASS(struct hva, hva) PASS(struct hvam, hvam) PASS(struct quads, quads) PASS(union hu, hu)
PASS(struct al16, al16) PASS(struct c1, c1) PASS(struct h16, h16) PASS(struct bf, bf) PASS(long double, ld) PASS(__int128, i128) PASS(float32x4_t, vec) PASS(float32x2_t, vecd)
PASS(_Complex double, cd) PASS(_Complex float, cf) PASS(long, lo) PASS(double, db) PASS(void *, ptr)
int many(int a, struct i16 b, struct i16 c, struct i16 d, struct i16 e, int f, struct al16 g, long double h, struct hfa4 i, struct hfa4 j, struct hfa4 k, float l) { return a + b.a + c.a + d.b + e.a + f + g.a + (int)h + (int)k.b.b + (int)l; }
typedef int v4si __attribute__((vector_size(16))); typedef double v8df __attribute__((vector_size(64)));
v4si ops(v4si a, v4si b) { return (a + b * a) ^ (a > b) | a << 3 | a / b; } v8df opd(v8df a, v8df b) { return a * b - a / b; }
int builtins(void *p) { __builtin_prefetch(p, 1, 2); return (__builtin_frame_address(0) == p) + (__builtin_return_address(0) == p) + __builtin_popcountl((long)p) + __builtin_ctz((int)(long)p); }
double fused(double a, double b, double c) { return __builtin_fma(a, b, c) + __builtin_sqrt(a) + __builtin_floor(b) + __builtin_copysign(a, c); }
__attribute__((target("+crc+aes"))) uint8x16_t crypt(uint8x16_t a) { return vaeseq_u8(a, a); }
__attribute__((aligned(64))) void aligned_function(void) {}
