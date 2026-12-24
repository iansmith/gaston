int f(int a) { return a; }
int v[3] __attribute__((aligned(64)));
extern __typeof__(f) a1 __attribute__((copy(f)));
extern __typeof__(f) a2 __attribute__((constructor, destructor, returns_twice));
void b1(void) { extern __typeof__(f) k; extern __typeof__(f) k1 __attribute__((constructor, copy(f))); }
typedef __typeof__(f) F;
extern F a3 __attribute__((constructor, copy(f)));
extern __typeof__(v) a4 __attribute__((copy(v)));
extern __typeof__(f) a5 __attribute__((copy(v)));
extern __typeof__(v) a6 __attribute__((copy(f)));
extern __typeof__(v) a7 __attribute__((constructor));
extern __typeof__(&f) a8 __attribute__((destructor));
extern __typeof__(f) *a9 __attribute__((copy(f)));
extern __typeof__(f(1)) a10 __attribute__((copy(f)));
