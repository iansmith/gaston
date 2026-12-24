/* _Alignof of a declared object is that of the object, which gcc gives while
   the type of the object is still incomplete: 1 then, or what the declaration
   asks for; for an enum that is not defined yet, that of unsigned int. After
   the definition it is the alignment of the type. */
int printf(const char *, ...);
extern struct u obj;
extern union uu uo;
extern enum ie eo;
extern struct u obj16 __attribute__((aligned(16)));
extern struct v objv;
int before[] = {_Alignof(obj), __alignof__(objv), _Alignof(uo), _Alignof(eo), _Alignof(obj16), _Alignof((obj))};
int early(void) { return _Alignof(obj) + 10 * __alignof__(uo); }
struct v { long double ld; };
struct u { long l; };
union uu { short s; };
enum ie { A, B };
int main(void) {
	for (int i = 0; i < 6; i++)
		printf("%d ", before[i]);
	printf("%d\n", early());
	printf("%d %d %d %d %d\n", (int)_Alignof(obj), (int)__alignof__(objv), (int)_Alignof(uo), (int)_Alignof(eo), (int)_Alignof(obj16));
	return 0;
}
