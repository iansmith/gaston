#include <stdarg.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

enum op { ADD, SUB = 5, MUL, DIV };
struct node {
	enum op op : 4;
	unsigned leaf : 1;
	union {
		long long value;
		struct node *kid[2];
	};
};
static const char *const names[] = {[ADD] = "+", [SUB] = "-", [MUL] = "*", [DIV] = "/"};
static double table[4][3] = {{1.5, 2.25}, {[2] = -3}};
extern int external;
static int counter;

static long long sum(int n, ...)
{
	va_list ap;
	long long s = 0;
	va_start(ap, n);
	while (n-- > 0)
		s += va_arg(ap, long long);
	va_end(ap);
	return s;
}

struct big {
	double d[3];
	char name[20];
};

struct big make(int x)
{
	struct big b = {{x, x / 3.0, x * 1e10}, "big"};
	return b;
}

long long eval(const struct node *n)
{
	long long a, b;
	if (n->leaf)
		return n->value;
	a = eval(n->kid[0]);
	b = eval(n->kid[1]);
	switch (n->op) {
	case ADD: return a + b;
	case SUB: return a - b;
	case MUL: return a * b;
	default: return b ? a / b : 0;
	}
}

void walk(uint32_t *p, size_t len)
{
	for (size_t i = 0; i < len; i++) {
		p[i] = (p[i] << 7 | p[i] >> 25) ^ (uint32_t)i;
		counter += external;
	}
	printf("%s %d %f %lld\n", names[MUL], counter, table[1][0] + table[0][1], sum(2, 3LL, 4LL));
	switch (counter) {
	case 1: case 2: case 3: puts("small"); break;
	case 100: case 101: case 102: case 103: case 104: puts("hundred"); break;
	default: puts(make((int)len).name);
	}
}
