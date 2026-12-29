/* The first program of gaston for macOS (M1 of GAST-144): gaston compiles it,
 * the cc of the Mac links it, and it runs. */
int printf(const char *, ...);
int puts(const char *);

static const char *const names[] = { "macOS", "gaston" };
int answer = 42;

int main(int argc, char **argv)
{
	puts("hello");
	printf("hello from %s on %s: %d %.1f %s\n", names[1], names[0], answer, 1.5, argc == 1 ? "alone" : "with arguments");
	return 0;
}
