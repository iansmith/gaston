/* typeof of a string literal is an array of its characters. */
#include <stddef.h>
#include <stdio.h>
#include <string.h>

#define COPY(s) ({ __typeof__(s) c_; memcpy(c_, s, sizeof c_); c_[0] = 'J'; (int)printf("%s %d\n", c_, (int)sizeof c_); })

static __typeof__("abc") file = "xyz";

int main(void)
{
	__typeof__("abc") v = "hi", *p = &v;
	__typeof__(L"ab") w = { 1, 2, 3 };
	char (*q)[4] = p;
	__typeof__(&"abc"[0]) s = "decayed";

	printf("%d %d %d %d\n", (int)sizeof v, (int)sizeof *p, (int)sizeof w, (int)sizeof(__typeof__("")));
	printf("%s %s %s %d\n", v, file, s, (int)((*q)[1] + w[2]));
	return COPY("hello") != 8;
}
