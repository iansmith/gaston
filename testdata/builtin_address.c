// The __builtin_ name of a library function is that function where it is not
// called: its address is the function's, and its type the one gcc gives the
// function, whatever the program declares under the plain name.
int printf(const char *, ...);

double abs(double); // another function: __builtin_abs is still int (int)

typedef void *copy_fn(void *, const void *, unsigned long);

static copy_fn *const copy = __builtin_memcpy;
static void *table[] = { __builtin_strlen, &__builtin_strcmp, __builtin_memcpy };
static struct { double (*f)(double); int (*g)(int); } ops = { __builtin_sqrt, __builtin_abs };
void (*flush)(void *, void *) = __builtin___clear_cache;

static double apply(double (*f)(double), double x) { return f(x); }

#define TYPE(f) _Generic(f, \
	unsigned long (*)(const char *): "strlen", \
	int (*)(int): "int(int)", \
	double (*)(double): "double(double)", \
	double (*)(double, double): "double(double, double)", \
	void *(*)(unsigned long): "alloc", \
	int (*)(const char *, ...): "printf", \
	void (*)(void): "void(void)", \
	default: "other")

int main(void)
{
	char buf[16];
	unsigned long (*len)(const char *) = __builtin_strlen;
	int (*cmp)(const char *, const char *) = &__builtin_strcmp;
	double (*fns[3])(double) = { __builtin_fabs, __builtin_floor, __builtin_sqrt };
	static double (*root)(double) = __builtin_sqrt;

	copy(buf, "hello", 6);
	printf("%s %lu %d\n", buf, len(buf), cmp(buf, "help") < 0);
	printf("%lu %d\n", ((unsigned long (*)(const char *))table[0])("four"), ((int (*)(const char *, const char *))table[1])("a", "a"));
	printf("%d %d %d\n", table[2] == (void *)copy, (void *)len == table[0], (void *)cmp == table[0]);
	printf("%g %d %g\n", ops.f(49), ops.g(-7), root(2.25));
	printf("%g %g %g %g\n", fns[0](-1.5), fns[1](-1.5), fns[2](6.25), apply(__builtin_ceil, 1.25));

	// called through the name: the same function
	printf("%d %d %d\n", (*__builtin_strcmp)("a", "b") < 0, (&__builtin_strcmp)("b", "a") > 0, (**&__builtin_strcmp)("a", "a"));
	printf("%lu\n", (1 ? __builtin_strlen : len)("seven"));
	printf("%d %d\n", __builtin_strlen != 0, (void *)__builtin_memcpy == (void *)__builtin_memmove);

	// the type of the name
	printf("%s %s %s\n", TYPE(__builtin_strlen), TYPE(__builtin_abs), TYPE(__builtin_fabs));
	printf("%s %s %s\n", TYPE(__builtin_copysign), TYPE(__builtin_malloc), TYPE(__builtin_alloca));
	printf("%s %s %s\n", TYPE(__builtin_printf), TYPE(__builtin_abort), TYPE(__builtin_ffs));
	printf("%d %d\n", (int)sizeof(__builtin_memcpy), (int)sizeof(__builtin_memcpy(buf, buf, 0)));
	__typeof__(__builtin_strlen) *len2 = len;
	__typeof__(&__builtin_strcmp) cmp2 = cmp;
	printf("%lu %d\n", len2("ab"), cmp2("x", "x"));
	printf("%d\n", __builtin_types_compatible_p(__typeof__(__builtin_memcpy), copy_fn));

	flush(buf, buf + sizeof buf);
	return 0;
}
