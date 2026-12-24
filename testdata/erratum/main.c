// Calls the functions of sites.s, and says what the linker made of each: "adr"
// if the ADRP is an ADR, "veneer" if a branch to a veneer took the place of the
// last access, and "as it was".
extern int printf(const char *, ...);
extern int strcmp(const char *, const char *);

typedef unsigned int insn;
extern struct site {
	const char *name;
	insn *start, *access;
} sites[];
extern long far;

// Where the branch at p goes, or 0 if there is none.
static insn *branch(insn *p)
{
	return *p >> 26 == 5 ? p + ((int)(*p << 6) >> 6) : 0;
}

static const char *kind(struct site *s)
{
	int adrp = (*s->start & 0x9f000000) == 0x90000000;
	insn *veneer = branch(s->access);

	if ((*s->start & 0x9f000000) == 0x10000000)
		return veneer ? "BOTH" : "adr";
	if (!adrp)
		return "NO ADRP";
	if (!veneer)
		return (*s->access & 0x3b0003e0) == 0x39000120 ? "as it was" : "NO ACCESS";
	if ((*veneer & 0x3b0003e0) != 0x39000120 || branch(veneer + 1) != s->access + 1)
		return "BAD VENEER";
	return "veneer";
}

int main(void)
{
	far = 5000;
	for (struct site *s = sites; s->name; s++) {
		long arg[2] = {7, 0}, value = 0;
		if (strcmp(s->name, "data"))
			value = ((long (*)(long *))s->start)(arg);
		printf("%s: %s, %ld\n", s->name, kind(s), value);
	}
	return 0;
}
