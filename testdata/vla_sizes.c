/* Variable length arrays: any element type, computed bounds, two dimensions,
 * and sizeof, which is evaluated with the bound at the declaration. */
#include <stdio.h>

struct item { long id; char *name; long n; };

static long structs(int n)
{
	struct item v[n + 1];
	long guard[2], sum = 0;
	int i;
	guard[0] = guard[1] = 7;
	for (i = 0; i <= n; i++) { v[i].id = i; v[i].name = "x"; v[i].n = 10 * i; }
	for (i = 0; i <= n; i++) sum += v[i].id + v[i].n + v[i].name[0] - 'x';
	return sum * 100 + guard[0] + guard[1];
}

static long pointers(int n, char **names)
{
	char *v[2 * n];
	long guard = 3, sum = 0;
	int i;
	for (i = 0; i < 2 * n; i++) v[i] = names[i % n];
	for (i = 0; i < 2 * n; i++) sum += v[i][0];
	return sum * 10 + guard;
}

static long grid(int n)
{
	unsigned char v[n][2];
	long w[n][3];
	long sum = 0;
	int i;
	for (i = 0; i < n; i++) {
		v[i][0] = i; v[i][1] = 2 * i;
		w[i][0] = 1; w[i][1] = i; w[i][2] = 3;
	}
	for (i = 0; i < n; i++) sum += v[i][0] * 100 + v[i][1] + w[i][0] * w[i][1] * w[i][2] * 10000;
	return sum;
}

static long sizes(int n)
{
	long a[n], b[n][3];
	struct item s[n];
	char c[n];
	long r;
	n = 100;
	r = sizeof a + sizeof b + sizeof(s) + sizeof c;
	return r * 1000 + sizeof(long[n + 1]) + sizeof(struct item[n]) % 97 + sizeof(char *[n][2]) % 89;
}

int main(void)
{
	char *names[3];
	int i;
	names[0] = "a"; names[1] = "b"; names[2] = "c";
	for (i = 1; i < 6; i += 2)
		printf("%ld %ld %ld\n", structs(i), grid(i), sizes(i));
	printf("%ld\n", pointers(3, names));
	return 0;
}
