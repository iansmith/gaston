int callee(int);
extern long __start_table[], __stop_table[];
long filled __attribute__((section("table"))) = 7;

int tail(int x) { return callee(x + 4); }
long entries(void) { return __stop_table - __start_table; }
long sum(void)
{
	long s = 0;
	for (long *p = __start_table; p < __stop_table; p++)
		s += *p;
	return s;
}
