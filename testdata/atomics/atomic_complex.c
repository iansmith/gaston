/* _Atomic on the complex types. _Atomic float _Complex is 8 bytes: it is read,
   written and updated in one piece, an update being a compare-and-swap loop.
   The two wider ones have only their layout here, and their parts: a part of
   an atomic complex object is an ordinary object, as in gcc. The test compares
   the output with gcc's. */
#include <stdio.h>
static _Atomic float _Complex fc = 1.0f + 2.0fi;
static _Atomic(float _Complex) fc2;
static _Atomic float gf = 3.0f;
static _Atomic double gd = 4.0;
static _Atomic int gi = 5;
struct holder { char c; _Atomic float _Complex z; char d; _Atomic double _Complex w; _Atomic long double _Complex l; };
static void show(const char *what, float _Complex z) { printf("%s %g %g\n", what, __real__ z, __imag__ z); }
static float _Complex pass(_Atomic float _Complex z) { return z; }
int main(void)
{
	float _Complex p = 0.5f - 1.5fi;
	_Atomic float _Complex local = 2.0f;
	_Atomic float _Complex *ptr = &fc;
	printf("layout %d %d %d %d %d %d\n", (int)sizeof(_Atomic float _Complex), (int)_Alignof(_Atomic float _Complex),
		(int)sizeof(_Atomic double _Complex), (int)_Alignof(_Atomic double _Complex),
		(int)sizeof(_Atomic long double _Complex), (int)_Alignof(_Atomic long double _Complex));
	printf("members %d %d %d %d\n", (int)__builtin_offsetof(struct holder, z), (int)__builtin_offsetof(struct holder, w),
		(int)__builtin_offsetof(struct holder, l), (int)sizeof(struct holder));
	show("load", fc);
	fc = p; show("store", fc);
	fc2 = fc; show("copy", fc2);
	fc += p; show("+=", fc);
	fc -= 1; show("-= int", fc);
	fc *= p; show("*=", fc);
	fc /= 2.0; show("/= double", fc);
	fc *= 2.0fi; show("*= i", fc);
	show("post++", fc++); show("after", fc);
	show("pre--", --fc);
	show("unary", -fc + ~fc);
	show("binary", fc * fc2 + 1);
	printf("eq %d %d %d\n", fc == fc, fc != fc2, fc == 0);
	printf("parts %g %g\n", __real__ fc, __imag__ fc);
	gf += fc2; printf("real += complex %g\n", gf);
	gd = fc; printf("real = complex %g\n", gd);
	gi += fc2; printf("int += complex %d\n", gi);
	gi = 7; fc = gi; show("complex = int", fc);
	fc = gf; show("complex = atomic float", fc);
	show("through pointer", *ptr); *ptr += local; show("ptr +=", *ptr);
	show("local", local); local = local * p; show("local *", local);
	show("pass", pass(fc2));
	show("cond", gi ? fc : fc2);
	show("comma", (fc = p, fc));
	show("assign chain", fc = fc2 = 3.0f + 4.0fi);
	printf("generic %d %d %d\n", _Generic(fc, float _Complex: 1, default: 2), _Generic(&fc, _Atomic float _Complex *: 1, float _Complex *: 2, default: 3),
		_Generic(fc + 1, float _Complex: 1, default: 2));
	{
		__typeof__(fc) same; __typeof__((void)0, fc) plain;
		printf("typeof %d %d\n", _Generic(&same, _Atomic float _Complex *: 1, default: 2), _Generic(&plain, float _Complex *: 1, default: 2));
	}
	{
		static _Atomic double _Complex dc;
		static _Atomic long double _Complex lc;
		__real__ dc = 1.5; __imag__ dc = -2.5;
		__real__ lc = 3.5L; __imag__ lc += 4.5L;
		__real__ fc = 5.5f; __imag__ fc -= 6.5f; __real__ fc++;
		printf("wide parts %g %g %Lg %Lg %g %g\n", __real__ dc, __imag__ dc, __real__ lc, __imag__ lc, __real__ fc, __imag__ fc);
		printf("part types %d %d %d\n", _Generic(&__real__ fc, float *: 1, _Atomic float *: 2, default: 3),
			_Generic(&__imag__ dc, double *: 1, _Atomic double *: 2, default: 3), (int)sizeof(__real__ lc));
	}
	return 0;
}
