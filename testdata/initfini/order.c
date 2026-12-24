/* Constructors run before main: by priority, then in the order of the object
 * files and of the definitions in each. When the program exits, what atexit
 * registered runs first, then the destructors in the reverse of that order,
 * and then the streams are flushed, so what a destructor prints is not lost.
 * _Exit runs none of them. The program ends in the way that its argument
 * names; other.c is linked after this file. */
#include <stdio.h>
#include <stdlib.h>

extern int other_ready;
static int ready;

static void handler_main(void) { printf("atexit main\n"); }
static void handler_constructor(void) { printf("atexit constructor\n"); }

__attribute__((constructor)) static void first(void)
{
	printf("constructor first %d\n", ready++);
	atexit(handler_constructor);
}
__attribute__((constructor(200))) static void early(void) { printf("constructor 200 %d\n", ready++); }
__attribute__((constructor(101))) static void earliest(void) { printf("constructor 101 %d\n", ready++); }
__attribute__((constructor)) static void second(void) { printf("constructor second %d\n", ready++); }
__attribute__((constructor, destructor)) static void both(void) { printf("both %d\n", ready++); }
__attribute__((constructor(65535))) static void lowest(void) { printf("constructor 65535 %d\n", ready++); }

__attribute__((destructor)) static void last(void) { printf("destructor first %d\n", ready++); }
__attribute__((destructor(200))) static void late(void) { printf("destructor 200 %d\n", ready++); }
__attribute__((destructor(101))) static void latest(void) { printf("destructor 101 %d\n", ready++); }
__attribute__((destructor)) static void second_last(void) { printf("destructor second %d\n", ready++); }

static void leave(int how)
{
	if (how == 1)
		exit(4);
	if (how == 2) {
		fflush(stdout);
		_Exit(5);
	}
}

int main(int argc, char **argv)
{
	printf("main %d %d\n", ready, other_ready);
	atexit(handler_main);
	leave(argc > 1 ? atoi(argv[1]) : 0);
	return 3;
}
