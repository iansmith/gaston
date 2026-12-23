/* Output helpers for the ABI tests. They take one argument and use no
   varargs, so a test of the calling convention does not depend on printf. */
long write(int fd, const void *buf, unsigned long n);

void putl(long v)
{
	char buf[32];
	int i;
	int neg;
	unsigned long u;

	neg = v < 0;
	u = v;
	if (neg) u = 0 - u;
	i = 31;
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

/* A double, in thousandths. */
void putd(double d)
{
	putl((long)(d * 1000.0));
}
