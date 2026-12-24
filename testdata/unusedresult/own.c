/* A function of the program's own that has the name of a library function. */
static int strdup(int n) { return n; }
static void *malloc(unsigned long n) { return (void *)n; }
int calloc(int);
void f(void)
{
	strdup(1);
	malloc(1);
	calloc(1);
}
