/* "*&x" is x: _Alignof of it is that of the declared object, also while the
   type of the object is incomplete, and with the alignment that the
   declaration of the object asks for. */
int printf(const char *, ...);
extern struct u obj;
extern union uu uo;
extern enum ie eo;
extern struct u obj16 __attribute__((aligned(16)));
extern int ia[];
int ia32[3] __attribute__((aligned(32)));
char c8 __attribute__((aligned(8)));
int before[] = {__alignof__(*&obj), __alignof__(*&uo), __alignof__(*&eo), __alignof__(*&obj16),
	__alignof__(*&*&obj16), __alignof__(*(&obj)), __alignof__((*&(obj16))), __alignof__(*&ia), __alignof__(*&ia32),
	__alignof__(*&c8), __alignof__(*&ia32[1])};
int early(void) { return __alignof__(*&obj) + 10 * __alignof__(*&uo); }
struct u { long l; };
union uu { short s; };
enum ie { A, B };
int main(void) {
	for (int i = 0; i < 11; i++)
		printf("%d ", before[i]);
	printf("%d\n", early());
	printf("%d %d %d %d\n", (int)__alignof__(*&obj), (int)__alignof__(*&uo), (int)__alignof__(*&eo), (int)__alignof__(*&obj16));
	return 0;
}
