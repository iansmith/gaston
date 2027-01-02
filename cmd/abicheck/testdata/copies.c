/* A library whose objects a program copies, by several names, and what the
   program says of them; -DUSE is the program, -DUSEALSO a second file. */
#if !defined USE && !defined USEALSO
int one = 1;
extern int one_too __attribute__((alias("one")));
extern int one_weakly __attribute__((weak, alias("one")));
_Alignas(64) char wide[100] = "wide";
__attribute__((visibility("protected"))) long guarded = 7;
const char *const strings[] = { "a", "b", 0 };
long double quad = 1.5L;
__thread long thr[9] = { 1, 2 };
__thread char thz;
int fun(int x) { return x + one; }
int fun2(int x) { return fun(x) + (int)thr[1] + thz; }
extern int fun3(int) __attribute__((alias("fun2")));
int (*const fp)(int) = fun;
int empty[0];
#elif defined USE
extern int one, one_too, one_weakly;
extern char wide[]; extern long guarded; extern const char *const strings[]; extern long double quad;
extern __thread long thr[9]; extern __thread char thz;
int fun(int), fun2(int), fun3(int);
extern int nothing __attribute__((weak)); extern int no_function(void) __attribute__((weak));
extern __thread int no_thread __attribute__((weak));
int (*pf)(int) = fun, (*pf2)(int);
int *po = &one_too; char *pw = wide + 7; const void *pn = &nothing; int (*pnf)(void) = no_function;
static __thread int mine = 3; __thread int shown[1000]; __thread _Alignas(256) int far = 4;
int main(void)
{
	pf2 = fun3;
	thr[3] = mine; shown[999] = 1; far++;
	if (&no_thread) no_thread = 1;
	return one + one_too + one_weakly + wide[3] + guarded + (strings[1] != 0) + (int)quad + (int)thr[1] + thz
		+ fun(1) + fun2(2) + pf(3) + pf2(4) + *po + (pf == fun) + (&nothing ? nothing : 0) + (no_function ? no_function() : 0);
}
#else
extern int one; extern __thread long thr[9]; int fun(int); extern __thread _Alignas(256) int far; extern __thread int shown[];
int also(void) { return one + fun(5) + (int)thr[2] + far + shown[3]; }
#endif
