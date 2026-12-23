extern int printf(const char *, ...);
int tail(int);
long entries(void), sum(void);
extern char absolute[], absolute_zero[];
extern long second_data;
long zero __attribute__((section("table")));

int callee(int x) { return x * 3; }

int main(void)
{
	zero++;
	printf("%d %ld %ld %lx %lx %ld\n", tail(1), sum() - zero, sum(), (long)absolute, (long)absolute_zero, second_data);
	return entries() == 2 ? 0 : 1;
}
