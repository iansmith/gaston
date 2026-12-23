/* A named parameter of type unsigned short; one grammar rule for
   "unsigned short id[N]" used to make the plain form a syntax error. */
extern int printf(const char *fmt, ...);
unsigned short next(unsigned short x) { return x + 1; }
int sum(unsigned short a, unsigned short b) { return a + b; }
int main(void) {
	printf("%d %d %d\n", next(65535), next(-2), sum(40000, 40000));
	return 0;
}
