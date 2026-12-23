/* Frame slots beyond the 4095-byte ADD immediate and beyond the 32760-byte
   LDR/STR immediate. */
void putl(long v);

struct S { long a, b; };

long sum(char *p, int n)
{
	int i;
	long s;
	s = 0;
	for (i = 0; i < n; i++) s = s + p[i];
	return s;
}

void fill(char *p, int n, int v)
{
	int i;
	for (i = 0; i < n; i++) p[i] = v;
}

long two(void)
{
	char a[5000];
	char b[5000];
	char c[100];
	struct S s;
	long k;
	long *p;
	fill(a, 5000, 1);
	fill(b, 5000, 2);
	fill(c, 100, 3);
	s.a = 4;
	s.b = 5;
	k = 6;
	p = &k;
	*p = *p + 1;
	return sum(a, 5000) + sum(b, 5000) + sum(c, 100) + s.a + s.b + k;
}

long huge(long x)
{
	char a[20000];
	char b[20000];
	long k;
	double d;
	k = x;
	d = 1.5;
	fill(a, 20000, 1);
	fill(b, 20000, 1);
	k = k + 1;
	d = d * 2.0;
	return sum(a, 20000) + sum(b, 20000) + k + (long)d;
}

int main(void)
{
	putl(two());
	putl(huge(5));
	return 0;
}
