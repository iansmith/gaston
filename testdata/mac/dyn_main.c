/* The program of dyn.h. Its arguments are the plug-ins that it loads. */
#include "dyn.h"

#ifdef __APPLE__
#define EVERYWHERE ((void *)-2) /* RTLD_DEFAULT */
#else
#define EVERYWHERE ((void *)0)
#endif

int host_value = 1000;
int host_callback(int x) { return x * 3; }

static int *count = &inner_count; /* an address of a library, in data */

/* The libraries are set up before the program that is linked with them. */
__attribute__((constructor)) static void main_setup(void) { inner_note('m'); }
__attribute__((destructor)) static void main_done(void) { printf("main: done\n"); }

struct seen { int first, mine, bumped, same, outer; };

/* Every thread has its own inner_tls, and the program and the two libraries
   mean the same variable by the name. */
static void *thread(void *arg)
{
	struct seen *s = arg;
	s->first = inner_tls;
	inner_tls += s->mine;
	s->bumped = inner_bump();
	s->same = &inner_tls == inner_tls_address();
	s->outer = outer_tls_of_inner();
	return 0;
}

int main(int argc, char **argv)
{
	struct seen seen[2] = { { 0, 100 }, { 0, 200 } };
	struct outer_pair pair;
	void *threads[2];
	int i, n;

	printf("set up: %s, libdyninner %d time(s)\n", inner_order(), *count);
	printf("inner: %d\n", inner_add(2, 3));
	printf("outer: %d %d %ld %d\n", outer_twice(21), outer_sum(), outer_table[0] + outer_table[3], outer_pointer(30, 12));
	pair = outer_make(7, 1.25);
	printf("pair: %ld %.1f\n", pair.a, pair.b);

	inner_tls = 50;
	for (i = 0; i < 2; i++)
		if (pthread_create(&threads[i], 0, thread, &seen[i]))
			return 2;
	for (i = 0; i < 2; i++) {
		pthread_join(threads[i], 0);
		printf("thread %d: began at %d, then %d, the same variable %d, and for libdynouter %d\n",
		       i + 1, seen[i].first, seen[i].bumped, seen[i].same, seen[i].outer);
	}
	n = inner_bump();
	printf("first thread: %d %d %d\n", n, inner_tls, outer_tls_of_inner());

	for (i = 1; i < argc; i++) {
		void *plugin = dlopen(argv[i], 2 /* RTLD_NOW */);
		int (*run)(int);
		int *(*address)(void);
		if (!plugin) {
			printf("dlopen: %s\n", dlerror());
			return 3;
		}
		run = (int (*)(int))dlsym(plugin, "plugin_run");
		address = (int *(*)(void))dlsym(plugin, "plugin_address");
		if (!run || !address) {
			printf("dlsym: %s\n", dlerror());
			return 4;
		}
		printf("plug-in %d: set up %s\n", i, inner_order());
		n = run(7);
		printf("plug-in %d: %d, the program's variable %d, what it hides %d\n", i, n, address() == &host_value,
		       dlsym(plugin, "plugin_hidden") != 0);
		host_value++;
		n = run(8);
		printf("plug-in %d: %d\n", i, n);
		if (dlclose(plugin))
			printf("dlclose: %s\n", dlerror());
		printf("plug-in %d: closed\n", i);
	}

	/* What dlsym finds in all that is loaded: a function of a library, one
	   of the program, and not what a library keeps to itself. */
	printf("dlsym: %d %d %d %d\n", dlsym(EVERYWHERE, "outer_twice") == (void *)outer_twice,
	       dlsym(EVERYWHERE, "host_callback") == (void *)host_callback,
	       dlsym(EVERYWHERE, "outer_internal") != 0, dlsym(EVERYWHERE, "outer_hidden") != 0);
	return 0;
}
