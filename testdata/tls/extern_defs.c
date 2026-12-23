char before = 1;
__thread char pad = 1;
__thread long given = 20;
__thread long table[4] = { 1, 2, 3, 4 };
__thread long zeroed;
static __thread long calls;

long bump(long by)
{
	calls++;
	given += by;
	return given * 100 + calls * 10 + table[3];
}

long *where(void) { return &given; }
