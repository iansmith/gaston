#pragma GCC visibility push(hidden)
void oldstyle(a, b) int a; long b; { }
#pragma GCC visibility pop
int a = 1;
long b = 2;
int last_before = 3;
#pragma GCC visibility push(hidden)
int first_in = 4;
int last_in = 5;
#pragma GCC visibility pop
int first_after = 6;
void fn_last_before(void) { }
#pragma GCC visibility push(protected)
void fn_first_in(void) { }
void fn_last_in(void) { }
#pragma GCC visibility pop
void fn_first_after(void) { }
#pragma GCC visibility push(hidden)
int m1, m2 = 2, *m3, m4[3];
struct tag { int m; } obj1, obj2 = { 1 };
struct tag2 { int in_struct; };
enum en { EN1, EN2 } en_obj;
typedef struct tag T, *PT;
T typed_obj;
int (*fptr)(void);
int (*fret(void))(int) { return 0; }
int tent2;
#pragma GCC visibility pop
int tent2;
int tent3;
#pragma GCC visibility push(internal)
int tent3;
void proto_only(void);
#pragma GCC visibility pop
void proto_only(void) { }
int attr_a __attribute__((visibility("hidden")));
int attr_a __attribute__((visibility("default"))) = 1;
int attr_b __attribute__((visibility("hidden")));
int attr_b __attribute__((visibility("hidden"))) = 1;
#pragma GCC visibility push(bogus)
int bogus1 = 1;
#pragma GCC visibility push(hidden)
int bogus2 = 1;
#pragma GCC visibility pop
int bogus3 = 1;
#pragma GCC visibility pop
int bogus4 = 1;
#define DECL(n) _Pragma("GCC visibility push(hidden)") int n = 1; _Pragma("GCC visibility pop")
DECL(mac1) DECL(mac2) int mac3 = 1;
int asm_lab __asm__("asm_sym") = 1;
#pragma GCC visibility push(hidden)
int asm_lab2 __asm__("asm_sym2") = 1;
extern int weak_und __attribute__((weak));
int *use_weak(void) { return &weak_und; }
void user(void) {
	for (int i = 0; i < 1; i++) { extern int in_for; in_for = i; }
	{ void block_proto(int); block_proto(1); }
	static int stat_local; stat_local++;
}
#pragma GCC visibility pop
void body_push(void) {
	extern int bp1; bp1 = 1;
#pragma GCC visibility push(hidden)
}
int after_body = 1;
void after_body_fn(void) { }
#pragma GCC visibility pop
int closed = 1;
