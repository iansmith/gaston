/* A program that uses every kind of symbol of lib.c, linked in every way and
 * run by any loader: dynlink_test.go. It includes no header, so that it can be
 * linked with any C library. */
int printf(const char *, ...);
int fflush(void *);
extern int counter;
extern const char *names[];
extern int alias_of_counter;
extern const int table[4];
extern __thread int tv;
int *tv_address(void);
int next(int);
int weak_in_both(void) { return 1; }
int from_library(void);
extern int absent(void) __attribute__((weak));
extern int absent_object __attribute__((weak));

int hook(int x) { return x * 2; }
int common_here;
int (*pointer)(int) = next;
int *object = &counter;
const int *const inside = &table[2];

int main(int argc, char **argv)
{
	int (*pp)(int) = next;
	printf("%d %s\n", next(3), names[1]);
	counter = 10;
	printf("%d\n", next(1));
	printf("%d %d\n", *object, alias_of_counter);
	printf("%d\n", pointer(1));
	tv = 7;
	printf("%d %d\n", *tv_address(), &tv == tv_address());
	printf("same function: %d\n", pp == pointer);
	printf("interposed: %d %d\n", weak_in_both(), from_library());
	printf("%d %d %d\n", table[3], *inside, common_here);
	printf("absent: %d %d\n", absent != 0, &absent_object != 0);
	fflush(0);
	return argc;
}
