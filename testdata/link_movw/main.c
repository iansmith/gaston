// The addresses that movw.s builds 16 bits at a time (R_AARCH64_MOVW_UABS_*).
extern int printf(const char *, ...);
long table[8] = {10, 11, 12, 13, 14, 15, 16, 17};
long *whole(void), *three(void), *as_tcc(void);
long small(void), medium(void), load(void);
int called(int x) { return x + 1; }
int (*function(void))(int);

int main(void)
{
	printf("%d %d %d %lx %lx %ld %d\n", whole() == table, three() == table + 3, as_tcc() == table + 5,
		small(), medium(), load(), function()(41));
	return 0;
}
