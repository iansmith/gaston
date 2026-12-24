/* __attribute__((aligned(N))) on functions: what __alignof__ says and where
   the code is. The attribute may be on any declaration, also one after the
   definition; an alignment under an instruction's 4 bytes changes nothing. */
int printf(const char *, ...);

void plain(void) {}
void f256(void) __attribute__((aligned(256)));
void f256(void) {}
__attribute__((aligned(64))) int f64(int x) { return x + 1; }
static void s32(void) __attribute__((aligned(32)));
static void s32(void) {}
void f2(void) __attribute__((aligned(2)));
void f2(void) {}
void f1(void) __attribute__((aligned(1)));
void f1(void) {}
void pad(void) {}
__attribute__((aligned(4096))) void page(void) {}
void biggest(void) __attribute__((aligned));
void biggest(void) {}
extern void elsewhere(void) __attribute__((aligned(128)));
void twice(void) __attribute__((aligned(16)));
void twice(void) __attribute__((aligned(64)));
void twice(void) {}
void later(void) {}
void later(void) __attribute__((aligned(32)));
__attribute__((section(".text.own"), aligned(512))) int own(int x) { return x * 3; }
__attribute__((section(".text.own"))) int own_plain(int x) { return x * 5; }
__attribute__((section(".text.own"), aligned(128))) int own128(int x) { return x * 7; }
__attribute__((aligned(64))) static inline int inl(int x) { return x - 1; }
typedef void fn(void);

#define AT(f, n) ((int)((unsigned long)(f) % (n)))

int main(void)
{
	void (*p)(void) = f256;
	printf("alignof: %d %d %d %d %d %d %d %d %d %d %d %d %d\n", (int)__alignof__(plain), (int)__alignof__(f256),
		(int)__alignof__(f64), (int)__alignof__(s32), (int)__alignof__(f2), (int)__alignof__(f1), (int)__alignof__(page),
		(int)__alignof__(biggest), (int)__alignof__(elsewhere), (int)__alignof__(twice), (int)__alignof__(later),
		(int)__alignof__(own), (int)__alignof__(inl));
	printf("designators: %d %d %d %d %d %d\n", (int)__alignof__(*plain), (int)__alignof__(*f256), (int)__alignof__((f256)),
		(int)__alignof__(**f256), (int)__alignof__(*p), (int)__alignof__(fn));
	printf("placed: %d %d %d %d %d %d %d %d %d %d\n", AT(f256, 256), AT(f64, 64), AT(s32, 32), AT(page, 4096), AT(biggest, 16),
		AT(twice, 64), AT(later, 32), AT(own, 512), AT(own128, 128), AT(inl, 64));
	plain(); f256(); s32(); f2(); f1(); pad(); page(); biggest(); twice(); later(); p();
	printf("called: %d %d %d %d %d\n", f64(1), own(2), own_plain(3), own128(4), inl(5));
	return 0;
}
