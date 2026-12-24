/* __VA_OPT__(tokens) in a variadic macro: the tokens when the call has
   variable arguments, nothing when it has none. */
#include <stdio.h>

#define EMPTY
#define LOG(fmt, ...) printf(fmt "\n" __VA_OPT__(,) __VA_ARGS__)
#define INIT(name, ...) int name[] = { 0 __VA_OPT__(,) __VA_ARGS__ }
#define STR(...) #__VA_OPT__(<__VA_ARGS__>)
#define JOIN(a, ...) a ## __VA_OPT__(_ ## __VA_ARGS__)
#define COUNT(a, args...) (1 __VA_OPT__(+ 1))

int main(void)
{
	INIT(one);
	INIT(four, 1, 2, 3);
	int x = 1, x_y = 2;

	LOG("plain");
	LOG("%d %d", 1, 2);
	LOG("%d %d", (int)(sizeof one / sizeof *one), (int)(sizeof four / sizeof *four));
	LOG("[%s] [%s] [%s]", STR(), STR(a, b), STR(EMPTY));
	LOG("%d %d %d", JOIN(x), JOIN(x, y), JOIN(x, EMPTY));
	LOG("%d %d %d", COUNT(0), COUNT(0, 0), COUNT(0, EMPTY));
	return 0;
}
