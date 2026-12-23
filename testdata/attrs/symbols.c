/* Every combination musl writes, and the positions around it. TestAttrSymbols
 * compares the symbol table with gcc's. */
#define weak __attribute__((__weak__))
#define hidden __attribute__((__visibility__("hidden")))
#define weak_alias(old, new) \
	extern __typeof(old) new __attribute__((__weak__, __alias__(#old)))

/* lists, runs, and each side of the specifiers */
__attribute__((__weak__, __visibility__("hidden"))) int list_prefix(void) { return 1; }
int __attribute__((__weak__)) __attribute__((visibility("protected"))) run_middle(void) { return 2; }
weak hidden int macros(void) { return 3; }
hidden int proto_suffix(void) __attribute__((__weak__));
int proto_suffix(void) { return 4; }

/* on the prototype only, or on a redeclaration after the definition */
hidden int decl_hidden(int);
int decl_hidden(int x) { return x; }
int late_weak(void) { return 5; }
extern int late_weak(void) weak;

/* two declarators: each takes its own attribute, a prefix goes to both */
hidden int two_a(int), two_b(int);
int two_a(int x) { return x; }
int two_b(int x) { return x; }
int first __attribute__((__weak__)) = 1, second = 2;
int third = 3, fourth __attribute__((__weak__)) = 4;
extern __typeof(first) weak fifth, sixth;

/* aliases */
static int impl(void) { return 6; }
weak_alias(impl, alias_static);
weak_alias(decl_hidden, alias_fun);
int obj = 9;
weak_alias(obj, alias_obj);
int alias_strong(void) __attribute__((alias("impl")));
extern hidden __typeof(impl) alias_hidden __attribute__((__alias__("impl")));

/* undefined */
extern weak hidden const unsigned long undef_array[];
extern weak hidden void (*undef_a)(void), (*undef_b)(void);
weak int undef_fun(int);
hidden int undef_hidden(int);

int use(int x)
{
	extern int undef_local __attribute__((__weak__));
	int aligned_local __attribute__((__aligned__(16))) = x;
	if (undef_array[0]) (*undef_a)(), (*undef_b)();
	return undef_fun(aligned_local) + undef_hidden(x) + undef_local + fifth + sixth;
}
