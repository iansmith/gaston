/* Output helpers for the complex tests. They take one scalar argument and use
   no varargs, so a test does not depend on printf or on how a complex value is
   passed. */
long write(int fd, const void *buf, unsigned long n);

/* A decimal integer and a newline. */
void putl(long v)
{
	char buf[32];
	int i = 31;
	int neg = v < 0;
	unsigned long u = v;

	if (neg) u = 0 - u;
	buf[i] = '\n';
	do {
		i = i - 1;
		buf[i] = '0' + u % 10;
		u = u / 10;
	} while (u != 0);
	if (neg) {
		i = i - 1;
		buf[i] = '-';
	}
	write(1, buf + i, 32 - i);
}

/* 16 hexadecimal digits and a space. */
void putx(unsigned long v)
{
	char buf[17];
	int i;

	for (i = 15; i >= 0; i = i - 1) {
		buf[i] = "0123456789abcdef"[v & 15];
		v = v >> 4;
	}
	buf[16] = ' ';
	write(1, buf, 17);
}

/* The bits of a double and of a float, as putx prints them. */
void putd(double d)
{
	union { double d; unsigned long u; } v;

	v.d = d;
	putx(v.u);
}

void putf(float f)
{
	union { float f; unsigned u; } v;

	v.f = f;
	putx(v.u);
}

void puts_(const char *s)
{
	unsigned long n = 0;

	while (s[n]) n = n + 1;
	write(1, s, n);
}

void nl(void)
{
	write(1, "\n", 1);
}
