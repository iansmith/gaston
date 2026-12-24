// The program of relink_test.go: main.c, part1.c, part2.c and member.c make
// one program, whose two parts are also linked into one object first.
int printf(const char *, ...);
int strcmp(const char *, const char *);

struct reg {
	const char *name;
	int (*fn)(int);
};
extern const struct reg __start_reg[], __stop_reg[];

extern int part1_sum(void), part2_sum(void);
extern const char *part1_name(int), *part2_name(int);
extern int weakly(void), only_weak(void);
extern int hidden_user(void);
extern int shared_count, big_common[];
extern _Thread_local int tl1, tl2;
extern int tl_sum(void);
extern int ctor_order;
extern int member_user(void);

int main(void) {
	printf("sums %d %d\n", part1_sum(), part2_sum());
	printf("names %s %s %s %s\n", part1_name(1), part2_name(1), part1_name(2), part2_name(2));
	printf("same text %d\n", strcmp(part1_name(2), part2_name(2)));
	printf("weak %d %d\n", weakly(), only_weak());
	printf("hidden %d\n", hidden_user());
	shared_count += 3;
	big_common[5] = 7;
	printf("common %d %d\n", shared_count, big_common[5] + big_common[0]);
	tl1 += 1;
	printf("tls %d %d %d\n", tl1, tl2, tl_sum());
	printf("constructors %d\n", ctor_order);
	for (const struct reg *r = __start_reg; r < __stop_reg; r++)
		printf("reg %s %d\n", r->name, r->fn(1));
	printf("member %d\n", member_user());
	return 0;
}
